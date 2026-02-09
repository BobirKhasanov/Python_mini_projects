package handlers

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/cache"
	"github.com/govdbot/govd/internal/core"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/statistics"
)

// CaptionDownloadHandler handles caption download requests
func CaptionDownloadHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	// Increment caption button presses counter
	statistics.IncrementCaptionButtonPresses(context.Background())

	data := ctx.CallbackQuery.Data
	if !strings.HasPrefix(data, "caption:get:") {
		return ext.EndGroups
	}

	// Extract message ID from callback data
	messageIDStr := strings.TrimPrefix(data, "caption:get:")
	messageID, err := strconv.ParseInt(messageIDStr, 10, 64)
	if err != nil {
		logger.L.Warnf("Failed to parse message ID from callback data: %s", messageIDStr)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "❌ Invalid request",
			ShowAlert: false,
		})
		return nil
	}

	// Get caption from cache
	caption, err := core.GetCaption(messageID)
	if err != nil {
		logger.L.Warnf("Failed to get caption for message %d: %v", messageID, err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "❌ Caption not found",
			ShowAlert: true,
		})
		return nil
	}

	if caption == "" {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "❌ No caption available",
			ShowAlert: true,
		})
		return nil
	}

	// Answer callback query
	ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text:      "📝 Sending caption...",
		ShowAlert: false,
	})

	// Send caption as text message
	chatID := ctx.CallbackQuery.Message.GetChat().Id
	_, err = bot.SendMessage(
		chatID,
		fmt.Sprintf("📝 <b>Post text:</b>\n\n%s", caption),
		&gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
			ReplyParameters: &gotgbot.ReplyParameters{
				MessageId:                ctx.CallbackQuery.Message.MessageId,
				AllowSendingWithoutReply: true,
			},
		},
	)
	if err != nil {
		logger.L.Errorf("Failed to send caption: %v", err)
		return err
	}

	return nil
}
