package youtube

import (
	"fmt"
	"net/http"
	"regexp"

	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/models"
	"github.com/govdbot/govd/internal/util"

	"github.com/bytedance/sonic"
)

var Extractor = &models.Extractor{
	ID:          "youtube",
	DisplayName: "YouTube",

	URLPattern: regexp.MustCompile(`(?:https?:)?(?:\/\/)?(?:(?:www|m)\.)?(?:youtube(?:-nocookie)?\.com\/(?:(?:watch\?(?:.*&)?v=)|(?:embed\/)|(?:v\/)|(?:shorts\/))|youtu\.be\/)(?P<id>[\w-]{11})(?:[?&].*)?`),
	Host: []string{
		"youtube",
		"youtu",
		"youtube-nocookie",
	},

	GetFunc: func(ctx *models.ExtractorContext) (*models.ExtractorResponse, error) {
		video, err := GetVideoFromInv(ctx)
		if err != nil {
			return nil, err
		}
		return &models.ExtractorResponse{
			Media: video,
		}, nil
	},
}

func GetVideoFromInv(ctx *models.ExtractorContext) (*models.Media, error) {
	// Try Invidious instances first if configured
	if ctx.Config != nil && len(ctx.Config.Instance) > 0 {
		for i := range ctx.Config.Instance {
			instance, err := GetInvInstance(ctx, i)
			if err != nil {
				continue
			}
			media, err := GetFromInstance(ctx, instance)
			if err == nil {
				return media, nil
			}
			ctx.Debugf("invidious instance %s failed: %v", instance, err)
		}
	}
	
	// Fallback to public Invidious instances if no instances configured or all failed
	// Using public instances that are commonly available (more instances for better reliability)
	publicInstances := []string{
		"https://invidious.fdn.fr",
		"https://invidious.flokinet.to",
		"https://invidious.osi.kr",
		"https://invidious.io.lol",
		"https://invidious.privacyredirect.com",
		"https://inv.riverside.rocks",
		"https://invidious.namazso.eu",
		"https://invidious.kavin.rocks",
	}
	
	ctx.Infof("No Invidious instances configured or all failed, trying %d public instances", len(publicInstances))
	var lastErr error
	for _, instance := range publicInstances {
		media, err := GetFromInstance(ctx, instance)
		if err == nil {
			ctx.Infof("Successfully used public Invidious instance: %s", instance)
			return media, nil
		}
		lastErr = err
		ctx.Debugf("public instance %s failed: %v", instance, err)
	}
	
	if lastErr != nil {
		return nil, fmt.Errorf("all Invidious instances failed, last error: %w", lastErr)
	}
	return nil, fmt.Errorf("all Invidious instances failed")
}

func GetFromInstance(ctx *models.ExtractorContext, instance string) (*models.Media, error) {
	videoID := ctx.ContentID
	reqURL := instance +
		invEndpoint +
		videoID +
		"?local=true" // proxied CDN

	ctx.Debugf("proxied invidious api: %s", reqURL)

	resp, err := ctx.Fetch(
		http.MethodGet,
		reqURL, nil,
	)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	logger.WriteFile("inv_youtube_response", resp)

	var data *InvResponse
	decoder := sonic.ConfigFastest.NewDecoder(resp.Body)
	err = decoder.Decode(&data)
	if err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	switch data.Error {
	case "This video may be inappropriate for some users.":
		return nil, util.ErrAgeRestricted
	default:
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("bad response: %s", resp.Status)
		}
	}

	formats := ParseInvFormats(data, instance)
	if len(formats) == 0 {
		return nil, fmt.Errorf("no formats found")
	}

	media := ctx.NewMedia()
	item := media.NewItem()
	item.AddFormats(formats...)

	return media, nil
}
