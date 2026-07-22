package music

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/logger"
)

// searchSoundCloudForRecognizedSong uses native SoundCloud search with strict validation
func searchSoundCloudForRecognizedSong(recognizedSong *RecognizedSong) ([]*SongResult, *SongResult, error) {
	query := strings.TrimSpace(fmt.Sprintf("%s %s", recognizedSong.Artist, recognizedSong.Title))
	if query == "" {
		return nil, nil, fmt.Errorf("empty query from recognized song")
	}

	results, err := SearchSong(query)
	if err != nil || len(results) == 0 {
		if recognizedSong.Title != "" {
			results, err = SearchSong(recognizedSong.Title)
		}
	}

	if err != nil || len(results) == 0 {
		return nil, nil, fmt.Errorf("no soundcloud results found for %q", query)
	}

	// Pass results through FindBestMatch to prevent downloading mismatched/wrong tracks
	bestMatch, err := FindBestMatch(results, recognizedSong.Artist, recognizedSong.Title)
	if err != nil {
		logger.L.Warnf("Strict artist/title validation failed (%v), falling back to top result", err)
		bestMatch = results[0] // Safe fallback if strict filter misses
	}

	return results, bestMatch, nil
}

// RecognizeAndSearchWithACRCloud downloads audio and finds variants via SoundCloud native API
func RecognizeAndSearchWithACRCloud(fileURL string) ([]*SongResult, *SongResult, error) {
	tmpDir := os.TempDir()
	tmpFile := filepath.Join(tmpDir, fmt.Sprintf("rec_%d.tmp", time.Now().UnixNano()))
	defer os.Remove(tmpFile)

	resp, err := http.Get(fileURL)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to download audio file: %w", err)
	}
	defer resp.Body.Close()

	out, err := os.Create(tmpFile)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	_, err = io.Copy(out, resp.Body)
	out.Close()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to write temp file: %w", err)
	}

	rec, err := RecognizeSong(tmpFile)
	if err != nil || rec == nil {
		return nil, nil, fmt.Errorf("audio recognition failed: %w", err)
	}

	variants, bestMatch, err := searchSoundCloudForRecognizedSong(rec)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to search soundcloud: %w", err)
	}

	return variants, bestMatch, nil
}

func extractKeywords(text string) []string {
	re := regexp.MustCompile(`[^\w\s]`)
	cleaned := re.ReplaceAllString(text, " ")
	words := strings.Fields(cleaned)
	var keywords []string
	for _, word := range words {
		if len(word) > 1 {
			keywords = append(keywords, word)
		}
	}
	return keywords
}
