package music

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

type FastSaverAPIResponse struct {
	Status string `json:"status"`
	Data   []struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Artist   string `json:"artist"`
		Duration int    `json:"duration"`
		URL      string `json:"url"`
		Thumbnail string `json:"thumbnail"`
	} `json:"data"`
	Message string `json:"message"`
}

// RecognizeAndSearchMusic recognizes music from video and searches for download links
func RecognizeAndSearchMusic(videoPath string) ([]*SongResult, error) {
	token := config.Env.FastSaverAPIToken
	if token == "" {
		return nil, fmt.Errorf("FastSaverAPI token not configured")
	}

	// Step 1: Upload audio and recognize (using existing recognition first to get song info)
	// For now, we'll use a generic search approach
	// In production, you'd upload the audio file to FastSaverAPI for recognition
	
	// For now, return empty - we'll implement the actual API call
	// This is a placeholder structure
	return nil, fmt.Errorf("FastSaverAPI integration pending")
}

// SearchMusicByQuery searches for music using FastSaverAPI
func SearchMusicByQuery(query string) ([]*SongResult, error) {
	token := config.Env.FastSaverAPIToken
	if token == "" {
		return nil, fmt.Errorf("FastSaverAPI token not configured")
	}

	// API endpoint - adjust this URL based on actual FastSaverAPI documentation
	// Common patterns: /search, /find, /recognize
	apiURL := fmt.Sprintf("https://fastsaverapi.com/api/search?q=%s&token=%s", 
		url.QueryEscape(query), token)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("failed to search: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		logger.L.Errorf("FastSaverAPI error: status=%d, body=%s", resp.StatusCode, string(body))
		return nil, fmt.Errorf("API error: %d", resp.StatusCode)
	}

	var apiResp FastSaverAPIResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		logger.L.Errorf("Failed to decode FastSaverAPI response: %v", err)
		// Try alternative response format or fallback to YouTube search
		return searchYouTubeFallback(query)
	}

	if apiResp.Status != "success" || len(apiResp.Data) == 0 {
		logger.L.Warnf("FastSaverAPI returned no results, falling back to YouTube")
		return searchYouTubeFallback(query)
	}

	results := make([]*SongResult, 0, len(apiResp.Data))
	for _, item := range apiResp.Data {
		duration := FormatDuration(item.Duration)
		if duration == "" && item.Duration > 0 {
			duration = fmt.Sprintf("%d:%02d", item.Duration/60, item.Duration%60)
		}
		
		results = append(results, &SongResult{
			Title:    item.Title,
			Artist:   item.Artist,
			Duration: duration,
			URL:      item.URL,
			Source:   "fastsaverapi",
		})
	}

	return results, nil
}

// searchYouTubeFallback falls back to YouTube search if FastSaverAPI fails
func searchYouTubeFallback(query string) ([]*SongResult, error) {
	searchURL := fmt.Sprintf("https://www.youtube.com/results?search_query=%s", url.QueryEscape(query))
	
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(searchURL)
	if err != nil {
		return nil, fmt.Errorf("failed to search YouTube: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	results := []*SongResult{}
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

// GetAudioDownloadURL gets the direct download URL for an audio file
func GetAudioDownloadURL(songURL string) (string, error) {
	// Use yt-dlp or similar to extract audio URL
	// For now, return the original URL - implement yt-dlp integration later
	return songURL, nil
}

