package handlers

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/localization"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/util"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

func StartHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveChat.Type != gotgbot.ChatTypePrivate {
		return HandleGroupStart(bot, ctx)
	}
	chat, err := util.ChatFromContext(ctx)
	if err != nil {
		return err
	}
	
	// If language is not set (XX or empty), show language selection
	if chat.Language == "" || chat.Language == "XX" {
		return showLanguageSelection(bot, ctx)
	}

	// Use selected language for welcome message
	localizer := localization.New(chat.Language)
	keyboard := getStartKeyboard(bot, localizer, chat.Language)

	text := localizer.T(&i18n.LocalizeConfig{
		MessageID: localization.WelcomeMessage.ID,
	})

	if ctx.Message != nil {
		ctx.EffectiveMessage.Reply(
			bot, text,
			&gotgbot.SendMessageOpts{
				ReplyMarkup: keyboard,
				ParseMode:   gotgbot.ParseModeHTML,
			},
		)
	} else if ctx.CallbackQuery != nil {
		ctx.CallbackQuery.Answer(bot, nil)
		ctx.EffectiveMessage.EditText(
			bot, text,
			&gotgbot.EditMessageTextOpts{
				ReplyMarkup: keyboard,
				ParseMode:   gotgbot.ParseModeHTML,
			},
		)
	}
	return nil
}

func showLanguageSelection(bot *gotgbot.Bot, ctx *ext.Context) error {
	// Use English as default for language selection UI
	localizer := localization.New("en")
	
	// Only show English, Russian, and Uzbek (ordered for consistent layout)
	allowedLanguages := []struct{ code, label string }{
		{"en", "🇬🇧 English"},
		{"ru", "🇷🇺 Русский"},
		{"uz", "🇺🇿 O'zbek"},
	}
	keyboard := [][]gotgbot.InlineKeyboardButton{}
	row := []gotgbot.InlineKeyboardButton{}
	for _, lang := range allowedLanguages {
		code := lang.code
		valueBytes, _ := json.Marshal(code)
		button := gotgbot.InlineKeyboardButton{
			Text:         lang.label,
			CallbackData: fmt.Sprintf("language:set:%s", string(valueBytes)),
		}
		row = append(row, button)
		if len(row) == 3 {
			keyboard = append(keyboard, row)
			row = []gotgbot.InlineKeyboardButton{}
		}
	}
	if len(row) > 0 {
		keyboard = append(keyboard, row)
	}
	
	text := localizer.T(&i18n.LocalizeConfig{
		MessageID: localization.LanguageSelectionMessage.ID,
	})
	
	if ctx.Message != nil {
		ctx.EffectiveMessage.Reply(
			bot, text,
			&gotgbot.SendMessageOpts{
				ReplyMarkup: gotgbot.InlineKeyboardMarkup{
					InlineKeyboard: keyboard,
				},
			},
		)
	} else if ctx.CallbackQuery != nil {
		ctx.CallbackQuery.Answer(bot, nil)
		ctx.EffectiveMessage.EditText(
			bot, text,
			&gotgbot.EditMessageTextOpts{
				ReplyMarkup: gotgbot.InlineKeyboardMarkup{
					InlineKeyboard: keyboard,
				},
			},
		)
	}
	return nil
}

func getStartKeyboard(
	bot *gotgbot.Bot,
	localizer *localization.Localizer,
	chatLanguage string,
) gotgbot.InlineKeyboardMarkup {
	addButton := localizer.T(&i18n.LocalizeConfig{
		MessageID: localization.AddButton.ID,
	})
	
	// Only show "add to group" button, no settings button
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text: addButton,
					Url: fmt.Sprintf(
						"https://t.me/%s?startgroup=true",
						bot.Username,
					),
				},
			},
		},
	}
}

func HandleGroupStart(bot *gotgbot.Bot, ctx *ext.Context) error {
	ctx.EffectiveMessage.Reply(bot, "✅", nil)
	return nil
}

func LanguageSelectHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveChat.Type != gotgbot.ChatTypePrivate {
		return nil
	}
	return showLanguageSelection(bot, ctx)
}

func LangHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveChat.Type != gotgbot.ChatTypePrivate {
		return nil
	}
	return showLanguageSelection(bot, ctx)
}

func LanguageSetHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	// Parse callback data: language:set:"en"
	callbackData := ctx.CallbackQuery.Data
	prefix := "language:set:"
	if len(callbackData) < len(prefix) {
		return nil
	}
	
	valueStr := callbackData[len(prefix):]
	var languageCode string
	err := json.Unmarshal([]byte(valueStr), &languageCode)
	if err != nil {
		return err
	}
	
	// Only allow en, ru, uz
	allowedLanguages := map[string]bool{
		"en": true,
		"ru": true,
		"uz": true,
	}
	if !allowedLanguages[languageCode] {
		return nil
	}
	
	chat, err := util.ChatFromContext(ctx)
	if err != nil {
		return err
	}
	
	// Update language in database
	err = database.Q().SetChatLanguage(context.Background(), database.SetChatLanguageParams{
		Language: languageCode,
		ChatID:   chat.ChatID,
	})
	if err != nil {
		return err
	}
	
	// Answer callback query first
	ctx.CallbackQuery.Answer(bot, nil)
	
	// Use selected language for welcome message
	localizer := localization.New(languageCode)
	keyboard := getStartKeyboard(bot, localizer, languageCode)
	
	text := localizer.T(&i18n.LocalizeConfig{
		MessageID: localization.WelcomeMessage.ID,
	})
	
	// Try to edit the message
	if ctx.EffectiveMessage != nil {
		_, _, err = ctx.EffectiveMessage.EditText(
			bot, text,
			&gotgbot.EditMessageTextOpts{
				ReplyMarkup: keyboard,
				ParseMode:   gotgbot.ParseModeHTML,
			},
		)
		if err != nil {
			// If edit fails, send new message
			_, err = bot.SendMessage(ctx.EffectiveChat.Id, text, &gotgbot.SendMessageOpts{
				ReplyMarkup: keyboard,
				ParseMode:   gotgbot.ParseModeHTML,
			})
			if err != nil {
				logger.L.Errorf("Failed to send welcome message: %v", err)
			}
		}
	} else {
		// If no message to edit, send new message
		_, err = bot.SendMessage(ctx.EffectiveChat.Id, text, &gotgbot.SendMessageOpts{
			ReplyMarkup: keyboard,
			ParseMode:   gotgbot.ParseModeHTML,
		})
		if err != nil {
			logger.L.Errorf("Failed to send welcome message: %v", err)
		}
	}
	
	return nil
}
