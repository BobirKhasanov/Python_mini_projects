package instagram

// Ensure all Instagram videos are downloaded with audio by setting AudioCodec
import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/bytedance/sonic"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/models"
	"github.com/govdbot/govd/internal/networking"
	"github.com/govdbot/govd/internal/util"
)

var instagramHost = []string{"instagram", "ddinstagram"}

var Extractor = &models.Extractor{
	ID:          "instagram",
	DisplayName: "Instagram",

	URLPattern: regexp.MustCompile(`https:\/\/(www\.)?(?:dd)?instagram\.com\/(reels?|p|tv)\/(?P<id>[a-zA-Z0-9_-]+)`),
	Host:       instagramHost,
	Redirect:   false,

	GetFunc: func(ctx *models.ExtractorContext) (*models.ExtractorResponse, error) {
		// Run all 4 methods in parallel and return the first successful result
		resultChan := make(chan *models.ExtractorResponse, 4)
		var wg sync.WaitGroup
		var once sync.Once
		var firstSuccess *models.ExtractorResponse
		var allErrors []error
		var mu sync.Mutex

		// Method 1: get media from GQL web API
		wg.Add(1)
		go func() {
			defer wg.Done()
			media, err := GetGQLMedia(ctx)
			if err == nil {
				once.Do(func() {
					firstSuccess = &models.ExtractorResponse{Media: media}
					resultChan <- firstSuccess
				})
			} else {
				mu.Lock()
				allErrors = append(allErrors, fmt.Errorf("method 1 (GQL): %w", err))
				mu.Unlock()
			}
		}()

		// Method 2: get media from embed page
		wg.Add(1)
		go func() {
			defer wg.Done()
			media, err := GetEmbedMedia(ctx)
			if err == nil {
				once.Do(func() {
					firstSuccess = &models.ExtractorResponse{Media: media}
					resultChan <- firstSuccess
				})
			} else {
				mu.Lock()
				allErrors = append(allErrors, fmt.Errorf("method 2 (embed): %w", err))
				mu.Unlock()
			}
		}()

		// Method 3: get media from 3rd party service
		wg.Add(1)
		go func() {
			defer wg.Done()
			media, err := GetIGramPost(ctx)
			if err == nil {
				once.Do(func() {
					firstSuccess = &models.ExtractorResponse{Media: media}
					resultChan <- firstSuccess
				})
			} else {
				mu.Lock()
				allErrors = append(allErrors, fmt.Errorf("method 3 (IGram): %w", err))
				mu.Unlock()
			}
		}()

		// Method 4: get media using yt-dlp (fallback)
		wg.Add(1)
		go func() {
			defer wg.Done()
			media, err := GetYtDlpMedia(ctx)
			if err == nil {
				once.Do(func() {
					firstSuccess = &models.ExtractorResponse{Media: media}
					resultChan <- firstSuccess
				})
			} else {
				mu.Lock()
				allErrors = append(allErrors, fmt.Errorf("method 4 (yt-dlp): %w", err))
				mu.Unlock()
			}
		}()

		// Wait for first success or all failures
		done := make(chan struct{})
		go func() {
			wg.Wait()
			close(done)
		}()

		select {
		case result := <-resultChan:
			// One method succeeded, return immediately
			// Other goroutines will finish but their results will be ignored
			return result, nil
		case <-done:
			// All methods completed, check if any succeeded
			select {
			case result := <-resultChan:
				return result, nil
			default:
				// All methods failed
				return nil, fmt.Errorf("all methods failed: %v", allErrors)
			}
		}
	},
}

var StoriesExtractor = &models.Extractor{
	ID:          "instagram",
	DisplayName: "Instagram Stories",

	URLPattern: regexp.MustCompile(`https:\/\/(www\.)?(?:dd)?instagram\.com\/stories\/[a-zA-Z0-9._]+\/(?P<id>\d+)`),
	Host:       instagramHost,
	Hidden:     true,

	GetFunc: func(ctx *models.ExtractorContext) (*models.ExtractorResponse, error) {
		// Run both methods in parallel and return the first successful result
		resultChan := make(chan *models.ExtractorResponse, 2)
		var wg sync.WaitGroup
		var once sync.Once
		var firstSuccess *models.ExtractorResponse
		var allErrors []error
		var mu sync.Mutex

		// Method 1: get story from IGram API
		wg.Add(1)
		go func() {
			defer wg.Done()
			media, err := GetIGramStory(ctx)
			if err == nil {
				once.Do(func() {
					firstSuccess = &models.ExtractorResponse{Media: media}
					resultChan <- firstSuccess
				})
			} else {
				mu.Lock()
				allErrors = append(allErrors, fmt.Errorf("method 1 (IGram): %w", err))
				mu.Unlock()
			}
		}()

		// Method 2: get story using yt-dlp (fallback)
		wg.Add(1)
		go func() {
			defer wg.Done()
			media, err := GetYtDlpMedia(ctx)
			if err == nil {
				once.Do(func() {
					firstSuccess = &models.ExtractorResponse{Media: media}
					resultChan <- firstSuccess
				})
			} else {
				mu.Lock()
				allErrors = append(allErrors, fmt.Errorf("method 2 (yt-dlp): %w", err))
				mu.Unlock()
			}
		}()

		// Wait for first success or all failures
		done := make(chan struct{})
		go func() {
			wg.Wait()
			close(done)
		}()

		select {
		case result := <-resultChan:
			// One method succeeded, return immediately
			return result, nil
		case <-done:
			// All methods completed, check if any succeeded
			select {
			case result := <-resultChan:
				return result, nil
			default:
				// All methods failed
				return nil, fmt.Errorf("all methods failed: %v", allErrors)
			}
		}
	},
}

var ShareURLExtractor = &models.Extractor{
	ID:          "instagram",
	DisplayName: "Instagram (Share)",

	URLPattern: regexp.MustCompile(`https?:\/\/(www\.)?(?:dd)?instagram\.com\/share\/((reels?|video|s|p)\/)?(?P<id>[^\/\?]+)`),
	Host:       instagramHost,

	Redirect: true,

	GetFunc: func(ctx *models.ExtractorContext) (*models.ExtractorResponse, error) {
		redirectURL, err := ctx.FetchLocation(ctx.ContentURL, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to get url location: %w", err)
		}
		return &models.ExtractorResponse{URL: redirectURL}, nil
	},
}

func GetGQLMedia(ctx *models.ExtractorContext) (*models.Media, error) {
	graphData, err := GetGQLData(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get graph data: %w", err)
	}
	return ParseGQLMedia(ctx, graphData.ShortcodeMedia)
}

func GetEmbedMedia(ctx *models.ExtractorContext) (*models.Media, error) {
	embedURL := fmt.Sprintf(
		"https://www.instagram.com/p/%s/embed/captioned",
		ctx.ContentID,
	)
	resp, err := ctx.Fetch(
		http.MethodGet,
		embedURL,
		&networking.RequestParams{
			Headers: webHeaders,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	logger.WriteFile("ig_embed_response", resp)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to get embed page: %s", resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}
	graphData, err := ParseEmbedGQL(body)
	if err != nil {
		return nil, fmt.Errorf("failed to parse embed page: %w", err)
	}
	return ParseGQLMedia(ctx, graphData)
}

func GetIGramPost(ctx *models.ExtractorContext) (*models.Media, error) {
	details, err := GetPostFromIGram(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get post: %w", err)
	}

	media := ctx.NewMedia()
	for _, obj := range details.Items {
		item := media.NewItem()
		if len(obj.URL) == 0 {
			return nil, fmt.Errorf("no media url found")
		}
		
		thumbnailURL, err := GetCDNURL(obj.Thumb)
		if err != nil {
			return nil, err
		}
		
		// Process all URLs - Instagram may provide separate video and audio streams
		var videoURL string
		var audioURL string
		
		for _, urlObj := range obj.URL {
			contentURL, err := GetCDNURL(urlObj.URL)
			if err != nil {
				continue
			}
			
			fileExt := urlObj.Ext
			formatType := strings.ToLower(urlObj.Type)
			
			// Check if this is an audio stream (m4a, mp3, etc.) or if type indicates audio
			if fileExt == "m4a" || fileExt == "mp3" || fileExt == "aac" || 
			   formatType == "audio" || strings.Contains(formatType, "audio") {
				audioURL = contentURL
			} else if fileExt == "mp4" || formatType == "video" || strings.Contains(formatType, "video") {
				videoURL = contentURL
			} else if fileExt == "jpg" || fileExt == "png" || fileExt == "webp" || fileExt == "heic" || fileExt == "jpeg" {
				// Image format
				item.AddFormats(&models.MediaFormat{
					Type:     database.MediaTypePhoto,
					FormatID: urlObj.Type,
					URL:      []string{contentURL},
				})
			}
		}
		
		// Add video format if found
		if videoURL != "" {
			item.AddFormats(&models.MediaFormat{
				FormatID:     "video",
				Type:         database.MediaTypeVideo,
				URL:          []string{videoURL},
				VideoCodec:   database.MediaCodecAvc,
				AudioCodec:   database.MediaCodecAac,
				ThumbnailURL: []string{thumbnailURL},
			})
		}
		
		// Add separate audio format if found (for videos with licensed music)
		if audioURL != "" {
			item.AddFormats(&models.MediaFormat{
				FormatID:   "audio",
				Type:       database.MediaTypeAudio,
				AudioCodec: database.MediaCodecAac,
				URL:        []string{audioURL},
			})
		}
		
		// If no formats were added, fall back to first URL (backward compatibility)
		if len(item.Formats) == 0 && len(obj.URL) > 0 {
			urlObj := obj.URL[0]
			contentURL, err := GetCDNURL(urlObj.URL)
			if err != nil {
				return nil, err
			}
			fileExt := urlObj.Ext
			formatID := urlObj.Type
			switch fileExt {
			case "mp4":
				item.AddFormats(&models.MediaFormat{
					FormatID:     formatID,
					Type:         database.MediaTypeVideo,
					URL:          []string{contentURL},
					VideoCodec:   database.MediaCodecAvc,
					AudioCodec:   database.MediaCodecAac,
					ThumbnailURL: []string{thumbnailURL},
				})
			case "jpg", "png", "webp", "heic", "jpeg":
				item.AddFormats(&models.MediaFormat{
					Type:     database.MediaTypePhoto,
					FormatID: formatID,
					URL:      []string{contentURL},
				})
			default:
				return nil, fmt.Errorf("unknown format: %s", fileExt)
			}
		}
	}

	if len(media.Items) == 0 {
		return nil, fmt.Errorf("no media found")
	}

	return media, nil
}

func GetIGramStory(ctx *models.ExtractorContext) (*models.Media, error) {
	details, err := GetStoryFromIGram(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get story: %w", err)
	}

	if len(details.Result) == 0 {
		return nil, util.ErrUnavailable
	}
	result := details.Result[0]
	isVideo := len(result.VideoVersions) > 0

	media := ctx.NewMedia()
	item := media.NewItem()
	if isVideo {
		video := GetBestVideoVersion(result.VideoVersions)
		item.AddFormats(&models.MediaFormat{
			FormatID:   "video",
			Type:       database.MediaTypeVideo,
			URL:        []string{video.URL},
			VideoCodec: database.MediaCodecAvc,
			AudioCodec: database.MediaCodecAac,
		})
	} else {
		image := GetBestCandidate(result.ImageVersions.Candidates)
		item.AddFormats(&models.MediaFormat{
			Type:     database.MediaTypePhoto,
			FormatID: "photo",
			URL:      []string{image.URL},
		})
	}

	if len(media.Items) == 0 {
		return nil, fmt.Errorf("no media found")
	}

	return media, nil
}

func GetPostFromIGram(ctx *models.ExtractorContext) (*IGramResponse, error) {
	igramHostname, _, _ := getIGramConfig()
	contentURL := "https://www.instagram.com/p/" + ctx.ContentID + "/"
	apiURL := fmt.Sprintf("https://%s/api/convert", igramHostname)
	payload, err := IGramBodyFromURL(contentURL)
	if err != nil {
		return nil, fmt.Errorf("failed to build signed payload: %w", err)
	}

	headers := map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
	}
	maps.Copy(headers, igramHeaders)

	resp, err := ctx.Fetch(
		http.MethodPost,
		apiURL,
		&networking.RequestParams{
			Body:    payload,
			Headers: headers,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	logger.WriteFile("ig_3party_response", resp)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to get response: %s", resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}
	response, err := ParseIGramResponse(body)
	if err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	return response, nil
}

func GetStoryFromIGram(ctx *models.ExtractorContext) (*IGramStoryResponse, error) {
	igramHostname, _, _ := getIGramConfig()
	apiURL := fmt.Sprintf("https://%s/api/v1/instagram/story", igramHostname)
	payload, err := IGramBodyFromParams(map[string]string{
		"url": ctx.ContentURL,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to build signed payload: %w", err)
	}

	headers := map[string]string{
		"Content-Type": "application/json",
	}
	maps.Copy(headers, igramHeaders)

	resp, err := ctx.Fetch(
		http.MethodPost,
		apiURL,
		&networking.RequestParams{
			Body:    payload,
			Headers: headers,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	logger.WriteFile("ig_story_3party_response", resp)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to get response: %s", resp.Status)
	}

	var story IGramStoryResponse
	decoder := sonic.ConfigFastest.NewDecoder(resp.Body)
	err = decoder.Decode(&story)
	if err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &story, nil
}

// GetYtDlpMedia uses yt-dlp to extract Instagram videos as fallback when other methods fail
func GetYtDlpMedia(ctx *models.ExtractorContext) (*models.Media, error) {
	logger.L.Infof("[instagram] Using yt-dlp to extract media from: %s", ctx.ContentURL)
	
	// Build yt-dlp command arguments
	args := []string{
		"--dump-json",
		"--no-playlist",
		"--no-warnings",
		"--user-agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"--add-header", "Referer:https://www.instagram.com/",
		"--add-header", "Accept-Language:en-US,en;q=0.9",
	}
	
	// Add cookies if available
	var cookiesFile string
	if config.Env.InstagramCookies != "" {
		// Create temporary cookies file
		tmpDir := os.TempDir()
		cookiesFile = filepath.Join(tmpDir, fmt.Sprintf("instagram_cookies_%d.txt", os.Getpid()))
		
		// Write cookies to file
		if err := os.WriteFile(cookiesFile, []byte(config.Env.InstagramCookies), 0600); err != nil {
			logger.L.Warnf("Failed to write cookies file: %v", err)
		} else {
			args = append(args, "--cookies", cookiesFile)
			ctx.FilesTracker.Add(cookiesFile) // Track for cleanup
			logger.L.Debugf("[instagram] Using cookies file: %s", cookiesFile)
		}
	}
	
	// Use yt-dlp to get video information as JSON
	cmd := exec.Command("yt-dlp", append(args, ctx.ContentURL)...)
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		logger.L.Warnf("yt-dlp failed for Instagram: %v, output: %s", err, string(output))
		return nil, fmt.Errorf("yt-dlp failed: %w, output: %s", err, string(output))
	}
	
	var info map[string]interface{}
	if err := json.Unmarshal(output, &info); err != nil {
		return nil, fmt.Errorf("failed to parse yt-dlp JSON: %w", err)
	}
	
	media := ctx.NewMedia()
	item := media.NewItem()

	formats, _ := info["formats"].([]interface{})
	if formats == nil {
		formats = []interface{}{}
	}

	// Helper: vcodec is none/missing (audio-only)
	isAudioOnly := func(f map[string]interface{}) bool {
		v, _ := f["vcodec"].(string)
		return v == "none" || v == ""
	}
	// Helper: has video
	hasVideo := func(f map[string]interface{}) bool {
		v, _ := f["vcodec"].(string)
		return v != "" && v != "none"
	}
	// Helper: has audio
	hasAudio := func(f map[string]interface{}) bool {
		a, _ := f["acodec"].(string)
		return a != "" && a != "none"
	}

	// 1) Prefer a combined format (video+audio) for main URL when available
	var videoURL string
	var combinedHeight float64
	for _, fi := range formats {
		f, _ := fi.(map[string]interface{})
		if f == nil {
			continue
		}
		if !hasVideo(f) || !hasAudio(f) {
			continue
		}
		urlStr, _ := f["url"].(string)
		if urlStr == "" {
			continue
		}
		h, _ := f["height"].(float64)
		if h > combinedHeight {
			combinedHeight = h
			videoURL = urlStr
		}
	}

	// 2) If no combined, use top-level url or best video-only format
	if videoURL == "" {
		if url, ok := info["url"].(string); ok && url != "" {
			videoURL = url
		} else {
			var bestH float64
			for _, fi := range formats {
				f, _ := fi.(map[string]interface{})
				if f == nil || !hasVideo(f) {
					continue
				}
				urlStr, _ := f["url"].(string)
				if urlStr == "" {
					continue
				}
				h, _ := f["height"].(float64)
				if h > bestH {
					bestH = h
					videoURL = urlStr
				}
			}
		}
	}

	// 3) Extract separate audio URL (vcodec none/missing + acodec present)
	var audioURL string
	for _, fi := range formats {
		f, _ := fi.(map[string]interface{})
		if f == nil {
			continue
		}
		if !isAudioOnly(f) || !hasAudio(f) {
			continue
		}
		urlStr, _ := f["url"].(string)
		if urlStr != "" {
			audioURL = urlStr
			break
		}
	}
	
	// Extract thumbnail
	var thumbnailURL string
	if thumb, ok := info["thumbnail"].(string); ok && thumb != "" {
		thumbnailURL = thumb
	} else if thumb, ok := info["thumbnails"].([]interface{}); ok && len(thumb) > 0 {
		if firstThumb, ok := thumb[0].(map[string]interface{}); ok {
			if url, ok := firstThumb["url"].(string); ok && url != "" {
				thumbnailURL = url
			}
		}
	}
	
	// Extract caption
	if description, ok := info["description"].(string); ok && description != "" {
		media.SetCaption(description)
	}
	
	// Extract dimensions
	var width, height int32
	if w, ok := info["width"].(float64); ok {
		width = int32(w)
	}
	if h, ok := info["height"].(float64); ok {
		height = int32(h)
	}
	
	// Add video format. When we have separate audio, do not set AudioCodec so core always runs merge.
	hasSeparateAudio := audioURL != ""
	if videoURL != "" {
		videoFormat := &models.MediaFormat{
			FormatID:     "video",
			Type:         database.MediaTypeVideo,
			URL:          []string{videoURL},
			VideoCodec:   database.MediaCodecAvc,
			ThumbnailURL: []string{thumbnailURL},
			Width:        width,
			Height:       height,
		}
		if !hasSeparateAudio {
			videoFormat.AudioCodec = database.MediaCodecAac
		}
		item.AddFormats(videoFormat)
	}

	// Add separate audio format so merge_audio plugin can merge it into the video
	if hasSeparateAudio {
		item.AddFormats(&models.MediaFormat{
			FormatID:   "audio",
			Type:       database.MediaTypeAudio,
			AudioCodec: database.MediaCodecAac,
			URL:        []string{audioURL},
		})
		logger.L.Infof("[instagram] Found separate audio stream via yt-dlp, will merge")
	}
	
	if len(item.Formats) == 0 {
		return nil, fmt.Errorf("no media formats found from yt-dlp")
	}
	
	logger.L.Infof("[instagram] Successfully extracted media using yt-dlp")
	return media, nil
}

// GetSaverAPIMedia uses saver API as fallback when other methods fail
// DEPRECATED: Replaced by GetYtDlpMedia
func GetSaverAPIMedia(ctx *models.ExtractorContext) (*models.Media, error) {
	// Get API key from config, fallback to default if not set
	saverAPIKey := config.Env.SaverAPIKey
	if saverAPIKey == "" {
		saverAPIKey = "sk_mla2ili5_69a95e19d22c61c688c1d1c9f68d208ca2e25a8aca7649ca7f51d164b16d723b" // Default fallback
	}
	
	// Try saverapi.net endpoints with different authentication methods
	// Try multiple endpoint paths and authentication approaches
	apiEndpoints := []struct {
		url    string
		method string
		auth   string // "bearer", "header", "query", "body"
	}{
		// Try with /api/ prefix
		{fmt.Sprintf("https://saverapi.net/api/v1/download?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		{fmt.Sprintf("https://saverapi.net/api/v1/instagram?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		{fmt.Sprintf("https://saverapi.net/api/v1/instagram/download?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		{fmt.Sprintf("https://saverapi.net/api/download?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		{fmt.Sprintf("https://saverapi.net/api/instagram?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		{fmt.Sprintf("https://saverapi.net/api/instagram/download?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		// Try without /api/ prefix
		{fmt.Sprintf("https://saverapi.net/v1/download?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		{fmt.Sprintf("https://saverapi.net/v1/instagram?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		{fmt.Sprintf("https://saverapi.net/v1/instagram/download?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		{fmt.Sprintf("https://saverapi.net/download?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		{fmt.Sprintf("https://saverapi.net/instagram?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		// Try api subdomain
		{fmt.Sprintf("https://api.saverapi.net/v1/download?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		{fmt.Sprintf("https://api.saverapi.net/v1/instagram?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		{fmt.Sprintf("https://api.saverapi.net/download?url=%s", ctx.ContentURL), http.MethodGet, "bearer"},
		// POST endpoints
		{"https://saverapi.net/api/v1/download", http.MethodPost, "body"},
		{"https://saverapi.net/api/v1/instagram", http.MethodPost, "body"},
		{"https://saverapi.net/v1/download", http.MethodPost, "body"},
	}
	
	var lastErr error
	for _, endpoint := range apiEndpoints {
		logger.L.Infof("Trying saver API: %s (method: %s, auth: %s)", endpoint.url, endpoint.method, endpoint.auth)
		
		headers := map[string]string{
			"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
		}
		
		var body io.Reader
		
		switch endpoint.auth {
		case "bearer":
			headers["Authorization"] = fmt.Sprintf("Bearer %s", saverAPIKey)
		case "header":
			headers["X-API-Key"] = saverAPIKey
			headers["Authorization"] = saverAPIKey
		case "body":
			headers["Content-Type"] = "application/json"
			body = strings.NewReader(fmt.Sprintf(`{"url":"%s","token":"%s"}`, ctx.ContentURL, saverAPIKey))
		}
		
		resp, err := ctx.Fetch(
			endpoint.method,
			endpoint.url,
			&networking.RequestParams{
				Headers: headers,
				Body:    body,
			},
		)
		if err != nil {
			lastErr = fmt.Errorf("failed to send request: %w", err)
			continue
		}
		defer resp.Body.Close()
		
		if resp.StatusCode != http.StatusOK {
			// Log response body for 404 to help debug
			if resp.StatusCode == http.StatusNotFound {
				bodyBytes, _ := io.ReadAll(resp.Body)
				if len(bodyBytes) > 0 && len(bodyBytes) < 500 {
					logger.L.Debugf("404 response body: %s", string(bodyBytes))
				}
			}
			lastErr = fmt.Errorf("invalid response code: %s", resp.Status)
			continue
		}
		
		responseBody, err := io.ReadAll(resp.Body)
		if err != nil {
			lastErr = fmt.Errorf("failed to read response: %w", err)
			continue
		}
		
		// Try to parse as JSON response
		var apiResp map[string]interface{}
		if err := sonic.ConfigFastest.Unmarshal(responseBody, &apiResp); err != nil {
			// If not JSON, might be HTML or direct URL
			bodyStr := string(responseBody)
			if strings.Contains(bodyStr, "http") && (strings.Contains(bodyStr, ".mp4") || strings.Contains(bodyStr, ".jpg")) {
				// Try to extract URL from response
				// This is a simple fallback - might need more sophisticated parsing
				logger.L.Warnf("Saver API returned non-JSON response, skipping")
				lastErr = fmt.Errorf("unexpected response format")
				continue
			}
			lastErr = fmt.Errorf("failed to parse response: %w", err)
			continue
		}
		
		// Parse response and create media
		media := ctx.NewMedia()
		item := media.NewItem()
		
		// Try to extract video/image URL from response
		// Response format may vary, so we try multiple paths
		var videoURL, imageURL, thumbnailURL string
		
		if data, ok := apiResp["data"].(map[string]interface{}); ok {
			if url, ok := data["url"].(string); ok && url != "" {
				videoURL = url
			}
			if thumb, ok := data["thumbnail"].(string); ok && thumb != "" {
				thumbnailURL = thumb
			}
		}
		
		if url, ok := apiResp["url"].(string); ok && url != "" {
			videoURL = url
		}
		
		if videoURL == "" && imageURL == "" {
			lastErr = fmt.Errorf("no media URL found in response")
			continue
		}
		
		if videoURL != "" {
			item.AddFormats(&models.MediaFormat{
				FormatID:     "video",
				Type:         database.MediaTypeVideo,
				URL:          []string{videoURL},
				VideoCodec:   database.MediaCodecAvc,
				AudioCodec:   database.MediaCodecAac,
				ThumbnailURL: []string{thumbnailURL},
			})
		} else if imageURL != "" {
			item.AddFormats(&models.MediaFormat{
				Type:     database.MediaTypePhoto,
				FormatID: "image",
				URL:      []string{imageURL},
			})
		}
		
		if len(media.Items) > 0 {
			logger.L.Infof("Successfully got media from saver API")
			return media, nil
		}
		
		lastErr = fmt.Errorf("no media formats found in response")
	}
	
	return nil, fmt.Errorf("saver API failed: %w", lastErr)
}
