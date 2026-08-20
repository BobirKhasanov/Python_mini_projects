package handlers

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/adgate"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/util"
)

var (
	adGateNStates = make(map[int64]bool)
	adGateNMutex  sync.Mutex
)

func AdminAdGateHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	ctx.CallbackQuery.Answer(bot, nil)
	return renderAdGateAdmin(bot, ctx)
}

func AdminAdGateToggleHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	settings, err := database.Q().GetAdGateSettings(context.Background())
	if err != nil {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Xatolik", ShowAlert: true})
		return nil
	}
	if err := database.Q().SetAdGateEnabled(context.Background(), !settings.Enabled); err != nil {
		logger.L.Warnf("ad gate: toggle failed: %v", err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Xatolik", ShowAlert: true})
		return nil
	}
	ctx.CallbackQuery.Answer(bot, nil)
	return renderAdGateAdmin(bot, ctx)
}

func AdminAdGateModeHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	mode := strings.TrimPrefix(ctx.CallbackQuery.Data, "admin:adgate:mode:")
	if mode != adgate.ModeOncePerDay && mode != adgate.ModeAfterN && mode != adgate.ModeFirstThenN {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Noto'g'ri rejim", ShowAlert: true})
		return nil
	}
	if err := database.Q().SetAdGateMode(context.Background(), mode); err != nil {
		logger.L.Warnf("ad gate: set mode failed: %v", err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Xatolik", ShowAlert: true})
		return nil
	}
	ctx.CallbackQuery.Answer(bot, nil)
	return renderAdGateAdmin(bot, ctx)
}

func AdminAdGateNHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	raw := strings.TrimPrefix(ctx.CallbackQuery.Data, "admin:adgate:n:")
	if raw == "custom" {
		adminID := ctx.EffectiveUser.Id
		adGateNMutex.Lock()
		adGateNStates[adminID] = true
		adGateNMutex.Unlock()
		ctx.CallbackQuery.Answer(bot, nil)
		_, _, _ = ctx.EffectiveMessage.EditText(
			bot,
			"🔢 <b>Bepul yuklab olishlar soni</b>\n\nHar nechta bepul yuklab olishdan keyin 1 ta reklama ko'rsatilsin? (0–1000).\n\nBekor qilish: /cancel",
			&gotgbot.EditMessageTextOpts{
				ParseMode:   gotgbot.ParseModeHTML,
				ReplyMarkup: getAdminBackKeyboard(),
			},
		)
		return nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 1000 {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Noto'g'ri son", ShowAlert: true})
		return nil
	}
	if err := database.Q().SetAdGateFreeDownloads(context.Background(), int32(n)); err != nil {
		logger.L.Warnf("ad gate: set N failed: %v", err)
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Xatolik", ShowAlert: true})
		return nil
	}
	ctx.CallbackQuery.Answer(bot, nil)
	return renderAdGateAdmin(bot, ctx)
}

func HandleAdGateNInput(bot *gotgbot.Bot, ctx *ext.Context) error {
	if !util.IsBotAdmin(ctx) || ctx.Message == nil || ctx.EffectiveUser == nil {
		return ext.EndGroups
	}
	adminID := ctx.EffectiveUser.Id
	adGateNMutex.Lock()
	waiting := adGateNStates[adminID]
	adGateNMutex.Unlock()
	if !waiting {
		return ext.ContinueGroups
	}

	text := strings.TrimSpace(ctx.EffectiveMessage.Text)
	if text == "/cancel" {
		adGateNMutex.Lock()
		delete(adGateNStates, adminID)
		adGateNMutex.Unlock()
		_, _ = ctx.EffectiveMessage.Reply(bot, "Bekor qilindi.", nil)
		return ext.EndGroups
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 0 || n > 1000 {
		_, _ = ctx.EffectiveMessage.Reply(bot, "0 dan 1000 gacha butun son yuboring.", nil)
		return ext.EndGroups
	}
	if err := database.Q().SetAdGateFreeDownloads(context.Background(), int32(n)); err != nil {
		logger.L.Warnf("ad gate: custom N failed: %v", err)
		_, _ = ctx.EffectiveMessage.Reply(bot, "Xatolik yuz berdi.", nil)
		return ext.EndGroups
	}
	adGateNMutex.Lock()
	delete(adGateNStates, adminID)
	adGateNMutex.Unlock()
	_, _ = ctx.EffectiveMessage.Reply(bot, fmt.Sprintf("Har %d ta bepul yuklab olishdan keyin 1 ta reklama.", n), nil)
	return ext.EndGroups
}

func renderAdGateAdmin(bot *gotgbot.Bot, ctx *ext.Context) error {
	settings, err := database.Q().GetAdGateSettings(context.Background())
	if err != nil {
		logger.L.Warnf("ad gate: load settings failed: %v", err)
		_, _, _ = ctx.EffectiveMessage.EditText(bot, "Sozlamalarni o'qib bo'lmadi.", nil)
		return nil
	}

	status := "❌ O'chiq"
	if settings.Enabled {
		status = "✅ Yoqilgan"
	}
	modeText := "1 reklama / 24 soat"
	switch settings.Mode {
	case adgate.ModeAfterN:
		modeText = fmt.Sprintf("Har %d ta bepul yuklab olishdan keyin 1 ta reklama (takrorlanadi)", settings.FreeDownloads)
	case adgate.ModeFirstThenN:
		modeText = fmt.Sprintf("Birinchi URL — reklama, keyin har %d ta bepul, 24 soat davomida takrorlanadi", settings.FreeDownloads)
	}

	miniApp := "❌ PUBLIC_MEDIA_BASE_URL yo'q"
	if strings.TrimSpace(config.Env.PublicMediaBaseURL) != "" {
		miniApp = "✅ " + strings.TrimRight(config.Env.PublicMediaBaseURL, "/") + "/ads"
	}
	zone := "❌ MONETAG_ZONE_ID yo'q"
	if strings.TrimSpace(config.Env.MonetagZoneID) != "" {
		zone = "✅ " + config.Env.MonetagZoneID
	}

	text := fmt.Sprintf(`📺 <b>Watch Ad darvozasi</b>

Holat: %s
Rejim: %s

Premium foydalanuvchilarga reklama ko'rsatilmaydi.
Faqat shaxsiy chatlarda ishlaydi.

<b>Mini App:</b> %s
<b>Monetag zona:</b> %s

BotFather → Bot Settings → Configure Mini App: yuqoridagi Mini App URL.

Rejimni va N ni tanlang:`,
		status, modeText, miniApp, zone)

	_, _, err = ctx.EffectiveMessage.EditText(bot, text, &gotgbot.EditMessageTextOpts{
		ParseMode:   gotgbot.ParseModeHTML,
		ReplyMarkup: adGateAdminKeyboard(settings),
	})
	if err != nil && !strings.Contains(strings.ToLower(err.Error()), "message is not modified") {
		return err
	}
	return nil
}

func adGateAdminKeyboard(settings database.AdGateSettings) gotgbot.InlineKeyboardMarkup {
	toggle := "▶️ Yoqish"
	if settings.Enabled {
		toggle = "⏸ O'chirish"
	}
	onceMark := ""
	nMark := ""
	bothMark := ""
	switch settings.Mode {
	case adgate.ModeOncePerDay:
		onceMark = "✅ "
	case adgate.ModeFirstThenN:
		bothMark = "✅ "
	default:
		nMark = "✅ "
	}

	rows := [][]gotgbot.InlineKeyboardButton{
		{{Text: toggle, CallbackData: "admin:adgate:toggle"}},
		{{Text: onceMark + "1 reklama / 24 soat", CallbackData: "admin:adgate:mode:once_per_day"}},
		{{Text: nMark + "Har N tadan keyin 1 reklama", CallbackData: "admin:adgate:mode:after_n"}},
		{{Text: bothMark + "Avval reklama, keyin har N (24 soat)", CallbackData: "admin:adgate:mode:first_then_n"}},
	}
	if settings.Mode == adgate.ModeAfterN || settings.Mode == adgate.ModeFirstThenN {
		var nRow []gotgbot.InlineKeyboardButton
		for _, n := range []int{1, 3, 5, 10, 20} {
			label := strconv.Itoa(n)
			if int(settings.FreeDownloads) == n {
				label = "✅ " + label
			}
			nRow = append(nRow, gotgbot.InlineKeyboardButton{
				Text:         label,
				CallbackData: "admin:adgate:n:" + strconv.Itoa(n),
			})
		}
		rows = append(rows, nRow)
		rows = append(rows, []gotgbot.InlineKeyboardButton{{
			Text:         fmt.Sprintf("✏️ Boshqa son (hozir: %d)", settings.FreeDownloads),
			CallbackData: "admin:adgate:n:custom",
		}})
	}
	rows = append(rows, []gotgbot.InlineKeyboardButton{{
		Text:         "⬅️ Admin Panelga Qaytish",
		CallbackData: "admin:panel",
	}})
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}
