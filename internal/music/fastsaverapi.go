package music

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

type FastSaverAPIResponse struct {
	Status string `json:"status"`
	Data   []struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		Artist    string `json:"artist"`
		Duration  int    `json:"duration"`
		URL       string `json:"url"`
		Thumbnail string `json:"thumbnail"`
		Shortcode string `json:"shortcode"` // YouTube video ID
	} `json:"data"`
	Message string `json:"message"`
}

type FastSaverRecognitionResponse struct {
	Status string `json:"status"`
	Data   struct {
		Title    string   `json:"title"`
		Artist   string   `json:"artist"`
		Duration int      `json:"duration"`
		Shortcode string  `json:"shortcode"` // YouTube video ID
		Results  []struct {
			Title     string `json:"title"`
			Artist    string `json:"artist"`
			Duration  int    `json:"duration"`
			Shortcode string `json:"shortcode"`
		} `json:"results"`
	} `json:"data"`
	Message string `json:"message"`
}

// RecognizeAndSearchMusic recognizes music from video file URL using FastSaverAPI
// fileURL should be a publicly accessible URL to the video/audio file
func RecognizeAndSearchMusic(fileURL string) ([]*SongResult, error) {
	token := config.Env.FastSaverAPIToken
	if token == "" {
		logger.L.Error("FastSaverAPI token is empty - check FASTSAVERAPI_TOKEN environment variable")
		return nil, fmt.Errorf("FastSaverAPI token not configured")
	}

	// Log token preview (first 4 and last 4 characters for security)
	tokenPreview := ""
	if len(token) >= 8 {
		tokenPreview = token[:4] + "..." + token[len(token)-4:]
	} else {
		tokenPreview = "***"
	}
	logger.L.Infof("FastSaverAPI token loaded: %s (len=%d)", tokenPreview, len(token))

	// Call FastSaverAPI recognize-music endpoint
	apiURL := fmt.Sprintf("https://fastsaverapi.com/recognize-music?file_url=%s&token=%s",
		url.QueryEscape(fileURL), token)

	logger.L.Infof("Calling FastSaverAPI recognize-music: fileURL=%s, apiURL=%s", fileURL, apiURL)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("failed to recognize music: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	bodyStr := string(body)
	logger.L.Infof("FastSaverAPI recognize response: status=%d, body=%s", resp.StatusCode, bodyStr)

	if resp.StatusCode != http.StatusOK {
		logger.L.Errorf("FastSaverAPI recognize error: status=%d, body=%s", resp.StatusCode, bodyStr)
		return nil, fmt.Errorf("API error: %d", resp.StatusCode)
	}

	var apiResp FastSaverRecognitionResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		logger.L.Errorf("Failed to decode FastSaverAPI recognition response: %v, body: %s", err, bodyStr)
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	logger.L.Infof("FastSaverAPI recognition parsed: status=%s, message=%s, hasData=%v", 
		apiResp.Status, apiResp.Message, apiResp.Data.Title != "")

	if apiResp.Status != "success" {
		logger.L.Warnf("FastSaverAPI recognition failed: status=%s, message=%s", apiResp.Status, apiResp.Message)
		return nil, fmt.Errorf("recognition failed: %s", apiResp.Message)
	}

	// Convert recognition results to SongResult format
	results := make([]*SongResult, 0)

	// Add the main recognized result
	if apiResp.Data.Title != "" {
		duration := FormatDuration(apiResp.Data.Duration)
		if duration == "" && apiResp.Data.Duration > 0 {
			duration = fmt.Sprintf("%d:%02d", apiResp.Data.Duration/60, apiResp.Data.Duration%60)
		}

		youtubeURL := ""
		if apiResp.Data.Shortcode != "" {
			youtubeURL = fmt.Sprintf("https://www.youtube.com/watch?v=%s", apiResp.Data.Shortcode)
		}

		results = append(results, &SongResult{
			Title:    apiResp.Data.Title,
			Artist:   apiResp.Data.Artist,
			Duration: duration,
			URL:      youtubeURL,
			Source:   "fastsaverapi",
		})
	}

	// Add additional results if available
	for _, result := range apiResp.Data.Results {
		duration := FormatDuration(result.Duration)
		if duration == "" && result.Duration > 0 {
			duration = fmt.Sprintf("%d:%02d", result.Duration/60, result.Duration%60)
		}

		youtubeURL := ""
		if result.Shortcode != "" {
			youtubeURL = fmt.Sprintf("https://www.youtube.com/watch?v=%s", result.Shortcode)
		}

		results = append(results, &SongResult{
			Title:    result.Title,
			Artist:   result.Artist,
			Duration: duration,
			URL:      youtubeURL,
			Source:   "fastsaverapi",
		})
	}

	logger.L.Infof("FastSaverAPI recognition successful: found %d results", len(results))
	return results, nil
}

// SearchMusicByQuery searches for music using FastSaverAPI
func SearchMusicByQuery(query string) ([]*SongResult, error) {
	token := config.Env.FastSaverAPIToken
	if token == "" {
		return nil, fmt.Errorf("FastSaverAPI token not configured")
	}

	// API endpoint: GET /search-music
	apiURL := fmt.Sprintf("https://fastsaverapi.com/search-music?q=%s&token=%s",
		url.QueryEscape(query), token)

	logger.L.Infof("Calling FastSaverAPI search-music: %s", query)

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

