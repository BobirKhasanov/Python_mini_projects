package music

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/logger"
)

type SongResult struct {
	Title    string
	Artist   string
	Duration string
	URL      string
	Source   string // "youtube", "soundcloud", etc.
}

// SearchSong searches for a song using FastSaverAPI, then SoundCloud, then YouTube
func SearchSong(query string) ([]*SongResult, error) {
	// Try FastSaverAPI first
	results, err := SearchMusicByQuery(query)
	if err == nil && len(results) > 0 {
		return results, nil
	}
	logger.L.Warnf("FastSaverAPI search failed: %v", err)

	// Try SoundCloud (no bot block; good for song downloads)
	results, err = searchSoundCloud(query)
	if err == nil && len(results) > 0 {
		return results, nil
	}
	logger.L.Warnf("SoundCloud search failed: %v", err)

	// Fallback to YouTube
	results, err = searchYouTube(query)
	if err != nil {
		logger.L.Warnf("YouTube search failed: %v", err)
	} else if len(results) > 0 {
		return results, nil
	}

	return nil, fmt.Errorf("no results found")
}

// searchYouTube searches for songs on YouTube
func searchYouTube(query string) ([]*SongResult, error) {
	// Use YouTube Data API v3 or yt-dlp for searching
	// For simplicity, we'll use a YouTube search URL
	searchURL := fmt.Sprintf("https://www.youtube.com/results?search_query=%s", url.QueryEscape(query))
	
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(searchURL)
	if err != nil {
		return nil, fmt.Errorf("failed to search YouTube: %w", err)
	}
	defer resp.Body.Close()

	// Parse YouTube search results
	// Note: This is a simplified version. In production, you'd want to use
	// YouTube Data API v3 or yt-dlp's search functionality
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Extract video IDs from the page (simplified)
	// In production, use yt-dlp or YouTube API
	results := []*SongResult{}
	
	// For now, create a result with the search query
	// In production, parse actual YouTube results
	videoID := extractVideoIDFromPage(string(body))
	if videoID != "" {
		results = append(results, &SongResult{
			Title:    query,
			Artist:   "",
			Duration: "",
			URL:      fmt.Sprintf("https://www.youtube.com/watch?v=%s", videoID),
			Source:   "youtube",
		})
	}

	return results, nil
}

// extractVideoIDFromPage extracts the first video ID from YouTube search page
// This is a simplified version - in production, use proper parsing
func extractVideoIDFromPage(html string) string {
	// Look for video ID pattern in the HTML
	// This is a simplified extraction
	startIdx := strings.Index(html, `"videoId":"`)
	if startIdx == -1 {
		return ""
	}
	startIdx += len(`"videoId":"`)
	endIdx := strings.Index(html[startIdx:], `"`)
	if endIdx == -1 {
		return ""
	}
	return html[startIdx : startIdx+endIdx]
}

// GetSongDownloadURL gets the download URL for a song
func GetSongDownloadURL(songURL string) (string, error) {
	// Use yt-dlp or similar to get direct download URL
	// For now, return the original URL
	// In production, you'd extract the actual audio stream URL
	return songURL, nil
}

// FormatDuration formats duration in seconds to MM:SS or HH:MM:SS
func FormatDuration(seconds int) string {
	hours := seconds / 3600
	minutes := (seconds % 3600) / 60
	secs := seconds % 60

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, secs)
	}
	return fmt.Sprintf("%d:%02d", minutes, secs)
}

