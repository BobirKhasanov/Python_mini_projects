package threads

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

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
		media, err := GetEmbedMedia(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to get media: %w", err)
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
