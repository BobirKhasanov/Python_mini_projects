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

	// Get stats for header display
	stats, err := database.Q().GetStats(
		context.Background(),
		pgtype.Timestamptz{
			Time:  time.Now().Add(-365 * 24 * time.Hour),
			Valid: true,
		},
	)
	if err != nil {
		// If stats fail, show panel without stats
		stats = database.GetStatsRow{
			TotalPrivateChats: 0,
			TotalGroupChats:   0,
			TotalDownloads:    0,
		}
	}

	totalUsers := stats.TotalPrivateChats + stats.TotalGroupChats

	text := fmt.Sprintf(`🔒 <b>Admin Panel</b>

📊 <b>Statistika:</b>
👥 Jami foydalanuvchilar: %d
📥 Jami yuklab olishlar: %d

Kerakli bo'limni tanlang:`,
		totalUsers,
		stats.TotalDownloads,
	)

	keyboard := getAdminMainKeyboard()

	// Stop stats and playlist stats auto-update when returning to admin panel
	stopStatsAutoUpdate()
	stopPlaylistStatsAutoUpdate()
	if ctx.EffectiveUser != nil {
		clearAdminPremiumWait(ctx.EffectiveUser.Id)
	}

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

// AdminStatsHandler is now in admin_stats.go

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
		text := fmt.Sprintf("❌ <b>Xatolik</b>\n\nFoydalanuvchi statistikasini olishda xatolik: %v", err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Statistikani olishda xatolik",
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

	text := fmt.Sprintf(`👥 <b>Foydalanuvchilar</b>

<b>Shaxsiy Chatlar:</b> %d
<b>Guruh Chatlari:</b> %d
<b>Jami Foydalanuvchilar:</b> %d

<b>Admin Foydalanuvchilar:</b> %d
<b>Oq Ro'yxat Foydalanuvchilari:</b> %d`,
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

// AdminAnalyticsHandler shows analytics (similar to stats but with different view)
func AdminAnalyticsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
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
		text := fmt.Sprintf("❌ <b>Xatolik</b>\n\nAnalitikani olishda xatolik: %v", err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Analitikani olishda xatolik",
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
	totalUsers := stats.TotalPrivateChats + stats.TotalGroupChats

	text := fmt.Sprintf(`📈 <b>Analitika</b>

<b>👥 Jami Foydalanuvchilar:</b> %d
  • Shaxsiy: %d
  • Guruhlar: %d

<b>📥 Yuklab Olishlar:</b> %d
<b>💾 Jami Hajm:</b> %.2f GB`,
		totalUsers,
		stats.TotalPrivateChats,
		stats.TotalGroupChats,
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

// AdminRefreshHandler refreshes the admin panel
func AdminRefreshHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "Yangilandi",
	})

	// Call AdminPanelHandler to refresh
	return AdminPanelHandler(bot, ctx)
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
					Text:         "📊 Statistika",
					CallbackData: "admin:stats",
				},
			},
			{
				{
					Text:         "📋 Playlist statistikasi",
					CallbackData: "admin:playlist_stats",
				},
			},
			{
				{
					Text:         "💝 To'lovlar (Donations / Premium)",
					CallbackData: "admin:payments",
				},
			},
			{
				{
					Text:         "⭐ Premium foydalanuvchilar",
					CallbackData: "admin:premium",
				},
			},
			{
				{
					Text:         "📢 Reklama Yuborish",
					CallbackData: "admin:broadcast",
				},
			},
			{
				{
					Text:         "🔄 Avtomatik Reklama",
					CallbackData: "admin:autosend",
				},
			},
			{
				{
					Text:         "📺 Watch Ad darvozasi",
					CallbackData: "admin:adgate",
				},
			},
			{
				{
					Text:         "🔄 Yangilash",
					CallbackData: "admin:refresh",
				},
			},
			{
				{
					Text:         "🚪 Chiqish",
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
					Text:         "⬅️ Admin Panelga Qaytish",
					CallbackData: "admin:panel",
				},
			},
		},
	}
}
