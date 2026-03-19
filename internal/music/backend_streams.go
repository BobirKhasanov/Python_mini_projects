package music

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/logger"
)

// GetBackendAudioStreamURL calls your backend to resolve a direct audio stream URL for a YouTube videoID.
// Expected endpoint format: {base}/streams/{videoID}
// Common JSON fields supported:
// - best_stream_url
// - stream_url
// - url
func GetBackendAudioStreamURL(baseURL, videoID string) (string, error) {
	baseURL = strings.TrimSpace(baseURL)
	videoID = strings.TrimSpace(videoID)
	if baseURL == "" {
		return "", fmt.Errorf("backend base url empty")
	}
	if videoID == "" {
		return "", fmt.Errorf("video id empty")
	}

	u := strings.TrimRight(baseURL, "/") + "/streams/" + url.PathEscape(videoID)

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	resp.Body.Close()
	if readErr != nil {
		return "", readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("backend streams status=%d body=%s", resp.StatusCode, string(body))
	}

	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", err
	}

	// Try direct key extraction.
	if m, ok := payload.(map[string]any); ok {
		for _, k := range []string{
			"best_stream_url",
			"bestStreamUrl",
			"stream_url",
			"streamUrl",
			"best_url",
			"url",
		} {
			if v, exists := m[k]; exists {
				if s, ok := v.(string); ok && strings.HasPrefix(s, "http") {
					return s, nil
				}
			}
		}
	}

	// Fallback: scan JSON recursively for an audio-like URL.
	if s := findFirstAudioLikeURL(payload); s != "" {
		return s, nil
	}

	logger.L.Warnf("backend streams: no stream url found for videoID=%s endpoint=%s", videoID, u)
	return "", fmt.Errorf("backend streams: no stream url found")
}

func findFirstAudioLikeURL(node any) string {
	switch v := node.(type) {
	case map[string]any:
		for k, val := range v {
			_ = k
			if s, ok := val.(string); ok {
				ls := strings.ToLower(s)
				if (strings.HasPrefix(ls, "http://") || strings.HasPrefix(ls, "https://")) &&
					(strings.Contains(ls, ".mp3") || strings.Contains(ls, ".m4a") || strings.Contains(ls, ".aac")) {
					return s
				}
			}
			if res := findFirstAudioLikeURL(val); res != "" {
				return res
			}
		}
	case []any:
		for _, item := range v {
			if res := findFirstAudioLikeURL(item); res != "" {
				return res
			}
		}
	case string:
		ls := strings.ToLower(v)
		if (strings.HasPrefix(ls, "http://") || strings.HasPrefix(ls, "https://")) &&
			(strings.Contains(ls, ".mp3") || strings.Contains(ls, ".m4a") || strings.Contains(ls, ".aac")) {
			return v
		}
	}
	return ""
}

