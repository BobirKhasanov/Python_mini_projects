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
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/govdbot/govd/internal/logger"
)

// SongResult holds search result metadata for a song.
type SongResult struct {
	Title       string
	Artist      string
	Duration    string
	DurationSec int
	URL         string
	Source      string // "soundcloud"
}

var (
	scClientIDCache   string
	scClientIDExpiry  time.Time
	scClientIDPattern = regexp.MustCompile(`"clientId"\s*:\s*"([0-9a-zA-Z]{32})"`)
	scScriptSrcRe     = regexp.MustCompile(`src="(https://[^"]+sndcdn\.com/assets/[^"]+)"`)
	letterTokenRe     = regexp.MustCompile(`\p{L}+`)
	parenStripRe      = regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)
)

// SearchSong searches SoundCloud. Native API is the source of truth; yt-dlp
// scsearch is only a last-resort listing fallback. Results are ranked.
func SearchSong(rawQuery string) ([]*SongResult, error) {
	return SearchSongWithHint(rawQuery, "", rawQuery, 0)
}

// SearchSongWithHint searches SoundCloud and ranks by artist/title/duration.
func SearchSongWithHint(rawQuery, artist, title string, durationSec int) ([]*SongResult, error) {
	queries := buildSCQueries(rawQuery)
	if len(queries) == 0 {
		return nil, fmt.Errorf("empty soundcloud query")
	}

	seen := make(map[string]bool)
	var all []*SongResult

	for _, q := range queries {
		results, err := searchNativeSC(q)
		if err != nil {
			logger.L.Warnf("native SoundCloud search failed for %q: %v", q, err)
			continue
		}
		for _, r := range results {
			if r.URL == "" || seen[r.URL] {
				continue
			}
			seen[r.URL] = true
			all = append(all, r)
		}
		if len(all) >= 8 {
			break
		}
	}

	if len(all) == 0 {
		logger.L.Warnf("native SoundCloud search empty for %q, trying yt-dlp scsearch", rawQuery)
		limit := 2
		if len(queries) < limit {
			limit = len(queries)
		}
		for _, q := range queries[:limit] {
			results, err := searchSoundCloud(q, rawQuery)
			if err != nil {
				logger.L.Warnf("yt-dlp scsearch failed for %q: %v", q, err)
				continue
			}
			for _, r := range results {
				if r.URL == "" || seen[r.URL] {
					continue
				}
				seen[r.URL] = true
				all = append(all, r)
			}
			if len(all) >= 5 {
				break
			}
		}
	}

	if len(all) == 0 {
		return nil, fmt.Errorf("no suitable soundcloud results found for %q", rawQuery)
	}

	hintTitle := title
	if strings.TrimSpace(hintTitle) == "" {
		hintTitle = rawQuery
	}
	ranked := RankSongResults(all, artist, hintTitle, durationSec)
	if len(ranked) > 5 {
		ranked = ranked[:5]
	}
	return ranked, nil
}

// searchSoundCloud executes yt-dlp scsearch5: as a listing fallback only.
func searchSoundCloud(query string, rawQuery string) ([]*SongResult, error) {
	cmd := exec.Command("yt-dlp",
		"scsearch5:"+query,
		"--dump-json",
		"--no-playlist",
		"--skip-download",
		"--ignore-errors",
	)

	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr

	err := cmd.Run()
	if out.Len() == 0 {
		logger.L.Warnf("yt-dlp scsearch failed for %q: err=%v stderr=%s", query, err, stderr.String())
		return nil, fmt.Errorf("zero soundcloud results or search failed for %q", query)
	}
	if err != nil {
		logger.L.Debugf("yt-dlp scsearch had partial failures for %q (continuing with partial results): %v", query, err)
	}

	decoder := json.NewDecoder(&out)
	var candidates []*SongResult
	wantsSlowed := wantsModified(rawQuery)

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
		dur := int(item.Duration)
		if !acceptDuration(dur) {
			continue
		}
		if skipModified(item.Title, wantsSlowed) {
			continue
		}
		candidates = append(candidates, &SongResult{
			Title:       item.Title,
			Artist:      item.Uploader,
			Duration:    FormatDuration(dur),
			DurationSec: dur,
			URL:         item.Webpage,
			Source:      "soundcloud",
		})
	}

	if len(candidates) == 0 {
		return nil, fmt.Errorf("no full-length tracks found in search results")
	}
	return candidates, nil
}

func searchNativeSC(query string) ([]*SongResult, error) {
	clientID, err := GetSoundCloudClientID()
	if err != nil {
		return nil, err
	}

	searchURL := fmt.Sprintf("https://api-v2.soundcloud.com/search/tracks?q=%s&client_id=%s&limit=10",
		url.QueryEscape(query), clientID)

	req, err := http.NewRequest("GET", searchURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("soundcloud search HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var searchResp struct {
		Collection []struct {
			Title        string `json:"title"`
			Permalink    string `json:"permalink_url"`
			Duration     int    `json:"duration"`
			FullDuration int    `json:"full_duration"`
			Policy       string `json:"policy"`
			User         struct {
				Username string `json:"username"`
			} `json:"user"`
			Media struct {
				Transcodings []struct {
					Preset string `json:"preset"`
					Format struct {
						Protocol string `json:"protocol"`
					} `json:"format"`
				} `json:"transcodings"`
			} `json:"media"`
		} `json:"collection"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, err
	}

	wantsSlowed := wantsModified(query)
	var results []*SongResult
	for _, item := range searchResp.Collection {
		policy := strings.ToUpper(item.Policy)
		if policy == "SNIP" || policy == "BLOCK" {
			continue
		}
		if !hasProgressiveMP3(item.Media.Transcodings) {
			continue
		}
		durSec := item.FullDuration / 1000
		if durSec <= 0 {
			durSec = item.Duration / 1000
		}
		if !acceptDuration(durSec) {
			continue
		}
		if skipModified(item.Title, wantsSlowed) {
			continue
		}
		results = append(results, &SongResult{
			Title:       item.Title,
			Artist:      item.User.Username,
			Duration:    FormatDuration(durSec),
			DurationSec: durSec,
			URL:         item.Permalink,
			Source:      "soundcloud",
		})
	}

	if len(results) == 0 {
		return nil, fmt.Errorf("no native sc results")
	}
	return results, nil
}

func hasProgressiveMP3(transcodings []struct {
	Preset string `json:"preset"`
	Format struct {
		Protocol string `json:"protocol"`
	} `json:"format"`
}) bool {
	if len(transcodings) == 0 {
		return true
	}
	for _, tc := range transcodings {
		if strings.HasPrefix(strings.ToLower(tc.Preset), "mp3") && strings.EqualFold(tc.Format.Protocol, "progressive") {
			return true
		}
	}
	return false
}

func acceptDuration(sec int) bool {
	return sec >= 45 && sec < 3600
}

func wantsModified(q string) bool {
	lower := strings.ToLower(q)
	return strings.Contains(lower, "slowed") || strings.Contains(lower, "reverb") || strings.Contains(lower, "nightcore")
}

func skipModified(title string, wants bool) bool {
	if wants {
		return false
	}
	lower := strings.ToLower(title)
	return strings.Contains(lower, "slowed") || strings.Contains(lower, "reverb") || strings.Contains(lower, "nightcore")
}

func buildSCQueries(raw string) []string {
	var list []string
	seen := make(map[string]bool)
	add := func(q string) {
		q = strings.Join(strings.Fields(q), " ")
		if q != "" && len([]rune(q)) >= 2 && !seen[strings.ToLower(q)] {
			seen[strings.ToLower(q)] = true
			list = append(list, q)
		}
	}

	add(raw)
	noHyphen := strings.ReplaceAll(raw, "-", " ")
	add(noHyphen)
	add(strings.ToLower(noHyphen))
	noParens := parenStripRe.ReplaceAllString(raw, "")
	add(noParens)
	add(strings.ToLower(parenStripRe.ReplaceAllString(noHyphen, "")))
	clean := strings.ReplaceAll(noParens, ".mp3", "")
	clean = strings.ReplaceAll(clean, "_", " ")
	add(clean)

	if looksCyrillic(raw) {
		add(cyrillicToLatin(raw))
		add(cyrillicToLatin(noHyphen))
	} else if looksUzbekLatin(raw) {
		add(latinToCyrillic(raw))
		add(latinToCyrillic(noHyphen))
		add(raw + " uzbek")
		add(raw + " o'zbek")
	}

	if len(list) > 8 {
		list = list[:8]
	}
	return list
}

func looksCyrillic(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}
	return false
}

func looksUzbekLatin(s string) bool {
	lower := strings.ToLower(s)
	if strings.Contains(lower, "o'") || strings.Contains(lower, "g'") ||
		strings.Contains(lower, "o‘") || strings.Contains(lower, "g‘") ||
		strings.Contains(lower, "oʻ") || strings.Contains(lower, "gʻ") {
		return true
	}
	for _, r := range lower {
		if r == 'q' || r == 'ʻ' || r == 'ʼ' {
			return true
		}
	}
	return false
}

func latinToCyrillic(s string) string {
	lower := strings.ToLower(s)
	repl := [][2]string{
		{"sh", "ш"}, {"ch", "ч"}, {"yo", "ё"}, {"yu", "ю"}, {"ya", "я"},
		{"o'", "ў"}, {"o‘", "ў"}, {"oʻ", "ў"}, {"g'", "ғ"}, {"g‘", "ғ"}, {"gʻ", "ғ"},
		{"a", "а"}, {"b", "б"}, {"d", "д"}, {"e", "е"}, {"f", "ф"}, {"g", "г"},
		{"h", "ҳ"}, {"i", "и"}, {"j", "ж"}, {"k", "к"}, {"l", "л"}, {"m", "м"},
		{"n", "н"}, {"o", "о"}, {"p", "п"}, {"q", "қ"}, {"r", "р"}, {"s", "с"},
		{"t", "т"}, {"u", "у"}, {"v", "в"}, {"x", "х"}, {"y", "й"}, {"z", "з"},
	}
	var b strings.Builder
	i := 0
	for i < len(lower) {
		matched := false
		for _, pair := range repl {
			if strings.HasPrefix(lower[i:], pair[0]) {
				b.WriteString(pair[1])
				i += len(pair[0])
				matched = true
				break
			}
		}
		if !matched {
			b.WriteByte(lower[i])
			i++
		}
	}
	return b.String()
}

func cyrillicToLatin(s string) string {
	repl := [][2]string{
		{"ш", "sh"}, {"ч", "ch"}, {"ё", "yo"}, {"ю", "yu"}, {"я", "ya"},
		{"ў", "o'"}, {"ғ", "g'"}, {"қ", "q"}, {"ҳ", "h"},
		{"а", "a"}, {"б", "b"}, {"д", "d"}, {"е", "e"}, {"ф", "f"}, {"г", "g"},
		{"и", "i"}, {"ж", "j"}, {"к", "k"}, {"л", "l"}, {"м", "m"}, {"н", "n"},
		{"о", "o"}, {"п", "p"}, {"р", "r"}, {"с", "s"}, {"т", "t"}, {"у", "u"},
		{"в", "v"}, {"х", "x"}, {"й", "y"}, {"з", "z"}, {"ъ", "'"}, {"ь", ""},
	}
	out := strings.ToLower(s)
	for _, pair := range repl {
		out = strings.ReplaceAll(out, pair[0], pair[1])
	}
	return out
}

func extractKeywords(text string) []string {
	words := letterTokenRe.FindAllString(strings.ToLower(text), -1)
	var keywords []string
	seen := make(map[string]bool)
	for _, word := range words {
		if len([]rune(word)) < 2 || seen[word] {
			continue
		}
		seen[word] = true
		keywords = append(keywords, word)
	}
	return keywords
}

// RankSongResults sorts candidates by Unicode-safe title/artist overlap and duration.
func RankSongResults(results []*SongResult, artist, title string, durationSec int) []*SongResult {
	if len(results) == 0 {
		return results
	}
	titleWords := extractKeywords(title)
	artistWords := extractKeywords(artist)

	type scored struct {
		r     *SongResult
		score int
	}
	items := make([]scored, 0, len(results))
	for _, r := range results {
		rTitle := strings.ToLower(r.Title)
		rArtist := strings.ToLower(r.Artist)
		combined := rTitle + " " + rArtist
		score := 0
		for _, w := range titleWords {
			if strings.Contains(rTitle, w) {
				score += 3
			} else if strings.Contains(combined, w) {
				score++
			}
		}
		for _, w := range artistWords {
			if strings.Contains(rArtist, w) {
				score += 3
			} else if strings.Contains(combined, w) {
				score++
			}
		}
		if durationSec > 0 && r.DurationSec > 0 {
			diff := durationSec - r.DurationSec
			if diff < 0 {
				diff = -diff
			}
			switch {
			case diff <= 5:
				score += 5
			case diff <= 15:
				score += 2
			case diff > 90:
				score -= 3
			}
		}
		items = append(items, scored{r: r, score: score})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].score > items[j].score
	})
	out := make([]*SongResult, len(items))
	for i, it := range items {
		out[i] = it.r
	}
	return out
}

// FindBestMatch picks the SongResult that best matches the recognized artist/title.
func FindBestMatch(results []*SongResult, artist, title string) (*SongResult, error) {
	ranked := RankSongResults(results, artist, title, 0)
	if len(ranked) == 0 {
		return nil, fmt.Errorf("no candidates to match against")
	}
	return ranked[0], nil
}

// GetSoundCloudClientID fetches or returns a cached valid client_id from soundcloud.com
func GetSoundCloudClientID() (string, error) {
	if scClientIDCache != "" && time.Now().Before(scClientIDExpiry) {
		return scClientIDCache, nil
	}

	client := &http.Client{Timeout: 10 * time.Second}
	body, err := httpGetBody(client, "https://soundcloud.com")
	if err != nil {
		return "", fmt.Errorf("failed to fetch soundcloud home: %w", err)
	}
	if id := firstClientID(body); id != "" {
		return cacheClientID(id), nil
	}
	for i, src := range scScriptSrcRe.FindAllStringSubmatch(string(body), 8) {
		if i > 7 {
			break
		}
		js, err := httpGetBody(client, src[1])
		if err != nil {
			continue
		}
		if id := firstClientID(js); id != "" {
			return cacheClientID(id), nil
		}
	}
	return "", fmt.Errorf("could not find client_id on soundcloud homepage")
}

func httpGetBody(client *http.Client, rawURL string) ([]byte, error) {
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 2<<20))
}

func firstClientID(body []byte) string {
	matches := scClientIDPattern.FindSubmatch(body)
	if len(matches) < 2 {
		return ""
	}
	return string(matches[1])
}

func cacheClientID(id string) string {
	scClientIDCache = id
	scClientIDExpiry = time.Now().Add(2 * time.Hour)
	return id
}

// GetSongDownloadURL fetches a direct progressive MP3 link using the native SoundCloud API.
func GetSongDownloadURL(songURL string) (string, error) {
	clientID, err := GetSoundCloudClientID()
	if err != nil {
		return "", err
	}

	client := &http.Client{Timeout: 10 * time.Second}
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
		proto := strings.ToLower(tc.Format.Protocol)
		if proto == "hls" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(tc.Preset), "mp3") && proto == "progressive" {
			targetTranscodingURL = tc.URL
			break
		}
	}
	if targetTranscodingURL == "" {
		return "", fmt.Errorf("no progressive mp3 stream available for this track")
	}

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
	if streamObj.URL == "" || strings.Contains(streamObj.URL, "preview-media") || strings.Contains(streamObj.URL, ".m3u8") {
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
