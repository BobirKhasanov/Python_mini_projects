package music

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/logger"
)

func searchSoundCloudForRecognizedSong(recognizedSong *RecognizedSong) ([]*SongResult, *SongResult, error) {
	query := strings.TrimSpace(fmt.Sprintf("%s %s", recognizedSong.Artist, recognizedSong.Title))
	if query == "" {
		return nil, nil, fmt.Errorf("empty query from recognized song")
	}

	results, err := SearchSongWithHint(query, recognizedSong.Artist, recognizedSong.Title, recognizedSong.Duration)
	if err != nil || len(results) == 0 {
		if recognizedSong.Title != "" && recognizedSong.Title != query {
			results, err = SearchSongWithHint(recognizedSong.Title, recognizedSong.Artist, recognizedSong.Title, recognizedSong.Duration)
		}
	}

	if err != nil || len(results) == 0 {
		return nil, nil, fmt.Errorf("no soundcloud results found for %q", query)
	}

	bestMatch := results[0]
	logger.L.Infof("SoundCloud ranked %d tracks for %q (top: %s — %s)", len(results), query, bestMatch.Artist, bestMatch.Title)
	return results, bestMatch, nil
}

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

	// Try SoundCloud first
	variants, bestMatch, err := searchSoundCloudForRecognizedSong(rec)
	if err != nil {
		logger.L.Warnf("SoundCloud search failed for %q: %v, trying Spotify...", rec.Title, err)
		
		// Fallback to Spotify search
		variants, bestMatch, err = searchSpotifyForRecognizedSong(rec)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to search soundcloud and spotify: %w", err)
		}
		
		logger.L.Infof("Successfully found song on Spotify after SoundCloud failure")
	}

	return variants, bestMatch, nil
}
