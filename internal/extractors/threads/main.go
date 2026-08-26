package threads

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/models"
	"github.com/govdbot/govd/internal/networking"
)

var Extractor = &models.Extractor{
	ID:          "threads",
	DisplayName: "Threads",

	URLPattern: regexp.MustCompile(`https:\/\/(www\.)?threads\.[^\/]+\/(?:(?:@[^\/]+\/)?p(?:ost)?|share)\/(?P<id>[a-zA-Z0-9_-]+)`),
	Host:       []string{"threads"},

	GetFunc: func(ctx *models.ExtractorContext) (*models.ExtractorResponse, error) {
		// Try embed method first (faster, no subprocess)
		media, err := GetEmbedMedia(ctx)
		if err != nil {
			logger.L.Warnf("[threads] Embed method failed: %v, falling back to yt-dlp", err)
			// Fallback to yt-dlp if embed fails (rate limit, unavailable, etc.)
			media, err = GetYtDlpMedia(ctx)
			if err != nil {
				return nil, fmt.Errorf("all methods failed: [embed: %v, yt-dlp: %w]", err, err)
			}
		}
		return &models.ExtractorResponse{Media: media}, nil
	},
}

func GetEmbedMedia(ctx *models.ExtractorContext) (*models.Media, error) {
	var embedURL string
	
	// Check if this is a share link by examining the original URL
	if strings.Contains(ctx.ContentURL, "/share/") {
		// For share links, first resolve the redirect to get the actual post URL
		// Fetch the share link and follow redirects
		resp, err := ctx.Fetch(
			http.MethodGet,
			ctx.ContentURL,
			&networking.RequestParams{
				Headers: headers,
			},
		)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve share link: %w", err)
		}
		defer resp.Body.Close()
		
		// The final URL after redirects should be the actual post URL
		finalURL := resp.Request.URL.String()
		logger.L.Infof("[threads] Share link resolved to: %s", finalURL)
		
		// Add delay to avoid rate limiting (1-2 seconds between requests)
		time.Sleep(1500 * time.Millisecond)
		
		// Extract post ID from the resolved URL
		// Format: https://www.threads.net/@username/post/POST_ID
		postIDRegex := regexp.MustCompile(`/p(?:ost)?/([a-zA-Z0-9_-]+)`)
		matches := postIDRegex.FindStringSubmatch(finalURL)
		if len(matches) < 2 {
			// If redirect didn't work, try using the original ID with standard format
			embedURL = fmt.Sprintf(
				"https://www.threads.net/@_/post/%s/embed",
				ctx.ContentID,
			)
		} else {
			embedURL = fmt.Sprintf(
				"https://www.threads.net/@_/post/%s/embed",
				matches[1],
			)
		}
	} else {
		// For regular post links, use the standard format
		embedURL = fmt.Sprintf(
			"https://www.threads.net/@_/post/%s/embed",
			ctx.ContentID,
		)
	}
	
	resp, err := ctx.Fetch(
		http.MethodGet,
		embedURL,
		&networking.RequestParams{
			Headers: headers,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	logger.WriteFile("threads_embed", resp)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to get embed media: %s", resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}
	return ParseEmbedMedia(ctx, body)
}

// GetYtDlpMedia uses yt-dlp to extract Threads media as fallback
func GetYtDlpMedia(ctx *models.ExtractorContext) (*models.Media, error) {
	logger.L.Infof("[threads] Using yt-dlp to extract media from: %s", ctx.ContentURL)

	// Build yt-dlp command
	args := []string{
		"--dump-json",
		"--no-warnings",
		"--no-playlist",
		ctx.ContentURL,
	}

	cmd := exec.Command("yt-dlp", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		logger.L.Warnf("yt-dlp failed for Threads: %v, output: %s", err, string(output))
		return nil, fmt.Errorf("yt-dlp failed: %w", err)
	}

	if len(output) == 0 {
		return nil, fmt.Errorf("yt-dlp returned empty output")
	}

	// Parse JSON output
	var info map[string]interface{}
	if err := json.Unmarshal(output, &info); err != nil {
		return nil, fmt.Errorf("failed to parse yt-dlp JSON: %w", err)
	}

	media := ctx.NewMedia()

	// Extract caption/description
	if description, ok := info["description"].(string); ok {
		media.SetCaption(description)
	}

	// Check for video URL
	if videoURL, ok := info["url"].(string); ok && videoURL != "" {
		item := media.NewItem()
		item.AddFormats(&models.MediaFormat{
			Type:       database.MediaTypeVideo,
			FormatID:   "video",
			URL:        []string{videoURL},
			VideoCodec: database.MediaCodecAvc,
			AudioCodec: database.MediaCodecAac,
		})
	} else if thumbnail, ok := info["thumbnail"].(string); ok && thumbnail != "" {
		// Fallback to thumbnail if no video
		item := media.NewItem()
		item.AddFormats(&models.MediaFormat{
			Type:     database.MediaTypePhoto,
			FormatID: "thumbnail",
			URL:      []string{thumbnail},
		})
	} else {
		return nil, fmt.Errorf("no media found in yt-dlp output")
	}

	logger.L.Infof("[threads] Successfully extracted media using yt-dlp")
	return media, nil
}
