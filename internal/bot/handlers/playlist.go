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

const playlistPageSize = 10

// playlistPageItems returns the slice of playlist item indices for the given page (0-based).
func playlistPageStartEnd(total int, page int) (start, end int) {
	start = page * playlistPageSize
	if start >= total {
		return total, total
	}
	end = start + playlistPageSize
	if end > total {
		end = total
	}
	return start, end
}

// buildPlaylistPageMessage builds message text and keyboard for a single page of playlist items.
// items must have at least (end) elements; list numbers are 1-based global (start+1 to end).
func buildPlaylistPageMessage(loc *localization.Localizer, title string, items []struct {
	ID     int32
	Artist string
	Title  string
}, total int, page int) (text string, keyboard [][]gotgbot.InlineKeyboardButton) {
	start, end := playlistPageStartEnd(total, page)
	pageItems := items[start:end]

	var b strings.Builder
	b.WriteString("🎵 <b>")
	b.WriteString(escapeHTML(title))
	b.WriteString("</b>\n\n")
	for i, row := range pageItems {
		globalNum := start + i + 1
		b.WriteString(fmt.Sprintf("%d. %s — %s\n", globalNum, escapeHTML(row.Artist), escapeHTML(row.Title)))
	}
	totalFmt := loc.T(&i18n.LocalizeConfig{MessageID: localization.PlaylistTotalCount.ID})
	totalMsg := fmt.Sprintf(totalFmt, total)
	b.WriteString("\n")
	b.WriteString(escapeHTML(totalMsg))

	// Number buttons for this page (max 8 per row — Telegram limit)
	const maxButtonsPerRow = 8
	var numberRows [][]gotgbot.InlineKeyboardButton
	for i := range pageItems {
		globalNum := start + i + 1
		btn := gotgbot.InlineKeyboardButton{
			Text:         strconv.Itoa(globalNum),
			CallbackData: fmt.Sprintf("playlist:send:%d", pageItems[i].ID),
		}
		if len(numberRows) == 0 || len(numberRows[len(numberRows)-1]) >= maxButtonsPerRow {
			numberRows = append(numberRows, []gotgbot.InlineKeyboardButton{})
		}
		numberRows[len(numberRows)-1] = append(numberRows[len(numberRows)-1], btn)
	}
	closeLabel := loc.T(&i18n.LocalizeConfig{MessageID: localization.CloseButton.ID})

	keyboard = make([][]gotgbot.InlineKeyboardButton, 0, len(numberRows)+2)
	for _, row := range numberRows {
		keyboard = append(keyboard, row)
	}

	// Pagination row: < and > buttons
	totalPages := (total + playlistPageSize - 1) / playlistPageSize
	if totalPages > 1 {
		navRow := []gotgbot.InlineKeyboardButton{}
		if page > 0 {
			navRow = append(navRow, gotgbot.InlineKeyboardButton{
				Text:         "◀️",
				CallbackData: fmt.Sprintf("playlist:page:%d", page-1),
			})
		}
		if page < totalPages-1 {
			navRow = append(navRow, gotgbot.InlineKeyboardButton{
				Text:         "▶️",
				CallbackData: fmt.Sprintf("playlist:page:%d", page+1),
			})
		}
		if len(navRow) > 0 {
			keyboard = append(keyboard, navRow)
		}
	}

	keyboard = append(keyboard, []gotgbot.InlineKeyboardButton{{Text: "❌ " + closeLabel, CallbackData: "close"}})
	return b.String(), keyboard
}

// PlaylistHandler handles /playlist — one message with bold title, first page of songs, number buttons, and pagination.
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

	// Convert to minimal struct for helper (avoid referencing generated type in buildPlaylistPageMessage)
	flat := make([]struct {
		ID     int32
		Artist string
		Title  string
	}, len(items))
	for i := range items {
		flat[i].ID = items[i].ID
		flat[i].Artist = items[i].Artist
		flat[i].Title = items[i].Title
	}

	text, keyboard := buildPlaylistPageMessage(loc, title, flat, len(items), 0)
	_, _ = bot.SendMessage(chatID, text, &gotgbot.SendMessageOpts{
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

// PlaylistPageHandler handles callback "playlist:page:<page>" — switch to another page of the playlist.
func PlaylistPageHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	callback := ctx.CallbackQuery
	if callback == nil || callback.Message == nil {
		return nil
	}
	data := callback.Data
	if !strings.HasPrefix(data, "playlist:page:") {
		return nil
	}
	pageStr := strings.TrimPrefix(data, "playlist:page:")
	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 0 {
		_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{ShowAlert: false})
		return nil
	}
	userID := callback.From.Id
	chatID := callback.Message.GetChat().Id
	messageID := callback.Message.GetMessageId()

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
	total := len(items)
	start, end := playlistPageStartEnd(total, page)
	if start >= end {
		_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{ShowAlert: false})
		return nil
	}

	flat := make([]struct {
		ID     int32
		Artist string
		Title  string
	}, len(items))
	for i := range items {
		flat[i].ID = items[i].ID
		flat[i].Artist = items[i].Artist
		flat[i].Title = items[i].Title
	}
	title := loc.T(&i18n.LocalizeConfig{MessageID: localization.PlaylistTitle.ID})
	text, keyboard := buildPlaylistPageMessage(loc, title, flat, total, page)

	_, _, editErr := bot.EditMessageText(text, &gotgbot.EditMessageTextOpts{
		ChatId:      chatID,
		MessageId:   messageID,
		ParseMode:   gotgbot.ParseModeHTML,
		ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
	})
	if editErr != nil {
		logger.L.Warnf("EditMessageText playlist page: %v", editErr)
	}
	_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{ShowAlert: false})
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
