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
	Error    bool   `json:"error"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Thumb    string `json:"thumb"`
	TrackURL string `json:"track_url"`
	Musics   []struct {
		Shortcode  string `json:"shortcode"`  // YouTube video ID
		Title      string `json:"title"`
		Duration   string `json:"duration"`   // Format: "2:09"
		Thumb      string `json:"thumb"`
		ThumbBest  string `json:"thumb_best"`
	} `json:"musics"`
}

// RecognizeAndSearchMusic recognizes music from video file URL using FastSaverAPI
// fileURL should be a publicly accessible URL to the video/audio file
// Returns: (song results, recognized song info, error)
func RecognizeAndSearchMusic(fileURL string) ([]*SongResult, *SongResult, error) {
	token := config.Env.FastSaverAPIToken
	if token == "" {
		logger.L.Error("FastSaverAPI token is empty - check FASTSAVERAPI_TOKEN environment variable")
		return nil, nil, fmt.Errorf("FastSaverAPI token not configured")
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

	// FastSaverAPI may take longer to process video recognition, use longer timeout
	client := &http.Client{Timeout: 120 * time.Second} // 2 minutes timeout
	
	// Retry logic for 502 errors (Bad Gateway - server issues)
	var resp *http.Response
	var err error
	var body []byte
	maxRetries := 3
	for attempt := 1; attempt <= maxRetries; attempt++ {
		resp, err = client.Get(apiURL)
		if err != nil {
			if timeoutErr, ok := err.(interface{ Timeout() bool }); ok && timeoutErr.Timeout() {
				logger.L.Warnf("FastSaverAPI recognition timeout after 120s (attempt %d/%d)", attempt, maxRetries)
				if attempt < maxRetries {
					time.Sleep(time.Duration(attempt) * 2 * time.Second) // Exponential backoff
					continue
				}
				return nil, nil, fmt.Errorf("recognition timeout: API took too long to respond")
			}
			logger.L.Warnf("FastSaverAPI request failed (attempt %d/%d): %v", attempt, maxRetries, err)
			if attempt < maxRetries {
				time.Sleep(time.Duration(attempt) * 2 * time.Second)
				continue
			}
			return nil, nil, fmt.Errorf("failed to recognize music: %w", err)
		}

		// Read body before checking status code
		body, err = io.ReadAll(resp.Body)
		resp.Body.Close()
		
		if err != nil {
			logger.L.Warnf("Failed to read response body (attempt %d/%d): %v", attempt, maxRetries, err)
			if attempt < maxRetries {
				time.Sleep(time.Duration(attempt) * 2 * time.Second)
				continue
			}
			return nil, nil, fmt.Errorf("failed to read response: %w", err)
		}

		// If we get 502 (Bad Gateway), retry
		if resp.StatusCode == 502 {
			logger.L.Warnf("FastSaverAPI returned 502 Bad Gateway (attempt %d/%d), retrying...", attempt, maxRetries)
			if attempt < maxRetries {
				time.Sleep(time.Duration(attempt) * 2 * time.Second)
				continue
			}
		}
		break
	}

	bodyStr := string(body)

	logger.L.Infof("FastSaverAPI recognize response: status=%d, body=%s", resp.StatusCode, bodyStr)

	if resp.StatusCode != http.StatusOK {
		logger.L.Errorf("FastSaverAPI recognize error: status=%d, body=%s", resp.StatusCode, bodyStr)
		if resp.StatusCode == 502 {
			return nil, nil, fmt.Errorf("API server error (502): FastSaverAPI service is temporarily unavailable")
		}
		return nil, nil, fmt.Errorf("API error: %d", resp.StatusCode)
	}

	var apiResp FastSaverRecognitionResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		logger.L.Errorf("Failed to decode FastSaverAPI recognition response: %v, body: %s", err, bodyStr)
		return nil, nil, fmt.Errorf("failed to decode response: %w", err)
	}

	logger.L.Infof("FastSaverAPI recognition parsed: error=%v, title=%s, artist=%s, musicsCount=%d", 
		apiResp.Error, apiResp.Title, apiResp.Artist, len(apiResp.Musics))

	if apiResp.Error {
		logger.L.Warnf("FastSaverAPI recognition returned error=true")
		return nil, nil, fmt.Errorf("recognition failed: API returned error")
	}

	// Create recognized song info from main recognition result
	var recognizedSong *SongResult
	if apiResp.Title != "" {
		recognizedSong = &SongResult{
			Title:    apiResp.Title,
			Artist:   apiResp.Artist,
			Duration: "", // Main recognition doesn't provide duration
			URL:      apiResp.TrackURL,
			Source:   "fastsaverapi",
		}
	}

	// Convert recognition results to SongResult format
	results := make([]*SongResult, 0)

	// Add all music results from the musics array
	for _, music := range apiResp.Musics {
		if music.Shortcode == "" {
			continue // Skip if no YouTube shortcode
		}

		// Parse title to extract artist and song name if needed
		// Format is usually "Artist - Song Title" or just "Song Title"
		title := music.Title
		artist := apiResp.Artist // Use main artist from recognition
		
		// If title contains " - ", try to split it
		if strings.Contains(title, " - ") {
			parts := strings.SplitN(title, " - ", 2)
			if len(parts) == 2 {
				artist = strings.TrimSpace(parts[0])
				title = strings.TrimSpace(parts[1])
			}
		}

		youtubeURL := fmt.Sprintf("https://www.youtube.com/watch?v=%s", music.Shortcode)

		results = append(results, &SongResult{
			Title:    title,
			Artist:   artist,
			Duration: music.Duration, // Already in "MM:SS" format
			URL:      youtubeURL,
			Source:   "fastsaverapi",
		})
	}

	logger.L.Infof("FastSaverAPI recognition successful: found %d results", len(results))
	return results, recognizedSong, nil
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

