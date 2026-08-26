package threads

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/models"
	"github.com/govdbot/govd/internal/util"

	"github.com/PuerkitoBio/goquery"
)

var headers = map[string]string{
	"Accept":                    "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7",
	"Accept-Language":           "en-US,en;q=0.9",
	"Accept-Encoding":           "gzip, deflate, br",
	"Cache-Control":             "no-cache",
	"Pragma":                    "no-cache",
	"Dnt":                       "1",
	"User-Agent":                "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
	"Sec-Ch-Ua":                 `"Google Chrome";v="131", "Chromium";v="131", "Not_A Brand";v="24"`,
	"Sec-Ch-Ua-Mobile":          "?0",
	"Sec-Ch-Ua-Platform":        `"Windows"`,
	"Sec-Fetch-Dest":            "document",
	"Sec-Fetch-Mode":            "navigate",
	"Sec-Fetch-Site":            "none",
	"Sec-Fetch-User":            "?1",
	"Upgrade-Insecure-Requests": "1",
}

func ParseEmbedMedia(ctx *models.ExtractorContext, body []byte) (*models.Media, error) {
	if bytes.Contains(body, []byte("Thread not available")) {
		return nil, util.ErrUnavailable
	}

	media := ctx.NewMedia()

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed parsing HTML: %w", err)
	}

	// Debug: Log what classes exist in the HTML
	logger.L.Infof("[threads] Looking for media containers...")
	mediaContainerCount := doc.Find(".MediaContainer, .SoloMediaContainer").Length()
	logger.L.Infof("[threads] Found %d .MediaContainer or .SoloMediaContainer elements", mediaContainerCount)
	
	// Try to find ANY video or img tags in the entire document
	videoCount := doc.Find("video").Length()
	imgCount := doc.Find("img").Length()
	logger.L.Infof("[threads] Found %d video tags and %d img tags in document", videoCount, imgCount)

	var caption string
	doc.Find(".BodyTextContainer").Each(func(i int, c *goquery.Selection) {
		caption = c.Text()
	})
	media.SetCaption(caption)

	doc.Find(".MediaContainer, .SoloMediaContainer").Each(func(i int, container *goquery.Selection) {
		container.Find("video").Each(func(j int, vid *goquery.Selection) {
			sourceEl := vid.Find("source")
			src, exists := sourceEl.Attr("src")
			if exists {
				item := media.NewItem()
				item.AddFormats(&models.MediaFormat{
					Type:       database.MediaTypeVideo,
					FormatID:   "video",
					URL:        []string{src},
					VideoCodec: database.MediaCodecAvc,
					AudioCodec: database.MediaCodecAac,
				})
			}
		})
		container.Find("img").Each(func(j int, img *goquery.Selection) {
			src, exists := img.Attr("src")
			if exists {
				item := media.NewItem()
				item.AddFormats(&models.MediaFormat{
					Type:     database.MediaTypePhoto,
					FormatID: "image",
					URL:      []string{src},
				})
			}
		})
	})
	
	// Fallback: If no items found in containers, try finding URLs in script tags
	if len(media.Items) == 0 {
		logger.L.Warnf("[threads] No media found in containers, trying script tag extraction")
		
		// Look for any video tags in the document
		doc.Find("video").Each(func(i int, vid *goquery.Selection) {
			sourceEl := vid.Find("source")
			src, exists := sourceEl.Attr("src")
			if !exists {
				// Try getting src directly from video tag
				src, exists = vid.Attr("src")
			}
			if exists && src != "" {
				logger.L.Infof("[threads] Found video URL in document: %s", src)
				item := media.NewItem()
				item.AddFormats(&models.MediaFormat{
					Type:       database.MediaTypeVideo,
					FormatID:   "video",
					URL:        []string{src},
					VideoCodec: database.MediaCodecAvc,
					AudioCodec: database.MediaCodecAac,
				})
			}
		})
		
		// Look for any img tags with actual image URLs (not icons/logos)
		doc.Find("img").Each(func(i int, img *goquery.Selection) {
			src, exists := img.Attr("src")
			// Filter out small icons and logos
			if exists && src != "" && !strings.Contains(src, "logo") && !strings.Contains(src, "icon") {
				logger.L.Infof("[threads] Found image URL in document: %s", src)
				item := media.NewItem()
				item.AddFormats(&models.MediaFormat{
					Type:     database.MediaTypePhoto,
					FormatID: "image",
					URL:      []string{src},
				})
			}
		})
		
		// Try extracting from script tags (JavaScript variables)
		if len(media.Items) == 0 {
			logger.L.Warnf("[threads] Trying to extract from script tags...")
			bodyStr := string(body)
			
			// Look for common video URL patterns in scripts
			// Threads might embed URLs in JavaScript like: video_url: "https://..."
			if strings.Contains(bodyStr, "video_url") || strings.Contains(bodyStr, "playback_url") {
				logger.L.Infof("[threads] Found potential video URL markers in scripts")
				// Note: This is a simplified approach - full implementation would need regex
			}
			
			logger.L.Warnf("[threads] HTML contains no media tags - content is likely loaded via JavaScript")
			logger.L.Warnf("[threads] Threads requires JavaScript rendering to extract media")
		}
	}

	return media, nil
}
