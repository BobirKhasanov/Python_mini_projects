package music

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/govdbot/govd/internal/logger"
)

const soundcloudSearchLimit = 5

type SongResult struct {
	Title    string
	Artist   string
	Duration string
	URL      string
	Source   string // "youtube", "soundcloud", etc.
}

// SearchSong searches for a song on SoundCloud.
func SearchSong(query string) ([]*SongResult, error) {
	results, err := searchSoundCloud(query)
	if err != nil {
		return nil, fmt.Errorf("no results found: %w", err)
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("no results found")
	}
	return results, nil
}

// GetSongDownloadURL gets the download URL for a song
func GetSongDownloadURL(songURL string) (string, error) {
	// Use yt-dlp or similar to get direct download URL
	// For now, return the original URL
	return songURL, nil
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

// searchSoundCloud searches SoundCloud using yt-dlp (scsearch) and returns song results.
func searchSoundCloud(query string) ([]*SongResult, error) {
	searchQuery := fmt.Sprintf("scsearch%d:%s", soundcloudSearchLimit, query)
	cmd := exec.Command("yt-dlp",
		"--flat-playlist",
		"--print", "%(url)s|%(title)s|%(duration)s|%(uploader)s",
		"--no-warnings",
		searchQuery,
	)
	cmd.Env = nil // use default PATH
	output, err := cmd.CombinedOutput()
	if err != nil {
		logger.L.Warnf("yt-dlp SoundCloud search failed: %v, output: %s", err, string(output))
		return nil, fmt.Errorf("soundcloud search failed: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	results := make([]*SongResult, 0, len(lines))

	for _, line := range lines {
		parts := strings.SplitN(line, "|", 4)
		if len(parts) < 2 {
			continue
		}

		urlStr := strings.TrimSpace(parts[0])
		title := strings.TrimSpace(parts[1])

		if urlStr == "" || title == "" || title == "NA" {
			continue
		}

		duration := ""
		if len(parts) >= 3 && parts[2] != "" && parts[2] != "NA" {
			if sec, err := strconv.ParseFloat(parts[2], 64); err == nil && sec > 0 {
				duration = FormatDuration(int(sec))
			}
		}

		artist := ""
		if len(parts) >= 4 && parts[3] != "" && parts[3] != "NA" {
			artist = strings.TrimSpace(parts[3])
		}

		if artist == "" && strings.Contains(title, " - ") {
			idx := strings.Index(title, " - ")
			artist = strings.TrimSpace(title[:idx])
			title = strings.TrimSpace(title[idx+3:])
		}

		results = append(results, &SongResult{
			Title:    title,
			Artist:   artist,
			Duration: duration,
			URL:      urlStr,
			Source:   "soundcloud",
		})
	}

	if len(results) == 0 {
		return nil, fmt.Errorf("no soundcloud results")
	}

	logger.L.Infof("SoundCloud search found %d results for %q", len(results), query)
	return results, nil
}

// SearchSoundCloudTrackURL searches SoundCloud using artist+title and returns the first track URL.
func SearchSoundCloudTrackURL(artist, title string) (string, error) {
	query := strings.TrimSpace(strings.TrimSpace(artist) + " " + strings.TrimSpace(title))
	if query == "" {
		return "", fmt.Errorf("empty soundcloud query")
	}

	results, err := searchSoundCloud(query)
	if err != nil || len(results) == 0 {
		if err == nil {
			err = fmt.Errorf("no soundcloud results")
		}
		return "", err
	}

	if results[0].URL == "" {
		return "", fmt.Errorf("soundcloud: empty url")
	}

	return results[0].URL, nil
}
