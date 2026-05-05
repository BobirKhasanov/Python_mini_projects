package tiktok

import (
	"fmt"
	"io"
	"net/http"
	"regexp"

	"github.com/bytedance/sonic"
	"github.com/govdbot/govd/internal/models"
	"github.com/govdbot/govd/internal/networking"
	"github.com/govdbot/govd/internal/util"
)

const videoURLBase = "https://www.tiktok.com/@_/video/"
const apiDetailURLBase = "https://www.tiktok.com/api/item/detail/?itemId="

var (
	universalDataPattern = regexp.MustCompile(`(?s)<script[^>]+\bid=["']__UNIVERSAL_DATA_FOR_REHYDRATION__["'][^>]*>(.*?)<\/script>`)
	sigiStatePattern     = regexp.MustCompile(`(?s)<script[^>]+\bid=["']SIGI_STATE["'][^>]*>(.*?)<\/script>`)
	nextDataPattern      = regexp.MustCompile(`(?s)<script[^>]+\bid=["']__NEXT_DATA__["'][^>]*>(.*?)<\/script>`)

	webHeaders = map[string]string{
		"Host":            "www.tiktok.com",
		"Connection":      "keep-alive",
		"User-Agent":      "Mozilla/5.0",
		"Accept":          "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		"Accept-Language": "en-us,en;q=0.5",
		"Sec-Fetch-Mode":  "navigate",
	}
)

func GetVideoWeb(ctx *models.ExtractorContext) (*WebItemStruct, []*http.Cookie, error) {
	awemeID := ctx.ContentID

	resp, err := ctx.Fetch(
		http.MethodGet,
		videoURLBase+awemeID,
		&networking.RequestParams{
			Headers: webHeaders,
		},
	)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.Request.URL.Path == "/login" {
		return nil, nil, util.ErrAuthenticationNeeded
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read response body: %w", err)
	}

	itemStruct, err := ParseUniversalData(body)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse universal data: %w", err)
	}
	return itemStruct, resp.Cookies(), nil
}

func GetVideoAPI(ctx *models.ExtractorContext) (*AwemeDetail, error) {
	awemeID := ctx.ContentID

	resp, err := ctx.Fetch(
		http.MethodGet,
		apiDetailURLBase+awemeID,
		&networking.RequestParams{
			Headers: webHeaders,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to send api request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read api response body: %w", err)
	}

	var apiResp Response
	if err := sonic.ConfigFastest.Unmarshal(body, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode api response: %w", err)
	}
	if apiResp.StatusCode != 0 {
		if apiResp.StatusMsg != "" {
			return nil, fmt.Errorf("api status %d: %s", apiResp.StatusCode, apiResp.StatusMsg)
		}
		return nil, fmt.Errorf("api status %d", apiResp.StatusCode)
	}
	if len(apiResp.AwemeDetails) == 0 || apiResp.AwemeDetails[0] == nil {
		return nil, util.ErrUnavailable
	}
	return apiResp.AwemeDetails[0], nil
}

func ParseUniversalData(body []byte) (*WebItemStruct, error) {
	candidates := make([]any, 0, 3)
	for _, p := range []*regexp.Regexp{universalDataPattern, sigiStatePattern, nextDataPattern} {
		matches := p.FindSubmatch(body)
		if len(matches) < 2 {
			continue
		}

		var data any
		if err := sonic.ConfigFastest.Unmarshal(matches[1], &data); err == nil {
			candidates = append(candidates, data)
		}
	}

	if len(candidates) == 0 {
		return nil, fmt.Errorf("universal data not found")
	}

	for _, data := range candidates {
		itemStruct := extractItemStruct(data)
		if itemStruct == nil {
			continue
		}
		itemStructBytes, err := sonic.ConfigFastest.Marshal(itemStruct)
		if err != nil {
			continue
		}

		var webItem WebItemStruct
		if err := sonic.ConfigFastest.Unmarshal(itemStructBytes, &webItem); err != nil {
			continue
		}
		if webItem.Video != nil || webItem.ImagePost != nil {
			return &webItem, nil
		}
	}

	return nil, util.ErrUnavailable
}

func extractItemStruct(data any) any {
	// Legacy/current TikTok web payload.
	if defaultScope := traverseJSON(data, "__DEFAULT_SCOPE__"); defaultScope != nil {
		if itemStruct := traverseJSON(defaultScope, "itemStruct"); itemStruct != nil {
			return itemStruct
		}
	}

	// Newer payload variants under webapp.video-detail.
	if itemStruct := traverseJSONPath(data, "__DEFAULT_SCOPE__", "webapp.video-detail", "itemInfo", "itemStruct"); itemStruct != nil {
		return itemStruct
	}

	// SIGI_STATE / __NEXT_DATA__ often expose ItemModule keyed by aweme id.
	if itemModule, ok := traverseJSON(data, "ItemModule").(map[string]any); ok {
		for _, v := range itemModule {
			if v != nil {
				return v
			}
		}
	}
	if itemModule, ok := traverseJSONPath(data, "props", "pageProps", "ItemModule").(map[string]any); ok {
		for _, v := range itemModule {
			if v != nil {
				return v
			}
		}
	}
	return nil
}

func traverseJSONPath(data any, keys ...string) any {
	current := data
	for _, key := range keys {
		current = traverseJSON(current, key)
		if current == nil {
			return nil
		}
	}
	return current
}

func traverseJSON(data any, key string) any {
	switch v := data.(type) {
	case map[string]any:
		return v[key]
	default:
		// Keep compatibility with any utility implementation in project.
		return util.TraverseJSON(data, key)
	}
}
