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

func adminPremiumKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: "➕ Premium qo'shish", CallbackData: "admin:premium:add"}},
			{{Text: "➖ Premium olib tashlash", CallbackData: "admin:premium:remove"}},
			{{Text: "🔄 Yangilash", CallbackData: "admin:premium"}},
			{{Text: "⬅️ Admin Panelga Qaytish", CallbackData: "admin:panel"}},
		},
	}
}

func adminPremiumWaitKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: "⬅️ Bekor qilish", CallbackData: "admin:premium"}},
		},
	}
}

func formatAdminPremiumList() string {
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

	return fmt.Sprintf(`⭐ <b>Premium foydalanuvchilar</b>

Faol: <b>%d</b> (Toshkent vaqti)
Muddati: 30 kun

%s

Telegram ID yuboring — premium qo'shish yoki olib tashlash.`,
		count, strings.Join(lines, "\n"))
}

func renderAdminPremium(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveUser != nil {
		clearAdminPremiumWait(ctx.EffectiveUser.Id)
	}
	if ctx.CallbackQuery != nil {
		_, _ = ctx.CallbackQuery.Answer(bot, nil)
		_, _, err := ctx.EffectiveMessage.EditText(bot, formatAdminPremiumList(), &gotgbot.EditMessageTextOpts{
			ParseMode:   gotgbot.ParseModeHTML,
			ReplyMarkup: adminPremiumKeyboard(),
		})
		if err != nil && !strings.Contains(strings.ToLower(err.Error()), "message is not modified") {
			return err
		}
		return nil
	}
	_, err := ctx.EffectiveMessage.Reply(bot, formatAdminPremiumList(), &gotgbot.SendMessageOpts{
		ParseMode:   gotgbot.ParseModeHTML,
		ReplyMarkup: adminPremiumKeyboard(),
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

func HandleAdminPremiumInput(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.Message == nil || ctx.EffectiveUser == nil {
		return ext.EndGroups
	}
	adminID := ctx.EffectiveUser.Id
	action, waiting := getAdminPremiumWait(adminID)
	if !waiting {
		return ext.ContinueGroups
	}

	adGateNMutex.Lock()
	waitingN := adGateNStates[adminID]
	adGateNMutex.Unlock()
	if waitingN || userSearchStates[adminID] {
		return ext.ContinueGroups
	}
	broadcastMutex.RLock()
	_, broadcasting := broadcastStates[adminID]
	broadcastMutex.RUnlock()
	autoSendAdMutex.RLock()
	_, autosending := autoSendAdStates[adminID]
	autoSendAdMutex.RUnlock()
	if broadcasting || autosending {
		return ext.ContinueGroups
	}

	text := strings.TrimSpace(ctx.EffectiveMessage.Text)
	if strings.HasPrefix(text, "/cancel") {
		clearAdminPremiumWait(adminID)
		_, _ = ctx.EffectiveMessage.Reply(bot, "Bekor qilindi.", &gotgbot.SendMessageOpts{
			ReplyMarkup: adminPremiumKeyboard(),
		})
		return ext.EndGroups
	}
	if strings.HasPrefix(text, "/") {
		return ext.ContinueGroups
	}

	userID, err := strconv.ParseInt(text, 10, 64)
	if err != nil || userID <= 0 {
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
		_, _ = ctx.EffectiveMessage.Reply(bot,
			fmt.Sprintf("✅ Premium qo'shildi.\n\nUser: <code>%d</code>\nAmal qiladi: <b>%s</b> gacha (Toshkent).", userID, untilStr),
			&gotgbot.SendMessageOpts{
				ParseMode:   gotgbot.ParseModeHTML,
				ReplyMarkup: adminPremiumKeyboard(),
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
		msg := fmt.Sprintf("✅ Premium olib tashlandi.\n\nUser: <code>%d</code>", userID)
		if !hadPremium {
			msg = fmt.Sprintf("ℹ️ Bu foydalanuvchida faol premium yo'q edi.\n\nUser: <code>%d</code>", userID)
		}
		_, _ = ctx.EffectiveMessage.Reply(bot, msg, &gotgbot.SendMessageOpts{
			ParseMode:   gotgbot.ParseModeHTML,
			ReplyMarkup: adminPremiumKeyboard(),
		})
	default:
		clearAdminPremiumWait(adminID)
		return ext.ContinueGroups
	}
	return ext.EndGroups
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
	if err := database.Q().SetPremiumUntil(context.Background(), database.SetPremiumUntilParams{
		ChatID:       userID,
		PremiumUntil: pgtype.Timestamptz{},
	}); err != nil {
		return hadPremium, err
	}
	return hadPremium, nil
}
