package music

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

// Recognition runs only when the user presses "Qo'shiqni yuklab olish" (music:recognize).
// Flow: recognize → find variants (YouTube) → show to user → user picks one or more → bot downloads.

var videoExtensions = map[string]bool{
	".mp4": true, ".mov": true, ".webm": true, ".mkv": true,
	".avi": true, ".m4v": true, ".3gp": true,
}

var audioExtensions = map[string]bool{
	".wav": true, ".mp3": true, ".ogg": true, ".m4a": true,
	".flac": true, ".aac": true,
}

// RecognizeSong takes a path to a file (video or audio), recognizes the song, and returns the result or error.
// Video: FFmpeg extracts audio to a temp file, then recognizers run; temp is deleted.
// Audio: file is passed to recognizers as-is.
func RecognizeSong(filePath string) (*RecognizedSong, error) {
	recognizer := NewRecognizer()
	hasACROrAudD := (recognizer.acrCloudHost != "" && recognizer.acrCloudAccessKey != "" && recognizer.acrCloudSecret != "") || recognizer.auddToken != ""
	hasShazamio := config.Env.ShazamioServiceURL != ""
	hasShazamGo := true // pure-Go Shazam client, always available
	if !hasACROrAudD && !hasShazamio && !hasShazamGo {
		return nil, fmt.Errorf("music recognition APIs not configured - please set ACRCloud, AudD, or use built-in Shazam")
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	isVideo := videoExtensions[ext]
	isAudio := audioExtensions[ext]

	var audioPath string
	if isVideo {
		extracted, err := recognizer.ExtractAudio(filePath)
		if err != nil {
			return nil, fmt.Errorf("failed to extract audio from video: %w", err)
		}
		defer os.Remove(extracted)
		audioPath = extracted
	} else if isAudio {
		audioPath = filePath
	} else {
		// Treat unknown as video (e.g. no extension)
		extracted, err := recognizer.ExtractAudio(filePath)
		if err != nil {
			return nil, fmt.Errorf("unsupported file type or failed to extract audio: %w", err)
		}
		defer os.Remove(extracted)
		audioPath = extracted
	}

	return runRecognizers(recognizer, audioPath)
}

func runRecognizers(recognizer *Recognizer, audioPath string) (*RecognizedSong, error) {
	hasACROrAudD := (recognizer.acrCloudHost != "" && recognizer.acrCloudAccessKey != "" && recognizer.acrCloudSecret != "") || recognizer.auddToken != ""
	hasShazamio := config.Env.ShazamioServiceURL != ""
	hasShazamGo := true

	// Run all configured recognizers in parallel, use first success
	var runners []func() *RecognizedSong
	if hasACROrAudD {
		r := recognizer
		path := audioPath
		runners = append(runners, func() *RecognizedSong {
			song, _ := r.RecognizeFromAudio(path)
			return song
		})
	}
	if hasShazamio {
		path := audioPath
		runners = append(runners, func() *RecognizedSong {
			song, _ := RecognizeWithShazamio(path)
			return song
		})
	}
	if hasShazamGo {
		path := audioPath
		runners = append(runners, func() *RecognizedSong {
			song, _ := RecognizeWithShazam(path)
			return song
		})
	}

	var recognizedSong *RecognizedSong
	if len(runners) == 1 {
		recognizedSong = runners[0]()
	} else {
		ch := make(chan *RecognizedSong, len(runners))
		for _, run := range runners {
			go func(fn func() *RecognizedSong) {
				if s := fn(); s != nil {
					ch <- s
				} else {
					ch <- nil
				}
			}(run)
		}
		for i := 0; i < len(runners); i++ {
			song := <-ch
			if recognizedSong == nil && song != nil {
				recognizedSong = song
			}
		}
	}

	if recognizedSong == nil {
		return nil, fmt.Errorf("music recognition failed - no song found in video")
	}
	logger.L.Infof("Music recognized via %s: %s - %s", recognizedSong.Source, recognizedSong.Artist, recognizedSong.Title)
	return recognizedSong, nil
}
