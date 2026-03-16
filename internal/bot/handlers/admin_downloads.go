package handlers

import (
	"context"
	"fmt"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/statistics"
	"github.com/govdbot/govd/internal/util"
	"github.com/jackc/pgx/v5/pgtype"
)

// AdminDownloadsHandler shows downloads statistics (videos + songs) and platform breakdown.
func AdminDownloadsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text, err := formatDownloadsMessage()
	if err != nil {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Yuklab olish statistikasi xatolik tufayli olinmadi",
			ShowAlert: true,
		})
		return nil
	}

	keyboard := getAdminBackKeyboard()

	ctx.CallbackQuery.Answer(bot, nil)
	_, _, err = ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:   gotgbot.ParseModeHTML,
		},
	)
	return err
}

func formatDownloadsMessage() (string, error) {
	now := time.Now()
	ctx := context.Background()

	// All‑time stats
	statsAll, err := database.Q().GetStats(ctx, pgtype.Timestamptz{
		Time:  now.Add(-100 * 365 * 24 * time.Hour),
		Valid: true,
	})
	if err != nil {
		return "", err
	}

	// By period (downloads only)
	dayAgo := now.Add(-24 * time.Hour)
	weekAgo := now.Add(-7 * 24 * time.Hour)
	monthAgo := now.Add(-30 * 24 * time.Hour)
	yearAgo := now.AddDate(-1, 0, 0)

	statsDay, _ := database.Q().GetStats(ctx, pgtype.Timestamptz{Time: dayAgo, Valid: true})
	statsWeek, _ := database.Q().GetStats(ctx, pgtype.Timestamptz{Time: weekAgo, Valid: true})
	statsMonth, _ := database.Q().GetStats(ctx, pgtype.Timestamptz{Time: monthAgo, Valid: true})
	statsYear, _ := database.Q().GetStats(ctx, pgtype.Timestamptz{Time: yearAgo, Valid: true})

	// Music statistics (songs downloaded – all time)
	musicStats := statistics.GetMusicStatistics()

	// Downloads by extractor/source (all time) – platforms
	downloadsBySource, _ := database.Q().GetDownloadStatsBySource(ctx, pgtype.Timestamptz{
		Time:  now.Add(-100 * 365 * 24 * time.Hour),
		Valid: true,
	})

	const maxSources = 10
	platformLines := ""
	for i, row := range downloadsBySource {
		if i >= maxSources {
			break
		}
		name := formatExtractorDisplayName(row.ExtractorID)
		platformLines += fmt.Sprintf("  • %s: %d\n", name, row.TotalDownloads)
	}

	if platformLines == "" {
		platformLines = "  • Ma'lumot yo'q\n"
	}

	text := fmt.Sprintf(`📥 <b>Yuklab Olishlar Statistikasi</b>

📺 <b>Yuklab olingan videolar (hammasi bo'yicha):</b>
  • Oxirgi 24 soat: %d
  • Oxirgi 7 kun: %d
  • Oxirgi 30 kun: %d
  • Oxirgi 1 yil: %d
  • Jami: %d

🎵 <b>Yuklab olingan qo'shiqlar:</b>
  • Jami yuklab olingan qo'shiqlar: %d

📱 <b>Platforma bo'yicha yuklab olishlar (jami):</b>
%s`,
		statsDay.TotalDownloads,
		statsWeek.TotalDownloads,
		statsMonth.TotalDownloads,
		statsYear.TotalDownloads,
		statsAll.TotalDownloads,
		musicStats.SongsDownloaded,
		platformLines,
	)

	return text, nil
}

