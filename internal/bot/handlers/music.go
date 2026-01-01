package handlers

import (
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"io"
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

	// Try ACRCloud first if configured, otherwise fallback to FastSaverAPI
	var results []*music.SongResult
	var recognizedSong *music.SongResult

	// Check if ACRCloud is configured
	hasACRCloud := config.Env.ACRCloudHost != "" && config.Env.ACRCloudAccessKey != "" && config.Env.ACRCloudSecret != ""
	
	var recognitionErr error
	if hasACRCloud {
		logger.L.Infof("Starting music recognition with ACRCloud for video: %s", publicFileURL)
		results, recognizedSong, recognitionErr = music.RecognizeAndSearchWithACRCloud(publicFileURL)
		if recognitionErr != nil {
			logger.L.Warnf("ACRCloud recognition failed: %v, falling back to FastSaverAPI", recognitionErr)
		}
	}

	// Fallback to FastSaverAPI if ACRCloud not configured or failed
	if !hasACRCloud || recognitionErr != nil || len(results) == 0 {
		hasFastSaverAPI := config.Env.FastSaverAPIToken != ""
		if hasFastSaverAPI {
			logger.L.Infof("Starting music recognition with FastSaverAPI for video: %s", publicFileURL)
			results, recognizedSong, recognitionErr = music.RecognizeAndSearchMusic(publicFileURL)
		} else {
			recognitionErr = fmt.Errorf("no music recognition API configured (ACRCloud or FastSaverAPI)")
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

	// Build result text with recognized song as header (like in screenshot)
	resultText := ""
	if recognizedSong != nil && recognizedSong.Artist != "" && recognizedSong.Title != "" {
		resultText = fmt.Sprintf("🎵 **%s — %s**\n\n", escapeMarkdown(recognizedSong.Artist), escapeMarkdown(recognizedSong.Title))
	} else if recognizedSong != nil && recognizedSong.Title != "" {
		resultText = fmt.Sprintf("🎵 **%s**\n\n", escapeMarkdown(recognizedSong.Title))
	} else {
		resultText = "🎵 **Topilgan qo'shiqlar:**\n\n"
	}
	resultText += strings.Join(resultLines, "\n")

	// Create keyboard with numbered buttons (1, 2, 3, 4, 5) in a horizontal row
	// Telegram callback_data has 64 byte limit, so we use MD5 hash for URLs
	var keyboardButtons []gotgbot.InlineKeyboardButton
	for i, result := range results {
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
	
	// Put all buttons in one horizontal row
	keyboard := [][]gotgbot.InlineKeyboardButton{keyboardButtons}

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
		
		// Use yt-dlp to download audio AND get metadata in one call
		// --print outputs metadata to stdout, but file is still downloaded
		// Use --newline to ensure clean output parsing
		cmd := exec.Command("yt-dlp",
			"-x",                    // Extract audio
			"--audio-format", "m4a", // Convert to M4A (faster than MP3)
			"--audio-quality", "128K", // 128K quality (faster download/processing)
			"--no-playlist",         // Skip playlists
			"--no-warnings",         // Reduce output
			"--newline",             // Use newline for output
			"--print", "%(artist)s|%(title)s", // Get metadata during download
			"--print", "after_dl:filepath:%(filepath)s", // Also print file path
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
		
		// Parse metadata and file path from output
		outputStr := string(output)
		lines := strings.Split(outputStr, "\n")
		var artist, title string
		var downloadedFilePath string
		
		// Parse output lines
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			
			// Check for file path (format: "after_dl:filepath:/path/to/file")
			if strings.HasPrefix(line, "after_dl:filepath:") {
				downloadedFilePath = strings.TrimPrefix(line, "after_dl:filepath:")
				logger.L.Infof("Found downloaded file path from yt-dlp: %s", downloadedFilePath)
				continue
			}
			
			// Find metadata line (format: "artist|title")
			if strings.Contains(line, "|") && !strings.Contains(line, "Downloading") && 
				!strings.Contains(line, "Extracting") && !strings.Contains(line, "[download]") &&
				!strings.Contains(line, "after_dl:") {
				parts := strings.Split(line, "|")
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
				} else if len(parts) == 1 && title == "" {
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
		
		// Use file path from yt-dlp output if available
		if downloadedFilePath != "" {
			if _, err := os.Stat(downloadedFilePath); err == nil {
				audioFile = downloadedFilePath
				logger.L.Infof("Using file path from yt-dlp output: %s", audioFile)
			}
		}

		// Find the downloaded file (yt-dlp may add extension)
		// yt-dlp with --print outputs metadata first, then downloads
		// The file might have a different name than expected
		files, err := os.ReadDir(tempDir)
		if err != nil {
			logger.L.Errorf("Failed to read temp directory: %v", err)
		} else {
			logger.L.Infof("Files in temp directory: %d", len(files))
			for _, file := range files {
				logger.L.Debugf("Found file: %s (isDir: %v)", file.Name(), file.IsDir())
				if !file.IsDir() {
					// Check for any audio file extension
					name := strings.ToLower(file.Name())
					if strings.HasSuffix(name, ".m4a") || 
						strings.HasSuffix(name, ".mp3") || 
						strings.HasSuffix(name, ".ogg") ||
						strings.HasSuffix(name, ".opus") ||
						strings.HasSuffix(name, ".webm") ||
						strings.HasSuffix(name, ".aac") {
						audioFile = filepath.Join(tempDir, file.Name())
						logger.L.Infof("Found audio file: %s", audioFile)
						break
					}
				}
			}
		}

		if audioFile == "" {
			logger.L.Errorf("Audio file not found after download. Temp dir: %s, Files: %v", tempDir, func() []string {
				files, _ := os.ReadDir(tempDir)
				names := make([]string, 0, len(files))
				for _, f := range files {
					names = append(names, f.Name())
				}
				return names
			}())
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

		// Cache the downloaded file and metadata
		if videoID != "" {
			cachedFile := filepath.Join(cacheDir, fmt.Sprintf("%s.m4a", videoID))
			metadataFile := filepath.Join(cacheDir, fmt.Sprintf("%s.meta", videoID))
			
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
			
			// Cache metadata
			if artist != "" || title != "" {
				metadata := fmt.Sprintf("%s|%s", artist, title)
				if err := os.WriteFile(metadataFile, []byte(metadata), 0644); err == nil {
					logger.L.Infof("Cached metadata: %s", metadata)
				} else {
					logger.L.Warnf("Failed to cache metadata: %v", err)
				}
			}
		}

		logger.L.Infof("Audio downloaded successfully: %s (Title: %s, Artist: %s)", audioFile, title, artist)
	} else {
		// Load metadata from cache if file is cached
		if videoID != "" {
			metadataFile := filepath.Join(cacheDir, fmt.Sprintf("%s.meta", videoID))
			if metadataBytes, err := os.ReadFile(metadataFile); err == nil {
				parts := strings.Split(strings.TrimSpace(string(metadataBytes)), "|")
				if len(parts) >= 2 {
					artist = strings.TrimSpace(parts[0])
					title = strings.TrimSpace(parts[1])
					logger.L.Infof("Loaded metadata from cache: %s - %s", artist, title)
				} else if len(parts) == 1 {
					title = strings.TrimSpace(parts[0])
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

