package handlers

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/localization"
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
	
	// Always use Uzbek language and custom welcome message
	uzbekLocalizer := localization.New("uz")
	keyboard := getStartKeyboard(bot, uzbekLocalizer, "uz")

	text := `🔥 Assalomu alaykum. @SavedInstaBot ga Xush kelibsiz. Bot orqali quyidagilarni yuklab olishingiz mumkin:

• 9GAG
• Instagram - post va IGTV
• Pinterest - suv belgisiz video va rasmlar
• Reddit
• SoundCloud
• Threads
• TikTok - suv belgisiz video
• Twitter (X)

🚀 Yuklab olmoqchi bo'lgan videoga havolani yuboring!`
	
	_ = chat // Use chat to avoid unused variable warning

	if ctx.Message != nil {
		ctx.EffectiveMessage.Reply(
			bot, text,
			&gotgbot.SendMessageOpts{
				ReplyMarkup: keyboard,
			},
		)
	} else if ctx.CallbackQuery != nil {
		ctx.CallbackQuery.Answer(bot, nil)
		ctx.EffectiveMessage.EditText(
			bot, text,
			&gotgbot.EditMessageTextOpts{
				ReplyMarkup: keyboard,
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
	chat, err := util.ChatFromContext(ctx)
	if err != nil {
		return err
	}
	
	// Use current language for the UI
	localizer := localization.New(chat.Language)
	
	// Only show English, Russian, and Uzbek
	allowedLanguages := map[string]string{
		"en": "English",
		"ru": "Русский",
		"uz": "O'zbek",
	}
	
	// Build language selection keyboard
	keyboard := [][]gotgbot.InlineKeyboardButton{}
	row := []gotgbot.InlineKeyboardButton{}
	
	for code, name := range allowedLanguages {
		valueBytes, _ := json.Marshal(code)
		button := gotgbot.InlineKeyboardButton{
			Text: name,
			CallbackData: fmt.Sprintf("language:set:%s", string(valueBytes)),
		}
		row = append(row, button)
		if len(row) == 2 {
			keyboard = append(keyboard, row)
			row = []gotgbot.InlineKeyboardButton{}
		}
	}
	if len(row) > 0 {
		keyboard = append(keyboard, row)
	}
	
	// Add back button
	backButton := localizer.T(&i18n.LocalizeConfig{
		MessageID: localization.BackButton.ID,
	})
	keyboard = append(keyboard, []gotgbot.InlineKeyboardButton{
		{
			Text:         backButton,
			CallbackData: "start",
		},
	})
	
	text := localizer.T(&i18n.LocalizeConfig{
		MessageID: localization.SelectLanguageMessage.ID,
	})
	
	if ctx.CallbackQuery != nil {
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
	
	// Always use Uzbek language and custom welcome message
	uzbekLocalizer := localization.New("uz")
	
	text := `🔥 Assalomu alaykum. @SavedInstaBot ga Xush kelibsiz. Bot orqali quyidagilarni yuklab olishingiz mumkin:

• 9GAG
• Instagram - post va IGTV
• Pinterest - suv belgisiz video va rasmlar
• Reddit
• SoundCloud
• Threads
• TikTok - suv belgisiz video
• Twitter (X)

🚀 Yuklab olmoqchi bo'lgan videoga havolani yuboring!`
	
	keyboard := getStartKeyboard(bot, uzbekLocalizer, "uz")
	
	ctx.CallbackQuery.Answer(bot, nil)
	ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
		},
	)
	
	return nil
}
