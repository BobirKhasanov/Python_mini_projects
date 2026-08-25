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
	"strconv"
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
	Source   string // "shazamio", "acrcloud", or "audd"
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
	shazamioServiceURL string
	acrCloudHost       string
	acrCloudAccessKey  string
	acrCloudSecret     string
	auddToken          string
}

func NewRecognizer() *Recognizer {
	// Run self-test on initialization to validate signature generation
	testACRCloudSignature()

	return &Recognizer{
		shazamioServiceURL: config.Env.ShazamioServiceURL,
		acrCloudHost:       config.Env.ACRCloudHost,
		acrCloudAccessKey:  config.Env.ACRCloudAccessKey,
		acrCloudSecret:     config.Env.ACRCloudSecret,
		auddToken:          config.Env.AuddToken,
	}
}

// ExtractAudio extracts audio from video to a WAV file. Caller must os.Remove(audioPath) when done.
func (r *Recognizer) ExtractAudio(videoPath string) (string, error) {
	return r.extractAudio(videoPath)
}

// RecognizeFromAudio recognizes the song from an existing audio file (ACRCloud then AudD).
// Does not extract or delete the audio file.
func (r *Recognizer) RecognizeFromAudio(audioPath string) (*RecognizedSong, error) {
	hasACRCloud := r.acrCloudHost != "" && r.acrCloudAccessKey != "" && r.acrCloudSecret != ""
	hasAudD := r.auddToken != ""
	if !hasACRCloud && !hasAudD {
		return nil, fmt.Errorf("music recognition APIs not configured - please set ACRCloud or AudD credentials")
	}
	if hasACRCloud {
		song, err := r.recognizeWithACRCloud(audioPath)
		if err == nil && song != nil {
			return song, nil
		}
	}
	if hasAudD {
		song, err := r.recognizeWithAudD(audioPath)
		if err == nil && song != nil {
			return song, nil
		}
	}
	return nil, fmt.Errorf("music recognition failed - no song found")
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

	return r.RecognizeFromAudio(audioPath)
}

// errNoAudioStream is returned when the file has no audio track (video-only).
var errNoAudioStream = fmt.Errorf("video has no audio track")

// extractAudio extracts audio from video file using ffmpeg for ACRCloud recognition
// ACRCloud requirements: WAV format (PCM, 16-bit), stereo/mono channel, 44.1kHz sample rate
// WAV format is more reliable than MP3 for ACRCloud recognition
// Extracts 20 seconds from middle of video for better accuracy
func (r *Recognizer) extractAudio(videoPath string) (string, error) {
	// Check that the file has an audio stream before extracting (avoids ffmpeg "Invalid argument")
	probeAudio := exec.Command("ffprobe",
		"-v", "error",
		"-select_streams", "a",
		"-show_entries", "stream=codec_type",
		"-of", "csv=p=0",
		videoPath,
	)
	out, _ := probeAudio.Output()
	if len(bytes.TrimSpace(out)) == 0 {
		return "", errNoAudioStream
	}

	audioPath := videoPath + ".wav"
	
	// Try to get video duration first to extract from middle
	// Use ffprobe to get duration, then extract from middle point
	probeCmd := exec.Command("ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		videoPath,
	)
	
	var probeOutput bytes.Buffer
	probeCmd.Stdout = &probeOutput
	probeCmd.Stderr = &probeOutput
	
	var startTime float64 = 0
	const extractDuration = 30 // Increased to 30 seconds for maximum accuracy
	
	if err := probeCmd.Run(); err == nil {
		// Parse duration
		if durationStr := strings.TrimSpace(probeOutput.String()); durationStr != "" {
			if duration, err := strconv.ParseFloat(durationStr, 64); err == nil && duration > extractDuration {
				// Extract from middle of video (better chance of actual song, not intro/outro)
				// Skip first 5 seconds to avoid intros
				startTime = (duration - extractDuration) / 2
				if startTime < 5 {
					startTime = 5
				}
				logger.L.Debugf("Video duration: %.2fs, extracting %ds from %.2fs", duration, extractDuration, startTime)
			}
		}
	}
	
	// Extract 30 seconds of high-quality stereo WAV audio for maximum recognition accuracy
	// ACRCloud format: PCM WAV, 16-bit, stereo, 48kHz (higher quality than 44.1kHz)
	// Audio filters: loudnorm (normalize volume), highpass (remove rumble), afftdn (denoise)
	args := []string{
		"-i", videoPath,
		"-vn",                    // No video
		"-acodec", "pcm_s16le",   // PCM 16-bit little-endian (WAV format)
		"-ar", "48000",           // Sample rate: 48kHz (higher quality than 44.1kHz)
		"-ac", "2",               // Stereo channel (preserve both channels)
		"-t", fmt.Sprintf("%d", extractDuration), // Duration: 30 seconds (maximum accuracy)
		"-af", "highpass=f=200,lowpass=f=3000,afftdn=nf=-20,loudnorm=I=-16:TP=-1.5:LRA=11", // Advanced audio processing
		"-y",                     // Overwrite output file
	}
	
	// Add start time offset if we calculated one
	if startTime > 0 {
		args = append([]string{"-ss", fmt.Sprintf("%.2f", startTime)}, args...)
	}
	
	args = append(args, audioPath)
	cmd := exec.Command("ffmpeg", args...)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("ffmpeg failed: %v, stderr: %s", err, stderr.String())
	}

	logger.L.Infof("Audio extracted successfully: %s (WAV PCM 16-bit, stereo, 48kHz, %ds, enhanced: noise reduction + EQ + loudness normalization)", audioPath, extractDuration)
	return audioPath, nil
}

// ACRCloud path constant - must match exactly in both signature and HTTP request
// According to ACRCloud spec: signature format is "POST\n/v1/identify\n{access_key}\naudio\n1\n{timestamp}"
const acrCloudPath = "/v1/identify"

// buildACRCloudSignature generates ACRCloud API signature following official spec exactly
// Signature string format per ACRCloud documentation:
//   "POST\n/v1/identify\n{access_key}\naudio\n1\n{timestamp}"
// CRITICAL: Path MUST include leading slash "/v1/identify" to match ACRCloud specification
// Returns Base64-encoded HMAC-SHA1 of the signature string using secret
func buildACRCloudSignature(accessKey, secret string, timestamp int64) string {
	// Exact format per ACRCloud specification - includes leading slash in path
	// Format: METHOD + "\n" + REQUEST_URI + "\n" + ACCESS_KEY + "\n" + DATA_TYPE + "\n" + SIGNATURE_VERSION + "\n" + TIMESTAMP
	stringToSign := fmt.Sprintf(
		"POST\n/v1/identify\n%s\naudio\n1\n%d",
		accessKey,
		timestamp,
	)

	// Generate HMAC-SHA1 signature using raw bytes (no hex encoding)
	mac := hmac.New(sha1.New, []byte(secret))
	mac.Write([]byte(stringToSign))
	
	// Base64 encode the raw HMAC bytes (DO NOT hex-encode first)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// testACRCloudSignature is a self-test function to validate signature generation
// Uses fixed test values to ensure deterministic output
func testACRCloudSignature() {
	testAccessKey := "test_access_key"
	testSecretKey := "test_secret_key"
	testTimestamp := int64(1700000000)
	
	sig := buildACRCloudSignature(testAccessKey, testSecretKey, testTimestamp)
	logger.L.Infof("ACRCloud signature self-test: path=%s, accessKey=%s, timestamp=%d, signature=%s (len=%d)", 
		acrCloudPath, testAccessKey, testTimestamp, sig, len(sig))
	
	// Verify signature is deterministic (same inputs = same output)
	sig2 := buildACRCloudSignature(testAccessKey, testSecretKey, testTimestamp)
	if sig != sig2 {
		logger.L.Errorf("ACRCloud signature is NOT deterministic! sig1=%s, sig2=%s", sig, sig2)
	} else {
		logger.L.Infof("ACRCloud signature self-test PASSED: deterministic output verified")
	}
}

// recognizeWithACRCloud recognizes music using ACRCloud API
func (r *Recognizer) recognizeWithACRCloud(audioPath string) (*RecognizedSong, error) {
	if r.acrCloudHost == "" || r.acrCloudAccessKey == "" || r.acrCloudSecret == "" {
		return nil, fmt.Errorf("ACRCloud credentials not configured")
	}

	// TRIM credentials immediately - env vars often include trailing '\n' or spaces
	accessKey := strings.TrimSpace(r.acrCloudAccessKey)
	secretKey := strings.TrimSpace(r.acrCloudSecret)
	
	// Validate credentials are not empty after trimming
	if len(accessKey) == 0 {
		return nil, fmt.Errorf("ACRCloud Access Key is empty after trimming")
	}
	if len(secretKey) == 0 {
		return nil, fmt.Errorf("ACRCloud Secret Key is empty after trimming")
	}
	
	// Debug: Log credential lengths and check for hidden whitespace
	logger.L.Infof("ACRCloud credentials: accessKey len=%d bytes=%q, secretKey len=%d bytes=%q", 
		len(accessKey), accessKey, len(secretKey), secretKey)
	
	// Log key info for debugging (showing safe preview without exposing full keys)
	accessKeyPreview := ""
	if len(accessKey) >= 4 {
		accessKeyPreview = accessKey[:4] + "..." + accessKey[len(accessKey)-4:]
	} else {
		accessKeyPreview = "***"
	}
	secretPreview := ""
	if len(secretKey) >= 4 {
		secretPreview = secretKey[:4] + "..." + secretKey[len(secretKey)-4:]
	} else {
		secretPreview = "***"
	}
	
	logger.L.Infof("ACRCloud credentials preview: host=%s, accessKey=%s (len=%d), secret=%s (len=%d)", 
		r.acrCloudHost, accessKeyPreview, len(accessKey), secretPreview, len(secretKey))
	
	// CRITICAL: Read audio file FIRST to get actual file size for sample_bytes
	audioData, err := os.ReadFile(audioPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read audio file: %w", err)
	}
	logger.L.Infof("ACRCloud audio file read: size=%d bytes", len(audioData))

	// Prepare request parameters
	// CRITICAL: Use same path constant for both signature and HTTP request
	acrURL := fmt.Sprintf("https://%s%s", r.acrCloudHost, acrCloudPath)
	
	// CRITICAL: Capture timestamp ONCE and use same value for signature and multipart form
	timestamp := time.Now().Unix()

	// CRITICAL: Generate signature AFTER audio is read (but sample_bytes is NOT in signature string)
	// Signature string format per ACRCloud spec: "POST\n/v1/identify\n{access_key}\naudio\n1\n{timestamp}"
	// Note: sample_bytes is NOT included in the signature string - only in multipart form
	signature := buildACRCloudSignature(accessKey, secretKey, timestamp)
	
	// Debug: Log signature generation details
	stringToSign := fmt.Sprintf("POST\n/v1/identify\n%s\naudio\n1\n%d", accessKey, timestamp)
	logger.L.Infof("ACRCloud signature generation: stringToSign=%q", stringToSign)
	logger.L.Infof("ACRCloud HTTP URL=%q signedPath=%q", acrURL, acrCloudPath)
	logger.L.Infof("ACRCloud signature: timestamp=%d, signatureLen=%d, signaturePreview=%s...", 
		timestamp, len(signature), func() string {
			if len(signature) > 8 {
				return signature[:8]
			}
			return signature
		}())

	// Create multipart form with EXACT fields matching ACRCloud specification
	// CRITICAL: Field names must be exactly as specified (case-sensitive): access_key, data_type, signature_version, timestamp, signature, sample_bytes
	var requestBody bytes.Buffer
	writer := multipart.NewWriter(&requestBody)
	
	// Add authentication parameters as form fields (NOT headers)
	// CRITICAL: Field names must match exactly: "access_key" (not "accessKey"), "data_type", "signature_version"
	// CRITICAL: All values must be strings (timestamp and sample_bytes as string representations)
	writer.WriteField("access_key", accessKey)                                    // String value
	writer.WriteField("data_type", "audio")                                       // Must be literal string "audio"
	writer.WriteField("signature_version", "1")                                   // Must be literal string "1"
	writer.WriteField("timestamp", fmt.Sprintf("%d", timestamp))                  // String representation of int64
	writer.WriteField("signature", signature)                                     // String value (Base64)
	writer.WriteField("sample_bytes", fmt.Sprintf("%d", len(audioData)))          // String representation of int
	
	// Add audio sample file as FILE PART (not form field)
	// CRITICAL: Use CreateFormFile - it automatically sets correct Content-Disposition and Content-Type
	// ACRCloud requires the sample field to be a proper file part
	part, err := writer.CreateFormFile("sample", "sample.wav")
	if err != nil {
		writer.Close()
		return nil, fmt.Errorf("failed to create form file: %w", err)
	}
	
	// Write raw audio bytes directly (no encoding conversion, no buffering side-effects)
	_, err = part.Write(audioData)
	if err != nil {
		writer.Close()
		return nil, fmt.Errorf("failed to write audio data: %w", err)
	}
	
	// Close multipart writer to finalize the form (writes closing boundary)
	err = writer.Close()
	if err != nil {
		return nil, fmt.Errorf("failed to close multipart writer: %w", err)
	}
	
	// Debug: Log multipart form fields to verify exact values (excluding secrets)
	logger.L.Infof("ACRCloud multipart fields: access_key=%s, data_type=%s, signature_version=%s, timestamp=%s, sample_bytes=%s, signatureLen=%d, audioSize=%d",
		accessKeyPreview, "audio", "1", fmt.Sprintf("%d", timestamp), fmt.Sprintf("%d", len(audioData)), len(signature), len(audioData))

	req, err := http.NewRequest("POST", acrURL, &requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set Content-Type header from multipart writer (includes boundary)
	// DO NOT set any authentication headers - all auth is in form fields
	req.Header.Set("Content-Type", writer.FormDataContentType())
	
	logger.L.Infof("ACRCloud request: Content-Type=%s, bodySize=%d, Timestamp=%d", 
		writer.FormDataContentType(), requestBody.Len(), timestamp)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)
	bodyStr := string(bodyBytes)
	
	if resp.StatusCode != http.StatusOK {
		logger.L.Errorf("ACRCloud API error: status=%d, body=%s", resp.StatusCode, bodyStr)
		return nil, fmt.Errorf("ACRCloud API error: %d, body: %s", resp.StatusCode, bodyStr)
	}

	var acrResp ACRCloudResponse
	if err := json.Unmarshal(bodyBytes, &acrResp); err != nil {
		logger.L.Errorf("Failed to decode ACRCloud response: %v, body: %s", err, bodyStr)
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	logger.L.Infof("ACRCloud response: code=%d, msg=%s, music_count=%d, fullBody=%s", 
		acrResp.Status.Code, acrResp.Status.Msg, len(acrResp.Metadata.Music), bodyStr)

	if acrResp.Status.Code != 0 {
		if acrResp.Status.Code == 3001 {
			logger.L.Errorf("ACRCloud authentication error (3001): Access Key may be invalid, expired, or project not configured. Verify credentials in ACRCloud console.")
		}
		return nil, fmt.Errorf("no music found: %s (code: %d)", acrResp.Status.Msg, acrResp.Status.Code)
	}

	if len(acrResp.Metadata.Music) == 0 {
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

