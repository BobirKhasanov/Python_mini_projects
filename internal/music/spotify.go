package music

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/logger"
)

// SpotifySearchResult represents a single Spotify search result from spotDL
type SpotifySearchResult struct {
	Name      string   `json:"name"`
	Artists   []string `json:"artists"`
	AlbumName string   `json:"album_name"`
	Duration  int      `json:"duration"` // in seconds
	URL       string   `json:"url"`
	CoverURL  string   `json:"cover_url"`
}

// SearchSpotify searches Spotify using spotDL and returns song results
func SearchSpotify(query string) ([]*SongResult, error) {
	if query == "" {
		return nil, fmt.Errorf("empty search query")
	}

	logger.L.Infof("Searching Spotify via spotDL for: %q", query)

	// Run spotDL search command
	cmd := exec.Command("spotdl", "search", query, "--json")
	
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Set timeout for search
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start spotdl: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case <-time.After(15 * time.Second):
		cmd.Process.Kill()
		return nil, fmt.Errorf("spotdl search timeout after 15s")
	case err := <-done:
		if err != nil {
			logger.L.Warnf("spotdl search failed: %v, stderr: %s", err, stderr.String())
			return nil, fmt.Errorf("spotdl search failed: %w", err)
		}
	}

	// Parse JSON output
	output := stdout.String()
	if output == "" {
		return nil, fmt.Errorf("spotdl returned empty output")
	}

	// spotDL returns array of results
	var spotifyResults []SpotifySearchResult
	if err := json.Unmarshal([]byte(output), &spotifyResults); err != nil {
		logger.L.Warnf("Failed to parse spotdl JSON output: %v, output: %s", err, output)
		return nil, fmt.Errorf("failed to parse spotdl output: %w", err)
	}

	if len(spotifyResults) == 0 {
		return nil, fmt.Errorf("no spotify results found for %q", query)
	}

	// Convert to SongResult format
	results := make([]*SongResult, 0, len(spotifyResults))
	for _, sr := range spotifyResults {
		// Format artist(s)
		artist := strings.Join(sr.Artists, ", ")
		
		// Format duration (convert seconds to MM:SS)
		duration := formatDuration(sr.Duration)

		// Use Spotify URL as the download URL
		// spotDL will handle downloading from YouTube Music when needed
		songResult := &SongResult{
			Artist:   artist,
			Title:    sr.Name,
			Duration: duration,
			URL:      sr.URL, // Spotify track URL
		}
		results = append(results, songResult)
	}

	logger.L.Infof("Found %d Spotify results for %q (top: %s — %s)", 
		len(results), query, results[0].Artist, results[0].Title)

	return results, nil
}

// formatDuration converts seconds to MM:SS format
func formatDuration(seconds int) string {
	if seconds <= 0 {
		return ""
	}
	minutes := seconds / 60
	secs := seconds % 60
	return fmt.Sprintf("%d:%02d", minutes, secs)
}

// searchSpotifyForRecognizedSong searches Spotify for a recognized song
func searchSpotifyForRecognizedSong(recognizedSong *RecognizedSong) ([]*SongResult, *SongResult, error) {
	// Try full query first (artist + title)
	query := strings.TrimSpace(fmt.Sprintf("%s %s", recognizedSong.Artist, recognizedSong.Title))
	if query == "" {
		return nil, nil, fmt.Errorf("empty query from recognized song")
	}

	results, err := SearchSpotify(query)
	
	// If full query fails or returns no results, try title only
	if err != nil || len(results) == 0 {
		if recognizedSong.Title != "" && recognizedSong.Title != query {
			logger.L.Infof("Full Spotify search failed, trying title only: %q", recognizedSong.Title)
			results, err = SearchSpotify(recognizedSong.Title)
		}
	}

	if err != nil || len(results) == 0 {
		return nil, nil, fmt.Errorf("no spotify results found for %q", query)
	}

	bestMatch := results[0]
	return results, bestMatch, nil
}
