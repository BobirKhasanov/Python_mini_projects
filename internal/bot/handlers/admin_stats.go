package handlers

import (
	"context"
	"fmt"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/util"
	"github.com/jackc/pgx/v5/pgtype"
)

// AdminStatsHandler shows statistics
func AdminStatsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}

	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text, err := formatStatsMessage("all")
	if err != nil {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Statistikani olishda xatolik",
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
	// Get stats for all time periods
	statsAll, err := database.Q().GetStats(
		context.Background(),
		pgtype.Timestamptz{
			Time:  time.Now().Add(-100 * 365 * 24 * time.Hour),
			Valid: true,
		},
	)
	if err != nil {
		return "", err
	}

	statsToday, _ := database.Q().GetStats(
		context.Background(),
		pgtype.Timestamptz{
			Time:  time.Now().Add(-24 * time.Hour),
			Valid: true,
		},
	)

	statsWeek, _ := database.Q().GetStats(
		context.Background(),
		pgtype.Timestamptz{
			Time:  time.Now().Add(-7 * 24 * time.Hour),
			Valid: true,
		},
	)

	statsMonth, _ := database.Q().GetStats(
		context.Background(),
		pgtype.Timestamptz{
			Time:  time.Now().Add(-30 * 24 * time.Hour),
			Valid: true,
		},
	)

	totalUsers := statsAll.TotalPrivateChats + statsAll.TotalGroupChats
	todayUsers := statsToday.TotalPrivateChats + statsToday.TotalGroupChats
	weekUsers := statsWeek.TotalPrivateChats + statsWeek.TotalGroupChats
	monthUsers := statsMonth.TotalPrivateChats + statsMonth.TotalGroupChats
	sizeGB := float64(statsAll.TotalDownloadsSize) / (1024 * 1024 * 1024)

	message := fmt.Sprintf(`👥 <b>Jami Foydalanuvchilar:</b> %d
  • Foydalanuvchilar: %d
  • Guruhlar: %d
  • Bugun: %d
  • Ohirgi Xafta: %d
  • Ohirgi oy: %d
  • Jami: %d

📥 <b>Yuklab Olishlar:</b> %d
💾 <b>Jami Hajm:</b> %.2f GB`,
		totalUsers,
		statsAll.TotalPrivateChats,
		statsAll.TotalGroupChats,
		todayUsers,
		weekUsers,
		monthUsers,
		totalUsers,
		statsAll.TotalDownloads,
		sizeGB,
	)

	return message, nil
}

func getStatsPeriodKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "🔄 Yangilash",
					CallbackData: "admin:stats",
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

