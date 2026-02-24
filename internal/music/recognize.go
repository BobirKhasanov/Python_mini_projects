package music

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/govdbot/govd/internal/logger"
)

// Recognition runs only when the user presses "Qo'shiqni yuklab olish" (music:recognize).
// Flow: try AcoustID (if ACOUSTID_API_KEY set) → Shazam → ACRCloud/AudD. Then find variants (YouTube) → show to user → user picks → bot downloads.

var videoExtensions = map[string]bool{
	".mp4": true, ".mov": true, ".webm": true, ".mkv": true,
	".avi": true, ".m4v": true, ".3gp": true,
}

var audioExtensions = map[string]bool{
	".wav": true, ".mp3": true, ".ogg": true, ".m4a": true,
	".flac": true, ".aac": true,
}

// RecognizeSong takes a path to a file (video or audio), recognizes the song, and returns the result or error.
// Order: AcoustID (if ACOUSTID_API_KEY set) → Shazam (Node/Go) → ACRCloud/AudD.
func RecognizeSong(filePath string) (*RecognizedSong, error) {
	recognizer := NewRecognizer()
	hasAcoustID := recognizer.acoustIDAPIKey != ""
	hasShazamio := recognizer.shazamioServiceURL != ""
	hasACROrAudD := (recognizer.acrCloudHost != "" && recognizer.acrCloudAccessKey != "" && recognizer.acrCloudSecret != "") || recognizer.auddToken != ""
	hasShazam := true
	if !hasAcoustID && !hasShazamio && !hasACROrAudD && !hasShazam {
		return nil, fmt.Errorf("music recognition not configured (set SHAZAMIO_SERVICE_URL, ACOUSTID_API_KEY and/or ACRCloud/AudD)")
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

// runRecognizers tries AcoustID first (if configured), then Shazamio HTTP (if configured), then Shazam, then ACRCloud/AudD.
func runRecognizers(recognizer *Recognizer, audioPath string) (*RecognizedSong, error) {
	hasACROrAudD := (recognizer.acrCloudHost != "" && recognizer.acrCloudAccessKey != "" && recognizer.acrCloudSecret != "") || recognizer.auddToken != ""

	// 1. Try AcoustID (Chromaprint + AcoustID API) first when configured
	if recognizer.acoustIDAPIKey != "" {
		song, err := RecognizeWithAcoustID(audioPath)
		if err == nil && song != nil {
			return song, nil
		}
		logger.L.Infof("AcoustID recognition failed or no result, trying next: %v", err)
	}

	// 2. Try Shazamio HTTP service when configured
	if recognizer.shazamioServiceURL != "" {
		song, err := RecognizeWithShazamioHTTP(audioPath)
		if err == nil && song != nil {
			logger.L.Infof("Music recognized via %s: %s - %s", song.Source, song.Artist, song.Title)
			return song, nil
		}
		logger.L.Infof("Shazamio HTTP recognition failed or no result, trying Shazam: %v", err)
	}

	// 3. Try Shazam (Node/Go)
	song, err := RecognizeWithShazam(audioPath)
	if err == nil && song != nil {
		logger.L.Infof("Music recognized via %s: %s - %s", song.Source, song.Artist, song.Title)
		return song, nil
	}
	logger.L.Infof("Shazam recognition failed or no result, falling back to ACRCloud/AudD: %v", err)

	// 4. Fallback to ACRCloud/AudD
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
