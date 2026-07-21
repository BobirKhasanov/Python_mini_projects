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

// searchSoundCloudForRecognizedSong searches SoundCloud using the artist and song title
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

	return results, results[0], nil
}

// RecognizeAndSearchWithACRCloud downloads the file and searches SoundCloud for variants
func RecognizeAndSearchWithACRCloud(fileURL string) ([]*SongResult, *SongResult, *RecognizedSong, error) {
	tmpDir := os.TempDir()
	tmpFile := filepath.Join(tmpDir, fmt.Sprintf("rec_%d.tmp", time.Now().UnixNano()))
	defer os.Remove(tmpFile)

	resp, err := http.Get(fileURL)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to download audio file: %w", err)
	}
	defer resp.Body.Close()

	out, err := os.Create(tmpFile)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	_, err = io.Copy(out, resp.Body)
	out.Close()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to write temp file: %w", err)
	}

	// Calls the recognition function defined in your package (recognize.go/recognizer.go)
	rec, err := RecognizeSong(tmpFile)
	if err != nil || rec == nil {
		return nil, nil, nil, fmt.Errorf("audio recognition failed: %w", err)
	}

	variants, bestMatch, err := searchSoundCloudForRecognizedSong(rec)
	if err != nil {
		return nil, nil, rec, fmt.Errorf("failed to search soundcloud: %w", err)
	}

	return variants, bestMatch, rec, nil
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
