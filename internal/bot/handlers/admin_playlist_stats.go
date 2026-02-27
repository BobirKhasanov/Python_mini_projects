package handlers

import (
	"context"
	"fmt"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/util"
)

var (
	playlistStatsMessageID   int64
	playlistStatsChatID      int64
	playlistStatsUpdateTicker *time.Ticker
	playlistStatsUpdateStop   chan struct{}
)

const playlistStatsMaxUsers = 50

// AdminPlaylistStatsHandler shows playlist statistics (songs per user) with auto-refresh.
func AdminPlaylistStatsHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	ok := util.IsBotAdmin(ctx)
	if !ok {
		return ext.EndGroups
	}
	if ctx.CallbackQuery == nil {
		return ext.EndGroups
	}

	text, err := formatPlaylistStatsMessage()
	if err != nil {
		ctx.CallbackQuery.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "Playlist statistikasini olishda xatolik",
			ShowAlert: true,
		})
		return nil
	}

	keyboard := getPlaylistStatsKeyboard()
	ctx.CallbackQuery.Answer(bot, nil)
	msg, isEdited, err := ctx.EffectiveMessage.EditText(
		bot, text,
		&gotgbot.EditMessageTextOpts{
			ReplyMarkup: keyboard,
			ParseMode:   gotgbot.ParseModeHTML,
		},
	)
	if err != nil {
		return err
	}

	if msg != nil && isEdited {
		playlistStatsMessageID = msg.MessageId
		playlistStatsChatID = msg.GetChat().Id
		if playlistStatsUpdateTicker == nil {
			startPlaylistStatsAutoUpdate(bot)
		}
	}

	return nil
}

func startPlaylistStatsAutoUpdate(bot *gotgbot.Bot) {
	if playlistStatsUpdateTicker != nil {
		return
	}
	playlistStatsUpdateTicker = time.NewTicker(5 * time.Second)
	playlistStatsUpdateStop = make(chan struct{})

	go func() {
		for {
			select {
			case <-playlistStatsUpdateTicker.C:
				if playlistStatsMessageID != 0 && playlistStatsChatID != 0 {
					text, err := formatPlaylistStatsMessage()
					if err != nil {
						continue
					}
					keyboard := getPlaylistStatsKeyboard()
					bot.EditMessageText(
						text,
						&gotgbot.EditMessageTextOpts{
							ChatId:      playlistStatsChatID,
							MessageId:   playlistStatsMessageID,
							ReplyMarkup: keyboard,
							ParseMode:   gotgbot.ParseModeHTML,
						},
					)
				}
			case <-playlistStatsUpdateStop:
				return
			}
		}
	}()
}

func stopPlaylistStatsAutoUpdate() {
	if playlistStatsUpdateTicker != nil {
		playlistStatsUpdateTicker.Stop()
		playlistStatsUpdateTicker = nil
	}
	if playlistStatsUpdateStop != nil {
		close(playlistStatsUpdateStop)
		playlistStatsUpdateStop = nil
	}
	playlistStatsMessageID = 0
	playlistStatsChatID = 0
}

func formatPlaylistStatsMessage() (string, error) {
	ctx := context.Background()
	rows, err := database.Q().GetPlaylistStatsByUser(ctx)
	if err != nil {
		return "", err
	}

	var totalUsers int64
	var totalSongs int64
	for _, r := range rows {
		totalUsers++
		totalSongs += r.SongCount
	}

	msg := fmt.Sprintf(`📋 <b>Playlist statistikasi</b>

<b>Jami:</b> %d foydalanuvchi, %d ta qo'shiq

<b>Foydalanuvchi bo'yicha (User ID — qo'shiqlar soni):</b>
`, totalUsers, totalSongs)

	limit := playlistStatsMaxUsers
	if len(rows) < limit {
		limit = len(rows)
	}
	for i := 0; i < limit; i++ {
		r := rows[i]
		msg += fmt.Sprintf("  • <code>%d</code>: %d ta qo'shiq\n", r.UserID, r.SongCount)
	}
	if len(rows) > playlistStatsMaxUsers {
		msg += fmt.Sprintf("\n... va yana %d ta foydalanuvchi.", len(rows)-playlistStatsMaxUsers)
	}

	return msg, nil
}

func getPlaylistStatsKeyboard() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{Text: "🔄 Yangilash", CallbackData: "admin:playlist_stats"},
			},
			{
				{Text: "⬅️ Admin Panelga Qaytish", CallbackData: "admin:panel"},
			},
		},
	}
}
