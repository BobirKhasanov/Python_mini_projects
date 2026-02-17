package core

import (
	"fmt"
	"html"
	"strings"
	"unicode/utf8"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/models"
)

// SendNotification sends a notification message to the configured channel
// after a successful media download
func SendNotification(
	bot *gotgbot.Bot,
	ctx *ext.Context,
	extractorCtx *models.ExtractorContext,
	media *models.Media,
) error {
	// Only send notification if channel ID is configured
	if config.Env.NotificationChannelID == 0 {
		return nil
	}

	// Convert channel ID to proper format if needed
	// Telegram channels use negative IDs with -100 prefix (e.g., -1003465322588)
	channelID := config.Env.NotificationChannelID
	if channelID > 0 {
		// Convert positive ID to channel format: -100 + ID
		channelID = -1000000000000 - channelID
	}

	// Build notification message
	var messageParts []string

	// Add user information if available
	if ctx.EffectiveUser != nil {
		userName := ctx.EffectiveUser.FirstName
		if ctx.EffectiveUser.LastName != "" {
			userName += " " + ctx.EffectiveUser.LastName
		}
		if ctx.EffectiveUser.Username != "" {
			messageParts = append(messageParts, fmt.Sprintf("👤 User: <a href=\"tg://user?id=%d\">%s</a> (@%s)", ctx.EffectiveUser.Id, html.EscapeString(userName), html.EscapeString(ctx.EffectiveUser.Username)))
		} else {
			messageParts = append(messageParts, fmt.Sprintf("👤 User: <a href=\"tg://user?id=%d\">%s</a>", ctx.EffectiveUser.Id, html.EscapeString(userName)))
		}
	}

	// Add platform/extractor name
	if extractorCtx.Extractor != nil {
		messageParts = append(messageParts, fmt.Sprintf("🔗 Platform: <b>%s</b>", strings.ToUpper(extractorCtx.Extractor.ID)))
	}

	// Add source URL
	if media.ContentURL != "" {
		messageParts = append(messageParts, fmt.Sprintf("📍 Source: <a href=\"%s\">Link</a>", media.ContentURL))
	}

	// Add media info
	mediaCount := len(media.Items)
	if mediaCount > 0 {
		mediaType := "item"
		if mediaCount > 1 {
			mediaType = "items"
		}
		messageParts = append(messageParts, fmt.Sprintf("📦 Media: %d %s", mediaCount, mediaType))
	}

	// Add caption if available
	if media.Caption != "" {
		// Truncate long captions and escape HTML
		caption := media.Caption
		if len(caption) > 200 {
			caption = caption[:200] + "..."
		}
		caption = html.EscapeString(caption)
		messageParts = append(messageParts, fmt.Sprintf("📝 Caption: %s", caption))
	}

	// Combine all parts
	message := strings.Join(messageParts, "\n")

	// Sanitize to valid UTF-8 (Telegram requires UTF-8)
	if !utf8.ValidString(message) {
		message = strings.ToValidUTF8(message, "")
	}

	// Send message to channel
	_, err := bot.SendMessage(
		channelID,
		message,
		&gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		},
	)

	return err
}

