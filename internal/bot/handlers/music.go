package handlers

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/music"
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
	if msg == nil {
		logger.L.Error("Callback message is nil")
		return ext.EndGroups
	}

	// Check if message is accessible
	accessibleMsg, ok := msg.(*gotgbot.Message)
	if !ok {
		logger.L.Errorf("Callback message is not accessible: %T", msg)
		return ext.EndGroups
	}

	chatID := accessibleMsg.GetChat().Id
	logger.L.Infof("Processing music recognition request from chat %d, message ID %d", chatID, accessibleMsg.MessageId)

	// Check if message has video
	var video *gotgbot.Video
	if accessibleMsg.Video != nil {
		video = accessibleMsg.Video
		logger.L.Infof("Found video in message: FileID=%s, Duration=%d", video.FileId, video.Duration)
	} else if accessibleMsg.Document != nil && strings.HasPrefix(accessibleMsg.Document.MimeType, "video/") {
		// Handle video as document
		logger.L.Warnf("Video found as document, not supported yet")
		return sendError(bot, chatID, "❌ Bu funksiya faqat videolar uchun!")
	} else {
		logger.L.Errorf("No video found in message. Video=%v, Document=%v, Photo=%v", 
			accessibleMsg.Video != nil, accessibleMsg.Document != nil, len(accessibleMsg.Photo) > 0)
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

	// Get file info
	videoFile, err := bot.GetFile(video.FileId, nil)
	if err != nil {
		statusMsg.EditText(bot, "❌ Video yuklab olinmadi", nil)
		return ext.EndGroups
	}

	// Create temp directory
	tempDir := filepath.Join(os.TempDir(), fmt.Sprintf("music_%d", chatID))
	os.MkdirAll(tempDir, 0755)
	defer os.RemoveAll(tempDir)

	videoPath := filepath.Join(tempDir, "video.mp4")
	
	// Download video file using HTTP
	fileURL := fmt.Sprintf("https://api.telegram.org/file/bot%s/%s", config.Env.BotToken, videoFile.FilePath)
	resp, err := http.Get(fileURL)
	if err != nil {
		logger.L.Errorf("Failed to download video file: %v", err)
		statusMsg.EditText(bot, "❌ Video yuklab olinmadi", nil)
		return ext.EndGroups
	}
	defer resp.Body.Close()

	// Save to file
	outFile, err := os.Create(videoPath)
	if err != nil {
		logger.L.Errorf("Failed to create video file: %v", err)
		statusMsg.EditText(bot, "❌ Video yuklab olinmadi", nil)
		return ext.EndGroups
	}
	defer outFile.Close()

	_, err = io.Copy(outFile, resp.Body)
	if err != nil {
		logger.L.Errorf("Failed to save video file: %v", err)
		statusMsg.EditText(bot, "❌ Video yuklab olinmadi", nil)
		return ext.EndGroups
	}
	
	logger.L.Infof("Video downloaded successfully: %s", videoPath)

	// Recognize music using ACRCloud and AudD
	logger.L.Infof("Starting music recognition for video: %s", videoPath)
	song, err := musicRecognizer.RecognizeMusic(videoPath)
	if err != nil {
		logger.L.Errorf("Music recognition failed: %v", err)
		// Provide user-friendly error message
		errorMsg := "❌ **Qo'shiq aniqlanmadi**\n\n"
		if strings.Contains(err.Error(), "credentials not configured") {
			errorMsg += "Musiqa aniqlash xizmati sozlangan emas.\n\nIltimos, administrator bilan bog'laning."
		} else if strings.Contains(err.Error(), "ffmpeg") {
			errorMsg += "Video audio qismini ajratib bo'lmadi.\n\nBoshqa video bilan urinib ko'ring."
		} else {
			errorMsg += "Qo'shiq topilmadi yoki xatolik yuz berdi.\n\nBoshqa video bilan urinib ko'ring."
		}
		_, _, editErr := statusMsg.EditText(bot, errorMsg, &gotgbot.EditMessageTextOpts{
			ParseMode: gotgbot.ParseModeMarkdown,
		})
		if editErr != nil {
			logger.L.Errorf("Failed to edit error message: %v", editErr)
			// Send as new message if edit fails
			bot.SendMessage(chatID, errorMsg, &gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeMarkdown,
			})
		}
		return ext.EndGroups
	}
	
	logger.L.Infof("Music recognized successfully: %s - %s", song.Artist, song.Title)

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

	// Update status message with recognized song info
	logger.L.Infof("Sending music recognition result: %s", infoText)
	_, _, err = statusMsg.EditText(bot, infoText, &gotgbot.EditMessageTextOpts{
		ParseMode: gotgbot.ParseModeMarkdown,
	})
	if err != nil {
		logger.L.Errorf("Failed to edit music recognition result: %v", err)
		// Try sending as a new message if edit fails
		_, sendErr := bot.SendMessage(chatID, infoText, &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeMarkdown,
		})
		if sendErr != nil {
			logger.L.Errorf("Failed to send music recognition result as new message: %v", sendErr)
		} else {
			logger.L.Infof("Successfully sent music recognition result as new message")
		}
	} else {
		logger.L.Infof("Successfully updated message with music recognition result")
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
		if msg == nil {
			return ext.EndGroups
		}
		accessibleMsg, ok := msg.(*gotgbot.Message)
		if !ok {
			return ext.EndGroups
		}
		chatID := accessibleMsg.GetChat().Id
		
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
	if msg == nil {
		return ext.EndGroups
	}
	accessibleMsg, ok := msg.(*gotgbot.Message)
	if !ok {
		return ext.EndGroups
	}
	chatID := accessibleMsg.GetChat().Id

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
		statusMsg.EditText(bot, 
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

	statusMsg.EditText(bot, resultText, &gotgbot.EditMessageTextOpts{
		ParseMode:   gotgbot.ParseModeMarkdown,
		ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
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
	if msg == nil {
		return ext.EndGroups
	}
	accessibleMsg, ok := msg.(*gotgbot.Message)
	if !ok {
		return ext.EndGroups
	}
	chatID := accessibleMsg.GetChat().Id

	// Send downloading message
	statusMsg, err := bot.SendMessage(chatID, "📥 **Qo'shiq yuklanmoqda...**", &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeMarkdown,
	})
	if err != nil {
		return ext.EndGroups
	}

	// For now, send the URL as a message
	// In production, you'd download and send the audio file
	statusMsg.EditText(bot, 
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

