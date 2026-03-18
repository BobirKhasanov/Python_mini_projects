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

// GetJioSaavnDownloadURL tries to find a direct audio download URL from an unofficial JioSaavn wrapper.
func GetJioSaavnDownloadURL(artist, title string) (string, error) {
	query := strings.TrimSpace(strings.TrimSpace(artist) + " " + strings.TrimSpace(title))
	if query == "" {
		return "", fmt.Errorf("empty jiosaavn query")
	}

	// Fast-fail: when JioSaavn is dead we don't want to waste time.
	client := &http.Client{Timeout: 3 * time.Second}

	// Correct hosts/endpoints right now (your provided update):
	// - route: /api/search/songs?query=...&page=1&limit=1
	hosts := []string{
		"https://saavn.dev",
		"https://jiosaavn-api-privatecvc2.vercel.app",
	}

	var lastErr error
	for _, host := range hosts {
		endpoint := host + "/api/search/songs?query=" + url.QueryEscape(query) + "&page=1&limit=1"
		dl, err := getAudioURLFromJSON(client, endpoint)
		if err == nil && dl != "" {
			return dl, nil
		}
		if err != nil {
			lastErr = err
			logger.L.Warnf("JioSaavn search failed host=%s: %v", host, err)
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("jiosaavn: download url not found")
	}
	return "", lastErr
}

func getFromSaavnAPIWrapper(client *http.Client, base, query string) (string, error) {
	// 1) Search
	searchURL := base + "/search?song=" + url.QueryEscape(query)
	req, err := http.NewRequest(http.MethodGet, searchURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Bot/1.0)")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	body, err := readBody(resp.Body, 2*1024*1024)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("jiosaavn wrapper search status=%d body=%s", resp.StatusCode, string(body))
	}

	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", err
	}

	songID := findFirstStringID(payload)
	if songID == "" {
		return "", fmt.Errorf("jiosaavn wrapper: song id not found")
	}

	// 2) Song by id (should contain download_url)
	songURL := base + "/song?id=" + url.QueryEscape(songID)
	req2, err := http.NewRequest(http.MethodGet, songURL, nil)
	if err != nil {
		return "", err
	}
	req2.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Bot/1.0)")

	resp2, err := client.Do(req2)
	if err != nil {
		return "", err
	}
	body2, err := readBody(resp2.Body, 2*1024*1024)
	if err != nil {
		return "", err
	}
	if resp2.StatusCode < 200 || resp2.StatusCode >= 300 {
		return "", fmt.Errorf("jiosaavn wrapper song status=%d body=%s", resp2.StatusCode, string(body2))
	}

	var songPayload any
	if err := json.Unmarshal(body2, &songPayload); err != nil {
		return "", err
	}

	// Prefer common download URL keys.
	for _, k := range []string{"download_url", "downloadUrl", "downloadurl", "downloadurl", "url"} {
		if dl := findFirstStringURLByKey(songPayload, k); dl != "" {
			return dl, nil
		}
	}

	// Fallback: find any audio-looking URL.
	if dl := findFirstAudioURL(songPayload); dl != "" {
		return dl, nil
	}

	return "", fmt.Errorf("jiosaavn wrapper: download url not found")
}

func readBody(r io.ReadCloser, limit int64) ([]byte, error) {
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, limit))
}

func getAudioURLFromJSON(client *http.Client, endpoint string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Bot/1.0)")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	body, err := readBody(resp.Body, 4*1024*1024)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("jiosaavn endpoint status=%d body=%s", resp.StatusCode, string(body))
	}

	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", err
	}

	// First try known keys for direct media links.
	for _, k := range []string{
		"download_url", "downloadUrl", "downloadurl",
		"audio_url", "audioUrl",
		"stream_url", "streamUrl",
		"url",
	} {
		if dl := findFirstStringURLByKey(payload, k); dl != "" {
			return dl, nil
		}
	}

	// Fallback: scan anything audio-like in the JSON.
	if dl := findFirstAudioURL(payload); dl != "" {
		return dl, nil
	}

	return "", fmt.Errorf("jiosaavn: audio url not found in json")
}

func findFirstStringID(node any) string {
	switch v := node.(type) {
	case map[string]any:
		for k, val := range v {
			kl := strings.ToLower(k)
			if kl == "id" || kl == "song_id" || kl == "songid" || kl == "sid" {
				switch t := val.(type) {
				case string:
					if !strings.Contains(t, "http") && len(t) > 0 && len(t) < 64 {
						return t
					}
				case float64:
					if t > 0 {
						return fmt.Sprintf("%.0f", t)
					}
				}
			}
			if res := findFirstStringID(val); res != "" {
				return res
			}
		}
	case []any:
		for _, item := range v {
			if res := findFirstStringID(item); res != "" {
				return res
			}
		}
	}
	return ""
}

func findFirstStringURLByKey(node any, key string) string {
	switch v := node.(type) {
	case map[string]any:
		for k, val := range v {
			if strings.EqualFold(k, key) {
				if s, ok := val.(string); ok && looksLikeURL(s) {
					if looksLikeAudioURL(s) {
						return s
					}
				}
			}
			if res := findFirstStringURLByKey(val, key); res != "" {
				return res
			}
		}
	case []any:
		for _, item := range v {
			if res := findFirstStringURLByKey(item, key); res != "" {
				return res
			}
		}
	}
	return ""
}

func findFirstAudioURL(node any) string {
	switch v := node.(type) {
	case map[string]any:
		for k, val := range v {
			kl := strings.ToLower(k)
			if strings.Contains(kl, "download") || strings.Contains(kl, "url") {
				if s, ok := val.(string); ok && looksLikeAudioURL(s) {
					return s
				}
			}
			if res := findFirstAudioURL(val); res != "" {
				return res
			}
		}
	case []any:
		for _, item := range v {
			if res := findFirstAudioURL(item); res != "" {
				return res
			}
		}
	case string:
		if looksLikeAudioURL(v) {
			return v
		}
	}
	return ""
}

func looksLikeURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func looksLikeAudioURL(s string) bool {
	if !looksLikeURL(s) {
		return false
	}
	ls := strings.ToLower(s)
	return strings.Contains(ls, ".mp3") ||
		strings.Contains(ls, ".m4a") ||
		strings.Contains(ls, ".aac") ||
		strings.Contains(ls, ".wav") ||
		strings.Contains(ls, ".ogg")
}

