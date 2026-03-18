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

// SearchNetEaseDownloadURL searches NetEase by artist+title and returns a direct mp3 URL.
func SearchNetEaseDownloadURL(artist, title string) (string, error) {
	query := strings.TrimSpace(strings.TrimSpace(artist) + " " + strings.TrimSpace(title))
	if query == "" {
		return "", fmt.Errorf("empty netease query")
	}

	client := &http.Client{Timeout: 16 * time.Second}

	// Step 1: search
	form := url.Values{}
	form.Set("s", query)
	form.Set("type", "1")
	form.Set("limit", "1")
	form.Set("offset", "0")

	req, err := http.NewRequest(http.MethodPost, "https://music.163.com/api/search/get", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Bot/1.0)")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	resp.Body.Close()
	if readErr != nil {
		return "", readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("netease search status=%d body=%s", resp.StatusCode, string(body))
	}

	var payload struct {
		Result struct {
			Songs []struct {
				ID int64 `json:"id"`
			} `json:"songs"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", err
	}
	if len(payload.Result.Songs) == 0 || payload.Result.Songs[0].ID == 0 {
		return "", fmt.Errorf("netease: not found")
	}

	id := payload.Result.Songs[0].ID
	mp3URL := fmt.Sprintf("https://music.163.com/song/media/outer/url?id=%d&type=mp3", id)

	// Step 2: get stream URL (redirects to CDN)
	r, err := client.Get(mp3URL)
	if err != nil {
		return "", err
	}
	io.Copy(io.Discard, r.Body)
	r.Body.Close()
	if r.StatusCode >= 200 && r.StatusCode < 300 {
		// r.Request.URL is the final URL after redirects.
		return r.Request.URL.String(), nil
	}
	logger.L.Warnf("netease stream redirect failed status=%d url=%s", r.StatusCode, mp3URL)
	return "", fmt.Errorf("netease: no stream")
}

