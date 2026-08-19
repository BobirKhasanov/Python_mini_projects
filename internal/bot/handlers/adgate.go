package handlers

import (
	"context"
	"errors"
	"slices"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/adgate"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/core"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/extractors"
	"github.com/govdbot/govd/internal/localization"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/util"
	"github.com/jackc/pgx/v5"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

func sendAdGate(bot *gotgbot.Bot, ctx *ext.Context, chat *database.GetOrCreateChatRow, rawURL string) error {
	localizer := localization.New(chat.Language)
	text := localizer.T(&i18n.LocalizeConfig{MessageID: localization.AdGateMessage.ID})
	watch := localizer.T(&i18n.LocalizeConfig{MessageID: localization.WatchAdButton.ID})
	premium := localizer.T(&i18n.LocalizeConfig{MessageID: localization.BuyPremiumButton.ID})
	skip := localizer.T(&i18n.LocalizeConfig{MessageID: localization.SkipButton.ID})

	token, err := adgate.NewToken()
	if err != nil {
		return err
	}

	var watchBtn gotgbot.InlineKeyboardButton
	if appURL := adgate.MiniAppURL(token); appURL != "" {
		watchBtn = gotgbot.InlineKeyboardButton{
			Text:   watch,
			WebApp: &gotgbot.WebAppInfo{Url: appURL},
		}
	} else {
		watchBtn = gotgbot.InlineKeyboardButton{
			Text:         watch,
			CallbackData: "adgate:noapp",
		}
	}

	keyboard := gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{watchBtn},
			{{Text: premium, CallbackData: "adgate:premium"}},
			{{Text: skip, CallbackData: "adgate:skip"}},
		},
	}

	msg, err := bot.SendMessage(chat.ChatID, text, &gotgbot.SendMessageOpts{
		ParseMode:   gotgbot.ParseModeHTML,
		ReplyMarkup: keyboard,
	})
	if err != nil {
		return err
	}

	var sourceID int64
	if ctx.EffectiveMessage != nil {
		sourceID = ctx.EffectiveMessage.MessageId
	}
	return adgate.SavePending(context.Background(), chat.ChatID, rawURL, token, sourceID, msg.MessageId)
}

func AdGateSkipHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.CallbackQuery == nil || ctx.EffectiveChat == nil {
		return ext.EndGroups
	}
	chatID := ctx.EffectiveChat.Id
	_ = adgate.DeletePending(context.Background(), chatID)
	chat, _ := util.ChatFromContext(ctx)
	lang := "en"
	if chat != nil && chat.Language != "" && chat.Language != "XX" {
		lang = chat.Language
	}
	localizer := localization.New(lang)
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	_, _, _ = ctx.EffectiveMessage.EditText(bot, localizer.T(&i18n.LocalizeConfig{
		MessageID: localization.AdGateSkipped.ID,
	}), &gotgbot.EditMessageTextOpts{ParseMode: gotgbot.ParseModeHTML})
	return nil
}

func AdGatePremiumHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.CallbackQuery == nil || ctx.EffectiveChat == nil {
		return ext.EndGroups
	}
	_, _ = ctx.CallbackQuery.Answer(bot, nil)
	return PremiumHandler(bot, ctx)
}

func AdGateNoAppHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}
	chat, _ := util.ChatFromContext(ctx)
	lang := "en"
	if chat != nil && chat.Language != "" && chat.Language != "XX" {
		lang = chat.Language
	}
	localizer := localization.New(lang)
	_, _ = ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text:      localizer.T(&i18n.LocalizeConfig{MessageID: localization.AdGateNotConfigured.ID}),
		ShowAlert: true,
	})
	return nil
}

// ResumeGatedDownload continues the stored URL after an ad was watched or premium was bought.
func ResumeGatedDownload(bot *gotgbot.Bot, chatID int64) {
	ctx := context.Background()
	pending, err := adgate.TakePending(ctx, chatID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			logger.L.Warnf("ad gate: take pending failed for %d: %v", chatID, err)
		}
		return
	}

	if pending.GateMessageID != 0 {
		chatRow, chatErr := database.Q().GetOrCreateChat(ctx, database.GetOrCreateChatParams{
			ChatID:          chatID,
			Type:            database.ChatTypePrivate,
			Language:        config.Env.DefaultLanguage,
			Captions:        config.Env.DefaultCaptions,
			Silent:          config.Env.DefaultSilent,
			Nsfw:            config.Env.DefaultNSFW,
			MediaAlbumLimit: config.Env.DefaultMediaAlbumLimit,
			DeleteLinks:     config.Env.DefaultDeleteLinks,
		})
		lang := config.Env.DefaultLanguage
		if chatErr == nil && chatRow.Language != "" && chatRow.Language != "XX" {
			lang = chatRow.Language
		}
		localizer := localization.New(lang)
		_, _, _ = bot.EditMessageText(localizer.T(&i18n.LocalizeConfig{
			MessageID: localization.AdGateUnlocked.ID,
		}), &gotgbot.EditMessageTextOpts{
			ChatId:    chatID,
			MessageId: pending.GateMessageID,
			ParseMode: gotgbot.ParseModeHTML,
		})
	}

	startDownloadFromURL(bot, chatID, pending.Url, pending.SourceMessageID)
}

func startDownloadFromURL(bot *gotgbot.Bot, chatID int64, rawURL string, sourceMessageID int64) {
	extractorCtx := extractors.FromURL(rawURL)
	if extractorCtx == nil || extractorCtx.Extractor == nil {
		return
	}
	defer extractorCtx.CancelFunc()

	if extractorCtx.Extractor.ID == "youtube" {
		return
	}

	chatRow, err := database.Q().GetOrCreateChat(context.Background(), database.GetOrCreateChatParams{
		ChatID:          chatID,
		Type:            database.ChatTypePrivate,
		Language:        config.Env.DefaultLanguage,
		Captions:        config.Env.DefaultCaptions,
		Silent:          config.Env.DefaultSilent,
		Nsfw:            config.Env.DefaultNSFW,
		MediaAlbumLimit: config.Env.DefaultMediaAlbumLimit,
		DeleteLinks:     config.Env.DefaultDeleteLinks,
	})
	if err != nil {
		logger.L.Warnf("ad gate: failed to load chat %d: %v", chatID, err)
		return
	}
	if slices.Contains(chatRow.DisabledExtractors, extractorCtx.Extractor.ID) {
		return
	}
	extractorCtx.SetChat(&chatRow)

	msg := &gotgbot.Message{
		MessageId: sourceMessageID,
		Chat:      gotgbot.Chat{Id: chatID, Type: gotgbot.ChatTypePrivate},
		Text:      rawURL,
	}
	dummy := &ext.Context{
		Update: &gotgbot.Update{
			Message: msg,
		},
		EffectiveChat:    &msg.Chat,
		EffectiveMessage: msg,
	}

	_ = util.SendTypingAction(bot, chatID)
	if err := core.HandleDownloadTask(bot, dummy, extractorCtx); err != nil {
		core.HandleError(bot, dummy, extractorCtx, err)
	}
}
