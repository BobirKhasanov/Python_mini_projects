package handlers

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/util"
	"github.com/jackc/pgx/v5/pgtype"
)

var adminTashkent *time.Location

func init() {
	var err error
	adminTashkent, err = time.LoadLocation("Asia/Tashkent")
	if err != nil {
		adminTashkent = time.UTC
	}
}

// AdminPaymentsHandler shows Donations / Premium submenu.
func AdminPaymentsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text := "💝 <b>To'lovlar statistikasi</b>\n\nDonations va Premium bo'yicha hisobotlarni ko'ring (joriy oy)."
	keyboard := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: "💝 Donations", CallbackData: "admin:payments:donate"}},
			{{Text: "⭐ Premium", CallbackData: "admin:payments:premium"}},
			{{Text: "⬅️ Admin Panelga Qaytish", CallbackData: "admin:panel"}},
		},
	}
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	_, _, _ = ctx.EffectiveMessage.EditText(bot, text, &gotgbot.EditMessageTextOpts{
		ReplyMarkup: keyboard,
		ParseMode:   gotgbot.ParseModeHTML,
	})
	return nil
}

// currentMonthRange returns start and end of current month in UTC.
func currentMonthRange() (start, end time.Time) {
	now := time.Now().UTC()
	start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	end = start.AddDate(0, 1, 0)
	return start, end
}

// AdminPaymentsDonateHandler shows donations for the current month.
func AdminPaymentsDonateHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	start, end := currentMonthRange()
	monthStr := start.Format("2006-01")

	rows, err := database.Q().GetDonationsByMonth(context.Background(), database.GetDonationsByMonthParams{
		StartTime: pgtype.Timestamptz{Time: start, Valid: true},
		EndTime:   pgtype.Timestamptz{Time: end, Valid: true},
	})
	if err != nil {
		_, _ = ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Xatolik", ShowAlert: true})
		return nil
	}

	var total int32
	var lines []string
	for _, r := range rows {
		total += r.AmountStars
		ts := ""
		if r.CreatedAt.Valid {
			ts = r.CreatedAt.Time.Format("02.01.2006 15:04")
		}
		lines = append(lines, fmt.Sprintf("• User <code>%d</code> — %d ⭐ — %s", r.UserID, r.AmountStars, ts))
	}
	const maxLines = 50
	if len(lines) > maxLines {
		lines = append(lines[:maxLines], fmt.Sprintf("... va yana %d ta", len(rows)-maxLines))
	}
	if len(lines) == 0 {
		lines = append(lines, "— Donations yo'q")
	}
	text := fmt.Sprintf("💝 <b>Donations</b> — %s\n\n<b>Jami: %d ⭐</b> (%d ta)\n\n%s",
		monthStr, total, len(rows), strings.Join(lines, "\n"))
	keyboard := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: "⬅️ Orqaga", CallbackData: "admin:payments"}},
		},
	}
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	_, _, _ = ctx.EffectiveMessage.EditText(bot, text, &gotgbot.EditMessageTextOpts{
		ReplyMarkup: keyboard,
		ParseMode:   gotgbot.ParseModeHTML,
	})
	return nil
}

// AdminPaymentsPremiumHandler shows premium purchases for the current month.
func AdminPaymentsPremiumHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	start, end := currentMonthRange()
	monthStr := start.Format("2006-01")

	rows, err := database.Q().GetPremiumByMonth(context.Background(), database.GetPremiumByMonthParams{
		StartTime: pgtype.Timestamptz{Time: start, Valid: true},
		EndTime:   pgtype.Timestamptz{Time: end, Valid: true},
	})
	if err != nil {
		_, _ = ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Xatolik", ShowAlert: true})
		return nil
	}

	var lines []string
	for _, r := range rows {
		startStr := ""
		endStr := ""
		if r.PremiumStart.Valid {
			startStr = r.PremiumStart.Time.In(adminTashkent).Format("02.01.2006 15:04")
		}
		if r.PremiumEnd.Valid {
			endStr = r.PremiumEnd.Time.In(adminTashkent).Format("02.01.2006 15:04")
		}
		lines = append(lines, fmt.Sprintf("• User <code>%d</code> — %d ⭐ — %s — %s", r.UserID, r.AmountStars, startStr, endStr))
	}
	const maxLines = 50
	if len(lines) > maxLines {
		lines = append(lines[:maxLines], fmt.Sprintf("... va yana %d ta", len(rows)-maxLines))
	}
	if len(lines) == 0 {
		lines = append(lines, "— Premium yo'q")
	}
	text := fmt.Sprintf("⭐ <b>Premium</b> — %s\n\n<b>Jami: %d ta</b> (Toshkent vaqti)\n\nUser ID | Stars | Start — End\n%s",
		monthStr, len(rows), strings.Join(lines, "\n"))
	keyboard := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: "⬅️ Orqaga", CallbackData: "admin:payments"}},
		},
	}
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	_, _, _ = ctx.EffectiveMessage.EditText(bot, text, &gotgbot.EditMessageTextOpts{
		ReplyMarkup: keyboard,
		ParseMode:   gotgbot.ParseModeHTML,
	})
	return nil
}
