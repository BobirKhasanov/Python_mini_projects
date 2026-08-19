package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/extractors"
	"github.com/govdbot/govd/internal/statistics"
	"github.com/govdbot/govd/internal/util"
	"github.com/jackc/pgx/v5/pgtype"
)

var rigaLocation *time.Location

func init() {
	var err error
	rigaLocation, err = time.LoadLocation("Europe/Riga")
	if err != nil {
		// Fallback to UTC if Riga timezone cannot be loaded
		rigaLocation = time.UTC
	}
}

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
	msg, isEdited, err := ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:   gotgbot.ParseModeHTML,
		},
	)
	if err != nil {
		return err
	}

	// Store message ID and chat ID for auto-update
	if msg != nil && isEdited {
		statsMessageID = msg.MessageId
		statsChatID = msg.GetChat().Id

		// Start auto-update if not already running
		if statsUpdateTicker == nil {
			startStatsAutoUpdate(bot)
		}
	}

	return nil
}

var (
	statsMessageID    int64
	statsChatID       int64
	statsUpdateTicker *time.Ticker
	statsUpdateStop   chan struct{}
)

// startStatsAutoUpdate starts the auto-update mechanism for stats
func startStatsAutoUpdate(bot *gotgbot.Bot) {
	if statsUpdateTicker != nil {
		return // Already running
	}

	statsUpdateTicker = time.NewTicker(5 * time.Second) // Update every 5 seconds
	statsUpdateStop = make(chan struct{})

	go func() {
		for {
			select {
			case <-statsUpdateTicker.C:
				if statsMessageID != 0 && statsChatID != 0 {
					text, err := formatStatsMessage("all")
					if err != nil {
						continue
					}

					keyboard := getStatsPeriodKeyboard()
					bot.EditMessageText(
						text,
						&gotgbot.EditMessageTextOpts{
							ChatId:      statsChatID,
							MessageId:   statsMessageID,
							ReplyMarkup: keyboard,
							ParseMode:   gotgbot.ParseModeHTML,
						},
					)
				}
			case <-statsUpdateStop:
				return
			}
		}
	}()
}

// stopStatsAutoUpdate stops the auto-update mechanism for stats
func stopStatsAutoUpdate() {
	if statsUpdateTicker != nil {
		statsUpdateTicker.Stop()
		statsUpdateTicker = nil
	}
	if statsUpdateStop != nil {
		close(statsUpdateStop)
		statsUpdateStop = nil
	}
	statsMessageID = 0
	statsChatID = 0
}

func formatStatsMessage(period string) (string, error) {
	// Get current time in Riga/Latvia timezone
	nowInRiga := time.Now().In(rigaLocation)

	ctx := context.Background()

	// Get stats for all time periods
	statsAll, err := database.Q().GetStats(ctx, pgtype.Timestamptz{
		Time:  time.Now().Add(-100 * 365 * 24 * time.Hour),
		Valid: true,
	})
	if err != nil {
		return "", err
	}

	// Calculate "Today" - start of today in Riga timezone
	todayStart := time.Date(nowInRiga.Year(), nowInRiga.Month(), nowInRiga.Day(), 0, 0, 0, 0, rigaLocation)
	statsToday, _ := database.Q().GetStats(ctx, pgtype.Timestamptz{
		Time:  todayStart,
		Valid: true,
	})

	// Calculate "Last Week" - 7 days ago from now in Riga timezone
	weekAgo := nowInRiga.Add(-7 * 24 * time.Hour)
	statsWeek, _ := database.Q().GetStats(ctx, pgtype.Timestamptz{
		Time:  weekAgo,
		Valid: true,
	})

	// Calculate "Last Month" - 30 days ago from now in Riga timezone
	monthAgo := nowInRiga.Add(-30 * 24 * time.Hour)
	statsMonth, _ := database.Q().GetStats(ctx, pgtype.Timestamptz{
		Time:  monthAgo,
		Valid: true,
	})

	totalUsers := statsAll.TotalPrivateChats + statsAll.TotalGroupChats
	todayUsers := statsToday.TotalPrivateChats + statsToday.TotalGroupChats
	weekUsers := statsWeek.TotalPrivateChats + statsWeek.TotalGroupChats
	monthUsers := statsMonth.TotalPrivateChats + statsMonth.TotalGroupChats
	sizeGB := float64(statsAll.TotalDownloadsSize) / (1024 * 1024 * 1024)

	// Downloads by period (videos)
	dayAgo := nowInRiga.Add(-24 * time.Hour)
	yearAgo := nowInRiga.AddDate(-1, 0, 0)

	statsDayDownloads, _ := database.Q().GetStats(ctx, pgtype.Timestamptz{Time: dayAgo, Valid: true})
	// For week/month we can reuse statsWeek/statsMonth (same GetStats query)
	statsWeekDownloads := statsWeek
	statsMonthDownloads := statsMonth
	statsYearDownloads, _ := database.Q().GetStats(ctx, pgtype.Timestamptz{Time: yearAgo, Valid: true})

	// Music statistics (songs downloaded – all time)
	musicStats := statistics.GetMusicStatistics()

	// Downloads by extractor/source (all time) – platforms
	downloadsBySource, _ := database.Q().GetDownloadStatsBySource(ctx, pgtype.Timestamptz{
		Time:  time.Now().Add(-100 * 365 * 24 * time.Hour),
		Valid: true,
	})

	const maxSources = 10
	var platformLines []string
	for i, row := range downloadsBySource {
		if i >= maxSources {
			break
		}
		name := formatExtractorDisplayName(row.ExtractorID)
		platformLines = append(platformLines, fmt.Sprintf("  • %s: %d", name, row.TotalDownloads))
	}
	platformBlock := "  • Ma'lumot yo'q"
	if len(platformLines) > 0 {
		platformBlock = strings.Join(platformLines, "\n")
	}

	// Get auto-send ad statistics (show 0 when no autosend ad is configured)
	autosendStats := statistics.GetAutoSendAdStatistics()
	ad, _ := database.Q().GetAutoSendAd(ctx)
	hasAutosendAd := ad.IsActive && ((ad.TextContent.Valid && ad.TextContent.String != "") ||
		(ad.MediaType.Valid && ad.MediaType.String != "none" && ad.MediaFileID.Valid && ad.MediaFileID.String != ""))
	if !hasAutosendAd {
		autosendStats = statistics.AutoSendAdStatistics{}
	}

	adGateToday, _ := database.Q().CountAdGateEventsSince(ctx, pgtype.Timestamptz{Time: todayStart, Valid: true})
	adGateWeek, _ := database.Q().CountAdGateEventsSince(ctx, pgtype.Timestamptz{Time: weekAgo, Valid: true})
	adGateMonth, _ := database.Q().CountAdGateEventsSince(ctx, pgtype.Timestamptz{Time: monthAgo, Valid: true})
	adGateYear, _ := database.Q().CountAdGateEventsSince(ctx, pgtype.Timestamptz{Time: yearAgo, Valid: true})
	adGateAll, _ := database.Q().CountAdGateEventsSince(ctx, pgtype.Timestamptz{
		Time:  time.Now().Add(-100 * 365 * 24 * time.Hour),
		Valid: true,
	})

	byLang := buildUsersByLanguage(statsAll.PrivateChatsByLanguage, statsAll.GroupChatsByLanguage)
	langLine := ""
	if byLang != "" {
		langLine = "\n  • Til bo'yicha: " + byLang
	}

	message := fmt.Sprintf(`👥 <b>Jami Foydalanuvchilar:</b> %d
  • Foydalanuvchilar: %d
  • Guruhlar: %d
  • Bugun: %d
  • Ohirgi Xafta: %d
  • Ohirgi oy: %d
  • Jami: %d%s

📥 <b>Yuklab Olishlar:</b>
  • Oxirgi 24 soat: %d
  • Oxirgi 7 kun: %d
  • Oxirgi 30 kun: %d
  • Oxirgi 1 yil: %d
  • Jami: %d
  • Yuklab olingan qo'shiqlar (jami): %d
💾 <b>Jami Hajm:</b> %.2f GB

📱 <b>Platforma bo'yicha yuklab olishlar (jami):</b>
%s

📺 <b>Watch Ad statistika:</b>
  • Reklama ko'rish tugmasi:
    • Bugun: %d
    • Oxirgi 7 kun: %d
    • Oxirgi 30 kun: %d
    • Oxirgi 1 yil: %d
    • Jami: %d
  • Mukofot berilgan:
    • Bugun: %d
    • Oxirgi 7 kun: %d
    • Oxirgi 30 kun: %d
    • Oxirgi 1 yil: %d
    • Jami: %d

📢 <b>Avtomatik Reklama Statistika:</b>
  • Yuborilgan reklamalar (jami): %d
  • Bugun yuborilgan: %d
  • Ohirgi haftada yuborilgan: %d
  • Ohirgi oyda yuborilgan: %d
  • Muvaffaqiyatsiz yuborishlar: %d`,
		totalUsers,
		statsAll.TotalPrivateChats,
		statsAll.TotalGroupChats,
		todayUsers,
		weekUsers,
		monthUsers,
		totalUsers,
		langLine,
		statsDayDownloads.TotalDownloads,
		statsWeekDownloads.TotalDownloads,
		statsMonthDownloads.TotalDownloads,
		statsYearDownloads.TotalDownloads,
		statsAll.TotalDownloads,
		musicStats.SongsDownloaded,
		sizeGB,
		platformBlock,
		adGateToday.WatchClicks,
		adGateWeek.WatchClicks,
		adGateMonth.WatchClicks,
		adGateYear.WatchClicks,
		adGateAll.WatchClicks,
		adGateToday.Rewards,
		adGateWeek.Rewards,
		adGateMonth.Rewards,
		adGateYear.Rewards,
		adGateAll.Rewards,
		autosendStats.AdsSent,
		autosendStats.AdsSentToday,
		autosendStats.AdsSentWeek,
		autosendStats.AdsSentMonth,
		autosendStats.AdsFailed,
	)

	return message, nil
}

// buildUsersByLanguage merges private and group chats by language from GetStats JSONB and returns a string like "uz 500, ru 100".
func buildUsersByLanguage(privateJSON, groupJSON []byte) string {
	parse := func(b []byte) map[string]int64 {
		if len(b) == 0 {
			return nil
		}
		var m map[string]interface{}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil
		}
		out := make(map[string]int64)
		for k, v := range m {
			switch n := v.(type) {
			case float64:
				out[k] = int64(n)
			case int64:
				out[k] = n
			}
		}
		return out
	}
	combined := make(map[string]int64)
	for lang, c := range parse(privateJSON) {
		combined[lang] += c
	}
	for lang, c := range parse(groupJSON) {
		combined[lang] += c
	}
	if len(combined) == 0 {
		return ""
	}
	langs := make([]string, 0, len(combined))
	for k := range combined {
		langs = append(langs, k)
	}
	sort.Strings(langs)
	var parts []string
	for _, lang := range langs {
		// Exclude empty/unknown language (XX or blank)
		if lang == "" || strings.EqualFold(lang, "xx") {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %d", lang, combined[lang]))
	}
	return strings.Join(parts, ", ")
}

// formatExtractorDisplayName maps an extractor ID to a human-readable display name.
func formatExtractorDisplayName(id string) string {
	for _, e := range extractors.Extractors {
		if e.ID == id {
			if e.DisplayName != "" {
				return e.DisplayName
			}
			break
		}
	}
	// Fallback to ID if no extractor found
	return id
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
