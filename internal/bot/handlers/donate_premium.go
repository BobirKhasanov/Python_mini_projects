package handlers

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/localization"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/util"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

const (
	premiumStarsAmount   = 50
	premiumDurationDays  = 30
	payloadPrefixPremium = "premium:"
	payloadPrefixDonate  = "donate:"
)

var tashkent *time.Location

func init() {
	var err error
	tashkent, err = time.LoadLocation("Asia/Tashkent")
	if err != nil {
		tashkent = time.UTC
	}
}

// premiumUntilTashkent returns the premium expiry instant: midnight Tashkent on the day that is premiumDurationDays from now (Uzbekistan/Tashkent time).
func premiumUntilTashkent() time.Time {
	nowInTashkent := time.Now().In(tashkent)
	expiryDate := nowInTashkent.AddDate(0, 0, premiumDurationDays)
	return time.Date(expiryDate.Year(), expiryDate.Month(), expiryDate.Day(), 0, 0, 0, 0, tashkent)
}

// donateAmounts are the preset Star amounts for donate buttons.
var donateAmounts = []int{1, 5, 10, 25, 50, 100, 250, 500, 1000, 10000}

// donorDisplayName returns the user's Telegram profile display name (e.g. "FirstName (@username)" or "FirstName LastName").
// Prefers from, falls back to effectiveUser if from is nil.
func donorDisplayName(from, effectiveUser *gotgbot.User) string {
	u := from
	if u == nil {
		u = effectiveUser
	}
	if u == nil {
		return ""
	}
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if name == "" {
		name = "User"
	}
	if u.Username != "" {
		return name + " (@" + u.Username + ")"
	}
	return name
}

// PremiumHandler handles /premium — shows premium benefits and sends invoice for 99 Stars.
func PremiumHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveChat == nil || ctx.EffectiveChat.Type != gotgbot.ChatTypePrivate {
		return nil
	}
	chat, err := util.ChatFromContext(ctx)
	if err != nil {
		return err
	}
	chatID := chat.ChatID
	localizer := localization.New(chat.Language)

	// Check if already premium (premium_until stored as UTC)
	premiumUntil, err := database.Q().GetPremiumUntil(context.Background(), chatID)
	if err == nil && premiumUntil.Valid && premiumUntil.Time.After(time.Now()) {
		msg := localizer.T(&i18n.LocalizeConfig{MessageID: localization.AlreadyPremium.ID})
		_, _ = bot.SendMessage(chatID, msg, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML})
		return nil
	}

	title := localizer.T(&i18n.LocalizeConfig{MessageID: localization.PremiumTitle.ID})
	b1 := localizer.T(&i18n.LocalizeConfig{MessageID: localization.PremiumBenefit1.ID})
	b2 := localizer.T(&i18n.LocalizeConfig{MessageID: localization.PremiumBenefit2.ID})
	b3 := localizer.T(&i18n.LocalizeConfig{MessageID: localization.PremiumBenefit3.ID})
	enjoy := localizer.T(&i18n.LocalizeConfig{MessageID: localization.PremiumEnjoy.ID})

	text := fmt.Sprintf("%s\n\n%s\n%s\n%s\n\n%s", title, b1, b2, b3, enjoy)
	_, err = bot.SendMessage(chatID, text, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML})
	if err != nil {
		logger.L.Warnf("failed to send premium message: %v", err)
		return err
	}

	// Send invoice (Telegram Stars — currency XTR, no provider_token)
	payload := payloadPrefixPremium + strconv.FormatInt(chatID, 10)
	buttonLabel := localizer.T(&i18n.LocalizeConfig{MessageID: localization.PremiumButton.ID})
	if err := sendStarsInvoice(bot, chatID, "Premium 1 month", "50 Stars — 1 month", payload, premiumStarsAmount, buttonLabel); err != nil {
		logger.L.Warnf("failed to send premium invoice: %v", err)
		_, _ = bot.SendMessage(chatID, localizer.T(&i18n.LocalizeConfig{MessageID: localization.ErrorMessage.ID}), nil)
		return err
	}
	return nil
}

// DonateHandler handles /donate — shows donate message and amount buttons (1, 5, 10, 25, 50, 100, 250, 500, 1000, 10000 Stars).
func DonateHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveChat == nil || ctx.EffectiveChat.Type != gotgbot.ChatTypePrivate {
		return nil
	}
	chat, err := util.ChatFromContext(ctx)
	if err != nil {
		return err
	}
	chatID := chat.ChatID
	localizer := localization.New(chat.Language)

	msg := localizer.T(&i18n.LocalizeConfig{MessageID: localization.DonateMessage.ID})
	if top, err := database.Q().GetTopDonators(context.Background()); err == nil && len(top) > 0 {
		title := localizer.T(&i18n.LocalizeConfig{MessageID: localization.TopDonatorsTitle.ID})
		var lines []string
		for i, row := range top {
			display := row.DonorName
			if display == "" {
				display = fmt.Sprintf("User#%d", row.UserID)
			}
			lines = append(lines, fmt.Sprintf("%d. %s — %d ⭐", i+1, html.EscapeString(display), row.TotalStars))
		}
		msg = msg + "\n\n" + title + "\n" + strings.Join(lines, "\n")
	}
	keyboard := buildDonateAmountKeyboard()
	_, err = bot.SendMessage(chatID, msg, &gotgbot.SendMessageOpts{
		ParseMode:   gotgbot.ParseModeHTML,
		ReplyMarkup: keyboard,
	})
	return err
}

// buildDonateAmountKeyboard returns inline buttons for donate amounts (1, 5, 10, 25, 50, 100, 250, 500, 1000, 10000).
func buildDonateAmountKeyboard() gotgbot.InlineKeyboardMarkup {
	const perRow = 5
	var rows [][]gotgbot.InlineKeyboardButton
	var row []gotgbot.InlineKeyboardButton
	for _, amount := range donateAmounts {
		row = append(row, gotgbot.InlineKeyboardButton{
			Text:         fmt.Sprintf("⭐ %d", amount),
			CallbackData: "donate:" + strconv.Itoa(amount),
		})
		if len(row) == perRow {
			rows = append(rows, row)
			row = nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

// DonateAmountHandler handles callback "donate:AMOUNT" — sends invoice for the chosen Stars amount.
func DonateAmountHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.CallbackQuery == nil || ctx.EffectiveChat == nil {
		return nil
	}
	data := ctx.CallbackQuery.Data
	prefix := payloadPrefixDonate
	if !strings.HasPrefix(data, prefix) {
		return nil
	}
	amountStr := strings.TrimPrefix(data, prefix)
	amount, err := strconv.Atoi(amountStr)
	if err != nil || amount < 1 || amount > 10000 {
		_, _ = ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Invalid amount"})
		return nil
	}
	chatID := ctx.EffectiveChat.Id
	_, _ = ctx.CallbackQuery.Answer(bot, nil)

	payload := payloadPrefixDonate + strconv.FormatInt(chatID, 10)
	label := fmt.Sprintf("⭐ %d", amount)
	if err := sendStarsInvoice(bot, chatID, "Donate", fmt.Sprintf("%d Stars — support the bot", amount), payload, amount, label); err != nil {
		logger.L.Warnf("failed to send donate invoice: %v", err)
		chat, _ := util.ChatFromContext(ctx)
		lang := "en"
		if chat != nil && chat.Language != "" && chat.Language != "XX" {
			lang = chat.Language
		}
		localizer := localization.New(lang)
		_, _ = bot.SendMessage(chatID, localizer.T(&i18n.LocalizeConfig{MessageID: localization.ErrorMessage.ID}), nil)
		return err
	}
	return nil
}

// sendStarsInvoice sends an invoice for Telegram Stars (XTR). provider_token is omitted for Stars.
func sendStarsInvoice(bot *gotgbot.Bot, chatID int64, title, description, payload string, amount int, label string) error {
	params := map[string]any{
		"chat_id":     chatID,
		"title":       title,
		"description": description,
		"payload":     payload,
		"currency":    "XTR",
		"prices":      []map[string]any{{"label": label, "amount": amount}},
	}
	_, err := bot.Request("sendInvoice", params, nil)
	return err
}

// PreCheckoutHandler answers pre-checkout queries (required for payments to complete).
func PreCheckoutHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.PreCheckoutQuery == nil {
		return nil
	}
	_, err := bot.AnswerPreCheckoutQuery(ctx.PreCheckoutQuery.Id, true, nil)
	if err != nil {
		logger.L.Warnf("answer pre-checkout failed: %v", err)
	}
	return err
}

// SuccessfulPaymentFilter returns true when the message contains a successful payment.
func SuccessfulPaymentFilter(msg *gotgbot.Message) bool {
	return msg != nil && msg.SuccessfulPayment != nil
}

// SuccessfulPaymentHandler handles message with successful_payment (premium or donate).
func SuccessfulPaymentHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.Message == nil || ctx.Message.SuccessfulPayment == nil {
		return nil
	}
	payment := ctx.Message.SuccessfulPayment
	payload := payment.InvoicePayload
	chatID := ctx.EffectiveChat.Id
	userID := chatID
	if ctx.Message.From != nil {
		userID = ctx.Message.From.Id
	} else if ctx.EffectiveUser != nil {
		userID = ctx.EffectiveUser.Id
	}
	amountStars := int32(payment.TotalAmount)

	chat, _ := util.ChatFromContext(ctx)
	lang := "en"
	if chat != nil && chat.Language != "" && chat.Language != "XX" {
		lang = chat.Language
	}
	localizer := localization.New(lang)

	switch {
	case strings.HasPrefix(payload, payloadPrefixPremium):
		// payload is "premium:<chat_id>"; expiry and renewal in Uzbekistan (Tashkent) time
		nowTashkent := time.Now().In(tashkent)
		until := premiumUntilTashkent()
		err := database.Q().SetPremiumUntil(context.Background(), database.SetPremiumUntilParams{
			ChatID:       chatID,
			PremiumUntil: pgtype.Timestamptz{Time: until, Valid: true},
		})
		if err != nil {
			logger.L.Warnf("set premium_until failed: %v", err)
			_, _ = bot.SendMessage(chatID, localization.ErrorMessage.Other, nil)
			return nil
		}
		_, _ = database.Q().InsertPaymentLog(context.Background(), database.InsertPaymentLogParams{
			ChatID:       chatID,
			UserID:       userID,
			Type:         "premium",
			AmountStars:  amountStars,
			PremiumStart: pgtype.Timestamptz{Time: nowTashkent, Valid: true},
			PremiumEnd:   pgtype.Timestamptz{Time: until, Valid: true},
			DonorName:    pgtype.Text{},
		})
		msg := localizer.T(&i18n.LocalizeConfig{MessageID: localization.ThankYouPremium.ID})
		_, _ = bot.SendMessage(chatID, msg, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML})
		go ResumeGatedDownload(bot, chatID)
	case strings.HasPrefix(payload, payloadPrefixDonate):
		donorName := donorDisplayName(ctx.Message.From, ctx.EffectiveUser)
		_, _ = database.Q().InsertPaymentLog(context.Background(), database.InsertPaymentLogParams{
			ChatID:      chatID,
			UserID:      userID,
			Type:        "donate",
			AmountStars: amountStars,
			DonorName:   pgtype.Text{String: donorName, Valid: donorName != ""},
		})
		msg := localizer.T(&i18n.LocalizeConfig{MessageID: localization.ThankYouDonate.ID})
		_, _ = bot.SendMessage(chatID, msg, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML})
	default:
		logger.L.Debugf("unknown payment payload: %s", payload)
	}
	return nil
}
