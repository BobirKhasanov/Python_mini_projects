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

	// Get or initialize broadcast state (don't reset if it already exists)
	adminID := ctx.EffectiveUser.Id
	broadcastMutex.RLock()
	state, exists := broadcastStates[adminID]
	broadcastMutex.RUnlock()

	if !exists {
		// Initialize state only if it doesn't exist
		broadcastMutex.Lock()
		broadcastStates[adminID] = &BroadcastState{
			Text:             "",
			MediaType:        "",
			Buttons:          []BroadcastButton{},
			WaitingForButton: false,
		}
		state = broadcastStates[adminID]
		broadcastMutex.Unlock()
	}

	// Build status text
	textStatus := "Not set"
	if state.Text != "" && state.Text != "WAITING_FOR_INPUT" {
		if len(state.Text) > 30 {
			textStatus = state.Text[:30] + "..."
		} else {
			textStatus = state.Text
		}
	}

	mediaStatus := "Not set"
	if state.MediaType != "" && state.MediaType != "WAITING_FOR_INPUT" {
		mediaStatus = strings.ToUpper(state.MediaType[:1]) + state.MediaType[1:]
	}

	buttonCount := 0
	for _, btn := range state.Buttons {
		if btn.Text != "" && btn.Text != "WAITING_FOR_INPUT" {
			buttonCount++
		}
	}

	text := fmt.Sprintf(`📢 <b>Broadcast Message</b>

Create a message to broadcast to all users.

<b>Current Status:</b>
• Text: %s
• Media: %s
• Buttons: %d/8

Use the buttons below to build your broadcast message.`, textStatus, mediaStatus, buttonCount)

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
	if previewText == "" || previewText == "WAITING_FOR_INPUT" {
		previewText = "<i>No text set</i>"
	}

	// Build inline keyboard from buttons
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

	// Send preview
	var err error

	if state.MediaType != "" && state.MediaType != "WAITING_FOR_INPUT" && state.MediaFileID != "" {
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
	text := `✅ <b>Preview Sent</b>

Check your messages above to see the preview.

If it looks good, click "Confirm & Send" to broadcast to all users.`

	keyboard := getBroadcastConfirmKeyboard()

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

// HandleBroadcastInput processes text/media input for broadcast
func HandleBroadcastInput(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.Message == nil {
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id
	broadcastMutex.RLock()
	state, exists := broadcastStates[adminID]
	if !exists {
		broadcastMutex.RUnlock()
		return ext.EndGroups
	}

	// Read all state values while holding the lock
	textWaiting := state.Text == "WAITING_FOR_INPUT"
	mediaWaiting := state.MediaType == "WAITING_FOR_INPUT"
	buttonWaiting := state.WaitingForButton
	broadcastMutex.RUnlock() // Unlock before processing

	// Handle text input
	if textWaiting {
		text := ctx.EffectiveMessage.Text
		if text == "" {
			ctx.EffectiveMessage.Reply(bot, "Please send a text message.", nil)
			return ext.EndGroups
		}

		// Check for cancel command
		if strings.HasPrefix(text, "/cancel") {
			broadcastMutex.Lock()
			delete(broadcastStates, adminID)
			broadcastMutex.Unlock()
			ctx.EffectiveMessage.Reply(bot, "❌ Broadcast cancelled. State cleared.", nil)
			return ext.EndGroups
		}

		broadcastMutex.Lock()
		stateToUpdate, exists := broadcastStates[adminID]
		if !exists {
			broadcastMutex.Unlock()
			ctx.EffectiveMessage.Reply(bot, "❌ Broadcast state was cleared. Please start over from the broadcast panel.", nil)
			return ext.EndGroups
		}
		stateToUpdate.Text = text
		broadcastMutex.Unlock()

		ctx.EffectiveMessage.Reply(bot, "✅ Text saved! Return to broadcast panel to continue.", nil)
		return ext.EndGroups
	}

	// Handle media input
	if mediaWaiting {
		// Check for cancel command (if text message)
		if ctx.EffectiveMessage.Text != "" && strings.HasPrefix(ctx.EffectiveMessage.Text, "/cancel") {
			broadcastMutex.Lock()
			delete(broadcastStates, adminID)
			broadcastMutex.Unlock()
			ctx.EffectiveMessage.Reply(bot, "❌ Broadcast cancelled. State cleared.", nil)
			return ext.EndGroups
		}

		var mediaType string
		var fileID string

		if ctx.EffectiveMessage.Photo != nil && len(ctx.EffectiveMessage.Photo) > 0 {
			mediaType = "photo"
			fileID = ctx.EffectiveMessage.Photo[len(ctx.EffectiveMessage.Photo)-1].FileId
		} else if ctx.EffectiveMessage.Video != nil {
			mediaType = "video"
			fileID = ctx.EffectiveMessage.Video.FileId
		} else if ctx.EffectiveMessage.Document != nil {
			mediaType = "document"
			fileID = ctx.EffectiveMessage.Document.FileId
		}

		if mediaType != "" {
			broadcastMutex.Lock()
			if state, exists := broadcastStates[adminID]; exists {
				state.MediaType = mediaType
				state.MediaFileID = fileID
			}
			broadcastMutex.Unlock()

			ctx.EffectiveMessage.Reply(bot, fmt.Sprintf("✅ %s saved! Return to broadcast panel to continue.", mediaType), nil)
		} else {
			ctx.EffectiveMessage.Reply(bot, "Please send a photo, video, or document. Send /cancel to cancel.", nil)
		}
		return ext.EndGroups
	}

	// Handle button input
	if buttonWaiting {
		text := ctx.EffectiveMessage.Text
		
		// Check for cancel command
		if strings.HasPrefix(text, "/cancel") {
			broadcastMutex.Lock()
			if state, exists := broadcastStates[adminID]; exists {
				state.WaitingForButton = false
			}
			broadcastMutex.Unlock()
			ctx.EffectiveMessage.Reply(bot, "❌ Button input cancelled.", nil)
			return ext.EndGroups
		}

		parts := splitButtonInput(text)
		if len(parts) == 2 {
			broadcastMutex.Lock()
			if state, exists := broadcastStates[adminID]; exists {
				if len(state.Buttons) < 8 {
					state.Buttons = append(state.Buttons, BroadcastButton{
						Text: parts[0],
						URL:  parts[1],
					})
					state.WaitingForButton = false // Clear waiting flag
				} else {
					broadcastMutex.Unlock()
					ctx.EffectiveMessage.Reply(bot, "❌ Maximum 8 buttons allowed. Clear some buttons first.", nil)
					return ext.EndGroups
				}
			}
			broadcastMutex.Unlock()

			ctx.EffectiveMessage.Reply(bot, "✅ Button added! Return to broadcast panel to continue.", nil)
		} else {
			ctx.EffectiveMessage.Reply(bot, "❌ Invalid format. Use: Button Text | URL\nSend /cancel to cancel.", nil)
		}
		return ext.EndGroups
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
					Text:         "📝 Set Text",
					CallbackData: "admin:broadcast:text",
				},
			},
			{
				{
					Text:         "🖼️ Add Media",
					CallbackData: "admin:broadcast:media",
				},
				{
					Text:         "🔘 Add Buttons",
					CallbackData: "admin:broadcast:buttons",
				},
			},
			{
				{
					Text:         "👁️ Preview",
					CallbackData: "admin:broadcast:preview",
				},
				{
					Text:         "✅ Confirm & Send",
					CallbackData: "admin:broadcast:confirm",
				},
			},
			{
				{
					Text:         "⬅️ Back to Admin Panel",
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

func getBroadcastConfirmKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "✅ Confirm & Send",
					CallbackData: "admin:broadcast:confirm",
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

