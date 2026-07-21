package music

import (
	"fmt"
	"strings"

	"github.com/govdbot/govd/internal/logger"
)

// SongResult holds search result metadata for a song.
type SongResult struct {
	Title    string
	Artist   string
	Duration string
	URL      string
	Source   string // "youtube", "soundcloud", etc.
}

// SearchSong searches for a song on SoundCloud using yt-dlp/scsearch.
func SearchSong(query string) ([]*SongResult, error) {
	results, err := searchSoundCloud(query)
	if err != nil {
		logger.L.Warnf("SoundCloud search failed: %v", err)
		return nil, fmt.Errorf("no results found: %w", err)
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("no results found")
	}
	return results, nil
}

// GetSongDownloadURL gets the download URL for a song.
func GetSongDownloadURL(songURL string) (string, error) {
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
