package music

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

type RecognizedSong struct {
	Title    string
	Artist   string
	Album    string
	Duration int
	Year     int
	Source   string // "acrcloud" or "audd"
}

type ACRCloudResponse struct {
	Status struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	} `json:"status"`
	Metadata struct {
		Music []struct {
			Title    string `json:"title"`
			Artists  []struct {
				Name string `json:"name"`
			} `json:"artists"`
			Album struct {
				Name string `json:"name"`
			} `json:"album"`
			DurationMs int `json:"duration_ms"`
			ReleaseDate string `json:"release_date"`
		} `json:"music"`
	} `json:"metadata"`
}

type AudDResponse struct {
	Status string `json:"status"`
	Result struct {
		Title    string `json:"title"`
		Artist   string `json:"artist"`
		Album    string `json:"album"`
		Duration int    `json:"duration"`
		ReleaseDate string `json:"release_date"`
	} `json:"result"`
}

type Recognizer struct {
	acrCloudHost      string
	acrCloudAccessKey string
	acrCloudSecret    string
	auddToken         string
}

func NewRecognizer() *Recognizer {
	return &Recognizer{
		acrCloudHost:      config.Env.ACRCloudHost,
		acrCloudAccessKey: config.Env.ACRCloudAccessKey,
		acrCloudSecret:    config.Env.ACRCloudSecret,
		auddToken:         config.Env.AuddToken,
	}
}

// RecognizeMusic extracts audio from video and recognizes the song
func (r *Recognizer) RecognizeMusic(videoPath string) (*RecognizedSong, error) {
	// Check if any API is configured
	hasACRCloud := r.acrCloudHost != "" && r.acrCloudAccessKey != "" && r.acrCloudSecret != ""
	hasAudD := r.auddToken != ""
	
	logger.L.Infof("Music recognition API status - ACRCloud: host=%s (hasKey=%v, hasSecret=%v), AudD: hasToken=%v", 
		r.acrCloudHost, r.acrCloudAccessKey != "", r.acrCloudSecret != "", hasAudD)
	
	if !hasACRCloud && !hasAudD {
		return nil, fmt.Errorf("music recognition APIs not configured - please set ACRCloud or AudD credentials")
	}

	// Extract audio from video
	audioPath, err := r.extractAudio(videoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to extract audio: %w", err)
	}
	defer os.Remove(audioPath)

	// Try ACRCloud first if configured
	if hasACRCloud {
		song, err := r.recognizeWithACRCloud(audioPath)
		if err == nil && song != nil {
			logger.L.Infof("ACRCloud recognition successful: %s - %s", song.Artist, song.Title)
			return song, nil
		}
		logger.L.Warnf("ACRCloud recognition failed: %v", err)
	}

	// Fallback to AudD if configured
	if hasAudD {
		song, err := r.recognizeWithAudD(audioPath)
		if err == nil && song != nil {
			logger.L.Infof("AudD recognition successful: %s - %s", song.Artist, song.Title)
			return song, nil
		}
		logger.L.Warnf("AudD recognition failed: %v", err)
	}

	return nil, fmt.Errorf("music recognition failed - no song found in video")
}

// extractAudio extracts audio from video file using ffmpeg
func (r *Recognizer) extractAudio(videoPath string) (string, error) {
	audioPath := videoPath + ".mp3"
	
	// Extract 20 seconds of audio starting from the beginning
	cmd := exec.Command("ffmpeg",
		"-i", videoPath,
		"-vn",                    // No video
		"-acodec", "libmp3lame",  // MP3 codec
		"-ar", "44100",           // Sample rate
		"-ac", "2",               // Stereo
		"-ab", "192k",            // Bitrate
		"-t", "20",               // Duration: 20 seconds
		"-y",                     // Overwrite output file
		audioPath,
	)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("ffmpeg failed: %v, stderr: %s", err, stderr.String())
	}

	return audioPath, nil
}

// recognizeWithACRCloud recognizes music using ACRCloud API
func (r *Recognizer) recognizeWithACRCloud(audioPath string) (*RecognizedSong, error) {
	if r.acrCloudHost == "" || r.acrCloudAccessKey == "" || r.acrCloudSecret == "" {
		return nil, fmt.Errorf("ACRCloud credentials not configured")
	}

	// Trim whitespace from credentials (in case they have newlines from env var)
	accessKey := strings.TrimSpace(r.acrCloudAccessKey)
	secret := strings.TrimSpace(r.acrCloudSecret)
	
	// Also trim any quotes that might have been added
	accessKey = strings.Trim(accessKey, `"'`)
	secret = strings.Trim(secret, `"'`)
	
	// Log key info for debugging (showing safe preview without exposing full keys)
	accessKeyPreview := ""
	if len(accessKey) >= 4 {
		accessKeyPreview = accessKey[:4] + "..." + accessKey[len(accessKey)-4:]
	} else {
		accessKeyPreview = "***"
	}
	secretPreview := ""
	if len(secret) >= 4 {
		secretPreview = secret[:4] + "..." + secret[len(secret)-4:]
	} else {
		secretPreview = "***"
	}
	
	logger.L.Infof("ACRCloud credentials: host=%s, accessKey=%s (len=%d), secret=%s (len=%d)", 
		r.acrCloudHost, accessKeyPreview, len(accessKey), secretPreview, len(secret))
	
	// Log first and last few characters to verify key format
	logger.L.Debugf("ACRCloud accessKey first 8: %s, last 8: %s", 
		func() string {
			if len(accessKey) >= 8 {
				return accessKey[:8]
			}
			return accessKey
		}(),
		func() string {
			if len(accessKey) >= 8 {
				return accessKey[len(accessKey)-8:]
			}
			return accessKey
		}())
	
	// Validate credentials are not empty
	if len(accessKey) == 0 {
		return nil, fmt.Errorf("ACRCloud Access Key is empty")
	}
	if len(secret) == 0 {
		return nil, fmt.Errorf("ACRCloud Secret Key is empty")
	}

	// Read audio file
	audioData, err := os.ReadFile(audioPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read audio file: %w", err)
	}

	// Prepare request
	httpMethod := "POST"
	httpURL := fmt.Sprintf("https://%s/v1/identify", r.acrCloudHost)
	httpURI := "/v1/identify" // URI path for signature (not full URL)
	dataType := "audio"
	signatureVersion := "1"
	timestamp := time.Now().Unix()

	// Create signature according to ACRCloud API documentation
	// Format: httpMethod + "\n" + httpUri + "\n" + accessKey + "\n" + dataType + "\n" + signatureVersion + "\n" + timestamp
	// Note: Each component should be on a separate line with \n
	stringToSign := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%d",
		httpMethod, httpURI, accessKey, dataType, signatureVersion, timestamp)
	
	// Verify stringToSign format (should have exactly 5 newlines)
	newlineCount := strings.Count(stringToSign, "\n")
	logger.L.Infof("ACRCloud signature stringToSign: %q (newlines=%d)", stringToSign, newlineCount)
	if newlineCount != 5 {
		logger.L.Warnf("ACRCloud stringToSign has %d newlines, expected 5", newlineCount)
	}
	
	mac := hmac.New(sha1.New, []byte(secret))
	mac.Write([]byte(stringToSign))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	
	logger.L.Infof("ACRCloud signature created: signatureLen=%d, signaturePreview=%s...", 
		len(signature), func() string {
			if len(signature) > 8 {
				return signature[:8]
			}
			return signature
		}())

	// Create multipart form with ALL auth params as form fields (NOT headers)
	// ACRCloud requires authentication parameters in the multipart form, not HTTP headers
	boundary := "----WebKitFormBoundary" + fmt.Sprintf("%d", time.Now().UnixNano())
	var requestBody bytes.Buffer
	writer := multipart.NewWriter(&requestBody)
	writer.SetBoundary(boundary)
	
	// Add authentication parameters as form fields
	if err := writer.WriteField("access_key", accessKey); err != nil {
		return nil, fmt.Errorf("failed to write access_key field: %w", err)
	}
	if err := writer.WriteField("data_type", dataType); err != nil {
		return nil, fmt.Errorf("failed to write data_type field: %w", err)
	}
	if err := writer.WriteField("signature_version", signatureVersion); err != nil {
		return nil, fmt.Errorf("failed to write signature_version field: %w", err)
	}
	if err := writer.WriteField("timestamp", fmt.Sprintf("%d", timestamp)); err != nil {
		return nil, fmt.Errorf("failed to write timestamp field: %w", err)
	}
	if err := writer.WriteField("signature", signature); err != nil {
		return nil, fmt.Errorf("failed to write signature field: %w", err)
	}
	if err := writer.WriteField("sample_bytes", fmt.Sprintf("%d", len(audioData))); err != nil {
		return nil, fmt.Errorf("failed to write sample_bytes field: %w", err)
	}
	
	// Add audio file as "sample" field (raw audio bytes)
	part, err := writer.CreateFormFile("sample", "audio.mp3")
	if err != nil {
		return nil, fmt.Errorf("failed to create sample file part: %w", err)
	}
	if _, err := part.Write(audioData); err != nil {
		return nil, fmt.Errorf("failed to write audio data: %w", err)
	}
	
	// Close multipart writer to finalize the form
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("failed to close multipart writer: %w", err)
	}

	req, err := http.NewRequest(httpMethod, httpURL, &requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set Content-Type header with boundary (multipart writer sets this correctly)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	
	logger.L.Infof("ACRCloud request: Content-Type=%s, bodySize=%d, access_key=%s, timestamp=%d", 
		writer.FormDataContentType(), requestBody.Len(), accessKeyPreview, timestamp)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)
	bodyStr := string(bodyBytes)
	
	// Log full response for debugging (even on error)
	logger.L.Infof("ACRCloud raw response: status=%d, body=%s", resp.StatusCode, bodyStr)
	
	if resp.StatusCode != http.StatusOK {
		logger.L.Errorf("ACRCloud API error: status=%d, body=%s", resp.StatusCode, bodyStr)
		// Check if it's an authentication error
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return nil, fmt.Errorf("ACRCloud authentication failed: status=%d, body=%s. Please verify Access Key and Secret Key match the ACRCloud console exactly", resp.StatusCode, bodyStr)
		}
		return nil, fmt.Errorf("ACRCloud API error: %d, body: %s", resp.StatusCode, bodyStr)
	}

	var acrResp ACRCloudResponse
	if err := json.Unmarshal(bodyBytes, &acrResp); err != nil {
		logger.L.Errorf("Failed to decode ACRCloud response: %v, body: %s", err, bodyStr)
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	logger.L.Infof("ACRCloud response: code=%d, msg=%s, music_count=%d", 
		acrResp.Status.Code, acrResp.Status.Msg, len(acrResp.Metadata.Music))

	if acrResp.Status.Code != 0 || len(acrResp.Metadata.Music) == 0 {
		// Code 3001 specifically means "Missing/Invalid Access Key"
		if acrResp.Status.Code == 3001 {
			return nil, fmt.Errorf("ACRCloud authentication failed (code 3001): %s. Please verify: 1) Access Key and Secret Key are correct, 2) Project is active in ACRCloud console, 3) Project region matches the host", acrResp.Status.Msg)
		}
		return nil, fmt.Errorf("no music found: %s", acrResp.Status.Msg)
	}

	music := acrResp.Metadata.Music[0]
	artists := make([]string, 0, len(music.Artists))
	for _, artist := range music.Artists {
		artists = append(artists, artist.Name)
	}

	year := 0
	if len(music.ReleaseDate) >= 4 {
		fmt.Sscanf(music.ReleaseDate[:4], "%d", &year)
	}

	return &RecognizedSong{
		Title:    music.Title,
		Artist:   artists[0],
		Album:    music.Album.Name,
		Duration: music.DurationMs / 1000,
		Year:     year,
		Source:   "acrcloud",
	}, nil
}

// recognizeWithAudD recognizes music using AudD API
func (r *Recognizer) recognizeWithAudD(audioPath string) (*RecognizedSong, error) {
	if r.auddToken == "" {
		return nil, fmt.Errorf("AudD token not configured")
	}

	// Read audio file
	audioData, err := os.ReadFile(audioPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read audio file: %w", err)
	}

	// Create multipart form with proper boundary
	boundary := "----WebKitFormBoundary" + fmt.Sprintf("%d", time.Now().UnixNano())
	var requestBody bytes.Buffer
	
	fmt.Fprintf(&requestBody, "--%s\r\n", boundary)
	fmt.Fprintf(&requestBody, "Content-Disposition: form-data; name=\"file\"; filename=\"audio.mp3\"\r\n")
	fmt.Fprintf(&requestBody, "Content-Type: audio/mpeg\r\n\r\n")
	requestBody.Write(audioData)
	fmt.Fprintf(&requestBody, "\r\n--%s\r\n", boundary)
	fmt.Fprintf(&requestBody, "Content-Disposition: form-data; name=\"api_token\"\r\n\r\n")
	fmt.Fprintf(&requestBody, "%s\r\n", r.auddToken)
	fmt.Fprintf(&requestBody, "--%s--\r\n", boundary)

	req, err := http.NewRequest("POST", "https://api.audd.io/", &requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", fmt.Sprintf("multipart/form-data; boundary=%s", boundary))

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("AudD API error: %d, body: %s", resp.StatusCode, string(body))
	}

	bodyBytes, _ := io.ReadAll(resp.Body)
	bodyStr := string(bodyBytes)
	
	var auddResp AudDResponse
	if err := json.Unmarshal(bodyBytes, &auddResp); err != nil {
		logger.L.Errorf("Failed to decode AudD response: %v, body: %s", err, bodyStr)
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	logger.L.Infof("AudD response: status=%s, title=%s", auddResp.Status, auddResp.Result.Title)

	if auddResp.Status != "success" || auddResp.Result.Title == "" {
		return nil, fmt.Errorf("no music found")
	}

	year := 0
	if len(auddResp.Result.ReleaseDate) >= 4 {
		fmt.Sscanf(auddResp.Result.ReleaseDate[:4], "%d", &year)
	}

	return &RecognizedSong{
		Title:    auddResp.Result.Title,
		Artist:   auddResp.Result.Artist,
		Album:    auddResp.Result.Album,
		Duration: auddResp.Result.Duration,
		Year:     year,
		Source:   "audd",
	}, nil
}

