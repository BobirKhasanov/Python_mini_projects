package music

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/logger"
)

// SearchAudiomackTrackURL searches Audiomack via its search HTML and returns the first track URL.
func SearchAudiomackTrackURL(artist, title string) (string, error) {
	query := strings.TrimSpace(strings.TrimSpace(artist) + " " + strings.TrimSpace(title))
	if query == "" {
		return "", fmt.Errorf("empty audiomack query")
	}

	searchURL := "https://audiomack.com/search?q=" + url.QueryEscape(query)
	client := &http.Client{Timeout: 14 * time.Second}
	req, err := http.NewRequest(http.MethodGet, searchURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Bot/1.0)")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 3*1024*1024))
	resp.Body.Close()
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("audiomack search status=%d body=%q", resp.StatusCode, string(body))
	}

	// Typical links: /song/<artist>/<song>
	re := regexp.MustCompile(`(?i)href\s*=\s*"(\/song\/[^"\?#]+)"`)
	m := re.FindStringSubmatch(string(body))
	if len(m) >= 2 && strings.TrimSpace(m[1]) != "" {
		return "https://audiomack.com" + m[1], nil
	}

	// Fallback: absolute URLs.
	re2 := regexp.MustCompile(`(?i)href\s*=\s*"(https?:\/\/audiomack\.com\/song\/[^"\?#]+)"`)
	m2 := re2.FindStringSubmatch(string(body))
	if len(m2) >= 2 && strings.TrimSpace(m2[1]) != "" {
		return m2[1], nil
	}

	logger.L.Warnf("audiomack search: no song links for query=%q", query)
	return "", fmt.Errorf("audiomack: no results")
}

