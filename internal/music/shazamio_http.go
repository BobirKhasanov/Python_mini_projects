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
	"strings"
	"time"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

// shazamioRecognizeResponse is the JSON response from the Shazamio HTTP service.
type shazamioRecognizeResponse struct {
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Duration int    `json:"duration"`
	Year     int    `json:"year"`
	Source   string `json:"source"`
}

// RecognizeWithShazamioHTTP recognizes the song by sending the audio file to the Shazamio HTTP service.
// Returns (nil, nil) if SHAZAMIO_SERVICE_URL is not set or request fails.
func RecognizeWithShazamioHTTP(audioPath string) (*RecognizedSong, error) {
	baseURL := strings.TrimSpace(config.Env.ShazamioServiceURL)
	if baseURL == "" {
		return nil, fmt.Errorf("SHAZAMIO_SERVICE_URL not set")
	}
	url := strings.TrimSuffix(baseURL, "/") + "/recognize"

	f, err := os.Open(audioPath)
	if err != nil {
		return nil, fmt.Errorf("open audio file: %w", err)
	}
	defer f.Close()

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", filepath.Base(audioPath))
	if err != nil {
		return nil, fmt.Errorf("create form file: %w", err)
	}
	if _, err := io.Copy(part, f); err != nil {
		return nil, fmt.Errorf("write file to form: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("close multipart writer: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, url, &body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.ContentLength = int64(body.Len())

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("shazamio service request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bs, _ := io.ReadAll(resp.Body)
		logger.L.Warnf("Shazamio service returned %d: %s", resp.StatusCode, string(bs))
		return nil, fmt.Errorf("shazamio service returned %d", resp.StatusCode)
	}

	var out shazamioRecognizeResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode shazamio response: %w", err)
	}
	if out.Title == "" && out.Artist == "" {
		return nil, fmt.Errorf("shazamio: no match")
	}
	return &RecognizedSong{
		Title:    out.Title,
		Artist:   out.Artist,
		Album:    out.Album,
		Duration: out.Duration,
		Year:     out.Year,
		Source:   "shazamio",
	}, nil
</think>
Fixing the Go client: building the multipart request and Content-Type header correctly.
<｜tool▁calls▁begin｜><｜tool▁call▁begin｜>
StrReplace