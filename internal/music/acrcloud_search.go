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

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

// RecognizedSong holds details extracted during recognition
type RecognizedSong struct {
	Artist string
	Title  string
	Album  string
}

// RecognizeAndSearchWithACRCloud downloads the file from fileURL, recognizes it via ACRCloud/AudD, 
// and searches SoundCloud for track variants.
func RecognizeAndSearchWithACRCloud(fileURL string) ([]*SongResult, *SongResult, *RecognizedSong, error) {
	// Download file locally to a temp folder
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

	// 1. Recognize song details using ACRCloud or Shazam service
	rec, err := RecognizeAudio(tmpFile)
	if err != nil || rec == nil {
		return nil, nil, nil, fmt.Errorf("audio recognition failed: %w", err)
	}

	// 2. Search SoundCloud for the recognized track and variants
	variants, bestMatch, err := searchSoundCloudForRecognizedSong(rec)
	if err != nil {
		return nil, nil, rec, fmt.Errorf("failed to search soundcloud: %w", err)
	}

	return variants, bestMatch, rec, nil
}

// searchSoundCloudForRecognizedSong searches SoundCloud using the artist and song title
func searchSoundCloudForRecognizedSong(recognizedSong *RecognizedSong) ([]*SongResult, *SongResult, error) {
	query := strings.TrimSpace(fmt.Sprintf("%s %s", recognizedSong.Artist, recognizedSong.Title))
	if query == "" {
		return nil, nil, fmt.Errorf("empty query from recognized song")
	}

	// Search queries on SoundCloud
	results, err := SearchSong(query)
	if err != nil || len(results) == 0 {
		// Fallback query: search with title only if full query fails
		if recognizedSong.Title != "" {
			results, err = SearchSong(recognizedSong.Title)
		}
	}

	if err != nil || len(results) == 0 {
		return nil, nil, fmt.Errorf("no soundcloud results found for %q", query)
	}

	// Return options and set the top match as default
	return results, results[0], nil
}

// extractKeywords cleans search queries from unwanted symbols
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
