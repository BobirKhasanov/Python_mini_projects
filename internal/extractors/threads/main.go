package threads

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strings"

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
		media, embedErr := GetEmbedMedia(ctx)
		if embedErr != nil || len(media.Items) == 0 {
			if embedErr != nil {
				logger.L.Warnf("[threads] Embed method failed: %v, falling back to yt-dlp", embedErr)
			} else {
				logger.L.Warnf("[threads] Embed method found 0 items (HTML structure changed?), falling back to yt-dlp")
			}
			// Fallback to yt-dlp if embed fails or returns no items
			var ytdlpErr error
			media, ytdlpErr = GetYtDlpMedia(ctx)
			if ytdlpErr != nil {
				return nil, fmt.Errorf("all methods failed: [embed: %v, yt-dlp: %w]", embedErr, ytdlpErr)
			}
		}
		return &models.ExtractorResponse{Media: media}, nil
	},
}

func GetEmbedMedia(ctx *models.ExtractorContext) (*models.Media, error) {
	var embedURL string
	
	// Check if this is a share link by examining the original URL
	if strings.Contains(ctx.ContentURL, "/share/") {
		// Share links need to be resolved to get the actual post URL
		// The share ID is different from the post ID
		logger.L.Infof("[threads] Detected share link, fetching page to find real post URL: %s", ctx.ContentID)
		
		// Fetch the share page to extract the real post URL from HTML
		shareResp, err := ctx.Fetch(
			http.MethodGet,
			ctx.ContentURL,
			&networking.RequestParams{
				Headers: headers,
			},
		)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch share page: %w", err)
		}
		defer shareResp.Body.Close()
		
		shareBody, err := io.ReadAll(shareResp.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to read share page: %w", err)
		}
		
		// Try to find the canonical URL or actual post URL in the HTML
		realPostURL := extractPostURLFromHTML(shareBody)
		if realPostURL != "" {
			logger.L.Infof("[threads] Found real post URL: %s", realPostURL)
			// Extract post ID from the real URL
			postIDRegex := regexp.MustCompile(`/post/([a-zA-Z0-9_-]+)`)
			matches := postIDRegex.FindStringSubmatch(realPostURL)
			if len(matches) >= 2 {
				embedURL = fmt.Sprintf(
					"https://www.threads.net/@_/post/%s/embed",
					matches[1],
				)
				logger.L.Infof("[threads] Using extracted post ID: %s", matches[1])
			} else {
				// Fallback to original ID
				embedURL = fmt.Sprintf(
					"https://www.threads.net/@_/post/%s/embed",
					ctx.ContentID,
				)
			}
		} else {
			// Couldn't find real URL, try with share ID anyway
			logger.L.Warnf("[threads] Couldn't extract real post URL, trying with share ID")
			embedURL = fmt.Sprintf(
				"https://www.threads.net/@_/post/%s/embed",
				ctx.ContentID,
			)
		}
	} else {
		// For regular post links, use the standard format
		embedURL = fmt.Sprintf(
			"https://www.threads.net/@_/post/%s/embed",
			ctx.ContentID,
		)
	}
	
	logger.L.Infof("[threads] Fetching embed page: %s", embedURL)
	resp, err := ctx.Fetch(
		http.MethodGet,
		embedURL,
		&networking.RequestParams{
			Headers: headers,
		},
	)
	if err != nil {
		logger.L.Errorf("[threads] Failed to fetch embed page: %v", err)
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()
	
	logger.L.Infof("[threads] Embed page fetched, status: %d", resp.StatusCode)
	
	// Skip logger.WriteFile for now - it might be causing hangs
	// logger.WriteFile("threads_embed", resp)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to get embed media: %s", resp.Status)
	}
	
	logger.L.Infof("[threads] Reading response body...")
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		logger.L.Errorf("[threads] Failed to read embed response body: %v", err)
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}
	
	logger.L.Infof("[threads] Parsing embed page (%d bytes)", len(body))
	media, err := ParseEmbedMedia(ctx, body)
	if err != nil {
		logger.L.Errorf("[threads] Failed to parse embed media: %v", err)
		return nil, err
	}
	
	itemCount := len(media.Items)
	logger.L.Infof("[threads] Successfully extracted media from embed: %d items", itemCount)
	
	// Log details about each item for debugging
	for i, item := range media.Items {
		formatCount := len(item.Formats)
		logger.L.Infof("[threads] Item %d: %d formats", i, formatCount)
		for j, format := range item.Formats {
			urlCount := len(format.URL)
			logger.L.Infof("[threads] Item %d, Format %d: type=%s, %d URLs", i, j, format.Type, urlCount)
			if urlCount > 0 {
				logger.L.Infof("[threads] First URL: %s", format.URL[0])
			}
		}
	}
	
	return media, nil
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

// extractPostURLFromHTML tries to find the real post URL from share page HTML
func extractPostURLFromHTML(body []byte) string {
	bodyStr := string(body)
	
	// Try 1: Look for canonical URL meta tag
	canonicalRegex := regexp.MustCompile(`<link[^>]*rel=["']canonical["'][^>]*href=["']([^"']+)["']`)
	matches := canonicalRegex.FindStringSubmatch(bodyStr)
	if len(matches) >= 2 && strings.Contains(matches[1], "/post/") {
		return matches[1]
	}
	
	// Try 2: Look for og:url meta tag
	ogURLRegex := regexp.MustCompile(`<meta[^>]*property=["']og:url["'][^>]*content=["']([^"']+)["']`)
	matches = ogURLRegex.FindStringSubmatch(bodyStr)
	if len(matches) >= 2 && strings.Contains(matches[1], "/post/") {
		return matches[1]
	}
	
	// Try 3: Look for any threads.net/@username/post/ID URL in the HTML
	postURLRegex := regexp.MustCompile(`https://www\.threads\.net/@[^/]+/post/[a-zA-Z0-9_-]+`)
	match := postURLRegex.FindString(bodyStr)
	if match != "" {
		return match
	}
	
	return ""
}
