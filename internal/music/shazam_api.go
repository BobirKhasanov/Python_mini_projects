package music

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/govdbot/govd/internal/logger"
)

const shazamSampleRate = 16000
const shazamMaxSeconds = 8

// extractAudioForShazam extracts up to 8s of 16kHz mono s16le raw audio to a temp file. Caller must os.Remove.
func extractAudioForShazam(inputPath string) (rawPath string, numSamples int, err error) {
	dir := filepath.Dir(inputPath)
	rawPath = filepath.Join(dir, "shazam_16k.raw")
	// FFmpeg: 16kHz, mono, s16le, max 8 seconds; from middle if long
	args := []string{
		"-i", inputPath, "-vn", "-ar", "16000", "-ac", "1", "-f", "s16le",
		"-t", fmt.Sprintf("%d", shazamMaxSeconds), "-y", rawPath,
	}
	cmd := exec.Command("ffmpeg", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", 0, fmt.Errorf("ffmpeg shazam extract: %v %s", err, stderr.Bytes())
	}
	f, err := os.Open(rawPath)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	stat, _ := f.Stat()
	numSamples = int(stat.Size()) / 2 // 2 bytes per sample
	return rawPath, numSamples, nil
}

// loadS16LESamples reads raw s16le file into float64 samples (-1..1).
func loadS16LESamples(path string) ([]float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	n := len(data) / 2
	samples := make([]float64, n)
	for i := 0; i < n; i++ {
		samples[i] = float64(int16(binary.LittleEndian.Uint16(data[i*2:]))) / 32768.0
	}
	return samples, nil
}

// RecognizeWithShazam recognizes the song using Shazam's API (pure Go, no external service).
func RecognizeWithShazam(audioPath string) (*RecognizedSong, error) {
	// Support both raw 16k s16le and any audio/video (we'll extract)
	ext := strings.ToLower(filepath.Ext(audioPath))
	var samples []float64
	var err error
	if ext == ".raw" {
		samples, err = loadS16LESamples(audioPath)
	} else {
		rawPath, _, exErr := extractAudioForShazam(audioPath)
		if exErr != nil {
			return nil, exErr
		}
		defer os.Remove(rawPath)
		samples, err = loadS16LESamples(rawPath)
	}
	if err != nil {
		return nil, fmt.Errorf("load samples: %w", err)
	}
	if len(samples) < shazamSampleRate*3 {
		return nil, fmt.Errorf("audio too short for Shazam")
	}

	sigURI, sampleMs, err := generateShazamSignature(samples)
	if err != nil {
		return nil, err
	}
	track, err := shazamRecognize(sigURI, sampleMs)
	if err != nil {
		return nil, err
	}
	if track == nil || (track.Title == "" && track.Subtitle == "") {
		return nil, fmt.Errorf("no song found")
	}
	logger.L.Infof("Shazam recognition successful: %s - %s", track.Subtitle, track.Title)
	return &RecognizedSong{
		Title:    track.Title,
		Artist:   track.Subtitle,
		Source:   "shazam",
		Duration: 0,
		Year:     0,
	}, nil
}

type shazamTrack struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
}

type shazamResponse struct {
	Track *shazamTrack `json:"track"`
	Matches []struct{} `json:"matches"`
}

func shazamRecognize(signatureURI string, sampleMs int) (*shazamTrack, error) {
	if sampleMs <= 0 {
		sampleMs = 8000
	}
	if sampleMs > 12000 {
		sampleMs = 12000
	}
	body := map[string]interface{}{
		"timezone":  "Europe/Paris",
		"signature": map[string]interface{}{
			"uri":      signatureURI,
			"samplems": sampleMs,
		},
		"timestamp": time.Now().UnixMilli(),
		"context":   map[string]interface{}{},
		"geolocation": map[string]interface{}{},
	}
	payload, _ := json.Marshal(body)

	u1 := uuid.New().String()
	u2 := uuid.New().String()
	url := fmt.Sprintf("https://amp.shazam.com/discovery/v5/en/US/android/-/tag/%s/%s?sync=true&webv3=true&sampling=true&connected=&shazamapiversion=v3&sharehub=true&video=v3",
		strings.ToUpper(u1), strings.ToUpper(u2))

	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Shazam-Platform", "IPHONE")
	req.Header.Set("X-Shazam-AppVersion", "14.1.0")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "en")
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 14_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/14.0 Mobile/15E148 Safari/604.1")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("shazam api %d: %s", resp.StatusCode, string(data))
	}
	var out shazamResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if len(out.Matches) == 0 && out.Track == nil {
		logger.L.Infof("Shazam API returned 200 but no matches (empty matches and no track)")
		return nil, nil
	}
	return out.Track, nil
}
