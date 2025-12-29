package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/util"
	"github.com/jackc/pgx/v5/pgtype"
)

// AdminStatsHandler shows statistics with time period selection
func AdminStatsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	// Show stats with "all" period by default
	text, err := formatStatsMessage("all")
	if err != nil {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Failed to get stats",
			ShowAlert: true,
		})
		return nil
	}

	keyboard := getStatsPeriodKeyboard()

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

// AdminStatsPeriodHandler handles period selection
func AdminStatsPeriodHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	// Parse period from callback data: admin:stats:1d
	data := ctx.CallbackQuery.Data
	parts := strings.Split(data, ":")
	if len(parts) < 3 {
		return nil
	}
	period := parts[2]

	text, err := formatStatsMessage(period)
	if err != nil {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Failed to get stats",
			ShowAlert: true,
		})
		return nil
	}

	keyboard := getStatsPeriodKeyboard()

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

func formatStatsMessage(period string) (string, error) {
	var sinceDate time.Time
	var periodText string

	switch period {
	case "1d":
		sinceDate = time.Now().Add(-24 * time.Hour)
		periodText = "Last 24 Hours"
	case "7d":
		sinceDate = time.Now().Add(-7 * 24 * time.Hour)
		periodText = "Last 7 Days"
	case "30d":
		sinceDate = time.Now().Add(-30 * 24 * time.Hour)
		periodText = "Last 30 Days"
	default:
		sinceDate = time.Now().Add(-100 * 365 * 24 * time.Hour)
		periodText = "All Time"
	}

	stats, err := database.Q().GetStats(
		context.Background(),
		pgtype.Timestamptz{
			Time:  sinceDate,
			Valid: true,
		},
	)
	if err != nil {
		return "", err
	}

	var privateChatsByLang map[string]int64
	var groupChatsByLang map[string]int64

	json.Unmarshal(stats.PrivateChatsByLanguage, &privateChatsByLang)
	json.Unmarshal(stats.GroupChatsByLanguage, &groupChatsByLang)

	sizeGB := float64(stats.TotalDownloadsSize) / (1024 * 1024 * 1024)

	type langStat struct {
		lang  string
		count int64
	}

	message := fmt.Sprintf("<b>📊 Statistics - %s</b>\n\n", periodText)
	message += fmt.Sprintf("<b>👤 Private Chats:</b> %d\n", stats.TotalPrivateChats)

	if len(privateChatsByLang) > 0 {
		message += "  Languages:\n"
		langs := make([]langStat, 0, len(privateChatsByLang))
		for k, v := range privateChatsByLang {
			langs = append(langs, langStat{lang: k, count: v})
		}
		slices.SortFunc(langs, func(a, b langStat) int {
			return int(b.count - a.count)
		})
		for _, item := range langs {
			message += fmt.Sprintf("    • %s: %d\n", item.lang, item.count)
		}
	}

	message += fmt.Sprintf("\n<b>👥 Group Chats:</b> %d\n", stats.TotalGroupChats)

	if len(groupChatsByLang) > 0 {
		message += "  Languages:\n"
		langs := make([]langStat, 0, len(groupChatsByLang))
		for k, v := range groupChatsByLang {
			langs = append(langs, langStat{lang: k, count: v})
		}
		slices.SortFunc(langs, func(a, b langStat) int {
			return int(b.count - a.count)
		})
		for _, item := range langs {
			message += fmt.Sprintf("    • %s: %d\n", item.lang, item.count)
		}
	}

	message += fmt.Sprintf("\n<b>📥 Downloads:</b> %d\n", stats.TotalDownloads)
	message += fmt.Sprintf("<b>💾 Total Size:</b> %.2f GB\n", sizeGB)

	return message, nil
}

func getStatsPeriodKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "📅 Daily",
					CallbackData: "admin:stats:1d",
				},
				{
					Text:         "📆 Weekly",
					CallbackData: "admin:stats:7d",
				},
			},
			{
				{
					Text:         "📊 Monthly",
					CallbackData: "admin:stats:30d",
				},
				{
					Text:         "♾️ Forever",
					CallbackData: "admin:stats:all",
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

