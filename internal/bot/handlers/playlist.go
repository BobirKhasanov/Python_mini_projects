package handlers

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/localization"
	"github.com/govdbot/govd/internal/util"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// PlaylistHandler handles /playlist command — sends user's playlist (each song with "Remove from playlist").
func PlaylistHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveMessage == nil {
		return nil
	}
	userID := ctx.EffectiveUser.Id
	chatID := ctx.EffectiveChat.Id

	language := "uz"
	if chat, err := util.ChatFromContext(ctx); err == nil && chat != nil && chat.Language != "" && chat.Language != "XX" {
		language = chat.Language
	}
	loc := localization.New(language)

	items, err := database.Q().ListUserPlaylistByUser(context.Background(), userID)
	if err != nil {
		logger.L.Errorf("ListUserPlaylistByUser: %v", err)
		_, _ = bot.SendMessage(chatID, loc.T(&i18n.LocalizeConfig{MessageID: localization.ErrorMessage.ID}), nil)
		return nil
	}

	title := loc.T(&i18n.LocalizeConfig{MessageID: localization.PlaylistTitle.ID})
	if len(items) == 0 {
		empty := loc.T(&i18n.LocalizeConfig{MessageID: localization.PlaylistEmpty.ID})
		_, _ = bot.SendMessage(chatID, "🎵 **"+title+"**\n\n"+empty, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
		return nil
	}

	removeLabel := loc.T(&i18n.LocalizeConfig{MessageID: localization.RemoveFromPlaylistButton.ID})
	_, _ = bot.SendMessage(chatID, "🎵 **"+title+"**", &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})

	for _, row := range items {
		caption := fmt.Sprintf("%s — %s", row.Artist, row.Title)
		keyboard := [][]gotgbot.InlineKeyboardButton{
			{{Text: removeLabel, CallbackData: fmt.Sprintf("playlist:remove:%d", row.ID)}},
		}
		_, err := bot.SendAudio(chatID, gotgbot.InputFileByID(row.FileID), &gotgbot.SendAudioOpts{
			Title:      row.Title,
			Performer:  row.Artist,
			Caption:    caption,
			ParseMode:  gotgbot.ParseModeMarkdown,
			ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
		})
		if err != nil {
			logger.L.Warnf("SendAudio for playlist item %d: %v", row.ID, err)
		}
	}
	return nil
}

// PlaylistAddHandler handles callback "playlist:add:<pending_id>" — add song to user's playlist.
func PlaylistAddHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	callback := ctx.CallbackQuery
	if callback == nil {
		return nil
	}
	data := callback.Data
	if !strings.HasPrefix(data, "playlist:add:") {
		return nil
	}
	pendingID := strings.TrimPrefix(data, "playlist:add:")
	userID := callback.From.Id

	language := "uz"
	if chat, err := util.ChatFromContext(ctx); err == nil && chat != nil && chat.Language != "" && chat.Language != "XX" {
		language = chat.Language
	}
	loc := localization.New(language)

	row, err := database.Q().GetPlaylistPending(context.Background(), pendingID)
	if err != nil {
		logger.L.Warnf("GetPlaylistPending %s: %v", pendingID, err)
		_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "❌", ShowAlert: true})
		return nil
	}

	_, err = database.Q().InsertUserPlaylist(context.Background(), database.InsertUserPlaylistParams{
		UserID: userID,
		FileID: row.FileID,
		Title:  row.Title,
		Artist: row.Artist,
	})
	if err != nil {
		logger.L.Warnf("InsertUserPlaylist: %v", err)
		_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "❌", ShowAlert: true})
		return nil
	}
	_ = database.Q().DeletePlaylistPending(context.Background(), pendingID)

	text := loc.T(&i18n.LocalizeConfig{MessageID: localization.AddedToPlaylist.ID})
	_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: text, ShowAlert: false})
	return nil
}

// PlaylistRemoveHandler handles callback "playlist:remove:<user_playlist_id>" — remove song from playlist.
func PlaylistRemoveHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	callback := ctx.CallbackQuery
	if callback == nil {
		return nil
	}
	data := callback.Data
	if !strings.HasPrefix(data, "playlist:remove:") {
		return nil
	}
	idStr := strings.TrimPrefix(data, "playlist:remove:")
	itemID, err := strconv.ParseInt(idStr, 10, 32)
	if err != nil {
		logger.L.Warnf("Invalid playlist remove id: %s", idStr)
		_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "❌", ShowAlert: true})
		return nil
	}
	userID := callback.From.Id

	err = database.Q().DeleteUserPlaylistItem(context.Background(), database.DeleteUserPlaylistItemParams{
		ID:     int32(itemID),
		UserID: userID,
	})
	if err != nil {
		logger.L.Warnf("DeleteUserPlaylistItem: %v", err)
		_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "❌", ShowAlert: true})
		return nil
	}

	_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "✓", ShowAlert: false})
	return nil
}
