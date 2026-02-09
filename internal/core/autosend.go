package core

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
)

// SendAutoSendAd sends the auto-send ad to a chat if it's active
func SendAutoSendAd(bot *gotgbot.Bot, chatID int64) error {
	ad, err := database.Q().GetAutoSendAd(context.Background())
	if err != nil {
		logger.L.Warnf("Failed to get auto-send ad: %v", err)
		return err
	}

	if !ad.IsActive {
		return nil // Ad is not active, don't send
	}

	// Check if ad has content
	hasText := ad.TextContent != nil && *ad.TextContent != ""
	hasMedia := ad.MediaType != nil && *ad.MediaType != "none" && ad.MediaFileID != nil && *ad.MediaFileID != ""
	
	if !hasText && !hasMedia {
		return nil // No content to send
	}

	// Parse buttons
	var keyboard *gotgbot.InlineKeyboardMarkup
	if ad.Buttons != nil && len(ad.Buttons) > 0 {
		var buttons [][]gotgbot.InlineKeyboardButton
		for _, btnRow := range ad.Buttons {
			var row []gotgbot.InlineKeyboardButton
			for _, btn := range btnRow {
				row = append(row, gotgbot.InlineKeyboardButton{
					Text: btn.Text,
					URL:  &btn.URL,
				})
			}
			if len(row) > 0 {
				buttons = append(buttons, row)
			}
		}
		if len(buttons) > 0 {
			keyboard = &gotgbot.InlineKeyboardMarkup{InlineKeyboard: buttons}
		}
	}

	caption := ""
	if ad.Caption != nil {
		caption = *ad.Caption
	}

	// Send based on media type
	if hasMedia {
		mediaType := *ad.MediaType
		mediaFileID := *ad.MediaFileID

		switch mediaType {
		case "photo":
			_, err = bot.SendPhoto(
				chatID,
				gotgbot.InputFileByID(mediaFileID),
				&gotgbot.SendPhotoOpts{
					Caption:     caption,
					ParseMode:   gotgbot.ParseModeHTML,
					ReplyMarkup: keyboard,
				},
			)
		case "video":
			_, err = bot.SendVideo(
				chatID,
				gotgbot.InputFileByID(mediaFileID),
				&gotgbot.SendVideoOpts{
					Caption:     caption,
					ParseMode:   gotgbot.ParseModeHTML,
					ReplyMarkup: keyboard,
				},
			)
		default:
			err = fmt.Errorf("unsupported media type: %s", mediaType)
		}
	} else if hasText {
		// Send text only
		_, err = bot.SendMessage(
			chatID,
			*ad.TextContent,
			&gotgbot.SendMessageOpts{
				ParseMode:   gotgbot.ParseModeHTML,
				ReplyMarkup: keyboard,
			},
		)
	}

	if err != nil {
		logger.L.Warnf("Failed to send auto-send ad to chat %d: %v", chatID, err)
		return err
	}

	return nil
}
