package music

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/govdbot/govd/internal/logger"
	"github.com/zmb3/spotify/v2"
	spotifyauth "github.com/zmb3/spotify/v2/auth"
	"golang.org/x/oauth2/clientcredentials"
)

var (
	spotifyClient     *spotify.Client
	spotifyClientOnce sync.Once
	spotifyClientErr  error
)

// getSpotifyClient returns a singleton Spotify client using client credentials flow
func getSpotifyClient() (*spotify.Client, error) {
	spotifyClientOnce.Do(func() {
		clientID := os.Getenv("SPOTIFY_CLIENT_ID")
		clientSecret := os.Getenv("SPOTIFY_CLIENT_SECRET")

		if clientID == "" || clientSecret == "" {
			spotifyClientErr = fmt.Errorf("SPOTIFY_CLIENT_ID or SPOTIFY_CLIENT_SECRET not set")
			return
		}

		config := &clientcredentials.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			TokenURL:     spotifyauth.TokenURL,
		}

		ctx := context.Background()
		token, err := config.Token(ctx)
		if err != nil {
			spotifyClientErr = fmt.Errorf("failed to get spotify token: %w", err)
			return
		}

		httpClient := spotifyauth.New().Client(ctx, token)
		spotifyClient = spotify.New(httpClient)
		logger.L.Info("Spotify SDK client initialized successfully")
	})

	return spotifyClient, spotifyClientErr
}

// SearchSpotify searches Spotify using the SDK and returns song results
func SearchSpotify(query string) ([]*SongResult, error) {
	if query == "" {
		return nil, fmt.Errorf("empty search query")
	}

	client, err := getSpotifyClient()
	if err != nil {
		return nil, fmt.Errorf("spotify client unavailable: %w", err)
	}

	logger.L.Infof("Searching Spotify via SDK for: %q", query)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Search for tracks (limit 10 results)
	results, err := client.Search(ctx, query, spotify.SearchTypeTrack, spotify.Limit(10))
	if err != nil {
		logger.L.Warnf("Spotify search failed: %v", err)
		return nil, fmt.Errorf("spotify search failed: %w", err)
	}

	if results.Tracks == nil || len(results.Tracks.Tracks) == 0 {
		return nil, fmt.Errorf("no spotify results found for %q", query)
	}

	// Convert to SongResult format
	songResults := make([]*SongResult, 0, len(results.Tracks.Tracks))
	for _, track := range results.Tracks.Tracks {
		// Format artist(s)
		artists := make([]string, len(track.Artists))
		for i, artist := range track.Artists {
			artists[i] = artist.Name
		}
		artistStr := strings.Join(artists, ", ")

		// Format duration (milliseconds to MM:SS)
		durationSec := int(track.Duration / 1000)
		duration := formatDuration(durationSec)

		// Store Spotify track URL with metadata
		// Download handler will convert this to YouTube search when downloading
		spotifyURL := string(track.URI) // spotify:track:XXXX format

		songResult := &SongResult{
			Artist:   artistStr,
			Title:    track.Name,
			Duration: duration,
			URL:      spotifyURL, // Store Spotify URI for identification
		}
		songResults = append(songResults, songResult)
	}

	logger.L.Infof("Found %d Spotify results for %q (top: %s — %s)",
		len(songResults), query, songResults[0].Artist, songResults[0].Title)

	return songResults, nil
}

// formatDuration converts seconds to MM:SS format
func formatDuration(seconds int) string {
	if seconds <= 0 {
		return ""
	}
	minutes := seconds / 60
	secs := seconds % 60
	return fmt.Sprintf("%d:%02d", minutes, secs)
}

// searchSpotifyForRecognizedSong searches Spotify for a recognized song
func searchSpotifyForRecognizedSong(recognizedSong *RecognizedSong) ([]*SongResult, *SongResult, error) {
	// Try full query first (artist + title)
	query := strings.TrimSpace(fmt.Sprintf("%s %s", recognizedSong.Artist, recognizedSong.Title))
	if query == "" {
		return nil, nil, fmt.Errorf("empty query from recognized song")
	}

	results, err := SearchSpotify(query)
	
	// If full query fails or returns no results, try title only
	if err != nil || len(results) == 0 {
		if recognizedSong.Title != "" && recognizedSong.Title != query {
			logger.L.Infof("Full Spotify search failed, trying title only: %q", recognizedSong.Title)
			results, err = SearchSpotify(recognizedSong.Title)
		}
	}

	if err != nil || len(results) == 0 {
		return nil, nil, fmt.Errorf("no spotify results found for %q", query)
	}

	bestMatch := results[0]
	return results, bestMatch, nil
}
