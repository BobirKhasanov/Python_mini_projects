package handlers

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/cache"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/music"
)

// Fallback in-memory cache for URL mapping (used when Redis is not available)
var urlCache = make(map[string]string)
var urlCacheMutex sync.RWMutex

const urlCacheTTL = 24 * time.Hour // Cache URLs for 24 hours

func storeURLCache(key, url string) {
	ctx := context.Background()
	
	// Try Redis first
	if cache.IsRedisAvailable() {
		if err := cache.Set(ctx, key, url, urlCacheTTL); err != nil {
			logger.L.Warnf("Failed to store URL in Redis, using in-memory cache: %v", err)
			// Fallback to in-memory cache
			urlCacheMutex.Lock()
			defer urlCacheMutex.Unlock()
			urlCache[key] = url
		}
		return
	}
	
	// Fallback to in-memory cache
	urlCacheMutex.Lock()
	defer urlCacheMutex.Unlock()
	urlCache[key] = url
}

func getURLCache(key string) (string, bool) {
	ctx := context.Background()
	
	// Try Redis first
	if cache.IsRedisAvailable() {
		url, err := cache.Get(ctx, key)
		if err == nil {
			return url, true
		}
		// If Redis lookup failed, try in-memory cache as fallback
		logger.L.Debugf("Redis lookup failed for key %s, trying in-memory cache: %v", key, err)
	}
	
	// Fallback to in-memory cache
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

	// Get file info to construct public URL (Telegram file URLs are publicly accessible)
	videoFile, err := bot.GetFile(video.FileId, nil)
	if err != nil {
		logger.L.Errorf("Failed to get video file info: %v", err)
		_, _, editErr := statusMsg.EditText(bot, "❌ Video fayli ma'lumotlari olinmadi", &gotgbot.EditMessageTextOpts{
			ParseMode: gotgbot.ParseModeMarkdown,
		})
		if editErr != nil {
			bot.SendMessage(chatID, "❌ Video fayli ma'lumotlari olinmadi", nil)
		}
		return ext.EndGroups
	}

	// Construct publicly accessible Telegram file URL
	// Telegram file URLs are publicly accessible: https://api.telegram.org/file/bot{token}/{file_path}
	publicFileURL := fmt.Sprintf("https://api.telegram.org/file/bot%s/%s", config.Env.BotToken, videoFile.FilePath)
	logger.L.Infof("Using public file URL for recognition: %s", publicFileURL)

	// Use ACRCloud for music recognition
	var results []*music.SongResult
	var recognizedSong *music.SongResult

	// Check if ACRCloud is configured
	hasACRCloud := config.Env.ACRCloudHost != "" && config.Env.ACRCloudAccessKey != "" && config.Env.ACRCloudSecret != ""
	
	var recognitionErr error
	if !hasACRCloud {
		recognitionErr = fmt.Errorf("ACRCloud credentials not configured")
	} else {
		logger.L.Infof("Starting music recognition with ACRCloud for video: %s", publicFileURL)
		results, recognizedSong, recognitionErr = music.RecognizeAndSearchWithACRCloud(publicFileURL)
		if recognitionErr != nil {
			logger.L.Warnf("ACRCloud recognition failed: %v", recognitionErr)
		}
	}

	if recognitionErr != nil || len(results) == 0 {
		logger.L.Warnf("Music recognition failed: %v", recognitionErr)
		errorMsg := "❌ **Qo'shiq topilmadi**\n\n"
		if recognitionErr != nil {
			if strings.Contains(recognitionErr.Error(), "timeout") {
				errorMsg += "Qo'shiqni aniqlash vaqti tugadi.\n\nVideo juda katta yoki xizmat sekin ishlamoqda.\n\nIltimos, qayta urinib ko'ring."
			} else if strings.Contains(recognitionErr.Error(), "502") || strings.Contains(recognitionErr.Error(), "temporarily unavailable") {
				errorMsg += "Musiqa aniqlash xizmati vaqtincha ishlamayapti.\n\nIltimos, bir necha daqiqa o'tgach qayta urinib ko'ring."
			} else {
				errorMsg += "Qo'shiq varianti topilmadi yoki xatolik yuz berdi.\n\nBoshqa video bilan urinib ko'ring."
			}
		} else {
			errorMsg += "Qo'shiq varianti topilmadi.\n\nBoshqa video bilan urinib ko'ring."
		}
		_, _, editErr := statusMsg.EditText(bot, errorMsg, &gotgbot.EditMessageTextOpts{
			ParseMode: gotgbot.ParseModeMarkdown,
		})
		if editErr != nil {
			bot.SendMessage(chatID, errorMsg, &gotgbot.SendMessageOpts{
				ParseMode: gotgbot.ParseModeMarkdown,
			})
		}
		return ext.EndGroups
	}

	// Limit to 5 results
	if len(results) > 5 {
		results = results[:5]
	}

	// Format results like in the screenshot: "Artist - Title <b>Duration</b>"
	var resultLines []string
	for i, result := range results {
		line := ""
		if result.Artist != "" {
			line = fmt.Sprintf("%s - %s", result.Artist, result.Title)
		} else {
			line = result.Title
		}
		if result.Duration != "" {
			// Format duration as bold (e.g., " <b>2:07</b>")
			line += fmt.Sprintf(" <b>%s</b>", result.Duration)
		}
		resultLines = append(resultLines, fmt.Sprintf("%d. %s", i+1, line))
	}

	// Build result text with recognized song as header (like in screenshot)
	// Use HTML bold for header, plain text for list items
	resultText := ""
	if recognizedSong != nil && recognizedSong.Artist != "" && recognizedSong.Title != "" {
		resultText = fmt.Sprintf("🎵<b>%s — %s</b>\n\n", recognizedSong.Artist, recognizedSong.Title)
	} else if recognizedSong != nil && recognizedSong.Title != "" {
		resultText = fmt.Sprintf("🎵<b>%s</b>\n\n", recognizedSong.Title)
	} else {
		resultText = "🎵<b>Topilgan qo'shiqlar:</b>\n\n"
	}
	resultText += strings.Join(resultLines, "\n")

	// Create keyboard with numbered buttons (1, 2, 3, 4, 5) in a horizontal row
	// Telegram callback_data has 64 byte limit, so we use MD5 hash for URLs
	// Only show download buttons for YouTube Shorts (duration <= 60s or /shorts/ in URL)
	var keyboardButtons []gotgbot.InlineKeyboardButton
	for i, result := range results {
		// Check if this is a YouTube short (only enable download for shorts)
		isShort := isYouTubeShort(result.URL, result.Duration)
		
		if isShort {
			// Always use MD5 hash to ensure we stay within 64 byte limit
			// "music:download:" = 16 bytes, MD5 hex = 32 bytes, total = 48 bytes (safe)
			hash := fmt.Sprintf("%x", md5.Sum([]byte(result.URL)))
			callbackData := fmt.Sprintf("music:download:%s", hash)
			
			// Store URL mapping in cache
			storeURLCache(hash, result.URL)
			
			logger.L.Debugf("Stored URL in cache: hash=%s, url=%s, callbackData length=%d", 
				hash, result.URL, len(callbackData))
			
			keyboardButtons = append(keyboardButtons, gotgbot.InlineKeyboardButton{
				Text:         fmt.Sprintf("%d", i+1),
				CallbackData: callbackData,
			})
		}
		// For long videos, skip adding button (don't enable download)
	}
	
	// Put all buttons in one horizontal row (only shorts will have buttons)
	keyboard := [][]gotgbot.InlineKeyboardButton{}
	if len(keyboardButtons) > 0 {
		keyboard = [][]gotgbot.InlineKeyboardButton{keyboardButtons}
	}

	// Update status message with song variants
	// Use ParseModeHTML for cleaner formatting (no escaping needed for list items)
	_, _, err = statusMsg.EditText(bot, resultText, &gotgbot.EditMessageTextOpts{
		ParseMode:   gotgbot.ParseModeHTML,
		ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
	})
	if err != nil {
		logger.L.Errorf("Failed to edit message with song variants: %v", err)
		bot.SendMessage(chatID, resultText, &gotgbot.SendMessageOpts{
			ParseMode:   gotgbot.ParseModeHTML,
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
	
	logger.L.Infof("MusicDownloadHandler: callback data length=%d, encodedData length=%d, encodedData=%s", 
		len(data), len(encodedData), encodedData)
	
	// Decode URL (try base64 first, fallback to hash lookup)
	var songURL string
	var decodeErr error
	
	// Try base64 decoding first
	if decoded, err := base64.StdEncoding.DecodeString(encodedData); err == nil {
		decodedStr := string(decoded)
		// Validate that it looks like a URL
		if strings.HasPrefix(decodedStr, "http://") || strings.HasPrefix(decodedStr, "https://") {
			songURL = decodedStr
			logger.L.Infof("Successfully decoded URL from base64: %s", songURL)
		} else {
			logger.L.Warnf("Base64 decoded but doesn't look like URL: %s", decodedStr)
			decodeErr = fmt.Errorf("decoded string is not a valid URL")
		}
	} else {
		logger.L.Warnf("Base64 decode failed: %v", err)
		decodeErr = err
	}
	
	// If base64 failed or produced invalid URL, try hash lookup
	if songURL == "" {
		if url, ok := getURLCache(encodedData); ok {
			songURL = url
			logger.L.Infof("Found URL in cache for hash: %s -> %s", encodedData, songURL)
		} else {
			logger.L.Warnf("URL not found in cache for hash: %s", encodedData)
		}
	}

	if songURL == "" {
		logger.L.Errorf("Failed to decode song URL from callback data. encodedData=%s, decodeErr=%v", encodedData, decodeErr)
		_, err := callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{
			Text: "❌ Xatolik: URL topilmadi",
		})
		if err != nil {
			logger.L.Warnf("failed to answer callback: %v", err)
		}
		return ext.EndGroups
	}
	
	logger.L.Infof("Final song URL: %s", songURL)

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

	// Extract YouTube video ID for caching
	videoID := extractYouTubeVideoID(songURL)
	
	// Cache directory for downloaded audio files
	cacheDir := filepath.Join(os.TempDir(), "music_cache")
	os.MkdirAll(cacheDir, 0755)
	
	var audioFile string
	var artist, title string // Declare metadata variables here
	
	// Check cache first
	if videoID != "" {
		cachedFile := filepath.Join(cacheDir, fmt.Sprintf("%s.m4a", videoID))
		if _, err := os.Stat(cachedFile); err == nil {
			logger.L.Infof("Using cached audio file: %s", cachedFile)
			audioFile = cachedFile
		}
	}
	
	// Download if not cached
	if audioFile == "" {
		tempDir := filepath.Join(os.TempDir(), fmt.Sprintf("music_download_%d", chatID))
		os.MkdirAll(tempDir, 0755)
		defer os.RemoveAll(tempDir)

		audioPath := filepath.Join(tempDir, "audio.%(ext)s")
		
		logger.L.Infof("Downloading audio from: %s", songURL)
		
		// Try to download as m4a first (with conversion)
		cmd := exec.Command("yt-dlp",
			"-f", "bestaudio/best",
			"-x",                     // Extract audio (convert if needed)
			"--audio-format", "m4a",  // Convert to M4A
			"--audio-quality", "128K", // 128K quality
			"--no-playlist",          // Skip playlists
			"--embed-metadata",       // Embed metadata
			"-o", audioPath,          // Output path
			songURL,
		)
		
		output, err := cmd.CombinedOutput()
		
		// If conversion failed, try downloading without conversion (webm/opus is fine)
		if err != nil {
			logger.L.Warnf("yt-dlp conversion failed, trying without conversion: %v, output: %s", err, string(output))
			
			// Try again without conversion - download best audio format directly
			cmd = exec.Command("yt-dlp",
				"-f", "bestaudio[ext=m4a]/bestaudio[ext=opus]/bestaudio[ext=webm]/bestaudio/best",
				"--no-playlist",
				"--embed-metadata",
				"-o", audioPath,
				songURL,
			)
			
			output, err = cmd.CombinedOutput()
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
		}

		// Find the downloaded file (yt-dlp may add extension)
		// Check for common audio formats, including webm as fallback
		files, _ := os.ReadDir(tempDir)
		for _, file := range files {
			if !file.IsDir() {
				name := strings.ToLower(file.Name())
				if strings.HasSuffix(name, ".m4a") || 
				   strings.HasSuffix(name, ".mp3") || 
				   strings.HasSuffix(name, ".ogg") ||
				   strings.HasSuffix(name, ".webm") ||
				   strings.HasSuffix(name, ".opus") {
					audioFile = filepath.Join(tempDir, file.Name())
					break
				}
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

		// Cache the downloaded file
		if videoID != "" {
			cachedFile := filepath.Join(cacheDir, fmt.Sprintf("%s.m4a", videoID))
			// Convert to m4a if needed and copy to cache
			if strings.HasSuffix(audioFile, ".m4a") {
				if err := copyFile(audioFile, cachedFile); err == nil {
					logger.L.Infof("Cached audio file: %s", cachedFile)
				} else {
					logger.L.Warnf("Failed to cache audio file: %v", err)
				}
			} else {
				// If not m4a, convert it
				convertCmd := exec.Command("ffmpeg",
					"-i", audioFile,
					"-acodec", "aac",
					"-ab", "128k",
					"-y",
					cachedFile,
				)
				if err := convertCmd.Run(); err == nil {
					logger.L.Infof("Converted and cached audio file: %s", cachedFile)
				} else {
					logger.L.Warnf("Failed to convert and cache audio file: %v", err)
				}
			}
		}

		logger.L.Infof("Audio downloaded successfully: %s", audioFile)
	}
	
	// Get artist and title from YouTube video metadata
	if videoID != "" {
		// Use yt-dlp to get video metadata
		cmd := exec.Command("yt-dlp",
			"--print", "%(artist)s|%(title)s",
			"--no-playlist",
			"--no-warnings",
			songURL,
		)
		output, err := cmd.CombinedOutput()
		if err == nil {
			parts := strings.Split(strings.TrimSpace(string(output)), "|")
			if len(parts) >= 2 {
				artist = strings.TrimSpace(parts[0])
				title = strings.TrimSpace(parts[1])
				// If artist is "NA" or empty, try to extract from title
				if artist == "NA" || artist == "" {
					if strings.Contains(title, " - ") {
						titleParts := strings.SplitN(title, " - ", 2)
						if len(titleParts) == 2 {
							artist = strings.TrimSpace(titleParts[0])
							title = strings.TrimSpace(titleParts[1])
						}
					}
				}
			} else if len(parts) == 1 {
				title = strings.TrimSpace(parts[0])
				// Try to extract artist from title
				if strings.Contains(title, " - ") {
					titleParts := strings.SplitN(title, " - ", 2)
					if len(titleParts) == 2 {
						artist = strings.TrimSpace(titleParts[0])
						title = strings.TrimSpace(titleParts[1])
					}
				}
			}
		}
	}
	
	// Fallback: use title only if artist extraction failed
	if title == "" {
		title = "Qo'shiq"
	}
	
	// Description text
	caption := "📥 @savefasterbot orqali yuklab olindi."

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
		Title:     title,
		Performer: artist,
		Caption:   caption,
		ParseMode: gotgbot.ParseModeMarkdown,
	})
	
	if err != nil {
		logger.L.Errorf("Failed to send audio: %v", err)
		bot.SendMessage(chatID, "❌ Qo'shiqni yuborishda xatolik yuz berdi.", nil)
		return ext.EndGroups
	}

	logger.L.Infof("Audio sent successfully to chat %d (Title: %s, Artist: %s)", chatID, title, artist)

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

// isYouTubeShort checks if a YouTube URL is a short video
// Returns true if URL contains /shorts/ or duration is <= 60 seconds
func isYouTubeShort(youtubeURL, duration string) bool {
	// Check if URL contains /shorts/ (YouTube Shorts format)
	if strings.Contains(youtubeURL, "/shorts/") {
		return true
	}
	
	// Check if it's a YouTube URL (if not, return false - not applicable)
	if !strings.Contains(youtubeURL, "youtube.com") && !strings.Contains(youtubeURL, "youtu.be") {
		return false
	}
	
	// Parse duration and check if <= 60 seconds
	if duration == "" {
		return false // No duration info, assume it's not a short
	}
	
	// Parse duration string (format: MM:SS or HH:MM:SS)
	parts := strings.Split(duration, ":")
	if len(parts) == 2 {
		// MM:SS format
		minutes, err1 := strconv.Atoi(parts[0])
		seconds, err2 := strconv.Atoi(parts[1])
		if err1 == nil && err2 == nil {
			totalSeconds := minutes*60 + seconds
			return totalSeconds <= 60
		}
	} else if len(parts) == 3 {
		// HH:MM:SS format
		hours, err1 := strconv.Atoi(parts[0])
		minutes, err2 := strconv.Atoi(parts[1])
		seconds, err3 := strconv.Atoi(parts[2])
		if err1 == nil && err2 == nil && err3 == nil {
			totalSeconds := hours*3600 + minutes*60 + seconds
			return totalSeconds <= 60
		}
	}
	
	return false // Couldn't parse duration, assume it's not a short
}

// extractYouTubeVideoID extracts video ID from YouTube URL
func extractYouTubeVideoID(url string) string {
	// Handle different YouTube URL formats
	// https://www.youtube.com/watch?v=VIDEO_ID
	// https://youtu.be/VIDEO_ID
	// https://www.youtube.com/embed/VIDEO_ID
	
	if strings.Contains(url, "youtube.com/watch?v=") {
		parts := strings.Split(url, "v=")
		if len(parts) > 1 {
			videoID := strings.Split(parts[1], "&")[0]
			return videoID
		}
	} else if strings.Contains(url, "youtu.be/") {
		parts := strings.Split(url, "youtu.be/")
		if len(parts) > 1 {
			videoID := strings.Split(parts[1], "?")[0]
			return videoID
		}
	} else if strings.Contains(url, "youtube.com/embed/") {
		parts := strings.Split(url, "embed/")
		if len(parts) > 1 {
			videoID := strings.Split(parts[1], "?")[0]
			return videoID
		}
	}
	return ""
}

// copyFile copies a file from src to dst
func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	return err
}

