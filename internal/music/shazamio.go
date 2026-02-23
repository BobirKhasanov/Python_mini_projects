package music

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

// shazamioResponse is the JSON response from the Shazamio service
type shazamioResponse struct {
	Artist string `json:"artist"`
	Title  string `json:"title"`
}

// RecognizeWithShazamio sends the audio file to the Shazamio service and returns recognized song or error.
// Returns nil if ShazamioServiceURL is not configured.
func RecognizeWithShazamio(audioPath string) (*RecognizedSong, error) {
	baseURL := config.Env.ShazamioServiceURL
	if baseURL == "" {
		return nil, fmt.Errorf("Shazamio service URL not configured")
	}
	url := baseURL + "/recognize"
	if baseURL[len(baseURL)-1] == '/' {
		url = baseURL + "recognize"
	}

	file, err := os.Open(audioPath)
	if err != nil {
		return nil, fmt.Errorf("open audio: %w", err)
	}
	defer file.Close()

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("audio", filepath.Base(audioPath))
	if err != nil {
		return nil, fmt.Errorf("create form file: %w", err)
	}
	if _, err := io.Copy(part, file); err != nil {
		return nil, fmt.Errorf("write audio to form: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("close multipart: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, url, &body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())

	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("shazamio request: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		logger.L.Warnf("Shazamio service error: %d %s", resp.StatusCode, string(respBody))
		return nil, fmt.Errorf("shazamio service: %d", resp.StatusCode)
	}

	var out shazamioResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		return nil, fmt.Errorf("shazamio response decode: %w", err)
	}
	if out.Title == "" && out.Artist == "" {
		return nil, fmt.Errorf("shazamio: no song recognized")
	}

	logger.L.Infof("Shazamio recognition successful: %s - %s", out.Artist, out.Title)
	return &RecognizedSong{
		Title:  out.Title,
		Artist:  out.Artist,
		Source:  "shazamio",
		Duration: 0,
		Year:   0,
	}, nil
}
