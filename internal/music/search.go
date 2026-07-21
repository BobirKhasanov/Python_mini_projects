package music

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/logger"
)

// SongResult holds metadata for a found song.
type SongResult struct {
	Title    string
	Artist   string
	Duration string
	URL      string
	Source   string // "soundcloud"
}

var (
	scClientIDCache   string
	scClientIDExpiry  time.Time
	scClientIDPattern = regexp.MustCompile(`"clientId"\s*:\s*"([0-9a-zA-Z]{32})"`)
)

// GetSoundCloudClientID fetches or returns a cached valid client_id from soundcloud.com
func GetSoundCloudClientID() (string, error) {
	if scClientIDCache != "" && time.Now().Before(scClientIDExpiry) {
		return scClientIDCache, nil
	}

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("GET", "https://soundcloud.com", nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch soundcloud home: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read home body: %w", err)
	}

	matches := scClientIDPattern.FindSubmatch(body)
	if len(matches) < 2 {
		return "", fmt.Errorf("could not find client_id on soundcloud homepage")
	}

	scClientIDCache = string(matches[1])
	scClientIDExpiry = time.Now().Add(2 * time.Hour)
	return scClientIDCache, nil
}

// SearchSong searches for a song on SoundCloud using native API with multi-stage fallback
func SearchSong(rawQuery string) ([]*SongResult, error) {
	queriesToTry := buildQueryFallbacks(rawQuery)

	for _, q := range queriesToTry {
		if strings.TrimSpace(q) == "" {
			continue
		}
		results, err := performSCSearch(q)
		if err == nil && len(results) > 0 {
			logger.L.Infof("SoundCloud search succeeded with query %q (original: %q)", q, rawQuery)
			return results, nil
		}
	}

	return nil, fmt.Errorf("no soundcloud results found for %q", rawQuery)
}

// buildQueryFallbacks generates prioritized query variations to maximize matches
func buildQueryFallbacks(rawQuery string) []string {
	var list []string
	seen := make(map[string]bool)

	add := func(q string) {
		q = strings.TrimSpace(q)
		if q != "" && len(q) >= 2 && !seen[q] {
			seen[q] = true
			list = append(list, q)
		}
	}

	// 1. Direct query
	add(rawQuery)

	// 2. Extract Title if format is "Artist - Title" or "Artist-Title"
	titlePart := rawQuery
	artistPart := ""
	if strings.Contains(rawQuery, " - ") {
		parts := strings.SplitN(rawQuery, " - ", 2)
		artistPart = parts[0]
		titlePart = parts[1]
	} else if strings.Contains(rawQuery, "-") {
		parts := strings.SplitN(rawQuery, "-", 2)
		artistPart = parts[0]
		titlePart = parts[1]
	}

	if titlePart != rawQuery {
		add(titlePart)
	}

	// 3. Strip parentheses & brackets (e.g. "(Slowed & Reverb Version)")
	reParens := regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)
	noParensRaw := reParens.ReplaceAllString(rawQuery, "")
	noParensTitle := reParens.ReplaceAllString(titlePart, "")

	add(noParensRaw)
	add(noParensTitle)

	// 4. Remove .mp3 / .wav inside query names (e.g. "daniel.mp3")
	noMp3Raw := strings.ReplaceAll(noParensRaw, ".mp3", "")
	noMp3Title := strings.ReplaceAll(noParensTitle, ".mp3", "")

	add(noMp3Raw)
	add(noMp3Title)

	// 5. If artist had .mp3 (e.g. "daniel.mp3 - 3 am walk"), try "daniel 3 am walk"
	if artistPart != "" {
		cleanArtist := strings.ReplaceAll(artistPart, ".mp3", "")
		add(cleanArtist + " " + noParensTitle)
	}

	// 6. Clean punctuation entirely
	add(cleanPunctuation(noParensTitle))
	add(cleanPunctuation(noParensRaw))

	return list
}

func performSCSearch(query string) ([]*SongResult, error) {
	clientID, err := GetSoundCloudClientID()
	if err != nil {
		return nil, fmt.Errorf("failed to get client id: %w", err)
	}

	searchURL := fmt.Sprintf("https://api-v2.soundcloud.com/search/tracks?q=%s&client_id=%s&limit=5",
		url.QueryEscape(query), clientID)

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("GET", searchURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("soundcloud search failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("soundcloud search status: %s", resp.Status)
	}

	var searchResp struct {
		Collection []struct {
			PermalinkURL string `json:"permalink_url"`
			Title        string `json:"title"`
			Duration     int    `json:"duration"`
			User         struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"collection"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, fmt.Errorf("failed to decode search result: %w", err)
	}

	var results []*SongResult
	for _, item := range searchResp.Collection {
		if item.PermalinkURL == "" || item.Title == "" {
			continue
		}

		durSec := item.Duration / 1000
		results = append(results, &SongResult{
			Title:    item.Title,
			Artist:   item.User.Username,
			Duration: FormatDuration(durSec),
			URL:      item.PermalinkURL,
			Source:   "soundcloud",
		})
	}

	if len(results) == 0 {
		return nil, fmt.Errorf("zero results for %q", query)
	}

	return results, nil
}

// cleanPunctuation strips out special characters while leaving spaces
func cleanPunctuation(q string) string {
	q = strings.ReplaceAll(q, ".", " ")
	q = strings.ReplaceAll(q, "(", " ")
	q = strings.ReplaceAll(q, ")", " ")
	q = strings.ReplaceAll(q, "[", " ")
	q = strings.ReplaceAll(q, "]", " ")
	q = strings.ReplaceAll(q, "_", " ")
	q = strings.ReplaceAll(q, "-", " ")
	q = strings.ReplaceAll(q, "&", " ")
	return strings.Join(strings.Fields(q), " ")
}

// GetSongDownloadURL fetches direct progressive MP3 link using native SoundCloud API
func GetSongDownloadURL(songURL string) (string, error) {
	clientID, err := GetSoundCloudClientID()
	if err != nil {
		return "", err
	}

	client := &http.Client{Timeout: 10 * time.Second}

	// 1. Resolve webpage URL to track object
	resolveURL := fmt.Sprintf("https://api-v2.soundcloud.com/resolve?url=%s&client_id=%s",
		url.QueryEscape(songURL), clientID)

	req, err := http.NewRequest("GET", resolveURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("resolve track failed: %w", err)
	}
	defer resp.Body.Close()

	var trackObj struct {
		Media struct {
			Transcodings []struct {
				URL    string `json:"url"`
				Preset string `json:"preset"`
				Format struct {
					Protocol string `json:"protocol"`
				} `json:"format"`
			} `json:"transcodings"`
		} `json:"media"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&trackObj); err != nil {
		return "", fmt.Errorf("failed to decode track info: %w", err)
	}

	var targetTranscodingURL string
	for _, tc := range trackObj.Media.Transcodings {
		if strings.HasPrefix(tc.Preset, "mp3") && tc.Format.Protocol == "progressive" {
			targetTranscodingURL = tc.URL
			break
		}
	}

	if targetTranscodingURL == "" {
		return "", fmt.Errorf("no progressive mp3 stream available for this track")
	}

	// 2. Fetch direct CDN stream URL
	streamReqURL := fmt.Sprintf("%s?client_id=%s", targetTranscodingURL, clientID)
	req2, err := http.NewRequest("GET", streamReqURL, nil)
	if err != nil {
		return "", err
	}
	req2.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	resp2, err := client.Do(req2)
	if err != nil {
		return "", fmt.Errorf("failed to fetch stream URL: %w", err)
	}
	defer resp2.Body.Close()

	var streamObj struct {
		URL string `json:"url"`
	}

	if err := json.NewDecoder(resp2.Body).Decode(&streamObj); err != nil {
		return "", fmt.Errorf("failed to decode stream url: %w", err)
	}

	if streamObj.URL == "" || strings.Contains(streamObj.URL, "preview-media") {
		return "", fmt.Errorf("track is paid/preview restricted")
	}

	return streamObj.URL, nil
}

// FormatDuration converts seconds to MM:SS or HH:MM:SS
func FormatDuration(seconds int) string {
	hours := seconds / 3600
	minutes := (seconds % 3600) / 60
	secs := seconds % 60

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, secs)
	}
	return fmt.Sprintf("%d:%02d", minutes, secs)
}

// extractVideoIDFromPage extracts video ID (kept for fastsaverapi.go compatibility)
func extractVideoIDFromPage(html string) string {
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
