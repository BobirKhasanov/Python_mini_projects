package core

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/statistics"
)

// SendAutoSendAd sends the auto-send ad to a chat if it's active and chat language matches target audience.
// chatLanguage is the chat's chosen language (e.g. "uz", "ru", "en"). If empty, treated as no match unless target is all.
func SendAutoSendAd(bot *gotgbot.Bot, chatID int64, chatLanguage string) error {
	ad, err := database.Q().GetAutoSendAd(context.Background())
	if err != nil {
		logger.L.Warnf("Failed to get auto-send ad: %v", err)
		return err
	}

	if !ad.IsActive {
		logger.L.Debugf("Auto-send ad is not active, skipping send to chat %d", chatID)
		return nil // Ad is not active, don't send
	}

	// Skip ads for premium users
	premiumRow, err := database.Q().GetPremiumUntil(context.Background(), chatID)
	if err == nil && premiumRow.PremiumUntil.Valid && premiumRow.PremiumUntil.Time.After(time.Now()) {
		logger.L.Debugf("Chat %d is premium, skipping auto-send ad", chatID)
		return nil
	}

	// Audience filter: empty target_languages = all; otherwise only send if chat language is in the list
	if ad.TargetLanguages != "" {
		targets := strings.Split(ad.TargetLanguages, ",")
		var matched bool
		for _, t := range targets {
			if strings.TrimSpace(t) == chatLanguage {
				matched = true
				break
			}
		}
		if !matched {
			logger.L.Debugf("Auto-send ad target audience does not include language %q, skipping chat %d", chatLanguage, chatID)
			return nil
		}
	}

	// Check if ad has content
	hasText := ad.TextContent.Valid && ad.TextContent.String != ""
	hasMedia := ad.MediaType.Valid && ad.MediaType.String != "none" && ad.MediaFileID.Valid && ad.MediaFileID.String != ""
	
	if !hasText && !hasMedia {
		logger.L.Warnf("Auto-send ad is active but has no content (text or media), skipping send to chat %d", chatID)
		return nil // No content to send
	}

	logger.L.Infof("Sending auto-send ad to chat %d (hasText=%v, hasMedia=%v, mediaType=%s)", 
		chatID, hasText, hasMedia, func() string {
			if ad.MediaType.Valid {
				return ad.MediaType.String
			}
			return "none"
		}())

	// Parse buttons from JSONB (sqlc generates []byte for JSONB)
	var keyboard *gotgbot.InlineKeyboardMarkup
	if len(ad.Buttons) > 0 {
		var buttonRows [][]map[string]string
		if err := json.Unmarshal(ad.Buttons, &buttonRows); err == nil {
			var buttons [][]gotgbot.InlineKeyboardButton
			for _, btnRow := range buttonRows {
				var row []gotgbot.InlineKeyboardButton
				for _, btn := range btnRow {
					if url, ok := btn["url"]; ok && url != "" {
						row = append(row, gotgbot.InlineKeyboardButton{
							Text: btn["text"],
							Url:  url,
						})
					}
				}
				if len(row) > 0 {
					buttons = append(buttons, row)
				}
			}
			if len(buttons) > 0 {
				keyboard = &gotgbot.InlineKeyboardMarkup{InlineKeyboard: buttons}
			}
		}
	}

	caption := ""
	if ad.Caption.Valid {
		caption = ad.Caption.String
	}

	// Send based on media type
	if hasMedia {
		mediaType := ad.MediaType.String
		mediaFileID := ad.MediaFileID.String

		switch mediaType {
		case "photo":
			opts := &gotgbot.SendPhotoOpts{
				Caption:   caption,
				ParseMode: gotgbot.ParseModeHTML,
			}
			if keyboard != nil {
				opts.ReplyMarkup = keyboard
			}
			_, err = bot.SendPhoto(
				chatID,
				gotgbot.InputFileByID(mediaFileID),
				opts,
			)
		case "video":
			opts := &gotgbot.SendVideoOpts{
				Caption:   caption,
				ParseMode: gotgbot.ParseModeHTML,
			}
			if keyboard != nil {
				opts.ReplyMarkup = keyboard
			}
			_, err = bot.SendVideo(
				chatID,
				gotgbot.InputFileByID(mediaFileID),
				opts,
			)
		default:
			err = fmt.Errorf("unsupported media type: %s", mediaType)
		}
	} else if hasText {
		// Send text only
		opts := &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
		}
		if keyboard != nil {
			opts.ReplyMarkup = keyboard
		}
		_, err = bot.SendMessage(
			chatID,
			ad.TextContent.String,
			opts,
		)
	}

	if err != nil {
		logger.L.Warnf("Failed to send auto-send ad to chat %d: %v", chatID, err)
		statistics.IncrementAutoSendAdFailed()
		return err
	}

	logger.L.Infof("Successfully sent auto-send ad to chat %d", chatID)
	statistics.IncrementAutoSendAdSent()
	return nil
}
