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
	if !hasACROrAudD && !hasShazamio {
		return nil, fmt.Errorf("music recognition APIs not configured - please set ACRCloud, AudD, or SHAZAMIO_SERVICE_URL")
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

	var recognizedSong *RecognizedSong
	if hasACROrAudD && hasShazamio {
		ch := make(chan *RecognizedSong, 2)
		go func() {
			song, _ := recognizer.RecognizeFromAudio(audioPath)
			if song != nil {
				ch <- song
			} else {
				ch <- nil
			}
		}()
		go func() {
			song, _ := RecognizeWithShazamio(audioPath)
			if song != nil {
				ch <- song
			} else {
				ch <- nil
			}
		}()
		for i := 0; i < 2; i++ {
			if song := <-ch; song != nil {
				recognizedSong = song
				break
			}
		}
	} else if hasACROrAudD {
		var err error
		recognizedSong, err = recognizer.RecognizeFromAudio(audioPath)
		if err != nil {
			return nil, err
		}
	} else {
		var err error
		recognizedSong, err = RecognizeWithShazamio(audioPath)
		if err != nil {
			return nil, err
		}
	}

	if recognizedSong == nil {
		return nil, fmt.Errorf("music recognition failed - no song found in video")
	}
	logger.L.Infof("Music recognized via %s: %s - %s", recognizedSong.Source, recognizedSong.Artist, recognizedSong.Title)
	return recognizedSong, nil
}
