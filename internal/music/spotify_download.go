package music

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/logger"
)

// DownloadSpotifyTrack downloads a Spotify track using spotDL
// Returns the path to the downloaded audio file
func DownloadSpotifyTrack(spotifyURL string) (string, error) {
	if spotifyURL == "" || !strings.Contains(spotifyURL, "open.spotify.com/track/") {
		return "", fmt.Errorf("invalid spotify URL: %s", spotifyURL)
	}

	logger.L.Infof("Downloading Spotify track via spotDL: %s", spotifyURL)

	// Create temp directory for download
	tmpDir, err := os.MkdirTemp("", "spotdl_*")
	if err != nil {
		return "", fmt.Errorf("failed to create temp dir: %w", err)
	}

	// spotDL command: download to temp directory
	// --output: custom output format (just filename without path info)
	// --format: mp3 (default, but explicit)
	cmd := exec.Command("spotdl", 
		"download",
		spotifyURL,
		"--output", filepath.Join(tmpDir, "{artists} - {title}.{output-ext}"),
		"--format", "mp3",
	)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Set timeout for download (2 minutes should be enough)
	if err := cmd.Start(); err != nil {
		os.RemoveAll(tmpDir)
		return "", fmt.Errorf("failed to start spotdl: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case <-time.After(120 * time.Second):
		cmd.Process.Kill()
		os.RemoveAll(tmpDir)
		return "", fmt.Errorf("spotdl download timeout after 120s")
	case err := <-done:
		if err != nil {
			logger.L.Warnf("spotdl download failed: %v, stderr: %s", err, stderr.String())
			os.RemoveAll(tmpDir)
			return "", fmt.Errorf("spotdl download failed: %w", err)
		}
	}

	// Find the downloaded file (should be only one .mp3 file in tmpDir)
	files, err := filepath.Glob(filepath.Join(tmpDir, "*.mp3"))
	if err != nil || len(files) == 0 {
		os.RemoveAll(tmpDir)
		return "", fmt.Errorf("no mp3 file found after spotdl download")
	}

	downloadedFile := files[0]
	logger.L.Infof("Spotify track downloaded successfully: %s", filepath.Base(downloadedFile))

	// Return the path - caller is responsible for cleanup
	return downloadedFile, nil
}
