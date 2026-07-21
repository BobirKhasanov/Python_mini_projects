package music

import (
	"fmt"

	"github.com/govdbot/govd/internal/logger"
)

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
