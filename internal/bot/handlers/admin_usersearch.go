package handlers

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/util"
)

// Note: We can't directly access broadcastStates here due to package structure
// Instead, we'll check if userSearchStates is set first

var userSearchStates = make(map[int64]bool) // adminID -> waiting for input

// AdminUserSearchHandler starts user search
func AdminUserSearchHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text := `🔍 <b>User Search</b>

Enter a user ID to search for their information and statistics.

Send the user ID as a number (e.g., 123456789).

Send /cancel to cancel.`

	keyboard := getAdminBackKeyboard()

	ctx.CallbackQuery.Answer(bot, nil)
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:  gotgbot.ParseModeHTML,
		},
	)

	// Set waiting state
	adminID := ctx.EffectiveUser.Id
	userSearchStates[adminID] = true

	return nil
}

// HandleUserSearchInput processes user ID input
func HandleUserSearchInput(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.Message == nil {
		return ext.EndGroups
	}

	adminID := ctx.EffectiveUser.Id
	
	// Don't process if broadcast is waiting for input (check with mutex lock)
	broadcastMutex.RLock()
	if broadcastState, exists := broadcastStates[adminID]; exists {
		if broadcastState.Text == "WAITING_FOR_INPUT" || broadcastState.MediaType == "WAITING_FOR_INPUT" {
			broadcastMutex.RUnlock()
			return ext.EndGroups // Let broadcast handler process this first
		}
	}
	broadcastMutex.RUnlock()
	
	if !userSearchStates[adminID] {
		return ext.EndGroups
	}

	// Clear waiting state
	delete(userSearchStates, adminID)

	userIDStr := strings.TrimSpace(ctx.EffectiveMessage.Text)
	userID, err := strconv.ParseInt(userIDStr, 10, 64)
	if err != nil {
		ctx.EffectiveMessage.Reply(bot, "❌ Invalid user ID. Please send a valid number.", nil)
		return ext.EndGroups
	}

	// Get user stats
	stats, err := getUserStats(context.Background(), userID)
	if err != nil {
		ctx.EffectiveMessage.Reply(bot, fmt.Sprintf("❌ Error getting user stats: %v", err), nil)
		return ext.EndGroups
	}

	// Get user info from Telegram
	user, err := bot.GetChat(userID, nil)
	if err != nil {
		// User might not be accessible, but we can still show stats
		text := formatUserStats(userID, stats, nil)
		ctx.EffectiveMessage.Reply(bot, text, &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeHTML,
			ReplyMarkup: getAdminBackKeyboard(),
		})
		return ext.EndGroups
	}

	text := formatUserStats(userID, stats, user)
	ctx.EffectiveMessage.Reply(bot, text, &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeHTML,
		ReplyMarkup: getAdminBackKeyboard(),
	})

	return ext.EndGroups
}

type UserStats struct {
	ChatID          int64
	ChatType        string
	FirstSeen       string
	LastSeen        string
	TotalDownloads  int64
	TotalSize       int64
}

func getUserStats(ctx context.Context, userID int64) (*UserStats, error) {
	// Get chat info
	var chatType string
	var firstSeen, lastSeen string
	err := database.Conn().QueryRow(
		ctx,
		"SELECT type, created_at, updated_at FROM chat WHERE chat_id = $1",
		userID,
	).Scan(&chatType, &firstSeen, &lastSeen)

	if err != nil {
		// User not found in database
		return &UserStats{
			ChatID:         userID,
			ChatType:       "unknown",
			TotalDownloads: 0,
			TotalSize:      0,
		}, nil
	}

	// Get download stats for this user
	// Note: This is a simplified query - you might need to adjust based on your schema
	var totalDownloads int64
	var totalSize int64
	err = database.Conn().QueryRow(
		ctx,
		`SELECT 
			COUNT(*) as total_downloads,
			COALESCE(SUM(mf.file_size), 0) as total_size
		FROM media m
		JOIN media_item mi ON mi.media_id = m.id
		JOIN media_format mf ON mf.item_id = mi.id
		WHERE m.content_id LIKE '%' || $1::text || '%'`,
		userID,
	).Scan(&totalDownloads, &totalSize)

	if err != nil {
		totalDownloads = 0
		totalSize = 0
	}

	return &UserStats{
		ChatID:         userID,
		ChatType:       chatType,
		FirstSeen:       firstSeen,
		LastSeen:        lastSeen,
		TotalDownloads: totalDownloads,
		TotalSize:       totalSize,
	}, nil
}

func formatUserStats(userID int64, stats *UserStats, user *gotgbot.ChatFullInfo) string {
	text := fmt.Sprintf(`👤 <b>User Information</b>

<b>User ID:</b> %d`, userID)

	if user != nil {
		if user.Type == "private" {
			if user.Username != "" {
				text += fmt.Sprintf("\n<b>Username:</b> @%s", user.Username)
			}
			if user.FirstName != "" {
				text += fmt.Sprintf("\n<b>First Name:</b> %s", user.FirstName)
			}
			if user.LastName != "" {
				text += fmt.Sprintf("\n<b>Last Name:</b> %s", user.LastName)
			}
		} else {
			if user.Title != "" {
				text += fmt.Sprintf("\n<b>Title:</b> %s", user.Title)
			}
		}
	}

	text += fmt.Sprintf("\n\n<b>📊 Statistics</b>")
	text += fmt.Sprintf("\n<b>Chat Type:</b> %s", stats.ChatType)
	if stats.FirstSeen != "" {
		text += fmt.Sprintf("\n<b>First Seen:</b> %s", stats.FirstSeen)
	}
	if stats.LastSeen != "" {
		text += fmt.Sprintf("\n<b>Last Seen:</b> %s", stats.LastSeen)
	}
	text += fmt.Sprintf("\n<b>Total Downloads:</b> %d", stats.TotalDownloads)
	
	sizeGB := float64(stats.TotalSize) / (1024 * 1024 * 1024)
	if sizeGB > 0 {
		text += fmt.Sprintf("\n<b>Total Size:</b> %.2f GB", sizeGB)
	} else {
		text += fmt.Sprintf("\n<b>Total Size:</b> 0 B")
	}

	return text
}

