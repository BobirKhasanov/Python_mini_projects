package handlers

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/util"
)

// BroadcastState stores the broadcast state for each admin
type BroadcastState struct {
	// Audience: nil or empty = all; else e.g. ["uz"], ["ru"], ["uz","ru"]
	TargetLanguages []string

	// Draft fields - updated by HandleBroadcastInput
	DraftText      string
	DraftMediaType string // "photo", "video", "document", or ""
	DraftMediaFileID string
	DraftButtons   []BroadcastButton

	// Final fields - committed from Draft when Preview is pressed
	Text           string
	MediaType      string // "photo", "video", "document", or ""
	MediaFileID    string
	Buttons        []BroadcastButton
}

type BroadcastButton struct {
	Text string
	URL  string
}

var broadcastStates = make(map[int64]*BroadcastState)
var broadcastMutex sync.RWMutex

// AdminBroadcastHandler starts the broadcast creation process
func AdminBroadcastHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id
	broadcastMutex.Lock()
	_, exists := broadcastStates[adminID]
	if !exists {
		broadcastStates[adminID] = &BroadcastState{
			TargetLanguages:  nil,
			DraftText:        "",
			DraftMediaType:   "",
			DraftMediaFileID: "",
			DraftButtons:     []BroadcastButton{},
			Text:             "",
			MediaType:        "",
			MediaFileID:      "",
			Buttons:          []BroadcastButton{},
		}
	}
	broadcastMutex.Unlock()

	text := `📢 <b>Reklama — Hammaga</b>

<b>Auditoriya:</b> Barcha foydalanuvchilar

Xabarni yuboring (matn, media, tugmalar). Yuborilgan xabar barcha foydalanuvchilarga yuboriladi.`

	ctx.CallbackQuery.Answer(bot, nil)
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: getBroadcastMainKeyboard(),
			ParseMode:   gotgbot.ParseModeHTML,
		},
	)
	return nil
}

// AdminBroadcastAudienceHandler sets audience (language) and shows the broadcast compose screen
func AdminBroadcastAudienceHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	data := ctx.CallbackQuery.Data
	const prefix = "admin:broadcast:audience:"
	if !strings.HasPrefix(data, prefix) {
		return ext.EndGroups
	}
	audience := strings.TrimPrefix(data, prefix)

	adminID := ctx.EffectiveUser.Id
	broadcastMutex.Lock()
	state, exists := broadcastStates[adminID]
	if !exists {
		state = &BroadcastState{
			TargetLanguages:  nil,
			DraftText:        "",
			DraftMediaType:   "",
			DraftMediaFileID: "",
			DraftButtons:     []BroadcastButton{},
			Text:             "",
			MediaType:        "",
			MediaFileID:      "",
			Buttons:          []BroadcastButton{},
		}
		broadcastStates[adminID] = state
	}
	switch audience {
	case "all":
		state.TargetLanguages = nil
	case "uz":
		state.TargetLanguages = []string{"uz"}
	case "ru":
		state.TargetLanguages = []string{"ru"}
	case "en":
		state.TargetLanguages = []string{"en"}
	case "uz_ru":
		state.TargetLanguages = []string{"uz", "ru"}
	case "uz_en":
		state.TargetLanguages = []string{"uz", "en"}
	case "ru_en":
		state.TargetLanguages = []string{"ru", "en"}
	default:
		state.TargetLanguages = nil
	}
	targetCopy := make([]string, len(state.TargetLanguages))
	copy(targetCopy, state.TargetLanguages)
	broadcastMutex.Unlock()

	audienceLabel := "Barcha foydalanuvchilar"
	if len(targetCopy) > 0 {
		audienceLabel = strings.Join(targetCopy, ", ") + " tillari"
	}
	text := fmt.Sprintf(`📢 <b>Reklama Yuborish</b>

<b>Auditoriya:</b> %s

Xabarni yuboring (matn, media, tugmalar). Yuborilgan xabar tanlangan auditoriyaga yuboriladi.`, audienceLabel)

	ctx.CallbackQuery.Answer(bot, nil)
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: getBroadcastMainKeyboard(),
			ParseMode:   gotgbot.ParseModeHTML,
		},
	)
	return nil
}

// AdminBroadcastTextHandler handles text input for broadcast
func AdminBroadcastTextHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text := `📝 <b>Set Broadcast Text</b>

Please send the text message you want to broadcast.

You can use HTML formatting:
• <b>bold</b>
• <i>italic</i>
• <code>code</code>
• <a href="url">link</a>

Send /cancel to cancel.`

	keyboard := getBroadcastBackKeyboard()

	ctx.CallbackQuery.Answer(bot, nil)
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:  gotgbot.ParseModeHTML,
		},
	)

	// This handler is no longer needed - HandleBroadcastInput handles all messages
	// Keep for backwards compatibility but do nothing

	return nil
}

// AdminBroadcastMediaHandler handles media selection
func AdminBroadcastMediaHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text := `🖼️ <b>Set Broadcast Media</b>

Please send a photo, video, or document to include in the broadcast.

Send /cancel to cancel.`

	keyboard := getBroadcastMediaKeyboard()

	ctx.CallbackQuery.Answer(bot, nil)
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:  gotgbot.ParseModeHTML,
		},
	)

	// This handler is no longer needed - HandleBroadcastInput handles all messages
	// Keep for backwards compatibility but do nothing

	return nil
}

// AdminBroadcastButtonHandler handles button management
func AdminBroadcastButtonHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id
	broadcastMutex.RLock()
	state, exists := broadcastStates[adminID]
	broadcastMutex.RUnlock()

	if !exists {
		return AdminBroadcastHandler(bot, ctx)
	}

	buttonCount := len(state.Buttons)
	text := fmt.Sprintf(`🔘 <b>Manage Buttons</b>

Current buttons: %d/8

To add a button, send a message in this format:
<code>Button Text | URL</code>

Example:
<code>Visit Website | https://example.com</code>

You can add up to 8 buttons.`, buttonCount)

	keyboard := getBroadcastButtonsKeyboard(buttonCount)

	ctx.CallbackQuery.Answer(bot, nil)
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:  gotgbot.ParseModeHTML,
		},
	)


	return nil
}

// AdminBroadcastPreviewHandler shows preview of the broadcast
func AdminBroadcastPreviewHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id
	broadcastMutex.Lock()
	state, exists := broadcastStates[adminID]
	if !exists {
		broadcastMutex.Unlock()
		return AdminBroadcastHandler(bot, ctx)
	}

	// Check if draft has content (text or media)
	if state.DraftText == "" && state.DraftMediaFileID == "" {
		broadcastMutex.Unlock()
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Xabar yo'q",
			ShowAlert: true,
		})
		return nil
	}

	// Commit: Copy Draft fields → Final fields
	state.Text = state.DraftText
	state.MediaType = state.DraftMediaType
	state.MediaFileID = state.DraftMediaFileID
	state.Buttons = state.DraftButtons
	broadcastMutex.Unlock()

	// Build preview message using Final fields
	previewText := state.Text
	if previewText == "" {
		previewText = "<i>Matn yo'q</i>"
	}

	// Build inline keyboard from buttons
	var inlineKeyboard [][]gotgbot.InlineKeyboardButton
	if len(state.Buttons) > 0 {
		row := []gotgbot.InlineKeyboardButton{}
		for i := range state.Buttons {
			btn := state.Buttons[i]
			if btn.Text != "" && btn.URL != "" {
				urlStr := btn.URL // Copy to avoid loop variable issue
				row = append(row, gotgbot.InlineKeyboardButton{
					Text: btn.Text,
					Url:  urlStr, // Use string directly, not pointer
				})
				if len(row) == 2 {
					inlineKeyboard = append(inlineKeyboard, row)
					row = []gotgbot.InlineKeyboardButton{}
				}
			}
		}
		if len(row) > 0 {
			inlineKeyboard = append(inlineKeyboard, row)
		}
	}

	// Send preview
	var err error

	if state.MediaType != "" && state.MediaFileID != "" {
		switch state.MediaType {
		case "photo":
			_, err = bot.SendPhoto(
				adminID,
				gotgbot.InputFileByID(state.MediaFileID),
				&gotgbot.SendPhotoOpts{
					Caption:   previewText,
					ParseMode: gotgbot.ParseModeHTML,
					ReplyMarkup: &gotgbot.InlineKeyboardMarkup{
						InlineKeyboard: inlineKeyboard,
					},
				},
			)
		case "video":
			_, err = bot.SendVideo(
				adminID,
				gotgbot.InputFileByID(state.MediaFileID),
				&gotgbot.SendVideoOpts{
					Caption:   previewText,
					ParseMode: gotgbot.ParseModeHTML,
					ReplyMarkup: &gotgbot.InlineKeyboardMarkup{
						InlineKeyboard: inlineKeyboard,
					},
				},
			)
		case "document":
			_, err = bot.SendDocument(
				adminID,
				gotgbot.InputFileByID(state.MediaFileID),
				&gotgbot.SendDocumentOpts{
					Caption:   previewText,
					ParseMode: gotgbot.ParseModeHTML,
					ReplyMarkup: &gotgbot.InlineKeyboardMarkup{
						InlineKeyboard: inlineKeyboard,
					},
				},
			)
		}
	} else {
		_, err = bot.SendMessage(
			adminID,
			previewText,
			&gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeHTML,
				ReplyMarkup: &gotgbot.InlineKeyboardMarkup{
					InlineKeyboard: inlineKeyboard,
				},
			},
		)
	}

	if err != nil {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      fmt.Sprintf("Error: %v", err),
			ShowAlert: true,
		})
		return nil
	}

	// PreviewSent flag removed - no longer needed

	// Update the broadcast panel
	text := `✅ <b>Ko'rib Chiqish Yuborildi</b>

Yuqoridagi xabarni ko'rib chiqing.

Agar yaxshi bo'lsa, "Yuborish" tugmasini bosing.`

	keyboard := getBroadcastPreviewKeyboard()

	ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "Preview sent to your chat",
	})
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:  gotgbot.ParseModeHTML,
		},
	)

	return nil
}

// AdminBroadcastCancelHandler cancels the broadcast and clears state
func AdminBroadcastCancelHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id
	broadcastMutex.Lock()
	delete(broadcastStates, adminID)
	broadcastMutex.Unlock()

	text := `❌ <b>Reklama Bekor Qilindi</b>

Reklama holati tozalandi.`

	keyboard := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "⬅️ Admin Panelga Qaytish",
					CallbackData: "admin:panel",
				},
			},
		},
	}

	ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "Reklama bekor qilindi",
	})
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:  gotgbot.ParseModeHTML,
		},
	)

	return nil
}

// AdminBroadcastConfirmHandler confirms and sends the broadcast
func AdminBroadcastConfirmHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id
	broadcastMutex.RLock()
	state, exists := broadcastStates[adminID]
	broadcastMutex.RUnlock()

	if !exists {
		return AdminBroadcastHandler(bot, ctx)
	}

	// Validate Final fields (must be committed via Preview first)
	if state.Text == "" && state.MediaType == "" {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Avval 'Ko'rib Chiqish' tugmasini bosing",
			ShowAlert: true,
		})
		return nil
	}

	// Get private chats (filter by audience language if set)
	var langs []string
	broadcastMutex.RLock()
	if state.TargetLanguages != nil {
		langs = make([]string, len(state.TargetLanguages))
		copy(langs, state.TargetLanguages)
	}
	broadcastMutex.RUnlock()
	chats, err := getPrivateChatsByLanguages(context.Background(), langs)
	if err != nil {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      fmt.Sprintf("Error getting users: %v", err),
			ShowAlert: true,
		})
		return nil
	}

	// Build inline keyboard
	var inlineKeyboard [][]gotgbot.InlineKeyboardButton
	if len(state.Buttons) > 0 {
		row := []gotgbot.InlineKeyboardButton{}
		for i := range state.Buttons {
			btn := state.Buttons[i]
			if btn.Text != "" && btn.URL != "" {
				urlStr := btn.URL // Copy to avoid loop variable issue
				row = append(row, gotgbot.InlineKeyboardButton{
					Text: btn.Text,
					Url:  urlStr, // Use string directly, not pointer
				})
				if len(row) == 2 {
					inlineKeyboard = append(inlineKeyboard, row)
					row = []gotgbot.InlineKeyboardButton{}
				}
			}
		}
		if len(row) > 0 {
			inlineKeyboard = append(inlineKeyboard, row)
		}
	}

	keyboard := &gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: inlineKeyboard,
	}

	// Start broadcasting
	ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "Starting broadcast...",
	})

	text := fmt.Sprintf(`📢 <b>Broadcasting...</b>

Total users: %d
Sent: 0
Failed: 0

Broadcast in progress...`, len(chats))

	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ParseMode: gotgbot.ParseModeHTML,
		},
	)

	// Broadcast in goroutine
	go func() {
		sent := 0
		failed := 0

		for _, chatID := range chats {
			var err error
			if state.MediaType != "" && state.MediaFileID != "" {
				switch state.MediaType {
				case "photo":
					_, err = bot.SendPhoto(
						chatID,
						gotgbot.InputFileByID(state.MediaFileID),
						&gotgbot.SendPhotoOpts{
							Caption:   state.Text,
							ParseMode: gotgbot.ParseModeHTML,
							ReplyMarkup: keyboard,
						},
					)
				case "video":
					_, err = bot.SendVideo(
						chatID,
						gotgbot.InputFileByID(state.MediaFileID),
						&gotgbot.SendVideoOpts{
							Caption:   state.Text,
							ParseMode: gotgbot.ParseModeHTML,
							ReplyMarkup: keyboard,
						},
					)
				case "document":
					_, err = bot.SendDocument(
						chatID,
						gotgbot.InputFileByID(state.MediaFileID),
						&gotgbot.SendDocumentOpts{
							Caption:   state.Text,
							ParseMode: gotgbot.ParseModeHTML,
							ReplyMarkup: keyboard,
						},
					)
				}
			} else {
				_, err = bot.SendMessage(
					chatID,
					state.Text,
					&gotgbot.SendMessageOpts{
						ParseMode: gotgbot.ParseModeHTML,
						ReplyMarkup: keyboard,
					},
				)
			}

			if err != nil {
				failed++
			} else {
				sent++
			}

			// Update progress every 10 messages
			if (sent+failed)%10 == 0 {
				progressText := fmt.Sprintf(`📢 <b>Broadcasting...</b>

Total users: %d
Sent: %d
Failed: %d

Progress: %.1f%%`, len(chats), sent, failed, float64(sent+failed)/float64(len(chats))*100)

				ctx.EffectiveMessage.EditText(
					bot, progressText,
					&gotgbot.EditMessageTextOpts{
						ParseMode: gotgbot.ParseModeHTML,
					},
				)
			}

			// Rate limiting
			time.Sleep(50 * time.Millisecond)
		}

		// Final update
		finalText := fmt.Sprintf(`✅ <b>Broadcast Complete</b>

Total users: %d
✅ Sent: %d
❌ Failed: %d

Success rate: %.1f%%`, len(chats), sent, failed, float64(sent)/float64(len(chats))*100)

		ctx.EffectiveMessage.EditText(
			bot, finalText,
			&gotgbot.EditMessageTextOpts{
				ParseMode: gotgbot.ParseModeHTML,
				ReplyMarkup: getBroadcastBackKeyboard(),
			},
		)

		// Clear state
		broadcastMutex.Lock()
		delete(broadcastStates, adminID)
		broadcastMutex.Unlock()
	}()

	return nil
}

// AdminBroadcastRemoveMediaHandler removes media from broadcast
func AdminBroadcastRemoveMediaHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id
	broadcastMutex.Lock()
	if state, exists := broadcastStates[adminID]; exists {
		state.MediaType = ""
		state.MediaFileID = ""
	}
	broadcastMutex.Unlock()

	ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "Media removed",
	})

	return AdminBroadcastHandler(bot, ctx)
}

// AdminBroadcastClearButtonsHandler clears all buttons
func AdminBroadcastClearButtonsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id
	broadcastMutex.Lock()
	if state, exists := broadcastStates[adminID]; exists {
		state.DraftButtons = []BroadcastButton{}
	}
	broadcastMutex.Unlock()

	ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "All buttons cleared",
	})

	return AdminBroadcastButtonHandler(bot, ctx)
}

// HandleBroadcastInput processes any message (text/media/buttons) for broadcast
func HandleBroadcastInput(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.Message == nil {
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id

	broadcastMutex.Lock()
	defer broadcastMutex.Unlock()

	state, exists := broadcastStates[adminID]
	if !exists {
		// No broadcast state - continue to next handlers (like auto-send ad)
		return ext.ContinueGroups
	}

	// Skip commands - they should be handled by command handlers
	if ctx.Message.Text != "" && strings.HasPrefix(ctx.Message.Text, "/") {
			return ext.EndGroups
		}

	// Clear previous draft
	state.DraftText = ""
	state.DraftMediaType = ""
	state.DraftMediaFileID = ""
	state.DraftButtons = nil

	// Store draft media and caption
	if ctx.Message.Photo != nil && len(ctx.Message.Photo) > 0 {
		state.DraftMediaType = "photo"
		state.DraftMediaFileID = ctx.Message.Photo[len(ctx.Message.Photo)-1].FileId
		state.DraftText = ctx.Message.Caption
	} else if ctx.Message.Video != nil {
		state.DraftMediaType = "video"
		state.DraftMediaFileID = ctx.Message.Video.FileId
		state.DraftText = ctx.Message.Caption
	} else if ctx.Message.Document != nil {
		state.DraftMediaType = "document"
		state.DraftMediaFileID = ctx.Message.Document.FileId
		state.DraftText = ctx.Message.Caption
	} else if ctx.Message.Text != "" {
		state.DraftText = ctx.Message.Text
	}

	// Store draft buttons if present
	if ctx.Message.ReplyMarkup != nil && ctx.Message.ReplyMarkup.InlineKeyboard != nil {
		state.DraftButtons = []BroadcastButton{}
		for _, row := range ctx.Message.ReplyMarkup.InlineKeyboard {
			for _, btn := range row {
				if btn.Url != "" {
					state.DraftButtons = append(state.DraftButtons, BroadcastButton{
						Text: btn.Text,
						URL:  btn.Url,
					})
				}
			}
		}
	}

	// Only confirm save when there is content (text or media); then admin must approve (Preview → Yuborish) to send
	hasContent := state.DraftText != "" || state.DraftMediaFileID != ""
	if hasContent {
		ctx.EffectiveMessage.Reply(bot, "📝 Draft saqlandi. Ko'rib chiqish tugmasini bosing, keyin «Yuborish» bilan tasdiqlang.", nil)
	} else {
		ctx.EffectiveMessage.Reply(bot, "❌ Matn yoki media yuboring. Yuborilgan xabar barcha foydalanuvchilarga yuboriladi.", nil)
	}
	return ext.EndGroups
}

func splitButtonInput(text string) []string {
	for _, sep := range []string{" | ", "|", " |"} {
		parts := strings.SplitN(text, sep, 2)
		if len(parts) == 2 {
			return []string{strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])}
		}
	}
	return nil
}

// getPrivateChatsByLanguages returns private chat IDs. If langs is nil or empty, returns all; otherwise only chats with settings.language in langs.
func getPrivateChatsByLanguages(ctx context.Context, langs []string) ([]int64, error) {
	if len(langs) == 0 {
		rows, err := database.Conn().Query(ctx, "SELECT chat_id FROM chat WHERE type = 'private'")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var chatIDs []int64
		for rows.Next() {
			var chatID int64
			if err := rows.Scan(&chatID); err != nil {
				continue
			}
			chatIDs = append(chatIDs, chatID)
		}
		return chatIDs, rows.Err()
	}
	// Build IN clause to avoid pgx array type issues
	placeholders := make([]string, len(langs))
	args := make([]interface{}, len(langs))
	for i := range langs {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = langs[i]
	}
	query := "SELECT c.chat_id FROM chat c JOIN settings s ON s.chat_id = c.chat_id WHERE c.type = 'private' AND s.language IN (" + strings.Join(placeholders, ",") + ")"
	rows, err := database.Conn().Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var chatIDs []int64
	for rows.Next() {
		var chatID int64
		if err := rows.Scan(&chatID); err != nil {
			continue
		}
		chatIDs = append(chatIDs, chatID)
	}
	return chatIDs, rows.Err()
}

func getBroadcastAudienceKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{Text: "🌐 Hammasi", CallbackData: "admin:broadcast:audience:all"},
			},
			{
				{Text: "🇺🇿 UZ", CallbackData: "admin:broadcast:audience:uz"},
				{Text: "🇷🇺 RU", CallbackData: "admin:broadcast:audience:ru"},
				{Text: "🇬🇧 EN", CallbackData: "admin:broadcast:audience:en"},
			},
			{
				{Text: "UZ + RU", CallbackData: "admin:broadcast:audience:uz_ru"},
				{Text: "UZ + EN", CallbackData: "admin:broadcast:audience:uz_en"},
				{Text: "RU + EN", CallbackData: "admin:broadcast:audience:ru_en"},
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

func getBroadcastMainKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "👁️ Ko'rib Chiqish",
					CallbackData: "admin:broadcast:preview",
				},
				{
					Text:         "✅ Yuborish",
					CallbackData: "admin:broadcast:confirm",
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

func getBroadcastPreviewKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "✅ Yuborish",
					CallbackData: "admin:broadcast:confirm",
				},
				{
					Text:         "❌ Bekor Qilish",
					CallbackData: "admin:broadcast:cancel",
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

func getBroadcastMediaKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "❌ Remove Media",
					CallbackData: "admin:broadcast:remove_media",
				},
			},
			{
				{
					Text:         "⬅️ Back",
					CallbackData: "admin:broadcast",
				},
			},
		},
	}
}

func getBroadcastButtonsKeyboard(count int) gotgbot.InlineKeyboardMarkup {
	keyboard := [][]gotgbot.InlineKeyboardButton{}

	if count > 0 {
		keyboard = append(keyboard, []gotgbot.InlineKeyboardButton{
			{
				Text:         "🗑️ Clear All Buttons",
				CallbackData: "admin:broadcast:clear_buttons",
			},
		})
	}

	keyboard = append(keyboard, []gotgbot.InlineKeyboardButton{
		{
			Text:         "⬅️ Back",
			CallbackData: "admin:broadcast",
		},
	})

	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard}
}


func getBroadcastBackKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "⬅️ Back to Broadcast",
					CallbackData: "admin:broadcast",
				},
			},
		},
	}
}

