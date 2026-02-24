package music

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/govdbot/govd/internal/logger"
)

// Recognition runs only when the user presses "Qo'shiqni yuklab olish" (music:recognize).
// Flow: Shazamio first, then ACRCloud/AudD as fallback. Then find variants (YouTube) → show to user → user picks → bot downloads.

var videoExtensions = map[string]bool{
	".mp4": true, ".mov": true, ".webm": true, ".mkv": true,
	".avi": true, ".m4v": true, ".3gp": true,
}

var audioExtensions = map[string]bool{
	".wav": true, ".mp3": true, ".ogg": true, ".m4a": true,
	".flac": true, ".aac": true,
}

// RecognizeSong takes a path to a file (video or audio), recognizes the song, and returns the result or error.
// Order: Shazamio first, then ACRCloud/AudD as fallback.
func RecognizeSong(filePath string) (*RecognizedSong, error) {
	recognizer := NewRecognizer()
	hasShazamio := recognizer.shazamioServiceURL != ""
	hasACROrAudD := (recognizer.acrCloudHost != "" && recognizer.acrCloudAccessKey != "" && recognizer.acrCloudSecret != "") || recognizer.auddToken != ""
	if !hasShazamio && !hasACROrAudD {
		return nil, fmt.Errorf("music recognition not configured (set SHAZAMIO_SERVICE_URL and/or ACRCloud/AudD credentials)")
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
		extracted, err := recognizer.ExtractAudio(filePath)
		if err != nil {
			return nil, fmt.Errorf("unsupported file type or failed to extract audio: %w", err)
		}
		defer os.Remove(extracted)
		audioPath = extracted
	}

	return runRecognizers(recognizer, audioPath)
}

// runRecognizers tries Shazamio first, then ACRCloud/AudD as fallback.
func runRecognizers(recognizer *Recognizer, audioPath string) (*RecognizedSong, error) {
	hasACROrAudD := (recognizer.acrCloudHost != "" && recognizer.acrCloudAccessKey != "" && recognizer.acrCloudSecret != "") || recognizer.auddToken != ""

	// 1. Try Shazamio HTTP service first when configured
	if recognizer.shazamioServiceURL != "" {
		song, err := RecognizeWithShazamioHTTP(audioPath)
		if err == nil && song != nil {
			logger.L.Infof("Music recognized via %s: %s - %s", song.Source, song.Artist, song.Title)
			return song, nil
		}
		logger.L.Infof("Shazamio recognition failed or no result, trying ACRCloud/AudD: %v", err)
	}

	// 2. Fallback to ACRCloud/AudD
	if hasACROrAudD {
		song, err := recognizer.RecognizeFromAudio(audioPath)
		if err == nil && song != nil {
			logger.L.Infof("Music recognized via %s: %s - %s", song.Source, song.Artist, song.Title)
			return song, nil
		}
		logger.L.Infof("ACRCloud/AudD recognition failed: %v", err)
	}

	return nil, fmt.Errorf("music recognition failed - no song found in video")
}
