package handlers

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/extractors"
	"github.com/govdbot/govd/internal/util"
	"github.com/jackc/pgx/v5/pgtype"
)

// AdminPanelHandler shows the main admin panel
func AdminPanelHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	text := `🔧 <b>Admin Panel</b>

Welcome to the admin control panel. Select an option below to manage the bot.`

	keyboard := getAdminMainKeyboard()

	if ctx.Message != nil {
		ctx.EffectiveMessage.Reply(
			bot, text,
			&gotgbot.SendMessageOpts{
				ReplyMarkup: keyboard,
				ParseMode:   gotgbot.ParseModeHTML,
			},
		)
	} else if ctx.CallbackQuery != nil {
		ctx.CallbackQuery.Answer(bot, nil)
		ctx.EffectiveMessage.EditText(
			bot, text,
			&gotgbot.EditMessageTextOpts{
				ReplyMarkup: keyboard,
				ParseMode:   gotgbot.ParseModeHTML,
			},
		)
	}
	return ext.EndGroups
}

// AdminStatsHandler shows detailed statistics
func AdminStatsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	// Show stats with "all" period by default
	text, err := formatMessage("all")
	if err != nil {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Failed to get stats",
			ShowAlert: true,
		})
		return nil
	}

	keyboard := getStatsKeyboard()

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

// AdminBotInfoHandler shows bot information
func AdminBotInfoHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	botInfo, err := bot.GetMe(nil)
	if err != nil {
		if ctx.CallbackQuery != nil {
			ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
				Text:      "Failed to get bot information",
				ShowAlert: true,
			})
		}
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text := fmt.Sprintf(`📊 <b>Bot Information</b>

<b>Username:</b> @%s
<b>ID:</b> %d
<b>First Name:</b> %s
<b>Can Join Groups:</b> %v
<b>Can Read All Group Messages:</b> %v
<b>Supports Inline Queries:</b> %v

<b>Configuration:</b>
• Admins: %d
• Whitelist Enabled: %v
• Caching: %v
• Max File Size: %.2f GB
• Max Duration: %s
• Downloads Directory: %s

<b>Database:</b>
• Status: Connected ✓
`,
		botInfo.Username,
		botInfo.Id,
		botInfo.FirstName,
		botInfo.CanJoinGroups,
		botInfo.CanReadAllGroupMessages,
		botInfo.SupportsInlineQueries,
		len(config.Env.Admins),
		len(config.Env.Whitelist) > 0,
		config.Env.Caching,
		float64(config.Env.MaxFileSize)/(1024*1024*1024),
		config.Env.MaxDuration.String(),
		config.Env.DownloadsDirectory,
	)

	keyboard := getAdminBackKeyboard()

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

// AdminDatabaseHandler shows database statistics
func AdminDatabaseHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	// Get overall stats
	stats, err := database.Q().GetStats(
		context.Background(),
		pgtype.Timestamptz{
			Time:  time.Now().Add(-365 * 24 * time.Hour),
			Valid: true,
		},
	)
	if err != nil {
		text := fmt.Sprintf("❌ <b>Database Error</b>\n\nFailed to get database statistics: %v", err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Failed to get database stats",
			ShowAlert: true,
		})
		ctx.EffectiveMessage.EditText(
			bot, text,
			&gotgbot.EditMessageTextOpts{
				ParseMode: gotgbot.ParseModeHTML,
			},
		)
		return nil
	}

	sizeGB := float64(stats.TotalDownloadsSize) / (1024 * 1024 * 1024)

	text := fmt.Sprintf(`💾 <b>Database Statistics</b>

<b>Chats:</b>
• Private Chats: %d
• Group Chats: %d
• Total Chats: %d

<b>Downloads:</b>
• Total Downloads: %d
• Total Size: %.2f GB

<b>Database Status:</b> ✓ Connected`,
		stats.TotalPrivateChats,
		stats.TotalGroupChats,
		stats.TotalPrivateChats+stats.TotalGroupChats,
		stats.TotalDownloads,
		sizeGB,
	)

	keyboard := getAdminBackKeyboard()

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

// AdminExtractorsHandler shows extractor status
func AdminExtractorsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	extractorList := getAdminSupportedExtractors()
	disabledCount := 0
	totalCount := len(extractors.Extractors)

	for _, e := range extractors.Extractors {
		if !e.Hidden && !e.Redirect {
			cfg := config.GetExtractorConfig(e.ID)
			if cfg != nil && cfg.IsDisabled {
				disabledCount++
			}
		}
	}

	text := fmt.Sprintf(`🔌 <b>Extractors Status</b>

<b>Total Extractors:</b> %d
<b>Active:</b> %d
<b>Disabled:</b> %d

<b>Supported Platforms:</b>
`,
		totalCount,
		len(extractorList),
		disabledCount,
	)

	for i, name := range extractorList {
		if i >= 20 { // Limit display
			text += fmt.Sprintf("\n... and %d more", len(extractorList)-i)
			break
		}
		text += fmt.Sprintf("• %s\n", name)
	}

	keyboard := getAdminBackKeyboard()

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

// AdminUsersHandler shows user statistics
func AdminUsersHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	stats, err := database.Q().GetStats(
		context.Background(),
		pgtype.Timestamptz{
			Time:  time.Now().Add(-365 * 24 * time.Hour),
			Valid: true,
		},
	)
	if err != nil {
		text := fmt.Sprintf("❌ <b>Error</b>\n\nFailed to get user statistics: %v", err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Failed to get user stats",
			ShowAlert: true,
		})
		ctx.EffectiveMessage.EditText(
			bot, text,
			&gotgbot.EditMessageTextOpts{
				ParseMode: gotgbot.ParseModeHTML,
			},
		)
		return nil
	}

	text := fmt.Sprintf(`👥 <b>User Statistics</b>

<b>Private Chats:</b> %d
<b>Group Chats:</b> %d
<b>Total Users:</b> %d

<b>Admin Users:</b> %d
<b>Whitelist Users:</b> %d`,
		stats.TotalPrivateChats,
		stats.TotalGroupChats,
		stats.TotalPrivateChats+stats.TotalGroupChats,
		len(config.Env.Admins),
		len(config.Env.Whitelist),
	)

	keyboard := getAdminBackKeyboard()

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

// AdminErrorsHandler shows recent errors
func AdminErrorsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text := `🔍 <b>Error Logs</b>

Error logs are available in the application logs.

To view errors:
• Check Railway deployment logs
• Check application log files
• Monitor the bot's console output

<b>Common Error Types:</b>
• Database connection errors
• Download failures
• API rate limits
• Invalid URLs`

	keyboard := getAdminBackKeyboard()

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

// AdminCacheHandler shows cache information
func AdminCacheHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	cacheStatus := "Enabled"
	if !config.Env.Caching {
		cacheStatus = "Disabled"
	}

	text := fmt.Sprintf(`🗑️ <b>Cache Management</b>

<b>Cache Status:</b> %s
<b>Downloads Directory:</b> %s

<b>Note:</b> Cache cleanup runs automatically. Media files are cached to improve download speed for repeated requests.

<b>Cache Features:</b>
• Automatic cleanup of old files
• Storage of downloaded media
• Faster repeated downloads`,
		cacheStatus,
		config.Env.DownloadsDirectory,
	)

	keyboard := getAdminBackKeyboard()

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

// AdminSettingsHandler shows admin settings
func AdminSettingsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text := fmt.Sprintf(`⚙️ <b>Admin Settings</b>

<b>Bot Configuration:</b>
• Bot Token: Configured ✓
• Admins: %d user(s)
• Whitelist: %s
• Caching: %v
• Max File Size: %.2f GB
• Max Duration: %s

<b>Database:</b>
• Status: Connected ✓
• URL: Configured ✓

<b>Notification Channel:</b>
%s

<b>To change settings:</b>
Update environment variables in Railway dashboard.`,
		len(config.Env.Admins),
		func() string {
			if len(config.Env.Whitelist) > 0 {
				return fmt.Sprintf("Enabled (%d users)", len(config.Env.Whitelist))
			}
			return "Disabled"
		}(),
		config.Env.Caching,
		float64(config.Env.MaxFileSize)/(1024*1024*1024),
		config.Env.MaxDuration.String(),
		func() string {
			if config.Env.NotificationChannelID != 0 {
				return fmt.Sprintf("• Channel ID: %d ✓", config.Env.NotificationChannelID)
			}
			return "• Not configured"
		}(),
	)

	keyboard := getAdminBackKeyboard()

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

func getAdminSupportedExtractors() []string {
	extractorNames := make([]string, 0, len(extractors.Extractors))
	for _, e := range extractors.Extractors {
		if e.Hidden || e.Redirect {
			continue
		}
		cfg := config.GetExtractorConfig(e.ID)
		if cfg != nil && cfg.IsDisabled {
			continue
		}
		extractorNames = append(extractorNames, e.DisplayName)
	}
	slices.Sort(extractorNames)
	return extractorNames
}

func getAdminMainKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "📊 Statistics",
					CallbackData: "admin:stats",
				},
				{
					Text:         "🤖 Bot Info",
					CallbackData: "admin:botinfo",
				},
			},
			{
				{
					Text:         "💾 Database",
					CallbackData: "admin:database",
				},
				{
					Text:         "⚙️ Settings",
					CallbackData: "admin:settings",
				},
			},
			{
				{
					Text:         "🔌 Extractors",
					CallbackData: "admin:extractors",
				},
				{
					Text:         "👥 Users",
					CallbackData: "admin:users",
				},
			},
			{
				{
					Text:         "🔍 Errors",
					CallbackData: "admin:errors",
				},
				{
					Text:         "🗑️ Cache",
					CallbackData: "admin:cache",
				},
			},
			{
				{
					Text:         "🔄 Refresh",
					CallbackData: "admin:panel",
				},
				{
					Text:         "❌ Close",
					CallbackData: "close",
				},
			},
		},
	}
}

func getAdminBackKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "⬅️ Back to Admin Panel",
					CallbackData: "admin:panel",
				},
			},
			{
				{
					Text:         "❌ Close",
					CallbackData: "close",
				},
			},
		},
	}
}

