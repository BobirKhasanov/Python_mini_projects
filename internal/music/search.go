package music

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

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

// SearchSong searches strictly on SoundCloud using yt-dlp with progressive query fallbacks.
func SearchSong(rawQuery string) ([]*SongResult, error) {
	queries := buildSCQueries(rawQuery)

	for _, q := range queries {
		results, err := searchSoundCloud(q)
		if err == nil && len(results) > 0 {
			logger.L.Infof("SoundCloud search succeeded with query %q (original: %q)", q, rawQuery)
			return results, nil
		}
	}

	return nil, fmt.Errorf("no soundcloud results found for %q", rawQuery)
}

// searchSoundCloud executes yt-dlp scsearch1:
func searchSoundCloud(query string) ([]*SongResult, error) {
	cmd := exec.Command("yt-dlp",
		"scsearch1:"+query,
		"--dump-json",
		"--no-playlist",
		"--skip-download",
	)

	var out bytes.Buffer
	cmd.Stdout = &out

	if err := cmd.Run(); err != nil || out.Len() == 0 {
		return nil, fmt.Errorf("zero soundcloud results or search failed for %q", query)
	}

	var item struct {
		Title    string  `json:"title"`
		Uploader string  `json:"uploader"`
		Duration float64 `json:"duration"`
		Webpage  string  `json:"webpage_url"`
	}

	if err := json.Unmarshal(out.Bytes(), &item); err != nil || item.Webpage == "" {
		return nil, fmt.Errorf("failed to parse soundcloud result")
	}

	return []*SongResult{
		{
			Title:    item.Title,
			Artist:   item.Uploader,
			Duration: FormatDuration(int(item.Duration)),
			URL:      item.Webpage,
			Source:   "soundcloud",
		},
	}, nil
}

// buildSCQueries generates cleaned query variations for SoundCloud keyword matching
func buildSCQueries(raw string) []string {
	var list []string
	seen := make(map[string]bool)

	add := func(q string) {
		q = strings.TrimSpace(q)
		if q != "" && len(q) >= 2 && !seen[q] {
			seen[q] = true
			list = append(list, q)
		}
	}

	// 1. Raw search string
	add(raw)

	// 2. Extract Title part if formatted as "Artist - Title" or "Artist-Title"
	titlePart := raw
	if strings.Contains(raw, "-") {
		parts := strings.SplitN(raw, "-", 2)
		titlePart = parts[1]
		add(titlePart)
	}

	// 3. Strip parentheses / brackets (e.g., "(Slowed & Reverb Version)")
	reParens := regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)
	noParensTitle := reParens.ReplaceAllString(titlePart, "")
	add(noParensTitle)

	// 4. Strip .mp3 extensions from social handles/titles
	noMp3Title := strings.ReplaceAll(noParensTitle, ".mp3", "")
	add(noMp3Title)

	// 5. Replace special symbols with spaces
	clean := strings.ReplaceAll(noMp3Title, "_", " ")
	clean = strings.ReplaceAll(clean, ".", " ")
	add(clean)

	return list
}

// GetSongDownloadURL fetches the direct audio stream URL from SoundCloud via yt-dlp
func GetSongDownloadURL(songURL string) (string, error) {
	cmd := exec.Command("yt-dlp", "-g", "-f", "bestaudio/best", songURL)
	var out bytes.Buffer
	cmd.Stdout = &out

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("failed to extract stream url: %w", err)
	}

	streamURL := strings.TrimSpace(out.String())
	if streamURL == "" {
		return "", fmt.Errorf("yt-dlp returned empty stream url")
	}

	return streamURL, nil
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
