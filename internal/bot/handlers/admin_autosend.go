package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/util"
	"github.com/jackc/pgx/v5/pgtype"
)

// AutoSendAdState tracks admin's auto-send ad creation/editing state
type AutoSendAdState struct {
	IsSetting      bool
	IsEditing      bool
	PendingAudience []string // selected language codes for new ad; nil or empty = all
}

var autoSendAdStates = make(map[int64]*AutoSendAdState)
var autoSendAdMutex sync.RWMutex

// AdminAutoSendAdHandler shows auto-send ad management panel
func AdminAutoSendAdHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	ok := util.IsBotAdmin(ctx)
	if !ok {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Ruxsat yo'q",
			ShowAlert: true,
		})
		return ext.EndGroups
	}

	ad, err := database.Q().GetAutoSendAd(context.Background())
	if err != nil {
		logger.L.Errorf("Failed to get auto-send ad: %v", err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Xatolik yuz berdi",
			ShowAlert: true,
		})
		return nil
	}

	var statusText string
	if ad.IsActive {
		statusText = "✅ Faol"
	} else {
		statusText = "❌ Nofaol"
	}

	var adInfo string
	if ad.TextContent.Valid && ad.TextContent.String != "" {
		adInfo = fmt.Sprintf("📝 Matn: %s\n", truncateString(toValidUTF8(ad.TextContent.String), 50))
	}
	if ad.MediaType.Valid && ad.MediaType.String != "none" {
		adInfo += fmt.Sprintf("📎 Media: %s\n", toValidUTF8(ad.MediaType.String))
	}
	if ad.Caption.Valid && ad.Caption.String != "" {
		adInfo += fmt.Sprintf("💬 Caption: %s\n", truncateString(toValidUTF8(ad.Caption.String), 50))
	}
	if len(ad.Buttons) > 0 {
		var buttonRows [][]map[string]string
		if err := json.Unmarshal(ad.Buttons, &buttonRows); err == nil {
			adInfo += fmt.Sprintf("🔘 Tugmalar: %d ta\n", len(buttonRows))
		}
	}
	if ad.TargetLanguages != "" {
		adInfo += fmt.Sprintf("👥 Auditoriya: %s\n", toValidUTF8(strings.ReplaceAll(ad.TargetLanguages, ",", ", ")))
	} else {
		adInfo += "👥 Auditoriya: Hammasi\n"
	}

	if adInfo == "" {
		adInfo = "❌ Avtomatik reklama o'rnatilmagan"
	}

	text := fmt.Sprintf(`📢 <b>Avtomatik Reklama Boshqaruvi</b>

Holat: %s

%s

Kerakli amalni tanlang:`, statusText, adInfo)

	keyboard := getAutoSendAdKeyboard(ad.IsActive)

	ctx.CallbackQuery.Answer(bot, nil)
	_, _, err = ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:   gotgbot.ParseModeHTML,
		},
	)
	if err != nil && !strings.Contains(strings.ToLower(err.Error()), "message is not modified") {
		return err
	}
	return nil
}

// AdminAutoSendAdSetHandler handles setting new auto-send ad; first step is audience selection
func AdminAutoSendAdSetHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text := `📢 <b>Yangi Avtomatik Reklama O'rnatish</b>

Avval auditoriyani tanlang (til bo'yicha), keyin reklamani yuboring.`

	ctx.CallbackQuery.Answer(bot, nil)
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: getAutoSendAudienceKeyboard(),
			ParseMode:   gotgbot.ParseModeHTML,
		},
	)

	adminID := ctx.EffectiveUser.Id
	autoSendAdMutex.Lock()
	autoSendAdStates[adminID] = &AutoSendAdState{
		IsSetting:       true,
		IsEditing:       false,
		PendingAudience: nil,
	}
	autoSendAdMutex.Unlock()
	return nil
}

// AdminAutoSendAdAudienceHandler sets audience for new auto-send ad and shows "send your ad" screen
func AdminAutoSendAdAudienceHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	data := ctx.CallbackQuery.Data
	const prefix = "admin:autosend:audience:"
	if !strings.HasPrefix(data, prefix) {
		return ext.EndGroups
	}
	audience := strings.TrimPrefix(data, prefix)

	adminID := ctx.EffectiveUser.Id
	autoSendAdMutex.Lock()
	state, exists := autoSendAdStates[adminID]
	if !exists || !state.IsSetting {
		autoSendAdMutex.Unlock()
		return ext.EndGroups
	}
	switch audience {
	case "all":
		state.PendingAudience = nil
	case "uz":
		state.PendingAudience = []string{"uz"}
	case "ru":
		state.PendingAudience = []string{"ru"}
	case "en":
		state.PendingAudience = []string{"en"}
	case "uz_ru":
		state.PendingAudience = []string{"uz", "ru"}
	case "uz_en":
		state.PendingAudience = []string{"uz", "en"}
	case "ru_en":
		state.PendingAudience = []string{"ru", "en"}
	default:
		state.PendingAudience = nil
	}
	autoSendAdMutex.Unlock()

	text := `📢 <b>Yangi Avtomatik Reklama O'rnatish</b>

Avtomatik yuboriladigan reklamani yuboring:

✅ <b>Qo'llab-quvvatlanadigan formatlar:</b>
• Faqat matn
• Matn + tugmalar
• Video + caption
• Video + caption + tugmalar
• Rasm + caption
• Rasm + caption + tugmalar

<b>Bekor qilish:</b> /cancel`

	keyboard := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: "⬅️ Orqaga", CallbackData: "admin:autosend"}},
		},
	}
	ctx.CallbackQuery.Answer(bot, nil)
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:   gotgbot.ParseModeHTML,
		},
	)
	return nil
}

func getAutoSendAudienceKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: "🌐 Hammasi", CallbackData: "admin:autosend:audience:all"}},
			{
				{Text: "🇺🇿 UZ", CallbackData: "admin:autosend:audience:uz"},
				{Text: "🇷🇺 RU", CallbackData: "admin:autosend:audience:ru"},
				{Text: "🇬🇧 EN", CallbackData: "admin:autosend:audience:en"},
			},
			{
				{Text: "UZ + RU", CallbackData: "admin:autosend:audience:uz_ru"},
				{Text: "UZ + EN", CallbackData: "admin:autosend:audience:uz_en"},
				{Text: "RU + EN", CallbackData: "admin:autosend:audience:ru_en"},
			},
			{{Text: "⬅️ Orqaga", CallbackData: "admin:autosend"}},
		},
	}
}

// AdminAutoSendAdEditHandler handles editing existing auto-send ad
func AdminAutoSendAdEditHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	// Similar to set handler, but loads existing ad data
	text := `📢 <b>Avtomatik Reklamani Tahrirlash</b>

Joriy reklamani yangilash uchun yangi kontent yuboring.

✅ <b>Qo'llab-quvvatlanadigan formatlar:</b>
• Faqat matn
• Matn + tugmalar
• Video + caption
• Video + caption + tugmalar
• Rasm + caption
• Rasm + caption + tugmalar

<b>Bekor qilish:</b> /cancel buyrug'ini yuboring`

	keyboard := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "⬅️ Orqaga",
					CallbackData: "admin:autosend",
				},
			},
		},
	}

	ctx.CallbackQuery.Answer(bot, nil)
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:   gotgbot.ParseModeHTML,
		},
	)

	// Store that admin is editing auto-send ad
	adminID := ctx.EffectiveUser.Id
	autoSendAdMutex.Lock()
	autoSendAdStates[adminID] = &AutoSendAdState{
		IsSetting: false,
		IsEditing: true,
	}
	autoSendAdMutex.Unlock()
	logger.L.Infof("Set auto-send ad state for admin %d: IsSetting=false, IsEditing=true", adminID)

	return nil
}

// AdminAutoSendAdDeleteHandler handles deleting auto-send ad
func AdminAutoSendAdDeleteHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	err := database.Q().DeleteAutoSendAd(context.Background())
	if err != nil {
		logger.L.Errorf("Failed to delete auto-send ad: %v", err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Xatolik yuz berdi",
			ShowAlert: true,
		})
		return nil
	}

	ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text:      "✅ Reklama o'chirildi",
		ShowAlert: false,
	})

	// Refresh the auto-send ad panel
	return AdminAutoSendAdHandler(bot, ctx)
}

// AdminAutoSendAdToggleHandler toggles auto-send ad active status
func AdminAutoSendAdToggleHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	ad, err := database.Q().GetAutoSendAd(context.Background())
	if err != nil {
		logger.L.Errorf("Failed to get auto-send ad: %v", err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Xatolik yuz berdi",
			ShowAlert: true,
		})
		return nil
	}

	newStatus := !ad.IsActive
	err = database.Q().SetAutoSendAdActive(context.Background(), newStatus)
	if err != nil {
		logger.L.Errorf("Failed to toggle auto-send ad: %v", err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Xatolik yuz berdi",
			ShowAlert: true,
		})
		return nil
	}

	statusText := "faollashtirildi"
	if !newStatus {
		statusText = "o'chirildi"
	}

	ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text:      fmt.Sprintf("✅ Reklama %s", statusText),
		ShowAlert: false,
	})

	// Refresh the auto-send ad panel
	return AdminAutoSendAdHandler(bot, ctx)
}

func getAutoSendAdKeyboard(isActive bool) gotgbot.InlineKeyboardMarkup {
	var toggleText string
	var toggleData string
	if isActive {
		toggleText = "❌ O'chirish"
		toggleData = "admin:autosend:toggle"
	} else {
		toggleText = "✅ Faollashtirish"
		toggleData = "admin:autosend:toggle"
	}

	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "➕ Yangi Reklama",
					CallbackData: "admin:autosend:set",
				},
			},
			{
				{
					Text:         "✏️ Tahrirlash",
					CallbackData: "admin:autosend:edit",
				},
			},
			{
				{
					Text:         "🗑️ O'chirish",
					CallbackData: "admin:autosend:delete",
				},
			},
			{
				{
					Text:         toggleText,
					CallbackData: toggleData,
				},
			},
			{
				{
					Text:         "⬅️ Admin Panelga Qaytish",
					CallbackData: "admin:panel",
				},
			},
		},
	}
}

// toValidUTF8 ensures the string is valid UTF-8 for Telegram API (replaces invalid sequences with U+FFFD).
func toValidUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	return string([]rune(s))
}

func truncateString(s string, maxLen int) string {
	s = toValidUTF8(s)
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen]) + "..."
}

// HandleAutoSendAdInput processes admin's message when setting/editing auto-send ad
func HandleAutoSendAdInput(bot *gotgbot.Bot, ctx *ext.Context) error {
	logger.L.Infof("HandleAutoSendAdInput called: Message=%v, IsAdmin=%v", 
		ctx.Message != nil, util.IsBotAdmin(ctx))
	
	if !util.IsBotAdmin(ctx) || ctx.Message == nil {
		logger.L.Infof("HandleAutoSendAdInput: Not admin or no message, skipping")
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id
	logger.L.Infof("HandleAutoSendAdInput: Processing message from admin %d", adminID)

	autoSendAdMutex.Lock()
	state, exists := autoSendAdStates[adminID]
	autoSendAdMutex.Unlock()

	if !exists {
		logger.L.Infof("Auto-send ad handler: admin %d state does not exist, skipping", adminID)
		return ext.ContinueGroups
	}

	if !state.IsSetting && !state.IsEditing {
		logger.L.Infof("Auto-send ad handler: admin %d state exists but not in setting/editing mode (IsSetting=%v, IsEditing=%v), skipping", 
			adminID, state.IsSetting, state.IsEditing)
		return ext.ContinueGroups
	}

	logger.L.Infof("Processing auto-send ad input from admin %d (IsSetting=%v, IsEditing=%v)", adminID, state.IsSetting, state.IsEditing)

	// Skip commands
	if ctx.Message.Text != "" && strings.HasPrefix(ctx.Message.Text, "/") {
		if ctx.Message.Text == "/cancel" {
			// Cancel auto-send ad setting/editing
			autoSendAdMutex.Lock()
			delete(autoSendAdStates, adminID)
			autoSendAdMutex.Unlock()

			_, err := bot.SendMessage(
				adminID,
				"❌ Avtomatik reklama o'rnatish bekor qilindi",
				&gotgbot.SendMessageOpts{
					ReplyMarkup: gotgbot.InlineKeyboardMarkup{
						InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
							{
								{
									Text:         "⬅️ Admin Panelga Qaytish",
									CallbackData: "admin:panel",
								},
							},
						},
					},
				},
			)
			if err != nil {
				logger.L.Warnf("Failed to send cancel message: %v", err)
			}
			return nil
		}
		return ext.EndGroups
	}

	// Extract content from message
	var textContent pgtype.Text
	var mediaType pgtype.Text
	var mediaFileID pgtype.Text
	var caption pgtype.Text
	var buttonsJSON []byte

	// Handle text
	logger.L.Debugf("Message content check: Text=%q, HasPhoto=%v, HasVideo=%v, HasCaption=%v, HasReplyMarkup=%v",
		ctx.Message.Text, ctx.Message.Photo != nil, ctx.Message.Video != nil,
		ctx.Message.Caption != "", ctx.Message.ReplyMarkup != nil)
	
	if ctx.Message.Text != "" {
		textContent = pgtype.Text{
			String: ctx.Message.Text,
			Valid:  true,
		}
		logger.L.Infof("Extracted text content: %s", ctx.Message.Text)
	} else {
		logger.L.Debugf("Message.Text is empty, checking if it's a media message with caption")
		// If no direct text, check caption (for media messages)
		if ctx.Message.Caption != "" {
			textContent = pgtype.Text{
				String: ctx.Message.Caption,
				Valid:  true,
			}
			logger.L.Infof("Extracted text from caption: %s", ctx.Message.Caption)
		}
	}

	// Handle media
	if ctx.Message.Photo != nil && len(ctx.Message.Photo) > 0 {
		mediaType = pgtype.Text{
			String: "photo",
			Valid:  true,
		}
		mediaFileID = pgtype.Text{
			String: ctx.Message.Photo[len(ctx.Message.Photo)-1].FileId,
			Valid:   true,
		}
		if ctx.Message.Caption != "" {
			caption = pgtype.Text{
				String: ctx.Message.Caption,
				Valid:  true,
			}
		}
	} else if ctx.Message.Video != nil {
		mediaType = pgtype.Text{
			String: "video",
			Valid:  true,
		}
		mediaFileID = pgtype.Text{
			String: ctx.Message.Video.FileId,
			Valid:   true,
		}
		if ctx.Message.Caption != "" {
			caption = pgtype.Text{
				String: ctx.Message.Caption,
				Valid:  true,
			}
		}
	} else {
		// Default to "none" if no media
		mediaType = pgtype.Text{
			String: "none",
			Valid:  true,
		}
	}

	// Handle buttons
	if ctx.Message.ReplyMarkup != nil && ctx.Message.ReplyMarkup.InlineKeyboard != nil {
		logger.L.Infof("Found ReplyMarkup with %d rows of buttons", len(ctx.Message.ReplyMarkup.InlineKeyboard))
		var buttonRows [][]map[string]string
		for _, row := range ctx.Message.ReplyMarkup.InlineKeyboard {
			var btnRow []map[string]string
			for _, btn := range row {
				if btn.Url != "" {
					btnRow = append(btnRow, map[string]string{
						"text": btn.Text,
						"url":  btn.Url,
					})
					logger.L.Infof("Added button: text=%s, url=%s", btn.Text, btn.Url)
				} else {
					logger.L.Debugf("Skipping button without URL: text=%s", btn.Text)
				}
			}
			if len(btnRow) > 0 {
				buttonRows = append(buttonRows, btnRow)
			}
		}
		if len(buttonRows) > 0 {
			buttonsBytes, err := json.Marshal(buttonRows)
			if err == nil {
				buttonsJSON = buttonsBytes
				logger.L.Infof("Serialized %d button rows to JSON", len(buttonRows))
			} else {
				logger.L.Warnf("Failed to marshal buttons: %v", err)
			}
		}
	} else {
		logger.L.Debugf("No ReplyMarkup found in message")
	}

	// If no content, return
	if !textContent.Valid && (!mediaType.Valid || mediaType.String == "none") {
		logger.L.Warnf("Auto-send ad handler: No content found in message from admin %d", adminID)
		_, err := bot.SendMessage(
			adminID,
			"❌ Xabar yuborilmadi. Matn yoki media yuboring.",
			nil,
		)
		if err != nil {
			logger.L.Warnf("Failed to send error message: %v", err)
		}
		// Return ext.EndGroups to prevent other handlers from processing
		return ext.EndGroups
	}

	// Log what we're saving
	logger.L.Infof("Saving auto-send ad: textContent.Valid=%v, mediaType=%s, hasButtons=%v", 
		textContent.Valid, func() string {
			if mediaType.Valid {
				return mediaType.String
			}
			return "none"
		}(), len(buttonsJSON) > 0)

	targetLanguages := ""
	if state.IsSetting && state.PendingAudience != nil && len(state.PendingAudience) > 0 {
		targetLanguages = strings.Join(state.PendingAudience, ",")
	}
	if state.IsEditing {
		ad, adErr := database.Q().GetAutoSendAd(context.Background())
		if adErr == nil {
			targetLanguages = ad.TargetLanguages
		}
	}

	err := database.Q().UpdateAutoSendAd(
		context.Background(),
		database.UpdateAutoSendAdParams{
			TextContent:     textContent,
			MediaType:       mediaType,
			MediaFileID:     mediaFileID,
			Caption:         caption,
			Buttons:         buttonsJSON,
			IsActive:        false,
			TargetLanguages: targetLanguages,
		},
	)
	if err != nil {
		logger.L.Errorf("Failed to update auto-send ad: %v", err)
		_, sendErr := bot.SendMessage(
			adminID,
			"❌ Xatolik yuz berdi. Qayta urinib ko'ring.",
			nil,
		)
		if sendErr != nil {
			logger.L.Warnf("Failed to send error message: %v", sendErr)
		}
		// Return ext.EndGroups to prevent other handlers from processing
		return ext.EndGroups
	}

	logger.L.Infof("Successfully saved auto-send ad to database")

	// Clear state
	autoSendAdMutex.Lock()
	delete(autoSendAdStates, adminID)
	autoSendAdMutex.Unlock()

	// Send success message
	successText := "✅ Avtomatik reklama saqlandi!\n\n"
	successText += "⚠️ Eslatma: Reklama avtomatik yuborilishi uchun uni faollashtirishingiz kerak."

	keyboard := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "✅ Faollashtirish",
					CallbackData: "admin:autosend:toggle",
				},
			},
			{
				{
					Text:         "⬅️ Avtomatik Reklama Boshqaruvi",
					CallbackData: "admin:autosend",
				},
			},
		},
	}

	msg, err := bot.SendMessage(
		adminID,
		successText,
		&gotgbot.SendMessageOpts{
			ReplyMarkup: keyboard,
			ParseMode:  gotgbot.ParseModeHTML,
		},
	)
	if err != nil {
		logger.L.Errorf("Failed to send success message: %v", err)
		return nil
	}

	logger.L.Infof("Successfully sent auto-send ad confirmation message (ID: %d) to admin %d", msg.MessageId, adminID)
	
	// Return ext.EndGroups to prevent other handlers (like URLHandler) from processing this message
	return ext.EndGroups
}
