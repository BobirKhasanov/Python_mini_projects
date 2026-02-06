package youtube

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/models"
	"github.com/govdbot/govd/internal/networking"

	"github.com/bytedance/sonic"
)

// CobaltAPIResponse represents the response from Cobalt API
type CobaltAPIResponse struct {
	Status string `json:"status"`
	Text   string `json:"text,omitempty"`
	URL    string `json:"url,omitempty"`
	Audio  string `json:"audio,omitempty"`
	Video  string `json:"video,omitempty"`
	VCodec string `json:"vCodec,omitempty"`
	ACodec string `json:"aCodec,omitempty"`
	Title  string `json:"title,omitempty"`
	Thumb  string `json:"thumb,omitempty"`
	Duration int  `json:"duration,omitempty"`
	Filesize int64 `json:"filesize,omitempty"`
}

// GetVideoFromCobalt uses Cobalt API to get YouTube video information and formats
func GetVideoFromCobalt(ctx *models.ExtractorContext) (*models.Media, error) {
	cobaltURL := config.Env.CobaltAPIURL
	if cobaltURL == "" {
		return nil, fmt.Errorf("cobalt API URL not configured")
	}

	// Ensure URL ends with /api or /api/json
	baseURL := strings.TrimSuffix(cobaltURL, "/")
	if !strings.HasSuffix(baseURL, "/api") {
		baseURL = baseURL + "/api"
	}
	apiURL := baseURL

	logger.L.Infof("[youtube] Using Cobalt API to get video info for: %s", ctx.ContentURL)

	// Cobalt API typically accepts POST requests with JSON body
	headers := map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json",
		"User-Agent":   "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
	}

	// Try both POST with JSON body and GET with query parameter
	apiEndpoints := []struct {
		url    string
		method string
		body   io.Reader
	}{
		{
			url:    apiURL,
			method: http.MethodPost,
			body:   strings.NewReader(fmt.Sprintf(`{"url":"%s"}`, ctx.ContentURL)),
		},
		{
			url:    apiURL + "?url=" + url.QueryEscape(ctx.ContentURL),
			method: http.MethodGet,
			body:   nil,
		},
		{
			url:    baseURL + "/json?url=" + url.QueryEscape(ctx.ContentURL),
			method: http.MethodGet,
			body:   nil,
		},
	}

	var lastErr error
	for _, endpoint := range apiEndpoints {
		logger.L.Debugf("[youtube] Trying Cobalt API: %s (method: %s)", endpoint.url, endpoint.method)

		resp, err := ctx.Fetch(
			endpoint.method,
			endpoint.url,
			&networking.RequestParams{
				Headers: headers,
				Body:    endpoint.body,
			},
		)
		if err != nil {
			lastErr = fmt.Errorf("failed to send request: %w", err)
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("invalid response code: %s", resp.Status)
			continue
		}

		responseBody, err := io.ReadAll(resp.Body)
		if err != nil {
			lastErr = fmt.Errorf("failed to read response: %w", err)
			continue
		}

		var cobaltResp CobaltAPIResponse
		if err := sonic.ConfigFastest.Unmarshal(responseBody, &cobaltResp); err != nil {
			lastErr = fmt.Errorf("failed to parse response: %w", err)
			continue
		}

		if cobaltResp.Status != "success" && cobaltResp.Status != "stream" {
			lastErr = fmt.Errorf("cobalt API error: %s", cobaltResp.Text)
			continue
		}

		// Create media from Cobalt response
		media := ctx.NewMedia()
		item := media.NewItem()

		// Set caption if available
		if cobaltResp.Title != "" {
			media.SetCaption(cobaltResp.Title)
		}

		// Determine media type and create format
		var format *models.MediaFormat
		if cobaltResp.Video != "" {
			// Video with optional audio
			format = &models.MediaFormat{
				Type:       database.MediaTypeVideo,
				FormatID:   "cobalt_video",
				URL:        []string{cobaltResp.Video},
				VideoCodec: parseCobaltCodec(cobaltResp.VCodec),
				AudioCodec: parseCobaltCodec(cobaltResp.ACodec),
				Duration:   int32(cobaltResp.Duration),
				FileSize:   cobaltResp.Filesize,
				Title:      cobaltResp.Title,
			}
			if cobaltResp.Thumb != "" {
				format.ThumbnailURL = []string{cobaltResp.Thumb}
			}
		} else if cobaltResp.Audio != "" {
			// Audio only
			format = &models.MediaFormat{
				Type:       database.MediaTypeAudio,
				FormatID:   "cobalt_audio",
				URL:        []string{cobaltResp.Audio},
				AudioCodec: parseCobaltCodec(cobaltResp.ACodec),
				Duration:   int32(cobaltResp.Duration),
				FileSize:   cobaltResp.Filesize,
				Title:      cobaltResp.Title,
			}
			if cobaltResp.Thumb != "" {
				format.ThumbnailURL = []string{cobaltResp.Thumb}
			}
		} else if cobaltResp.URL != "" {
			// Direct URL (fallback)
			format = &models.MediaFormat{
				Type:     database.MediaTypeVideo,
				FormatID: "cobalt_direct",
				URL:      []string{cobaltResp.URL},
				Title:    cobaltResp.Title,
			}
			if cobaltResp.Thumb != "" {
				format.ThumbnailURL = []string{cobaltResp.Thumb}
			}
		} else {
			lastErr = fmt.Errorf("no media URL in Cobalt response")
			continue
		}

		item.AddFormats(format)
		logger.L.Infof("[youtube] Successfully parsed Cobalt API response")

		return media, nil
	}

	return nil, fmt.Errorf("all Cobalt API endpoints failed, last error: %w", lastErr)
}

// parseCobaltCodec converts Cobalt codec string to database codec type
func parseCobaltCodec(codec string) database.MediaCodec {
	if codec == "" {
		return ""
	}

	codecLower := strings.ToLower(codec)

	switch {
	case strings.Contains(codecLower, "avc") || strings.Contains(codecLower, "h264"):
		return database.MediaCodecAvc
	case strings.Contains(codecLower, "hevc") || strings.Contains(codecLower, "h265"):
		return database.MediaCodecHevc
	case strings.Contains(codecLower, "vp9"):
		return database.MediaCodecVp9
	case strings.Contains(codecLower, "aac"):
		return database.MediaCodecAac
	case strings.Contains(codecLower, "mp3"):
		return database.MediaCodecMp3
	case strings.Contains(codecLower, "opus"):
		return database.MediaCodecOpus
	default:
		return database.MediaCodecAvc // Default fallback
	}
}
