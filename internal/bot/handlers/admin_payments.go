package handlers

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/util"
	"github.com/jackc/pgx/v5/pgtype"
)

// AdminPaymentsHandler shows Donations / Premium submenu (month selection).
func AdminPaymentsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text := "💝 <b>To'lovlar statistikasi</b>\n\nDonations va Premium bo'yicha oylik hisobotlarni ko'ring."
	keyboard := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: "💝 Donations", CallbackData: "admin:payments:donate"}},
			{{Text: "⭐ Premium", CallbackData: "admin:payments:premium"}},
			{{Text: "⬅️ Admin Panelga Qaytish", CallbackData: "admin:panel"}},
		},
	}
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	_, _, _ = ctx.EffectiveMessage.EditText(bot, text, &gotgbot.EditMessageTextOpts{
		ReplyMarkup: &keyboard,
		ParseMode:   gotgbot.ParseModeHTML,
	})
	return nil
}

// AdminPaymentsDonateHandler shows month selector for donations.
func AdminPaymentsDonateHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	keyboard := getPaymentsMonthKeyboard("donate")
	text := "💝 <b>Donations</b>\n\nOy tanlang:"
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	_, _, _ = ctx.EffectiveMessage.EditText(bot, text, &gotgbot.EditMessageTextOpts{
		ReplyMarkup: &keyboard,
		ParseMode:   gotgbot.ParseModeHTML,
	})
	return nil
}

// AdminPaymentsPremiumHandler shows month selector for premium.
func AdminPaymentsPremiumHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	keyboard := getPaymentsMonthKeyboard("premium")
	text := "⭐ <b>Premium</b>\n\nOy tanlang:"
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	_, _, _ = ctx.EffectiveMessage.EditText(bot, text, &gotgbot.EditMessageTextOpts{
		ReplyMarkup: &keyboard,
		ParseMode:   gotgbot.ParseModeHTML,
	})
	return nil
}

func getPaymentsMonthKeyboard(typ string) gotgbot.InlineKeyboardMarkup {
	now := time.Now().UTC()
	var rows [][]gotgbot.InlineKeyboardButton
	for i := 0; i < 12; i++ {
		t := now.AddDate(0, -i, 0)
		label := t.Format("2006-01")
		rows = append(rows, []gotgbot.InlineKeyboardButton{{
			Text:         label,
			CallbackData: "admin:payments:" + typ + ":" + label,
		}})
	}
	rows = append(rows, []gotgbot.InlineKeyboardButton{{
		Text:         "⬅️ Orqaga",
		CallbackData: "admin:payments",
	}})
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

// AdminPaymentsDonateMonthHandler shows donations for the selected month.
func AdminPaymentsDonateMonthHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	data := ctx.CallbackQuery.Data
	// admin:payments:donate:2025-02
	parts := strings.Split(data, ":")
	if len(parts) != 4 {
		_, _ = ctx.CallbackQuery.Answer(bot, nil)
		return nil
	}
	monthStr := parts[3]
	start, end, err := parseMonthRange(monthStr)
	if err != nil {
		_, _ = ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Invalid month"})
		return nil
	}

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
			{{Text: "⬅️ Orqaga", CallbackData: "admin:payments:donate"}},
		},
	}
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	_, _, _ = ctx.EffectiveMessage.EditText(bot, text, &gotgbot.EditMessageTextOpts{
		ReplyMarkup: &keyboard,
		ParseMode:   gotgbot.ParseModeHTML,
	})
	return nil
}

// AdminPaymentsPremiumMonthHandler shows premium purchases for the selected month.
func AdminPaymentsPremiumMonthHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	data := ctx.CallbackQuery.Data
	parts := strings.Split(data, ":")
	if len(parts) != 4 {
		_, _ = ctx.CallbackQuery.Answer(bot, nil)
		return nil
	}
	monthStr := parts[3]
	start, end, err := parseMonthRange(monthStr)
	if err != nil {
		_, _ = ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Invalid month"})
		return nil
	}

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
			startStr = r.PremiumStart.Time.Format("02.01.2006 15:04")
		}
		if r.PremiumEnd.Valid {
			endStr = r.PremiumEnd.Time.Format("02.01.2006 15:04")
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
	text := fmt.Sprintf("⭐ <b>Premium</b> — %s\n\n<b>Jami: %d ta</b>\n\nUser ID | Stars | Start — End\n%s",
		monthStr, len(rows), strings.Join(lines, "\n"))
	keyboard := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: "⬅️ Orqaga", CallbackData: "admin:payments:premium"}},
		},
	}
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	_, _, _ = ctx.EffectiveMessage.EditText(bot, text, &gotgbot.EditMessageTextOpts{
		ReplyMarkup: &keyboard,
		ParseMode:   gotgbot.ParseModeHTML,
	})
	return nil
}

func parseMonthRange(monthStr string) (start, end time.Time, err error) {
	parts := strings.Split(monthStr, "-")
	if len(parts) != 2 {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid month")
	}
	year, _ := strconv.Atoi(parts[0])
	month, _ := strconv.Atoi(parts[1])
	if year < 2000 || year > 2100 || month < 1 || month > 12 {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid month")
	}
	start = time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	end = start.AddDate(0, 1, 0)
	return start, end, nil
}
