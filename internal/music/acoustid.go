package music

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

const acoustIDLookupURL = "https://api.acoustid.org/v2/lookup"

// fpcalcOutput is the JSON output from fpcalc -json
type fpcalcOutput struct {
	Duration    float64 `json:"duration"`
	Fingerprint string  `json:"fingerprint"`
}

// acoustIDResponse is the AcoustID v2 lookup response with meta=recordings
type acoustIDResponse struct {
	Status  string `json:"status"`
	Results []struct {
		ID         string  `json:"id"`
		Score      float64 `json:"score"`
		Recordings []struct {
			ID       string `json:"id"`
			Title    string `json:"title"`
			Duration int    `json:"duration"`
			Artists  []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"artists"`
		} `json:"recordings"`
	} `json:"results"`
}

// RecognizeWithAcoustID uses Chromaprint (fpcalc) + AcoustID API to identify the song.
// Requires ACOUSTID_API_KEY and fpcalc on PATH. Returns nil if not configured or no match.
func RecognizeWithAcoustID(audioPath string) (*RecognizedSong, error) {
	apiKey := strings.TrimSpace(config.Env.AcoustIDAPIKey)
	if apiKey == "" {
		return nil, fmt.Errorf("acoustid: ACOUSTID_API_KEY not set")
	}

	// Run fpcalc: -json for parseable output, -length to cap audio used (AcoustID expects full duration; we use up to 120s)
	cmd := exec.Command("fpcalc", "-json", "-length", "120", audioPath)
	cmd.Stderr = nil
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("fpcalc: %w", err)
	}

	var fp fpcalcOutput
	if err := json.Unmarshal(out, &fp); err != nil {
		return nil, fmt.Errorf("fpcalc output: %w", err)
	}
	if fp.Fingerprint == "" || fp.Duration < 1 {
		return nil, fmt.Errorf("acoustid: no fingerprint or duration too short")
	}

	durationSec := int(fp.Duration)
	if durationSec < 1 {
		durationSec = 1
	}

	// Lookup: GET with client, duration, fingerprint, meta=recordings for title/artist
	params := url.Values{}
	params.Set("client", apiKey)
	params.Set("duration", strconv.Itoa(durationSec))
	params.Set("fingerprint", fp.Fingerprint)
	params.Set("meta", "recordings")

	reqURL := acoustIDLookupURL + "?" + params.Encode()
	req, err := http.NewRequest(http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("acoustid lookup: %w", err)
	}
	defer resp.Body.Close()

	var result acoustIDResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("acoustid response: %w", err)
	}
	if result.Status != "ok" {
		return nil, fmt.Errorf("acoustid: status %s", result.Status)
	}
	if len(result.Results) == 0 {
		return nil, fmt.Errorf("acoustid: no results")
	}

	// Use best-scoring result with recordings
	best := result.Results[0]
	if best.Score < 0.5 {
		return nil, fmt.Errorf("acoustid: best score too low %.2f", best.Score)
	}
	if len(best.Recordings) == 0 {
		return nil, fmt.Errorf("acoustid: no recordings in result")
	}

	rec := best.Recordings[0]
	title := strings.TrimSpace(rec.Title)
	if title == "" {
		return nil, fmt.Errorf("acoustid: empty recording title")
	}

	var artistNames []string
	for _, a := range rec.Artists {
		if n := strings.TrimSpace(a.Name); n != "" {
			artistNames = append(artistNames, n)
		}
	}
	artist := strings.Join(artistNames, ", ")
	if artist == "" {
		artist = "Unknown"
	}

	logger.L.Infof("Music recognized via acoustid: %s - %s", artist, title)
	return &RecognizedSong{
		Title:    title,
		Artist:   artist,
		Source:   "acoustid",
		Duration: rec.Duration,
	}, nil
}
