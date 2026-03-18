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

// GetPipedAudioStreamURL tries multiple public Piped instances and returns the best audio stream URL.
// It does not download the audio; it only returns the direct stream URL.
func GetPipedAudioStreamURL(videoID string) (streamURL string, mimeType string, err error) {
	videoID = strings.TrimSpace(videoID)
	if videoID == "" {
		return "", "", fmt.Errorf("empty piped video id")
	}

	hosts := []string{
		"https://pipedapi.kavin.rocks",
		"https://api.piped.victr.me",
		"https://piped-api.lunar.icu",
		"https://api-piped.mha.fi",
		"https://pipedapi.adminforge.de",
		"https://pipedapi.syncpundit.io",
	}

	client := &http.Client{Timeout: 5 * time.Second}

	var lastErr error
	for _, host := range hosts {
		endpoint := host + "/streams/" + url.PathEscape(videoID)
		logger.L.Debugf("Piped: trying endpoint=%s", endpoint)

		req, newReqErr := http.NewRequest(http.MethodGet, endpoint, nil)
		if newReqErr != nil {
			lastErr = newReqErr
			continue
		}
		// Use a real-looking browser UA to reduce Cloudflare/anti-bot challenges.
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")
		req.Header.Set("Accept", "application/json")

		resp, doErr := client.Do(req)
		if doErr != nil {
			lastErr = doErr
			continue
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 3*1024*1024))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("piped status=%d body=%q", resp.StatusCode, string(body))
			continue
		}

		// Many dead instances respond with HTML (nginx/Cloudflare). Detect and fast-fail.
		bs := strings.TrimSpace(string(body))
		if strings.HasPrefix(strings.ToLower(bs), "<!doctype") || strings.HasPrefix(strings.ToLower(bs), "<html") {
			lastErr = fmt.Errorf("piped: html response status=%d", resp.StatusCode)
			continue
		}
		if !strings.HasPrefix(bs, "{") && !strings.HasPrefix(bs, "[") {
			lastErr = fmt.Errorf("piped: unexpected response start")
			continue
		}

		var payload struct {
			AudioStreams []map[string]any `json:"audioStreams"`
		}
		dec := json.NewDecoder(strings.NewReader(bs))
		dec.UseNumber()
		if err := dec.Decode(&payload); err != nil {
			lastErr = err
			continue
		}

		best := struct {
			urlStr    string
			mime      string
			score     int64
			preferM4A bool
		}{score: -1}

		for _, s := range payload.AudioStreams {
			u := asString(s["url"])
			if u == "" {
				// sometimes url is nested or called differently; best-effort search
				u = findFirstStringByKey(s, "url")
			}
			if u == "" {
				continue
			}

			mime := asString(s["mimeType"])
			if mime == "" {
				mime = asString(s["mime"])
			}

			bitrate := asInt64(s["bitrate"])
			if bitrate == 0 {
				bitrate = asInt64(s["averageBitrate"])
			}
			preferM4A := strings.Contains(strings.ToLower(mime), "mp4") || strings.Contains(strings.ToLower(mime), "m4a")

			// Prefer m4a/mime mp4. If no mime is provided, bitrate decides.
			// Add a big constant for preferM4A so it wins even with slightly lower bitrate.
			score := bitrate
			if preferM4A {
				score += 1_000_000_000
			}
			if score > best.score {
				best.urlStr = u
				best.mime = mime
				best.score = score
				best.preferM4A = preferM4A
			}
		}

		if best.urlStr != "" {
			return best.urlStr, best.mime, nil
		}

		lastErr = fmt.Errorf("piped: no audioStreams url found")
	}

	return "", "", lastErr
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	}
	return ""
}

func asInt64(v any) int64 {
	if v == nil {
		return 0
	}
	switch t := v.(type) {
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
		if f, err := t.Float64(); err == nil {
			return int64(f)
		}
	case float64:
		return int64(t)
	case int64:
		return t
	case int:
		return int64(t)
	case string:
		// best-effort parse
		if strings.TrimSpace(t) == "" {
			return 0
		}
		if n, err := json.Number(t).Int64(); err == nil {
			return n
		}
	}
	return 0
}

func findFirstStringByKey(node map[string]any, key string) string {
	kl := strings.ToLower(key)
	for k, val := range node {
		if strings.ToLower(k) == kl {
			return asString(val)
		}
	}
	return ""
}

