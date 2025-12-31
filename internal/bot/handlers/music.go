package handlers

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/callbackquery"
	"github.com/govdbot/govd/internal/core"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/localization"
	"github.com/govdbot/govd/internal/music"
	"github.com/govdbot/govd/internal/util"
)

var musicRecognizer *music.Recognizer

func init() {
	musicRecognizer = music.NewRecognizer()
}

// MusicRecognitionHandler handles music recognition from video messages
func MusicRecognitionHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	callback := ctx.CallbackQuery
	if callback == nil || callback.Message == nil {
		return ext.EndGroups
	}

	// Answer callback to remove loading state
	_, err := callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "🎵 Qo'shiq aniqlanmoqda...",
	})
	if err != nil {
		logger.L.Warnf("failed to answer callback: %v", err)
	}

	msg := callback.Message
	chatID := msg.GetChat().Id

	// Check if message has video
	var video *gotgbot.Video
	if msg.Video != nil {
		video = msg.Video
	} else if msg.Document != nil && strings.HasPrefix(msg.Document.MimeType, "video/") {
		// Handle video as document
		return sendError(bot, chatID, "❌ Bu funksiya faqat videolar uchun!")
	} else {
		return sendError(bot, chatID, "❌ Bu funksiya faqat videolar uchun!")
	}

	// Send processing message
	statusMsg, err := bot.SendMessage(chatID, "🎵 **Qo'shiq aniqlanmoqda...**\n\n⏳ Iltimos, kuting...", &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeMarkdown,
	})
	if err != nil {
		logger.L.Errorf("failed to send status message: %v", err)
		return ext.EndGroups
	}

	// Download video
	videoFile, err := bot.GetFile(video.FileId, nil)
	if err != nil {
		statusMsg.EditText(bot, chatID, "❌ Video yuklab olinmadi", nil)
		return ext.EndGroups
	}

	// Create temp directory
	tempDir := filepath.Join(os.TempDir(), fmt.Sprintf("music_%d", chatID))
	os.MkdirAll(tempDir, 0755)
	defer os.RemoveAll(tempDir)

	videoPath := filepath.Join(tempDir, "video.mp4")
	
	// Download video file
	err = bot.DownloadFile(videoFile.FilePath, videoPath, nil)
	if err != nil {
		statusMsg.EditText(bot, chatID, "❌ Video yuklab olinmadi", nil)
		return ext.EndGroups
	}

	// Recognize music using ACRCloud and AudD
	song, err := musicRecognizer.RecognizeMusic(videoPath)
	if err != nil {
		statusMsg.EditText(bot, chatID, 
			fmt.Sprintf("❌ **Qo'shiq aniqlanmadi**\n\n%s\n\nBoshqa video bilan urinib ko'ring.", err.Error()),
			&gotgbot.EditMessageTextOpts{
				ParseMode: gotgbot.ParseModeMarkdown,
			})
		return ext.EndGroups
	}

	// Format song info
	var infoParts []string
	infoParts = append(infoParts, fmt.Sprintf("🎵 **%s**", escapeMarkdown(song.Title)))
	if song.Artist != "" {
		infoParts = append(infoParts, fmt.Sprintf("👤 %s", escapeMarkdown(song.Artist)))
	}
	if song.Album != "" {
		infoParts = append(infoParts, fmt.Sprintf("💿 %s", escapeMarkdown(song.Album)))
	}
	if song.Year > 0 {
		infoParts = append(infoParts, fmt.Sprintf("📅 %d", song.Year))
	}
	if song.Duration > 0 {
		infoParts = append(infoParts, fmt.Sprintf("⏱ %s", music.FormatDuration(song.Duration)))
	}

	infoText := strings.Join(infoParts, "\n")

	_, err = statusMsg.EditText(bot, chatID, infoText, &gotgbot.EditMessageTextOpts{
		ParseMode:             gotgbot.ParseModeMarkdown,
		DisableWebPagePreview: true,
	})
	if err != nil {
		logger.L.Errorf("failed to edit message: %v", err)
	}

	return ext.EndGroups
}

// MusicSearchHandler handles song search
func MusicSearchHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	callback := ctx.CallbackQuery
	if callback == nil {
		return ext.EndGroups
	}

	// Extract query from callback data
	data := callback.Data
	if !strings.HasPrefix(data, "music:search:") {
		return ext.EndGroups
	}

	query := strings.TrimPrefix(data, "music:search:")
	
	// Handle direct search (user wants to search without recognition)
	if query == "direct" {
		// Ask user for search query
		msg := callback.Message
		chatID := msg.GetChat().Id
		
		_, err := callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text: "Qo'shiq nomini yuboring",
		})
		if err != nil {
			logger.L.Warnf("failed to answer callback: %v", err)
		}
		
		_, err = bot.SendMessage(chatID, 
			"🔍 **Qo'shiq qidirish**\n\nQo'shiq nomi yoki ijrochi ismini yuboring:", 
			&gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeMarkdown,
			})
		return ext.EndGroups
	}
	
	// Answer callback
	_, err := callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "🔍 Qidirilmoqda...",
	})
	if err != nil {
		logger.L.Warnf("failed to answer callback: %v", err)
	}

	msg := callback.Message
	chatID := msg.GetChat().Id

	// Send searching message
	statusMsg, err := bot.SendMessage(chatID, "🔍 **Qo'shiq qidirilmoqda...**", &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeMarkdown,
	})
	if err != nil {
		return ext.EndGroups
	}

	// Search for songs
	results, err := music.SearchSong(query)
	if err != nil || len(results) == 0 {
		statusMsg.EditText(bot, chatID, 
			fmt.Sprintf("❌ **Qo'shiq topilmadi**\n\n\"%s\" uchun natijalar topilmadi.", escapeMarkdown(query)),
			&gotgbot.EditMessageTextOpts{
				ParseMode: gotgbot.ParseModeMarkdown,
			})
		return ext.EndGroups
	}

	// Format results
	var resultLines []string
	resultLines = append(resultLines, fmt.Sprintf("🎵 **Topilgan qo'shiqlar:**\n"))

	for i, result := range results {
		if i >= 5 { // Limit to 5 results
			break
		}
		line := fmt.Sprintf("%d. %s", i+1, escapeMarkdown(result.Title))
		if result.Artist != "" {
			line += fmt.Sprintf(" - %s", escapeMarkdown(result.Artist))
		}
		if result.Duration != "" {
			line += fmt.Sprintf(" (%s)", result.Duration)
		}
		resultLines = append(resultLines, line)
	}

	resultText := strings.Join(resultLines, "\n")
	resultText += "\n\n📥 Qo'shiqni yuklab olish uchun raqamni tanlang:"

	// Create keyboard with song options
	var keyboard [][]gotgbot.InlineKeyboardButton
	for i, result := range results {
		if i >= 5 {
			break
		}
		keyboard = append(keyboard, []gotgbot.InlineKeyboardButton{
			{
				Text:         fmt.Sprintf("%d. %s", i+1, result.Title),
				CallbackData: fmt.Sprintf("music:download:%s", result.URL),
			},
		})
	}

	statusMsg.EditText(bot, chatID, resultText, &gotgbot.EditMessageTextOpts{
		ParseMode:             gotgbot.ParseModeMarkdown,
		ReplyMarkup:           &gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
		DisableWebPagePreview: true,
	})

	return ext.EndGroups
}

// MusicDownloadHandler handles song download
func MusicDownloadHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	callback := ctx.CallbackQuery
	if callback == nil {
		return ext.EndGroups
	}

	// Extract URL from callback data
	data := callback.Data
	if !strings.HasPrefix(data, "music:download:") {
		return ext.EndGroups
	}

	songURL := strings.TrimPrefix(data, "music:download:")

	// Answer callback
	_, err := callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "📥 Yuklanmoqda...",
	})
	if err != nil {
		logger.L.Warnf("failed to answer callback: %v", err)
	}

	msg := callback.Message
	chatID := msg.GetChat().Id

	// Send downloading message
	statusMsg, err := bot.SendMessage(chatID, "📥 **Qo'shiq yuklanmoqda...**", &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeMarkdown,
	})
	if err != nil {
		return ext.EndGroups
	}

	// For now, send the URL as a message
	// In production, you'd download and send the audio file
	statusMsg.EditText(bot, chatID, 
		fmt.Sprintf("📥 **Qo'shiq yuklab olish**\n\n🔗 %s\n\n⚠️ Qo'shiqni yuklab olish funksiyasi hozircha ishlab chiqilmoqda.", songURL),
		&gotgbot.EditMessageTextOpts{
			ParseMode: gotgbot.ParseModeMarkdown,
		})

	return ext.EndGroups
}

func sendError(bot *gotgbot.Bot, chatID int64, text string) error {
	_, err := bot.SendMessage(chatID, text, nil)
	return err
}

func escapeMarkdown(text string) string {
	// Escape Markdown special characters
	replacer := strings.NewReplacer(
		"_", "\\_",
		"*", "\\*",
		"[", "\\[",
		"]", "\\]",
		"(", "\\(",
		")", "\\)",
		"~", "\\~",
		"`", "\\`",
		">", "\\>",
		"#", "\\#",
		"+", "\\+",
		"-", "\\-",
		"=", "\\=",
		"|", "\\|",
		"{", "\\{",
		"}", "\\}",
		".", "\\.",
		"!", "\\!",
	)
	return replacer.Replace(text)
}

