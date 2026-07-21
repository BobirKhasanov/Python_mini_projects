package music

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/logger"
)

// SongResult holds search result metadata for a song.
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

// SearchSong searches strictly on SoundCloud, fetching top matches and picking full-length songs.
func SearchSong(rawQuery string) ([]*SongResult, error) {
	queries := buildSCQueries(rawQuery)

	for _, q := range queries {
		results, err := searchSoundCloud(q, rawQuery)
		if err == nil && len(results) > 0 {
			logger.L.Infof("SoundCloud search succeeded with query %q (found %d full tracks)", q, len(results))
			return results, nil
		}
	}

	return nil, fmt.Errorf("no suitable soundcloud results found for %q", rawQuery)
}

// searchSoundCloud executes yt-dlp scsearch5: to fetch up to 5 tracks and filter out snippets/remixes
func searchSoundCloud(query string, rawQuery string) ([]*SongResult, error) {
	// Request top 5 results to evaluate full songs vs short edits
	cmd := exec.Command("yt-dlp",
		"scsearch5:"+query,
		"--dump-json",
		"--no-playlist",
		"--skip-download",
	)

	var out bytes.Buffer
	cmd.Stdout = &out

	if err := cmd.Run(); err != nil || out.Len() == 0 {
		return nil, fmt.Errorf("zero soundcloud results or search failed for %q", query)
	}

	decoder := json.NewDecoder(&out)
	var candidates []*SongResult

	rawLower := strings.ToLower(rawQuery)
	wantsSlowed := strings.Contains(rawLower, "slowed") || strings.Contains(rawLower, "reverb")

	for decoder.More() {
		var item struct {
			Title    string  `json:"title"`
			Uploader string  `json:"uploader"`
			Duration float64 `json:"duration"`
			Webpage  string  `json:"webpage_url"`
		}

		if err := decoder.Decode(&item); err != nil || item.Webpage == "" {
			continue
		}

		// 1. Skip short previews/snippets (< 60 seconds)
		if item.Duration < 60 {
			logger.L.Debugf("Skipping SC track %q: duration too short (%.0fs)", item.Title, item.Duration)
			continue
		}

		titleLower := strings.ToLower(item.Title)

		// 2. Unless requested, avoid slowed/reverb edits if looking for full official tracks
		if !wantsSlowed && (strings.Contains(titleLower, "slowed") || strings.Contains(titleLower, "reverb") || strings.Contains(titleLower, "nightcore")) {
			logger.L.Debugf("Skipping modified track %q for clean query %q", item.Title, rawQuery)
			continue
		}

		candidates = append(candidates, &SongResult{
			Title:    item.Title,
			Artist:   item.Uploader,
			Duration: FormatDuration(int(item.Duration)),
			URL:      item.Webpage,
			Source:   "soundcloud",
		})
	}

	if len(candidates) == 0 {
		return nil, fmt.Errorf("no full-length tracks found in search results")
	}

	return candidates, nil
}

// buildSCQueries generates cleaned query variations for SoundCloud keyword matching
func buildSCQueries(raw string) []string {
	var list []string
	seen := make(map[string]bool)

	add := func(q string) {
		q = strings.Join(strings.Fields(q), " ")
		if q != "" && len(q) >= 2 && !seen[q] {
			seen[q] = true
			list = append(list, q)
		}
	}

	// 1. Raw string
	add(raw)

	// 2. Replace hyphens with spaces (e.g., "Artist - Title" -> "Artist Title")
	noHyphen := strings.ReplaceAll(raw, "-", " ")
	add(noHyphen)

	// 3. Strip parentheses / brackets
	reParens := regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)
	noParens := reParens.ReplaceAllString(raw, "")
	add(noParens)

	// 4. Strip parentheses AND replace hyphens with spaces
	add(reParens.ReplaceAllString(noHyphen, ""))

	// 5. Title-only fallback if hyphen existed
	if strings.Contains(raw, "-") {
		parts := strings.SplitN(raw, "-", 2)
		if len(parts) == 2 {
			add(parts[1])
			add(reParens.ReplaceAllString(parts[1], ""))
		}
	}

	// 6. Clean .mp3 and special punctuation
	clean := strings.ReplaceAll(noParens, ".mp3", "")
	clean = strings.ReplaceAll(clean, "_", " ")
	add(clean)

	return list
}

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
