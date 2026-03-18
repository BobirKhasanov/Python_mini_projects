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

// GetSpotifydownDownloadURL tries to get a direct audio download URL from spotifydown.
//
// Because spotifydown doesn't expose a stable public API, we:
// - try multiple base domains
// - try to POST the discovered search/download form (or fall back to guessed fields)
// - parse the HTML/JSON response for the first media URL
func GetSpotifydownDownloadURL(artist, title string) (string, error) {
	query := strings.TrimSpace(strings.TrimSpace(artist) + " " + strings.TrimSpace(title))
	if query == "" {
		return "", fmt.Errorf("empty spotifydown query")
	}

	spotifySearchURL := "https://open.spotify.com/search/" + url.QueryEscape(query)

	// Try common domains (user requested spotifydown.com; we also try spotify-down.com)
	bases := []string{
		"https://spotifydown.com",
		"https://www.spotifydown.com",
		"https://spotify-down.com",
		"https://www.spotify-down.com",
	}

	var lastErr error
	for _, base := range bases {
		dl, err := getSpotifydownFromBase(base, query, spotifySearchURL)
		if err == nil && dl != "" {
			return dl, nil
		}
		if err != nil {
			lastErr = err
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("spotifydown: download url not found")
	}
	logger.L.Warnf("Spotifydown: download url not found for query=%q (lastErr=%v)", query, lastErr)
	return "", lastErr
}

func getSpotifydownFromBase(base, query, spotifySearchURL string) (string, error) {
	client := &http.Client{
		Timeout: 18 * time.Second,
		// Let redirect follow; spotifydown usually redirects after POST.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return nil
		},
	}

	homeURL := base + "/"
	req, err := http.NewRequest(http.MethodGet, homeURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Bot/1.0)")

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
		return "", fmt.Errorf("spotifydown home status=%d body=%q", resp.StatusCode, string(body))
	}

	// 1) Try parsing direct download link from the home response (sometimes auto-search works).
	if dl := extractFirstMediaURL(base, string(body)); dl != "" {
		return dl, nil
	}

	// 2) Try to find a likely form and POST it.
	form := findFirstSpotifydownForm(string(body))
	if form != nil {
		// Build payload based on input names.
		payload := buildPayloadForForm(form.inputNames, query, spotifySearchURL)
		dl := postAndExtract(client, base, form.action, form.method, payload)
		if dl != "" {
			return dl, nil
		}
	}

	// 3) Fallback to guessed endpoints/fields.
	// Some implementations accept POST with query/url fields directly.
	guessedPayloads := []url.Values{
		{"query": []string{query}},
		{"q": []string{query}},
		{"search": []string{query}},
		{"url": []string{spotifySearchURL}},
		{"link": []string{spotifySearchURL}},
	}

	guessedActions := []string{"/", "/download", "/api/download", "/api/search", "/downloadUrl", "/search"}
	for _, action := range guessedActions {
		for _, p := range guessedPayloads {
				dl := postAndExtract(client, base, action, "POST", p)
			if dl != "" {
				return dl, nil
			}
		}
	}

	return "", fmt.Errorf("spotifydown: no direct media url found")
}

type spotifydownForm struct {
	action     string
	method     string
	inputNames []string
}

func findFirstSpotifydownForm(html string) *spotifydownForm {
	// Find the first form block that contains any input name that looks useful.
	forms := regexp.MustCompile(`(?is)<form[^>]*>.*?</form>`).FindAllString(html, -1)
	for _, fhtml := range forms {
		// action
		action := ""
		if m := regexp.MustCompile(`(?i)action\s*=\s*"([^"]+)"`).FindStringSubmatch(fhtml); len(m) == 2 {
			action = m[1]
		}
		// method
		method := "POST"
		if m := regexp.MustCompile(`(?i)method\s*=\s*"([^"]+)"`).FindStringSubmatch(fhtml); len(m) == 2 {
			method = strings.ToUpper(strings.TrimSpace(m[1]))
		}

		inputNames := regexp.MustCompile(`(?i)<input[^>]*name\s*=\s*"([^"]+)"`).FindAllStringSubmatch(fhtml, -1)
		names := make([]string, 0, len(inputNames))
		for _, sm := range inputNames {
			if len(sm) == 2 && strings.TrimSpace(sm[1]) != "" {
				names = append(names, sm[1])
			}
		}
		if len(names) == 0 {
			continue
		}

		// If the form likely accepts either a query or a URL.
		var hasGood bool
		for _, n := range names {
			ln := strings.ToLower(n)
			if strings.Contains(ln, "url") || strings.Contains(ln, "link") || strings.Contains(ln, "spotify") ||
				strings.Contains(ln, "query") || strings.Contains(ln, "search") || ln == "q" {
				hasGood = true
				break
			}
		}
		if !hasGood {
			continue
		}

		if action == "" {
			action = "/"
		}

		return &spotifydownForm{
			action:     action,
			method:     method,
			inputNames: names,
		}
	}

	return nil
}

func buildPayloadForForm(inputNames []string, query, spotifySearchURL string) url.Values {
	vals := url.Values{}
	for _, n := range inputNames {
		ln := strings.ToLower(n)
		switch {
		case strings.Contains(ln, "url") || strings.Contains(ln, "link") || strings.Contains(ln, "spotify"):
			vals.Set(n, spotifySearchURL)
		case strings.Contains(ln, "query") || strings.Contains(ln, "search") || ln == "q":
			vals.Set(n, query)
		case strings.Contains(ln, "artist") || strings.Contains(ln, "name"):
			// If the site splits fields, query still might work.
			vals.Set(n, query)
		default:
			// Default: provide the query.
			vals.Set(n, query)
		}
	}

	// Ensure common keys exist (even if they weren't in the HTML input list).
	// Some parsers ignore unknown, some only check for specific ones.
	if vals.Get("query") == "" {
		vals.Set("query", query)
	}
	if vals.Get("q") == "" {
		vals.Set("q", query)
	}
	if vals.Get("url") == "" {
		vals.Set("url", spotifySearchURL)
	}

	return vals
}

func postAndExtract(client *http.Client, base, action, method string, payload url.Values) string {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = "POST"
	}
	if payload == nil {
		payload = url.Values{}
	}

	target := action
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		if strings.HasPrefix(target, "/") {
			target = base + target
		} else {
			target = base + "/" + target
		}
	}

	var req *http.Request
	if method == "GET" {
		u, _ := url.Parse(target)
		q := u.Query()
		for k, arr := range payload {
			if len(arr) > 0 {
				q.Set(k, arr[0])
			}
		}
		u.RawQuery = q.Encode()
		req, _ = http.NewRequest(http.MethodGet, u.String(), nil)
	} else {
		req, _ = http.NewRequest(http.MethodPost, target, strings.NewReader(payload.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Bot/1.0)")

	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	resp.Body.Close()
	if readErr != nil {
		return ""
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return ""
	}

	dl := extractFirstMediaURL(base, string(data))
	if dl != "" {
		return dl
	}

	// 2nd chance: sometimes the response contains a redirect/download link that then reveals the file.
	// We'll try to follow one "download" href.
	next := extractNextDownloadPage(base, string(data))
	if next == "" {
		return ""
	}

	// Best-effort GET next.
	nextReq, _ := http.NewRequest(http.MethodGet, next, nil)
	nextReq.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Bot/1.0)")
	nextResp, err := client.Do(nextReq)
	if err != nil {
		return ""
	}
	nextData, _ := io.ReadAll(io.LimitReader(nextResp.Body, 4*1024*1024))
	nextResp.Body.Close()

	return extractFirstMediaURL(base, string(nextData))
}

func extractNextDownloadPage(base, html string) string {
	// Look for links that likely lead to a download.
	re := regexp.MustCompile(`(?i)href\s*=\s*"([^"]*(download|mp3|m4a)[^"]*)"`).
		FindStringSubmatch(html)
	if len(re) >= 2 && re[1] != "" {
		u := re[1]
		if strings.HasPrefix(u, "/") {
			return base + u
		}
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
			return u
		}
	}
	return ""
}

func extractFirstMediaURL(base, body string) string {
	// Fast path: MP3/M4A direct links.
	mediaRe := regexp.MustCompile(`https?://[^\s"'<>]+?\.(mp3|m4a|aac|ogg|flac|wav)(\?[^\s"'<>]*)?`)
	if m := mediaRe.FindStringSubmatch(body); len(m) >= 1 && m[0] != "" {
		return m[0]
	}

	// Look for JSON-like fields containing "download_url"/"downloadUrl".
	if maybe := extractURLFromJSON(body); maybe != "" {
		return maybe
	}

	// Slower fallback: any http URL that contains "download" + media-like extension.
	urlRe := regexp.MustCompile(`https?://[^\s"'<>]+`)
	for _, u := range urlRe.FindAllString(body, -1) {
		ul := strings.ToLower(u)
		if (strings.Contains(ul, "download") || strings.Contains(ul, "cdn") || strings.Contains(ul, "media")) &&
			(strings.Contains(ul, ".mp3") || strings.Contains(ul, ".m4a") || strings.Contains(ul, ".aac")) {
			return u
		}
	}

	// Relative urls.
	relRe := regexp.MustCompile(`href\s*=\s*"(/[^"]+\.(mp3|m4a|aac)(\?[^"]*)?)"`)
	if m := relRe.FindStringSubmatch(body); len(m) >= 2 && m[1] != "" {
		return base + m[1]
	}

	return ""
}

func extractURLFromJSON(body string) string {
	trim := strings.TrimSpace(body)
	if trim == "" {
		return ""
	}
	// If body isn't JSON, ignore.
	if !strings.HasPrefix(trim, "{") && !strings.HasPrefix(trim, "[") {
		return ""
	}

	var node any
	if err := json.Unmarshal([]byte(trim), &node); err != nil {
		return ""
	}

	return findFirstStringURL(node)
}

func findFirstStringURL(node any) string {
	switch v := node.(type) {
	case map[string]any:
		for k, val := range v {
			if isURLKey(k) {
				if s, ok := val.(string); ok {
					if isMediaURL(s) {
						return s
					}
					// Some wrappers use "url" without extension.
					if strings.Contains(strings.ToLower(s), "download") {
						return s
					}
				}
			}
			if res := findFirstStringURL(val); res != "" {
				return res
			}
		}
	case []any:
		for _, item := range v {
			if res := findFirstStringURL(item); res != "" {
				return res
			}
		}
	case string:
		if isMediaURL(v) {
			return v
		}
	}
	return ""
}

func isURLKey(k string) bool {
	kl := strings.ToLower(k)
	return strings.Contains(kl, "download") || strings.Contains(kl, "url")
}

func isMediaURL(u string) bool {
	ul := strings.ToLower(u)
	return strings.HasPrefix(ul, "http://") || strings.HasPrefix(ul, "https://") &&
		(strings.Contains(ul, ".mp3") || strings.Contains(ul, ".m4a") || strings.Contains(ul, ".aac"))
}

