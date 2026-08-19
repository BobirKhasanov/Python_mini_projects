package handlers

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/localization"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/util"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

const (
	adminPremiumWaitAdd    = "add"
	adminPremiumWaitRemove = "remove"
)

var (
	adminPremiumWait  = make(map[int64]string)
	adminPremiumMutex sync.Mutex
)

func clearAdminPremiumWait(adminID int64) {
	adminPremiumMutex.Lock()
	delete(adminPremiumWait, adminID)
	adminPremiumMutex.Unlock()
}

func setAdminPremiumWait(adminID int64, action string) {
	adminPremiumMutex.Lock()
	adminPremiumWait[adminID] = action
	adminPremiumMutex.Unlock()
}

func getAdminPremiumWait(adminID int64) (string, bool) {
	adminPremiumMutex.Lock()
	action, ok := adminPremiumWait[adminID]
	adminPremiumMutex.Unlock()
	return action, ok
}

func adminPremiumKeyboard(users []database.ListActivePremiumUsersRow) gotgbot.InlineKeyboardMarkup {
	rows := [][]gotgbot.InlineKeyboardButton{
		{{Text: "➕ Premium qo'shish", CallbackData: "admin:premium:add"}},
		{{Text: "➖ ID orqali olib tashlash", CallbackData: "admin:premium:remove"}},
	}
	const maxRevokeButtons = 20
	for i, user := range users {
		if i >= maxRevokeButtons {
			break
		}
		until := ""
		if user.PremiumUntil.Valid {
			until = " · " + user.PremiumUntil.Time.In(tashkent).Format("02.01")
		}
		rows = append(rows, []gotgbot.InlineKeyboardButton{{
			Text:         fmt.Sprintf("❌ %d%s", user.ChatID, until),
			CallbackData: fmt.Sprintf("admin:premium:revoke:%d", user.ChatID),
		}})
	}
	rows = append(rows,
		[]gotgbot.InlineKeyboardButton{{Text: "🔄 Yangilash", CallbackData: "admin:premium"}},
		[]gotgbot.InlineKeyboardButton{{Text: "⬅️ Admin Panelga Qaytish", CallbackData: "admin:panel"}},
	)
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func adminPremiumWaitKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: "⬅️ Bekor qilish", CallbackData: "admin:premium"}},
		},
	}
}

func loadActivePremiumUsers() (int64, []database.ListActivePremiumUsersRow) {
	ctx := context.Background()
	count, err := database.Q().CountActivePremiumUsers(ctx)
	if err != nil {
		logger.L.Warnf("admin premium: count failed: %v", err)
		count = 0
	}
	rows, err := database.Q().ListActivePremiumUsers(ctx)
	if err != nil {
		logger.L.Warnf("admin premium: list failed: %v", err)
		rows = nil
	}
	return count, rows
}

func formatAdminPremiumList() (string, gotgbot.InlineKeyboardMarkup) {
	count, rows := loadActivePremiumUsers()
	var lines []string
	for _, row := range rows {
		until := "—"
		if row.PremiumUntil.Valid {
			until = row.PremiumUntil.Time.In(tashkent).Format("02.01.2006")
		}
		lines = append(lines, fmt.Sprintf("• <code>%d</code> — %s", row.ChatID, until))
	}
	if len(lines) == 0 {
		lines = append(lines, "— Faol premium yo'q")
	} else if count > int64(len(rows)) {
		lines = append(lines, fmt.Sprintf("... va yana %d ta", count-int64(len(rows))))
	}

	text := fmt.Sprintf(`⭐ <b>Premium foydalanuvchilar</b>

Faol: <b>%d</b> (Toshkent vaqti)
Muddati: 30 kun

%s

Ro'yxatdagi ❌ tugmasini bosing yoki ID yuboring.`,
		count, strings.Join(lines, "\n"))
	return text, adminPremiumKeyboard(rows)
}

func renderAdminPremium(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveUser != nil {
		clearAdminPremiumWait(ctx.EffectiveUser.Id)
	}
	text, markup := formatAdminPremiumList()
	if ctx.CallbackQuery != nil {
		_, _ = ctx.CallbackQuery.Answer(bot, nil)
		_, _, err := ctx.EffectiveMessage.EditText(bot, text, &gotgbot.EditMessageTextOpts{
			ParseMode:   gotgbot.ParseModeHTML,
			ReplyMarkup: markup,
		})
		if err != nil && !strings.Contains(strings.ToLower(err.Error()), "message is not modified") {
			return err
		}
		return nil
	}
	_, err := ctx.EffectiveMessage.Reply(bot, text, &gotgbot.SendMessageOpts{
		ParseMode:   gotgbot.ParseModeHTML,
		ReplyMarkup: markup,
	})
	return err
}

func AdminPremiumHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	return renderAdminPremium(bot, ctx)
}

func AdminPremiumAddHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.CallbackQuery == nil || ctx.EffectiveUser == nil {
		return ext.EndGroups
	}
	setAdminPremiumWait(ctx.EffectiveUser.Id, adminPremiumWaitAdd)
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	_, _, _ = ctx.EffectiveMessage.EditText(bot,
		`➕ <b>Premium qo'shish</b>

Foydalanuvchining Telegram ID sini yuboring (masalan: <code>123456789</code>).

30 kunlik premium beriladi. Allaqachon premium bo'lsa, muddat yana 30 kunga uzaytiriladi.

Bekor qilish: /cancel`,
		&gotgbot.EditMessageTextOpts{
			ParseMode:   gotgbot.ParseModeHTML,
			ReplyMarkup: adminPremiumWaitKeyboard(),
		},
	)
	return nil
}

func AdminPremiumRemoveHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.CallbackQuery == nil || ctx.EffectiveUser == nil {
		return ext.EndGroups
	}
	setAdminPremiumWait(ctx.EffectiveUser.Id, adminPremiumWaitRemove)
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	_, _, _ = ctx.EffectiveMessage.EditText(bot,
		`➖ <b>Premium olib tashlash</b>

Foydalanuvchining Telegram ID sini yuboring (masalan: <code>123456789</code>).

Bekor qilish: /cancel`,
		&gotgbot.EditMessageTextOpts{
			ParseMode:   gotgbot.ParseModeHTML,
			ReplyMarkup: adminPremiumWaitKeyboard(),
		},
	)
	return nil
}

func AdminPremiumRevokeCallbackHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	raw := strings.TrimPrefix(ctx.CallbackQuery.Data, "admin:premium:revoke:")
	userID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || userID <= 0 {
		_, _ = ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Noto'g'ri ID",
			ShowAlert: true,
		})
		return nil
	}
	hadPremium, err := adminRevokePremium(userID)
	if err != nil {
		logger.L.Warnf("admin premium: revoke callback %d failed: %v", userID, err)
		_, _ = ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Olib tashlab bo'lmadi",
			ShowAlert: true,
		})
		return nil
	}
	text := "✅ Premium olib tashlandi"
	if !hadPremium {
		text = "Bu foydalanuvchida faol premium yo'q edi"
	}
	_, _ = ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: text})
	if ctx.EffectiveUser != nil {
		clearAdminPremiumWait(ctx.EffectiveUser.Id)
	}
	list, markup := formatAdminPremiumList()
	_, _, err = ctx.EffectiveMessage.EditText(bot, list, &gotgbot.EditMessageTextOpts{
		ParseMode:   gotgbot.ParseModeHTML,
		ReplyMarkup: markup,
	})
	if err != nil && !strings.Contains(strings.ToLower(err.Error()), "message is not modified") {
		return err
	}
	return nil
}

func HandleAdminPremiumInput(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.Message == nil || ctx.EffectiveUser == nil {
		return ext.ContinueGroups
	}
	adminID := ctx.EffectiveUser.Id
	action, waiting := getAdminPremiumWait(adminID)
	if !waiting {
		return ext.ContinueGroups
	}

	text := strings.TrimSpace(ctx.EffectiveMessage.Text)
	if strings.HasPrefix(text, "/cancel") {
		clearAdminPremiumWait(adminID)
		list, markup := formatAdminPremiumList()
		_, _ = ctx.EffectiveMessage.Reply(bot, "Bekor qilindi.\n\n"+list, &gotgbot.SendMessageOpts{
			ParseMode:   gotgbot.ParseModeHTML,
			ReplyMarkup: markup,
		})
		return ext.EndGroups
	}
	if strings.HasPrefix(text, "/") {
		return ext.ContinueGroups
	}

	userID, err := parseTelegramUserID(text)
	if err != nil {
		_, _ = ctx.EffectiveMessage.Reply(bot, "Noto'g'ri ID. Musbat son yuboring yoki /cancel.", nil)
		return ext.EndGroups
	}

	switch action {
	case adminPremiumWaitAdd:
		until, err := adminGrantPremium(bot, userID)
		if err != nil {
			logger.L.Warnf("admin premium: grant %d failed: %v", userID, err)
			_, _ = ctx.EffectiveMessage.Reply(bot, "❌ Premium qo'shib bo'lmadi: "+err.Error(), nil)
			return ext.EndGroups
		}
		clearAdminPremiumWait(adminID)
		untilStr := until.In(tashkent).Format("02.01.2006")
		list, markup := formatAdminPremiumList()
		_, _ = ctx.EffectiveMessage.Reply(bot,
			fmt.Sprintf("✅ Premium qo'shildi.\nUser: <code>%d</code>\nAmal qiladi: <b>%s</b> gacha (Toshkent).\n\n%s", userID, untilStr, list),
			&gotgbot.SendMessageOpts{
				ParseMode:   gotgbot.ParseModeHTML,
				ReplyMarkup: markup,
			},
		)
	case adminPremiumWaitRemove:
		hadPremium, err := adminRevokePremium(userID)
		if err != nil {
			logger.L.Warnf("admin premium: revoke %d failed: %v", userID, err)
			_, _ = ctx.EffectiveMessage.Reply(bot, "❌ Premium olib tashlab bo'lmadi: "+err.Error(), nil)
			return ext.EndGroups
		}
		clearAdminPremiumWait(adminID)
		msg := fmt.Sprintf("✅ Premium olib tashlandi.\nUser: <code>%d</code>", userID)
		if !hadPremium {
			msg = fmt.Sprintf("ℹ️ Bu foydalanuvchida faol premium yo'q edi.\nUser: <code>%d</code>", userID)
		}
		list, markup := formatAdminPremiumList()
		_, _ = ctx.EffectiveMessage.Reply(bot, msg+"\n\n"+list, &gotgbot.SendMessageOpts{
			ParseMode:   gotgbot.ParseModeHTML,
			ReplyMarkup: markup,
		})
	default:
		clearAdminPremiumWait(adminID)
		return ext.ContinueGroups
	}
	return ext.EndGroups
}

func parseTelegramUserID(text string) (int64, error) {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "tg://user?id=")
	if id, err := strconv.ParseInt(text, 10, 64); err == nil && id > 0 {
		return id, nil
	}
	var best, current strings.Builder
	flush := func() {
		if current.Len() > best.Len() {
			best.Reset()
			best.WriteString(current.String())
		}
		current.Reset()
	}
	for _, r := range text {
		if r >= '0' && r <= '9' {
			current.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	if best.Len() < 5 {
		return 0, fmt.Errorf("invalid telegram id")
	}
	id, err := strconv.ParseInt(best.String(), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid telegram id")
	}
	return id, nil
}

func ensurePrivateChatSettings(chatID int64) (database.GetOrCreateChatRow, error) {
	lang := config.Env.DefaultLanguage
	if lang == "" {
		lang = "uz"
	}
	return database.Q().GetOrCreateChat(context.Background(), database.GetOrCreateChatParams{
		ChatID:          chatID,
		Type:            database.ChatTypePrivate,
		Language:        lang,
		Captions:        config.Env.DefaultCaptions,
		Silent:          config.Env.DefaultSilent,
		Nsfw:            config.Env.DefaultNSFW,
		MediaAlbumLimit: config.Env.DefaultMediaAlbumLimit,
		DeleteLinks:     config.Env.DefaultDeleteLinks,
	})
}

func adminGrantExpiry(current pgtype.Timestamptz) time.Time {
	base := time.Now().In(tashkent)
	if current.Valid && current.Time.After(time.Now()) {
		base = current.Time.In(tashkent)
	}
	expiryDate := base.AddDate(0, 0, premiumDurationDays)
	return time.Date(expiryDate.Year(), expiryDate.Month(), expiryDate.Day(), 0, 0, 0, 0, tashkent)
}

func adminGrantPremium(bot *gotgbot.Bot, userID int64) (time.Time, error) {
	chat, err := ensurePrivateChatSettings(userID)
	if err != nil {
		return time.Time{}, err
	}
	current, _ := database.Q().GetPremiumUntil(context.Background(), userID)
	until := adminGrantExpiry(current)
	if err := database.Q().SetPremiumUntil(context.Background(), database.SetPremiumUntilParams{
		ChatID:       userID,
		PremiumUntil: pgtype.Timestamptz{Time: until, Valid: true},
	}); err != nil {
		return time.Time{}, err
	}

	lang := chat.Language
	if lang == "" || lang == "XX" {
		lang = config.Env.DefaultLanguage
		if lang == "" {
			lang = "uz"
		}
	}
	localizer := localization.New(lang)
	msg := localizer.T(&i18n.LocalizeConfig{MessageID: localization.ThankYouPremium.ID})
	_, _ = bot.SendMessage(userID, msg, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML})
	ResumeGatedDownload(bot, userID)
	return until, nil
}

func adminRevokePremium(userID int64) (hadPremium bool, err error) {
	if _, err := ensurePrivateChatSettings(userID); err != nil {
		return false, err
	}
	current, err := database.Q().GetPremiumUntil(context.Background(), userID)
	if err != nil {
		return false, err
	}
	hadPremium = current.Valid && current.Time.After(time.Now())
	if err := database.Q().ClearPremiumUntil(context.Background(), userID); err != nil {
		return hadPremium, err
	}
	return hadPremium, nil
}
