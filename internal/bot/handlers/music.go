package handlers

import (
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/music"
)

// Simple in-memory cache for URL mapping (use Redis in production)
var urlCache = make(map[string]string)
var urlCacheMutex sync.RWMutex

func storeURLCache(key, url string) {
	urlCacheMutex.Lock()
	defer urlCacheMutex.Unlock()
	urlCache[key] = url
}

func getURLCache(key string) (string, bool) {
	urlCacheMutex.RLock()
	defer urlCacheMutex.RUnlock()
	url, ok := urlCache[key]
	return url, ok
}

var (
	musicRecognizer     *music.Recognizer
	musicRecognizerOnce sync.Once
)

// getMusicRecognizer returns the music recognizer, initializing it lazily
func getMusicRecognizer() *music.Recognizer {
	musicRecognizerOnce.Do(func() {
		musicRecognizer = music.NewRecognizer()
	})
	return musicRecognizer
}

// MusicRecognitionHandler handles music recognition from video messages
func MusicRecognitionHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	logger.L.Infof("MusicRecognitionHandler called with callback data: %s", func() string {
		if ctx.CallbackQuery != nil {
			return ctx.CallbackQuery.Data
		}
		return "nil"
	}())
	
	callback := ctx.CallbackQuery
	if callback == nil {
		logger.L.Warn("MusicRecognitionHandler: callback is nil")
		return ext.EndGroups
	}

	// Answer callback to remove loading state
	_, err := callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "🎵 Qo'shiq aniqlanmoqda...",
	})
	if err != nil {
		logger.L.Warnf("failed to answer callback: %v", err)
	}

	// Use EffectiveMessage which handles MaybeInaccessibleMessage automatically
	msg := ctx.EffectiveMessage
	if msg == nil {
		logger.L.Error("EffectiveMessage is nil")
		return ext.EndGroups
	}

	chatID := msg.GetChat().Id
	logger.L.Infof("Processing music recognition request from chat %d, message ID %d", chatID, msg.MessageId)

	// Check if message has video
	var video *gotgbot.Video
	if msg.Video != nil {
		video = msg.Video
		logger.L.Infof("Found video in message: FileID=%s, Duration=%d", video.FileId, video.Duration)
	} else if msg.Document != nil && strings.HasPrefix(msg.Document.MimeType, "video/") {
		// Handle video as document
		logger.L.Warnf("Video found as document, not supported yet")
		return sendError(bot, chatID, "❌ Bu funksiya faqat videolar uchun!")
	} else {
		logger.L.Errorf("No video found in message. Video=%v, Document=%v, Photo=%v", 
			msg.Video != nil, msg.Document != nil, len(msg.Photo) > 0)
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

	// Recognize music using ACRCloud/AudD to get song title and artist
	logger.L.Infof("Starting music recognition for video: %s", videoPath)
	song, err := getMusicRecognizer().RecognizeMusic(videoPath)
	
	var searchQuery string
	if err != nil {
		logger.L.Warnf("Music recognition failed, will try generic search: %v", err)
		// If recognition fails, we can't search for specific songs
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
			bot.SendMessage(chatID, errorMsg, &gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeMarkdown,
			})
		}
		return ext.EndGroups
	}
	
	logger.L.Infof("Music recognized successfully: %s - %s", song.Artist, song.Title)

	// Build search query from recognized song
	if song.Artist != "" && song.Title != "" {
		searchQuery = fmt.Sprintf("%s %s", song.Artist, song.Title)
	} else if song.Title != "" {
		searchQuery = song.Title
	} else {
		searchQuery = fmt.Sprintf("%s %s", song.Artist, song.Title)
	}

	// Search for song variants using FastSaverAPI
	logger.L.Infof("Searching for song variants: %s", searchQuery)
	results, searchErr := music.SearchMusicByQuery(searchQuery)
	if searchErr != nil || len(results) == 0 {
		logger.L.Warnf("FastSaverAPI search failed, showing recognized song info only: %v", searchErr)
		// Fallback: show recognized song info without download options
		var infoParts []string
		infoParts = append(infoParts, fmt.Sprintf("🎵 **%s**", escapeMarkdown(song.Title)))
		if song.Artist != "" {
			infoParts = append(infoParts, fmt.Sprintf("👤 %s", escapeMarkdown(song.Artist)))
		}
		if song.Album != "" {
			infoParts = append(infoParts, fmt.Sprintf("💿 %s", escapeMarkdown(song.Album)))
		}
		if song.Duration > 0 {
			infoParts = append(infoParts, fmt.Sprintf("⏱ %s", music.FormatDuration(song.Duration)))
		}
		infoText := strings.Join(infoParts, "\n")
		infoText += "\n\n❌ Qo'shiq varianti topilmadi."

		_, _, editErr := statusMsg.EditText(bot, infoText, &gotgbot.EditMessageTextOpts{
			ParseMode: gotgbot.ParseModeMarkdown,
		})
		if editErr != nil {
			bot.SendMessage(chatID, infoText, &gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeMarkdown,
			})
		}
		return ext.EndGroups
	}

	// Limit to 5 results
	if len(results) > 5 {
		results = results[:5]
	}

	// Format results like in the screenshot: "Artist — Title"
	var resultLines []string
	for i, result := range results {
		line := ""
		if result.Artist != "" {
			line = fmt.Sprintf("%s — %s", escapeMarkdown(result.Artist), escapeMarkdown(result.Title))
		} else {
			line = escapeMarkdown(result.Title)
		}
		if result.Duration != "" {
			line += fmt.Sprintf(" (%s)", result.Duration)
		}
		resultLines = append(resultLines, fmt.Sprintf("%d. %s", i+1, line))
	}

	// Build result text with artist and title header
	resultText := ""
	if song.Artist != "" && song.Title != "" {
		resultText = fmt.Sprintf("🎵 **%s — %s**\n\n", escapeMarkdown(song.Artist), escapeMarkdown(song.Title))
	} else {
		resultText = fmt.Sprintf("🎵 **%s**\n\n", escapeMarkdown(song.Title))
	}
	resultText += strings.Join(resultLines, "\n")

	// Create keyboard with numbered buttons (1, 2, 3, 4, 5)
	// Use base64 encoding for URLs to fit in callback_data (64 bytes limit)
	var keyboard [][]gotgbot.InlineKeyboardButton
	for i, result := range results {
		// Encode URL using base64 to make it shorter and safe
		encodedURL := base64.StdEncoding.EncodeToString([]byte(result.URL))
		callbackData := fmt.Sprintf("music:download:%s", encodedURL)
		
		// Telegram callback_data has 64 byte limit, truncate if needed
		if len(callbackData) > 64 {
			// Use a hash instead if URL is too long
			hash := fmt.Sprintf("%x", md5.Sum([]byte(result.URL)))
			callbackData = fmt.Sprintf("music:download:%s", hash)
			// Store URL mapping in a simple cache (for production, use Redis or similar)
			storeURLCache(hash, result.URL)
		}
		
		keyboard = append(keyboard, []gotgbot.InlineKeyboardButton{
			{
				Text:         fmt.Sprintf("%d", i+1),
				CallbackData: callbackData,
			},
		})
	}

	// Update status message with song variants
	_, _, err = statusMsg.EditText(bot, resultText, &gotgbot.EditMessageTextOpts{
		ParseMode:   gotgbot.ParseModeMarkdown,
		ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
	})
	if err != nil {
		logger.L.Errorf("Failed to edit message with song variants: %v", err)
		bot.SendMessage(chatID, resultText, &gotgbot.SendMessageOpts{
			ParseMode:   gotgbot.ParseModeMarkdown,
			ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
		})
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
		msg := ctx.EffectiveMessage
		if msg == nil {
			return ext.EndGroups
		}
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

	msg := ctx.EffectiveMessage
	if msg == nil {
		return ext.EndGroups
	}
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

	encodedData := strings.TrimPrefix(data, "music:download:")
	
	// Decode URL (try base64 first, fallback to direct or hash lookup)
	var songURL string
	if decoded, err := base64.StdEncoding.DecodeString(encodedData); err == nil {
		songURL = string(decoded)
	} else {
		// Try hash lookup
		if url, ok := getURLCache(encodedData); ok {
			songURL = url
		} else {
			songURL = encodedData // Fallback to direct URL
		}
	}

	if songURL == "" {
		logger.L.Errorf("Failed to decode song URL from callback data")
		return ext.EndGroups
	}

	// Answer callback
	_, err := callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
		Text: "📥 Yuklanmoqda...",
	})
	if err != nil {
		logger.L.Warnf("failed to answer callback: %v", err)
	}

	msg := ctx.EffectiveMessage
	if msg == nil {
		return ext.EndGroups
	}
	chatID := msg.GetChat().Id

	// Send downloading message
	statusMsg, err := bot.SendMessage(chatID, "📥 **Qo'shiq yuklanmoqda...**", &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeMarkdown,
	})
	if err != nil {
		return ext.EndGroups
	}

	// Download audio using yt-dlp
	tempDir := filepath.Join(os.TempDir(), fmt.Sprintf("music_download_%d", chatID))
	os.MkdirAll(tempDir, 0755)
	defer os.RemoveAll(tempDir)

	audioPath := filepath.Join(tempDir, "audio.%(ext)s")
	
	logger.L.Infof("Downloading audio from: %s", songURL)
	
	// Use yt-dlp to download audio
	cmd := exec.Command("yt-dlp",
		"-x",                    // Extract audio
		"--audio-format", "mp3", // Convert to MP3
		"--audio-quality", "0",  // Best quality
		"-o", audioPath,         // Output path
		songURL,
	)
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		logger.L.Errorf("yt-dlp failed: %v, output: %s", err, string(output))
		_, _, editErr := statusMsg.EditText(bot, 
			"❌ **Xatolik**\n\nQo'shiqni yuklab bo'lmadi. Iltimos, qayta urinib ko'ring.",
			&gotgbot.EditMessageTextOpts{
				ParseMode: gotgbot.ParseModeMarkdown,
			})
		if editErr != nil {
			bot.SendMessage(chatID, "❌ Qo'shiqni yuklab bo'lmadi.", nil)
		}
		return ext.EndGroups
	}

	// Find the downloaded file (yt-dlp may add extension)
	var audioFile string
	files, _ := os.ReadDir(tempDir)
	for _, file := range files {
		if !file.IsDir() && (strings.HasSuffix(file.Name(), ".mp3") || 
			strings.HasSuffix(file.Name(), ".m4a") || 
			strings.HasSuffix(file.Name(), ".ogg")) {
			audioFile = filepath.Join(tempDir, file.Name())
			break
		}
	}

	if audioFile == "" {
		logger.L.Errorf("Audio file not found after download")
		_, _, editErr := statusMsg.EditText(bot, 
			"❌ **Xatolik**\n\nYuklangan fayl topilmadi.",
			&gotgbot.EditMessageTextOpts{
				ParseMode: gotgbot.ParseModeMarkdown,
			})
		if editErr != nil {
			bot.SendMessage(chatID, "❌ Xatolik yuz berdi.", nil)
		}
		return ext.EndGroups
	}

	logger.L.Infof("Audio downloaded successfully: %s", audioFile)

	// Send audio file
	file, err := os.Open(audioFile)
	if err != nil {
		logger.L.Errorf("Failed to open audio file: %v", err)
		return ext.EndGroups
	}
	defer file.Close()

	// Delete status message and send audio
	statusMsg.Delete(bot, nil)
	
	audioInput := gotgbot.InputFileByReader(filepath.Base(audioFile), file)
	_, err = bot.SendAudio(chatID, audioInput, &gotgbot.SendAudioOpts{
		ParseMode: gotgbot.ParseModeMarkdown,
	})
	
	if err != nil {
		logger.L.Errorf("Failed to send audio: %v", err)
		bot.SendMessage(chatID, "❌ Qo'shiqni yuborishda xatolik yuz berdi.", nil)
		return ext.EndGroups
	}

	logger.L.Infof("Audio sent successfully to chat %d", chatID)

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

