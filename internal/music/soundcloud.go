package music

import (
	"fmt"
	"strings"
)

// SearchSoundCloudTrackURL performs a native search and returns the top track URL
func SearchSoundCloudTrackURL(artist, title string) (string, error) {
	query := strings.TrimSpace(artist + " " + title)
	if query == "" {
		return "", fmt.Errorf("empty query")
	}

	results, err := SearchSong(query)
	if err != nil || len(results) == 0 {
		return "", fmt.Errorf("no soundcloud track found for query: %s", query)
	}

	return results[0].URL, nil
}
