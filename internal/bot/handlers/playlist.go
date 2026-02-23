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

// PlaylistHandler handles /playlist — one message with bold title, numbered list, and number buttons to send a song.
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
		_, _ = bot.SendMessage(chatID, "🎵 <b>"+escapeHTML(title)+"</b>\n\n"+escapeHTML(empty), &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeHTML})
		return nil
	}

	var b strings.Builder
	b.WriteString("🎵 <b>")
	b.WriteString(escapeHTML(title))
	b.WriteString("</b>\n\n")
	for i, row := range items {
		b.WriteString(fmt.Sprintf("%d. %s — %s\n", i+1, escapeHTML(row.Artist), escapeHTML(row.Title)))
	}
	totalFmt := loc.T(&i18n.LocalizeConfig{MessageID: localization.PlaylistTotalCount.ID})
	totalMsg := fmt.Sprintf(totalFmt, len(items))
	b.WriteString("\n")
	b.WriteString(escapeHTML(totalMsg))

	// Row 1: number buttons 1, 2, 3, ...
	numberRow := []gotgbot.InlineKeyboardButton{}
	for i := range items {
		idx := i + 1
		numberRow = append(numberRow, gotgbot.InlineKeyboardButton{
			Text:         strconv.Itoa(idx),
			CallbackData: fmt.Sprintf("playlist:send:%d", items[i].ID),
		})
	}
	closeLabel := loc.T(&i18n.LocalizeConfig{MessageID: localization.CloseButton.ID})
	keyboard := [][]gotgbot.InlineKeyboardButton{
		numberRow,
		{{Text: "❌ " + closeLabel, CallbackData: "close"}},
	}

	_, _ = bot.SendMessage(chatID, b.String(), &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeHTML,
		ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
	})
	return nil
}

func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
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

// PlaylistSendHandler handles callback "playlist:send:<user_playlist_id>" — send the chosen song as audio.
func PlaylistSendHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	callback := ctx.CallbackQuery
	if callback == nil {
		return nil
	}
	data := callback.Data
	if !strings.HasPrefix(data, "playlist:send:") {
		return nil
	}
	idStr := strings.TrimPrefix(data, "playlist:send:")
	itemID, err := strconv.ParseInt(idStr, 10, 32)
	if err != nil {
		logger.L.Warnf("Invalid playlist send id: %s", idStr)
		_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "❌", ShowAlert: true})
		return nil
	}
	userID := callback.From.Id
	chatID := callback.Message.GetChat().Id

	language := "uz"
	if chat, err := util.ChatFromContext(ctx); err == nil && chat != nil && chat.Language != "" && chat.Language != "XX" {
		language = chat.Language
	}
	loc := localization.New(language)

	items, err := database.Q().ListUserPlaylistByUser(context.Background(), userID)
	if err != nil {
		logger.L.Errorf("ListUserPlaylistByUser: %v", err)
		_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "❌", ShowAlert: true})
		return nil
	}
	var idx int = -1
	for i := range items {
		if items[i].ID == int32(itemID) {
			idx = i
			break
		}
	}
	if idx < 0 {
		_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "❌", ShowAlert: true})
		return nil
	}

	item := items[idx]
	caption := fmt.Sprintf("%s — %s", item.Artist, item.Title)
	removeLabel := loc.T(&i18n.LocalizeConfig{MessageID: localization.RemoveFromPlaylistButton.ID})
	keyboard := [][]gotgbot.InlineKeyboardButton{
		{{Text: removeLabel, CallbackData: fmt.Sprintf("playlist:remove:%d", item.ID)}},
	}
	_, err = bot.SendAudio(chatID, gotgbot.InputFileByID(item.FileID), &gotgbot.SendAudioOpts{
		Title:       item.Title,
		Performer:   item.Artist,
		Caption:     caption,
		ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
	})
	if err != nil {
		logger.L.Warnf("SendAudio for playlist item %d: %v", item.ID, err)
		_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "❌", ShowAlert: true})
		return nil
	}
	_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{ShowAlert: false})
	return nil
}
