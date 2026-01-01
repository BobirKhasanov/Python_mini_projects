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
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/util"
)

// BroadcastState stores the broadcast state for each admin
type BroadcastState struct {
	Text           string
	MediaType      string // "photo", "video", "document", or ""
	MediaFileID    string
	Buttons        []BroadcastButton
	PreviewSent    bool
	WaitingForButton bool // Flag to indicate we're waiting for button input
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

	// Initialize broadcast state only if it doesn't exist (don't reset if user already has saved content)
	adminID := ctx.EffectiveUser.Id
	broadcastMutex.Lock()
	_, exists := broadcastStates[adminID]
	if !exists {
		broadcastStates[adminID] = &BroadcastState{
			Text:             "",
			MediaType:        "",
			Buttons:          []BroadcastButton{},
			WaitingForButton: false,
		}
	}
	broadcastMutex.Unlock()

	text := `📢 <b>Reklama Yuborish</b>

Barcha foydalanuvchilarga yuboriladigan xabarni yuboring.

Yuborilgan xabar (matn, media, tugmalar) barcha foydalanuvchilarga yuboriladi.`

	keyboard := getBroadcastMainKeyboard()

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

	// Set a flag to wait for text input
	adminID := ctx.EffectiveUser.Id
	broadcastMutex.Lock()
	state, exists := broadcastStates[adminID]
	if !exists {
		// Initialize state if it doesn't exist
		broadcastStates[adminID] = &BroadcastState{
			Text:             "WAITING_FOR_INPUT",
			MediaType:        "",
			Buttons:          []BroadcastButton{},
			WaitingForButton: false,
		}
	} else {
		state.Text = "WAITING_FOR_INPUT"
	}
	broadcastMutex.Unlock()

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

	adminID := ctx.EffectiveUser.Id
	broadcastMutex.Lock()
	if state, exists := broadcastStates[adminID]; exists {
		state.MediaType = "WAITING_FOR_INPUT"
	}
	broadcastMutex.Unlock()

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

	// Set flag to wait for button input
	broadcastMutex.Lock()
	if state, exists := broadcastStates[adminID]; exists {
		state.WaitingForButton = true
	}
	broadcastMutex.Unlock()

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
	broadcastMutex.RLock()
	state, exists := broadcastStates[adminID]
	broadcastMutex.RUnlock()

	if !exists {
		return AdminBroadcastHandler(bot, ctx)
	}

	// Build preview message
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

	broadcastMutex.Lock()
	if state, exists := broadcastStates[adminID]; exists {
		state.PreviewSent = true
	}
	broadcastMutex.Unlock()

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

	// Validate state
	if state.Text == "" || state.Text == "WAITING_FOR_INPUT" {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Please set the broadcast text first",
			ShowAlert: true,
		})
		return nil
	}

	// Get all private chats
	chats, err := getAllPrivateChats(context.Background())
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
			if btn.Text != "" && btn.Text != "WAITING_FOR_INPUT" && btn.URL != "" {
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
			if state.MediaType != "" && state.MediaType != "WAITING_FOR_INPUT" && state.MediaFileID != "" {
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
		state.Buttons = []BroadcastButton{}
		state.WaitingForButton = false
	}
	broadcastMutex.Unlock()

	ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "All buttons cleared",
	})

	return AdminBroadcastButtonHandler(bot, ctx)
}

// HandleBroadcastInput processes any message (text/media/buttons) for broadcast
func HandleBroadcastInput(bot *gotgbot.Bot, ctx *ext.Context) error {
	// First check if user is admin - if not, let other handlers process
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.Message == nil {
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id
	
	// Check if broadcast state exists - if not, let other handlers process
	broadcastMutex.RLock()
	state, exists := broadcastStates[adminID]
	broadcastMutex.RUnlock()

	// DEBUG: Log to see if handler is being called
	logger.L.Infof("HandleBroadcastInput called for admin %d, state exists: %v, message text: %q", 
		adminID, exists, func() string {
			if ctx.EffectiveMessage != nil && ctx.EffectiveMessage.Text != "" {
				return ctx.EffectiveMessage.Text
			}
			if ctx.Message != nil && ctx.Message.Text != "" {
				return ctx.Message.Text
			}
			return "(empty)"
		}())

	if !exists {
		// No broadcast state - let other handlers process this message
		return ext.EndGroups
	}

	// Skip commands - they should be handled by command handlers
	// Only skip if it's actually a command (starts with /)
	if ctx.Message.Text != "" && strings.HasPrefix(ctx.Message.Text, "/") {
		return ext.EndGroups
	}

	// We have a broadcast state - process this message
	broadcastMutex.Lock()
	// Re-check state exists (might have been cleared)
	state, exists = broadcastStates[adminID]
	if !exists {
		broadcastMutex.Unlock()
		return ext.EndGroups
	}

	// Store media first (if present)
	if ctx.EffectiveMessage.Photo != nil && len(ctx.EffectiveMessage.Photo) > 0 {
		state.MediaType = "photo"
		state.MediaFileID = ctx.EffectiveMessage.Photo[len(ctx.EffectiveMessage.Photo)-1].FileId
	} else if ctx.EffectiveMessage.Video != nil {
		state.MediaType = "video"
		state.MediaFileID = ctx.EffectiveMessage.Video.FileId
	} else if ctx.EffectiveMessage.Document != nil {
		state.MediaType = "document"
		state.MediaFileID = ctx.EffectiveMessage.Document.FileId
	} else {
		// Clear media if sending text-only message
		state.MediaType = ""
		state.MediaFileID = ""
	}

	// Store text/caption (caption takes priority if media is present)
	// Try multiple ways to get text to ensure we capture it
	textToSave := ""
	if ctx.EffectiveMessage != nil {
		if ctx.EffectiveMessage.Caption != "" {
			textToSave = ctx.EffectiveMessage.Caption
		} else if ctx.EffectiveMessage.Text != "" {
			textToSave = ctx.EffectiveMessage.Text
		}
	}
	if textToSave == "" && ctx.Message != nil {
		if ctx.Message.Caption != "" {
			textToSave = ctx.Message.Caption
		} else if ctx.Message.Text != "" {
			textToSave = ctx.Message.Text
		}
	}
	
	// DEBUG: Log what text we found
	logger.L.Infof("Broadcast text extraction: EffectiveMessage.Text=%q, Message.Text=%q, final textToSave=%q", 
		func() string {
			if ctx.EffectiveMessage != nil {
				return ctx.EffectiveMessage.Text
			}
			return "(nil)"
		}(),
		func() string {
			if ctx.Message != nil {
				return ctx.Message.Text
			}
			return "(nil)"
		}(),
		textToSave,
	)
	
	if textToSave != "" {
		state.Text = textToSave
	}

	// Store buttons if present
	if ctx.EffectiveMessage.ReplyMarkup != nil && ctx.EffectiveMessage.ReplyMarkup.InlineKeyboard != nil {
		state.Buttons = []BroadcastButton{}
		for _, row := range ctx.EffectiveMessage.ReplyMarkup.InlineKeyboard {
			for _, btn := range row {
				if btn.Url != "" {
					state.Buttons = append(state.Buttons, BroadcastButton{
						Text: btn.Text,
						URL:  btn.Url,
					})
				}
			}
		}
	}

	broadcastMutex.Unlock()

	// Always send confirmation message to verify handler is being called
	// Show what was actually saved for debugging
	confirmMsg := fmt.Sprintf("✅ Xabar saqlandi.\n\nMatn: %s\nMedia: %s\n\n'Ko'rib Chiqish' yoki 'Yuborish' tugmasini bosing.", 
		func() string {
			if state.Text != "" {
				if len(state.Text) > 50 {
					return state.Text[:50] + "..."
				}
				return state.Text
			}
			return "yo'q"
		}(),
		func() string {
			if state.MediaType != "" {
				return state.MediaType
			}
			return "yo'q"
		}(),
	)
	
	ctx.EffectiveMessage.Reply(bot, confirmMsg, nil)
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

func getAllPrivateChats(ctx context.Context) ([]int64, error) {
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

