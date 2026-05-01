package handlers

import (
	"context"
	"crypto/rand"
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"io"
	"net/url"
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
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/localization"
	"github.com/govdbot/govd/internal/music"
	"github.com/govdbot/govd/internal/publicmedia"
	"github.com/govdbot/govd/internal/statistics"
	"github.com/govdbot/govd/internal/util"
	"github.com/govdbot/govd/internal/util/libav"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// Fallback in-memory cache for URL mapping (used when Redis is not available)
var urlCache = make(map[string]string)
var urlCacheMutex sync.RWMutex

// Fallback in-memory cache for recognized song metadata (artist|title) per variant hash
var musicMetaCache = make(map[string]string)
var musicMetaCacheMutex sync.RWMutex

const urlCacheTTL = 24 * time.Hour // Cache URLs for 24 hours
const musicMetaCachePrefix = "music_meta:"
const musicFileIDCachePrefix = "music_file_id:" // Telegram file_id cache for sent audio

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

func storeMusicMetaCache(hash, artist, title string) {
	if hash == "" {
		return
	}
	val := artist + "|" + title
	ctx := context.Background()
	key := musicMetaCachePrefix + hash
	if cache.IsRedisAvailable() {
		if err := cache.Set(ctx, key, val, urlCacheTTL); err != nil {
			musicMetaCacheMutex.Lock()
			musicMetaCache[hash] = val
			musicMetaCacheMutex.Unlock()
		}
		return
	}
	musicMetaCacheMutex.Lock()
	musicMetaCache[hash] = val
	musicMetaCacheMutex.Unlock()
}

func getMusicMetaCache(hash string) (artist, title string, ok bool) {
	if hash == "" {
		return "", "", false
	}
	ctx := context.Background()
	key := musicMetaCachePrefix + hash
	if cache.IsRedisAvailable() {
		val, err := cache.Get(ctx, key)
		if err == nil && val != "" {
			parts := strings.SplitN(val, "|", 2)
			if len(parts) >= 2 {
				return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
			}
			if len(parts) == 1 && parts[0] != "" {
				return "", strings.TrimSpace(parts[0]), true
			}
		}
	}
	musicMetaCacheMutex.RLock()
	val := musicMetaCache[hash]
	musicMetaCacheMutex.RUnlock()
	if val == "" {
		return "", "", false
	}
	parts := strings.SplitN(val, "|", 2)
	if len(parts) >= 2 {
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
	}
	return "", strings.TrimSpace(parts[0]), true
}

// Fallback in-memory cache for Telegram audio file_id (used when Redis is not available)
var musicFileIDCache = make(map[string]string)
var musicFileIDCacheMutex sync.RWMutex

func storeMusicFileIDCache(key, fileID string) {
	if key == "" || fileID == "" {
		return
	}
	ctx := context.Background()
	fullKey := musicFileIDCachePrefix + key
	if cache.IsRedisAvailable() {
		if err := cache.Set(ctx, fullKey, fileID, urlCacheTTL); err != nil {
			logger.L.Warnf("Failed to store music file_id in Redis, using in-memory cache: %v", err)
			musicFileIDCacheMutex.Lock()
			musicFileIDCache[key] = fileID
			musicFileIDCacheMutex.Unlock()
		}
		return
	}
	musicFileIDCacheMutex.Lock()
	musicFileIDCache[key] = fileID
	musicFileIDCacheMutex.Unlock()
}

func getMusicFileIDCache(key string) (string, bool) {
	if key == "" {
		return "", false
	}
	ctx := context.Background()
	fullKey := musicFileIDCachePrefix + key
	if cache.IsRedisAvailable() {
		fileID, err := cache.Get(ctx, fullKey)
		if err == nil && fileID != "" {
			return fileID, true
		}
	}
	musicFileIDCacheMutex.RLock()
	fileID := musicFileIDCache[key]
	musicFileIDCacheMutex.RUnlock()
	return fileID, fileID != ""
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

// runMusicRecognitionAsync runs recognition in the background and edits the status message with result or error.
func runMusicRecognitionAsync(bot *gotgbot.Bot, chatID int64, statusMsg *gotgbot.Message, publicFileURL, language string) {
	results, recognizedSong, recognitionErr := music.RecognizeAndSearchWithACRCloud(publicFileURL)
	if recognitionErr != nil {
		logger.L.Warnf("Music recognition failed: %v", recognitionErr)
	}
	if recognitionErr != nil || len(results) == 0 {
		localizer := localization.New(language)
		title := localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundTitle.ID})
		var body string
		if recognitionErr != nil {
			if strings.Contains(recognitionErr.Error(), "timeout") {
				body = localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundTimeout.ID})
			} else if strings.Contains(recognitionErr.Error(), "502") || strings.Contains(recognitionErr.Error(), "temporarily unavailable") {
				body = localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundServiceUnavailable.ID})
			} else {
				body = localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundGeneric.ID})
			}
		} else {
			body = localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundNoVariants.ID})
		}
		errorMsg := title + "\n\n" + body
		_, _, editErr := statusMsg.EditText(bot, errorMsg, &gotgbot.EditMessageTextOpts{ParseMode: gotgbot.ParseModeMarkdown})
		if editErr != nil {
			bot.SendMessage(chatID, errorMsg, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
		}
		return
	}
	statistics.IncrementSongRecognitionSuccess()
	filteredResults := make([]*music.SongResult, 0, len(results))
	for _, result := range results {
		if !isLongHourSong(result.Duration) {
			filteredResults = append(filteredResults, result)
		}
	}
	results = filteredResults
	if len(results) > 5 {
		results = results[:5]
	}
	var resultLines []string
	for i, result := range results {
		line := ""
		if result.Artist != "" {
			line = fmt.Sprintf("%s - %s", result.Artist, result.Title)
		} else {
			line = result.Title
		}
		if result.Duration != "" {
			line += fmt.Sprintf(" <b>%s</b>", result.Duration)
		}
		resultLines = append(resultLines, fmt.Sprintf("%d. %s", i+1, line))
	}
	resultText := ""
	if recognizedSong != nil && recognizedSong.Artist != "" && recognizedSong.Title != "" {
		resultText = fmt.Sprintf("🎵<b>%s — %s</b>\n\n", recognizedSong.Artist, recognizedSong.Title)
	} else if recognizedSong != nil && recognizedSong.Title != "" {
		resultText = fmt.Sprintf("🎵<b>%s</b>\n\n", recognizedSong.Title)
	} else {
		resultText = "🎵<b>Topilgan qo'shiqlar:</b>\n\n"
	}
	resultText += strings.Join(resultLines, "\n")
	var keyboardButtons []gotgbot.InlineKeyboardButton
	for i, result := range results {
		hash := fmt.Sprintf("%x", md5.Sum([]byte(result.URL)))
		storeURLCache(hash, result.URL)
		if recognizedSong != nil {
			storeMusicMetaCache(hash, recognizedSong.Artist, recognizedSong.Title)
		}
		keyboardButtons = append(keyboardButtons, gotgbot.InlineKeyboardButton{
			Text:         fmt.Sprintf("%d", i+1),
			CallbackData: fmt.Sprintf("music:download:%s", hash),
		})
	}
	var keyboard [][]gotgbot.InlineKeyboardButton
	if len(keyboardButtons) > 0 {
		keyboard = [][]gotgbot.InlineKeyboardButton{keyboardButtons}
	}
	statusMsg.Delete(bot, nil)
	_, err := bot.SendMessage(chatID, resultText, &gotgbot.SendMessageOpts{
		ParseMode:   gotgbot.ParseModeHTML,
		ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
	})
	if err != nil {
		logger.L.Errorf("Failed to send song variants: %v", err)
	}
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

	// Increment analyze song presses counter
	statistics.IncrementAnalyzeSongPresses()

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
	statusMsg, err := bot.SendMessage(chatID, "⏳", &gotgbot.SendMessageOpts{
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
	publicFileURL := fmt.Sprintf("https://api.telegram.org/file/bot%s/%s", config.Env.BotToken, videoFile.FilePath)
	logger.L.Infof("Using public file URL for recognition: %s", publicFileURL)

	hasShazamio := config.Env.ShazamioServiceURL != ""
	hasACRCloud := config.Env.ACRCloudHost != "" && config.Env.ACRCloudAccessKey != "" && config.Env.ACRCloudSecret != ""
	hasAudD := config.Env.AuddToken != ""
	hasAnyRecognizer := hasShazamio || hasACRCloud || hasAudD

	language := "uz"
	if chat, chatErr := util.ChatFromContext(ctx); chatErr == nil && chat != nil && chat.Language != "" && chat.Language != "XX" {
		language = chat.Language
	}

	if !hasAnyRecognizer {
		localizer := localization.New(language)
		title := localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundTitle.ID})
		body := localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundGeneric.ID})
		errorMsg := title + "\n\n" + body
		_, _, editErr := statusMsg.EditText(bot, errorMsg, &gotgbot.EditMessageTextOpts{ParseMode: gotgbot.ParseModeMarkdown})
		if editErr != nil {
			bot.SendMessage(chatID, errorMsg, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
		}
		return ext.EndGroups
	}

	logger.L.Infof("Starting async music recognition for video: %s (Shazamio=%v, ACRCloud=%v, AudD=%v)", publicFileURL, hasShazamio, hasACRCloud, hasAudD)
	go runMusicRecognitionAsync(bot, chatID, statusMsg, publicFileURL, language)
	return ext.EndGroups
}

// MusicSearchHandler handles song search
func MusicSearchHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	callback := ctx.CallbackQuery
	if callback == nil {
		return ext.EndGroups
	}

	data := callback.Data
	if !strings.HasPrefix(data, "music:search:") {
		return ext.EndGroups
	}

	query := strings.TrimPrefix(data, "music:search:")
	
	if query == "direct" {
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

	statusMsg, err := bot.SendMessage(chatID, "🔍 **Qo'shiq qidirilmoqda...**", &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeMarkdown,
	})
	if err != nil {
		return ext.EndGroups
	}

	results, err := music.SearchSong(query)
	if err != nil || len(results) == 0 {
		// Get chat to use correct language
		chat, chatErr := util.ChatFromContext(ctx)
		if chatErr != nil {
			logger.L.Warnf("Failed to get chat from context: %v", chatErr)
			chat = nil
		}
		
		// Use localized error message based on chat language
		language := "uz" // Default to Uzbek
		if chat != nil && chat.Language != "" && chat.Language != "XX" {
			language = chat.Language
		}
		localizer := localization.New(language)
		
		errorMsg := localizer.T(&i18n.LocalizeConfig{
			MessageID: localization.MusicSearchNotFound.ID,
			TemplateData: map[string]interface{}{
				"Query": escapeMarkdown(query),
			},
		})
		
		statusMsg.EditText(bot, errorMsg, &gotgbot.EditMessageTextOpts{
			ParseMode: gotgbot.ParseModeMarkdown,
		})
		return ext.EndGroups
	}

	var resultLines []string
	resultLines = append(resultLines, fmt.Sprintf("🎵 **Topilgan qo'shiqlar:**\n"))

	for i, result := range results {
		if i >= 5 {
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

	var keyboard [][]gotgbot.InlineKeyboardButton
	for i, result := range results {
		if i >= 5 {
			break
		}
		hash := fmt.Sprintf("%x", md5.Sum([]byte(result.URL)))
		storeURLCache(hash, result.URL)
		keyboard = append(keyboard, []gotgbot.InlineKeyboardButton{
			{
				Text:         fmt.Sprintf("%d. %s", i+1, result.Title),
				CallbackData: fmt.Sprintf("music:download:%s", hash),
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

	data := callback.Data
	if !strings.HasPrefix(data, "music:download:") {
		return ext.EndGroups
	}

	encodedData := strings.TrimPrefix(data, "music:download:")
	
	logger.L.Infof("MusicDownloadHandler: callback data length=%d, encodedData length=%d, encodedData=%s", 
		len(data), len(encodedData), encodedData)
	
	var songURL string
	var decodeErr error
	
	if decoded, err := base64.StdEncoding.DecodeString(encodedData); err == nil {
		decodedStr := string(decoded)
		if strings.HasPrefix(decodedStr, "http://") || strings.HasPrefix(decodedStr, "https://") {
			songURL = decodedStr
			logger.L.Infof("Successfully decoded URL from base64: %s", songURL)
		} else {
			logger.L.Debugf("Base64 decoded but not a URL, will try cache lookup")
			decodeErr = fmt.Errorf("decoded string is not a valid URL")
		}
	} else {
		logger.L.Debugf("Base64 decode failed (callback_data may be hash): %v", err)
		decodeErr = err
	}
	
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

	songCacheKeys := buildMusicFileIDCacheKeys(songURL)
	if cachedFileID, ok := getMusicFileIDFromAnyKey(songCacheKeys); ok {
		_, _ = callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "📥"})
		msg := ctx.EffectiveMessage
		if msg == nil {
			return ext.EndGroups
		}
		chatID := msg.GetChat().Id
		chat, _ := util.ChatFromContext(ctx)
		language := "uz"
		if chat != nil && chat.Language != "" && chat.Language != "XX" {
			language = chat.Language
		}
		localizer := localization.New(language)
		caption := localizer.T(&i18n.LocalizeConfig{MessageID: localization.DownloadedViaBotCaption.ID})
		artist, title, _ := getMusicMetaCache(encodedData)
		if title == "" {
			title = "Qo'shiq"
		}
		opts := &gotgbot.SendAudioOpts{
			Title:     title,
			Performer: artist,
			Caption:   caption,
			ParseMode: gotgbot.ParseModeMarkdown,
		}
		sentMsg, err := bot.SendAudio(chatID, gotgbot.InputFileByID(cachedFileID), opts)
		if err != nil {
			logger.L.Warnf("Failed to send cached audio by file_id: %v", err)
			// Fall through to download path below by not returning
		} else {
			if sentMsg != nil && sentMsg.Audio != nil && sentMsg.Audio.FileId != "" {
				shortID := mustShortID()
				dbCtx := context.Background()
				if _, insErr := database.Q().InsertPlaylistPending(dbCtx, database.InsertPlaylistPendingParams{
					ID:     shortID,
					FileID: sentMsg.Audio.FileId,
					Title:  title,
					Artist: artist,
				}); insErr == nil {
					addToPlaylistLabel := localizer.T(&i18n.LocalizeConfig{MessageID: localization.AddToPlaylistButton.ID})
					keyboard := [][]gotgbot.InlineKeyboardButton{
						{{Text: addToPlaylistLabel, CallbackData: fmt.Sprintf("playlist:add:%s", shortID)}},
					}
					_, _, _ = bot.EditMessageReplyMarkup(&gotgbot.EditMessageReplyMarkupOpts{
						ChatId:      chatID,
						MessageId:   sentMsg.MessageId,
						ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
					})
				}
			}
			statistics.IncrementSongsDownloaded()
			logger.L.Infof("Audio sent from cache (file_id) to chat %d", chatID)
			return ext.EndGroups
		}
	}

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

	statusMsg, err := bot.SendMessage(chatID, "⏳", &gotgbot.SendMessageOpts{
		ParseMode: gotgbot.ParseModeMarkdown,
	})
	if err != nil {
		return ext.EndGroups
	}

	videoID := extractYouTubeVideoID(songURL)
	cacheDir := filepath.Join(os.TempDir(), "music_cache")
	os.MkdirAll(cacheDir, 0755)

	// Prefer Telegram remote fetch by direct media URL.
	// If it fails (expired/blocked URL), we gracefully fall back to local download/upload.
	if directAudioURL, resolveErr := resolveDirectAudioURL(songURL); resolveErr == nil && directAudioURL != "" {
		chat, chatErr := util.ChatFromContext(ctx)
		if chatErr != nil {
			logger.L.Warnf("Failed to get chat from context: %v", chatErr)
			chat = nil
		}
		language := "uz"
		if chat != nil && chat.Language != "" && chat.Language != "XX" {
			language = chat.Language
		}
		localizer := localization.New(language)
		caption := localizer.T(&i18n.LocalizeConfig{MessageID: localization.DownloadedViaBotCaption.ID})
		artist, title, _ := getMusicMetaCache(encodedData)
		if title == "" {
			title = "Qo'shiq"
		}

		opts := &gotgbot.SendAudioOpts{
			Title:     title,
			Performer: artist,
			Caption:   caption,
			ParseMode: gotgbot.ParseModeMarkdown,
		}
		statusMsg.Delete(bot, nil)
		sentMsg, sendErr := bot.SendAudio(chatID, gotgbot.InputFileByURL(directAudioURL), opts)
		if sendErr == nil {
			if sentMsg != nil && sentMsg.Audio != nil && sentMsg.Audio.FileId != "" {
				storeMusicFileIDForAllKeys(songCacheKeys, sentMsg.Audio.FileId)
			}

			if sentMsg != nil && sentMsg.Audio != nil && sentMsg.Audio.FileId != "" {
				shortID := mustShortID()
				dbCtx := context.Background()
				if _, insErr := database.Q().InsertPlaylistPending(dbCtx, database.InsertPlaylistPendingParams{
					ID:     shortID,
					FileID: sentMsg.Audio.FileId,
					Title:  title,
					Artist: artist,
				}); insErr != nil {
					logger.L.Warnf("Failed to insert playlist pending: %v", insErr)
				} else {
					addToPlaylistLabel := localizer.T(&i18n.LocalizeConfig{MessageID: localization.AddToPlaylistButton.ID})
					keyboard := [][]gotgbot.InlineKeyboardButton{
						{{Text: addToPlaylistLabel, CallbackData: fmt.Sprintf("playlist:add:%s", shortID)}},
					}
					_, _, editErr := bot.EditMessageReplyMarkup(&gotgbot.EditMessageReplyMarkupOpts{
						ChatId:      chatID,
						MessageId:   sentMsg.MessageId,
						ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
					})
					if editErr != nil {
						logger.L.Warnf("Failed to add playlist button to message: %v", editErr)
					}
				}
			}

			logger.L.Infof("Audio sent via Telegram remote fetch URL to chat %d", chatID)
			statistics.IncrementSongsDownloaded()
			return ext.EndGroups
		}

		logger.L.Warnf("SendAudio by URL failed, falling back to local download/upload: %v", sendErr)
		statusMsg, _ = bot.SendMessage(chatID, "⏳", &gotgbot.SendMessageOpts{
			ParseMode: gotgbot.ParseModeMarkdown,
		})
	} else if resolveErr != nil {
		logger.L.Warnf("Failed to resolve direct audio URL, falling back to local download/upload: %v", resolveErr)
	}

	// Unique ID per download so concurrent clicks don't share/overwrite the same temp file
	uniqueID := videoID
	if uniqueID == "" {
		uniqueID = fmt.Sprintf("%x", md5.Sum([]byte(songURL)))[:16]
	}
	
	var audioFile string
	var artist, title string 
	
	if videoID != "" {
		cachedFile := filepath.Join(cacheDir, fmt.Sprintf("%s.mp3", videoID))
		if _, err := os.Stat(cachedFile); err == nil {
			logger.L.Infof("Using cached audio file: %s", cachedFile)
			audioFile = cachedFile
		}
	}
	
	if audioFile == "" {
		tempDir := filepath.Join(os.TempDir(), fmt.Sprintf("music_download_%d_%s", chatID, uniqueID))
		os.MkdirAll(tempDir, 0755)
		defer os.RemoveAll(tempDir)

		audioPath := filepath.Join(tempDir, "audio.%(ext)s")
		logger.L.Infof("Downloading audio from: %s", songURL)

		// YouTube bypass only for YouTube URLs; SoundCloud etc. use plain yt-dlp
		var baseArgs []string
		if isYouTubeURL(songURL) {
			baseArgs = buildYtDlpBypassArgs()
		}
		runYtDlp := func(extraArgs ...string) ([]byte, error) {
			args := append(append([]string{}, baseArgs...), extraArgs...)
			args = append(args, "-o", audioPath, songURL)
			return exec.Command("yt-dlp", args...).CombinedOutput()
		}

		// All downloads: convert to 128k m4a regardless of source.
		var output []byte
		if isYouTubeURL(songURL) {
			output, err = runYtDlp(
				"-f", "bestaudio/best", "-x",
				"--audio-format", "mp3", "--audio-quality", "128K",
				"--no-playlist", "--embed-metadata", "--no-warnings",
			)
			if err != nil {
				// Some clients only serve combined formats — extract audio from best combined stream.
				logger.L.Warnf("yt-dlp YouTube attempt 1 failed, retrying with best: %v", err)
				output, err = runYtDlp(
					"-f", "best[ext=m4a]/best[ext=mp4]/best", "-x",
					"--audio-format", "mp3", "--audio-quality", "128K",
					"--no-playlist", "--embed-metadata", "--no-warnings",
				)
			}
		} else {
			output, err = runYtDlp(
				"-f", "bestaudio/best", "-x",
				"--audio-format", "mp3", "--audio-quality", "128K",
				"--no-playlist", "--embed-metadata", "--no-warnings",
			)
			if err != nil {
				logger.L.Warnf("yt-dlp direct download failed, retrying: %v, output: %s", err, string(output))
				output, err = runYtDlp(
					"-f", "best", "-x",
					"--audio-format", "mp3", "--audio-quality", "128K",
					"--no-playlist", "--embed-metadata", "--no-warnings",
				)
			}
		}
		if err != nil {
			logger.L.Errorf("yt-dlp failed: %v, output: %s", err, string(output))
			statusMsg.Delete(bot, nil)
			chat, chatErr := util.ChatFromContext(ctx)
			if chatErr != nil {
				chat = nil
			}
			language := "uz"
			if chat != nil && chat.Language != "" && chat.Language != "XX" {
				language = chat.Language
			}
			localizer := localization.New(language)
			errorMsg := localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundGeneric.ID})
			_, _ = bot.SendMessage(chatID, errorMsg, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
			return ext.EndGroups
		}

		files, _ := os.ReadDir(tempDir)
		for _, file := range files {
			if !file.IsDir() {
				name := strings.ToLower(file.Name())
				// Check for audio file extensions, including .mp4 which yt-dlp may download
				if strings.HasSuffix(name, ".m4a") || 
				   strings.HasSuffix(name, ".mp3") || 
				   strings.HasSuffix(name, ".mp4") ||
				   strings.HasSuffix(name, ".ogg") ||
				   strings.HasSuffix(name, ".webm") ||
				   strings.HasSuffix(name, ".opus") {
					audioFile = filepath.Join(tempDir, file.Name())
					logger.L.Debugf("Found audio file: %s", audioFile)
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

		if videoID != "" {
			cachedFile := filepath.Join(cacheDir, fmt.Sprintf("%s.mp3", videoID))
			if strings.HasSuffix(strings.ToLower(audioFile), ".mp3") {
				if err := copyFile(audioFile, cachedFile); err == nil {
					logger.L.Infof("Cached audio file: %s", cachedFile)
				} else {
					logger.L.Warnf("Failed to cache audio file: %v", err)
				}
			} else {
				convertCmd := exec.Command("ffmpeg",
					"-i", audioFile,
					"-codec:a", "libmp3lame",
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
	
	// Extract metadata (artist, title, duration) via yt-dlp (YouTube bypass only for YouTube URLs)
	var durationSec int
	metaBase := []string{}
	if isYouTubeURL(songURL) {
		metaBase = buildYtDlpBypassArgs()
	}
	metaArgs := append(metaBase,
		"--print", "%(artist)s|%(title)s|%(duration)s",
		"--no-playlist",
		"--no-warnings",
		songURL,
	)
	cmd := exec.Command("yt-dlp", metaArgs...)
	output, err := cmd.CombinedOutput()
	if err == nil {
		outputStr := strings.TrimSpace(string(output))
		if outputStr != "" && outputStr != "NA|NA" {
			parts := strings.Split(outputStr, "|")
			if len(parts) >= 2 {
				artist = strings.TrimSpace(parts[0])
				title = strings.TrimSpace(parts[1])
				if artist == "NA" {
					artist = ""
				}
				if title == "NA" {
					title = ""
				}
				if artist == "" && strings.Contains(title, " - ") {
					titleParts := strings.SplitN(title, " - ", 2)
					if len(titleParts) == 2 {
						artist = strings.TrimSpace(titleParts[0])
						title = strings.TrimSpace(titleParts[1])
					}
				}
			} else if len(parts) == 1 {
				title = strings.TrimSpace(parts[0])
				if title != "NA" && strings.Contains(title, " - ") {
					titleParts := strings.SplitN(title, " - ", 2)
					if len(titleParts) == 2 {
						artist = strings.TrimSpace(titleParts[0])
						title = strings.TrimSpace(titleParts[1])
					}
				}
			}
			if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" && parts[2] != "NA" {
				if d, err := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64); err == nil && d > 0 {
					durationSec = int(d)
				}
			}
			logger.L.Infof("Extracted metadata: artist='%s', title='%s', duration=%ds", artist, title, durationSec)
		}
	} else {
		logger.L.Warnf("Failed to extract metadata: %v, output: %s", err, string(output))
	}

	// Use recognized song metadata as fallback when yt-dlp didn't provide artist/title
	if fallbackArtist, fallbackTitle, hasMeta := getMusicMetaCache(encodedData); hasMeta {
		if artist == "" && fallbackArtist != "" {
			artist = fallbackArtist
		}
		if title == "" && fallbackTitle != "" {
			title = fallbackTitle
		}
		if artist != "" || title != "" {
			logger.L.Debugf("Using fallback metadata: artist=%q, title=%q", artist, title)
		}
	}

	if durationSec == 0 && audioFile != "" {
		_, _, d := libav.ExtractVideoMetadata(audioFile)
		if d > 0 {
			durationSec = int(d)
		}
	}

	if title == "" {
		title = "Qo'shiq"
	}
	
	// Get chat to use correct language for caption
	chat, err := util.ChatFromContext(ctx)
	if err != nil {
		logger.L.Warnf("Failed to get chat from context: %v", err)
		chat = nil
	}
	
	// Use localized caption based on chat language
	language := "uz" // Default to Uzbek
	if chat != nil && chat.Language != "" && chat.Language != "XX" {
		language = chat.Language
	}
	localizer := localization.New(language)
	caption := localizer.T(&i18n.LocalizeConfig{
		MessageID: localization.DownloadedViaBotCaption.ID,
	})

	// If configured, publish a short-lived public URL and let Telegram fetch it anonymously.
	if config.Env.PublicMediaBaseURL != "" && audioFile != "" {
		if publishedURL, pubErr := publicmedia.PublishFile(audioFile); pubErr == nil && publishedURL != "" {
			statusMsg.Delete(bot, nil)
			urlOpts := &gotgbot.SendAudioOpts{
				Title:     title,
				Performer: artist,
				Caption:   caption,
				ParseMode: gotgbot.ParseModeMarkdown,
			}
			if durationSec > 0 {
				urlOpts.Duration = int64(durationSec)
			}
			if sentURLMsg, sendURLErr := bot.SendAudio(chatID, gotgbot.InputFileByURL(publishedURL), urlOpts); sendURLErr == nil {
				if sentURLMsg != nil && sentURLMsg.Audio != nil && sentURLMsg.Audio.FileId != "" {
					storeMusicFileIDForAllKeys(songCacheKeys, sentURLMsg.Audio.FileId)
				}
				if sentURLMsg != nil && sentURLMsg.Audio != nil && sentURLMsg.Audio.FileId != "" {
					shortID := mustShortID()
					dbCtx := context.Background()
					if _, insErr := database.Q().InsertPlaylistPending(dbCtx, database.InsertPlaylistPendingParams{
						ID:     shortID,
						FileID: sentURLMsg.Audio.FileId,
						Title:  title,
						Artist: artist,
					}); insErr == nil {
						addToPlaylistLabel := localizer.T(&i18n.LocalizeConfig{MessageID: localization.AddToPlaylistButton.ID})
						keyboard := [][]gotgbot.InlineKeyboardButton{
							{{Text: addToPlaylistLabel, CallbackData: fmt.Sprintf("playlist:add:%s", shortID)}},
						}
						_, _, _ = bot.EditMessageReplyMarkup(&gotgbot.EditMessageReplyMarkupOpts{
							ChatId:      chatID,
							MessageId:   sentURLMsg.MessageId,
							ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
						})
					}
				}
				logger.L.Infof("Audio sent via bot-hosted public URL to chat %d", chatID)
				statistics.IncrementSongsDownloaded()
				return ext.EndGroups
			} else if sendURLErr != nil {
				logger.L.Warnf("Bot-hosted URL send failed, falling back to upload: %v", sendURLErr)
			}
		} else if pubErr != nil {
			logger.L.Warnf("Failed to publish audio for Telegram remote fetch: %v", pubErr)
		}
	}

	file, err := os.Open(audioFile)
	if err != nil {
		logger.L.Errorf("Failed to open audio file: %v", err)
		return ext.EndGroups
	}
	defer file.Close()

	statusMsg.Delete(bot, nil)

	audioInput := gotgbot.InputFileByReader(filepath.Base(audioFile), file)
	opts := &gotgbot.SendAudioOpts{
		Title:     title,
		Performer: artist,
		Caption:   caption,
		ParseMode: gotgbot.ParseModeMarkdown,
	}
	if durationSec > 0 {
		opts.Duration = int64(durationSec)
	}
	msg, err = bot.SendAudio(chatID, audioInput, opts)
	if err != nil {
		logger.L.Errorf("Failed to send audio: %v", err)
		bot.SendMessage(chatID, "❌ Qo'shiqni yuborishda xatolik yuz berdi.", nil)
		return ext.EndGroups
	}

	if msg != nil && msg.Audio != nil && msg.Audio.FileId != "" {
		storeMusicFileIDForAllKeys(songCacheKeys, msg.Audio.FileId)
	}

	// Add "Add to playlist" button: store pending row and edit message with inline keyboard
	if msg != nil && msg.Audio != nil && msg.Audio.FileId != "" {
		shortID := mustShortID()
		dbCtx := context.Background()
		if _, insErr := database.Q().InsertPlaylistPending(dbCtx, database.InsertPlaylistPendingParams{
			ID:     shortID,
			FileID: msg.Audio.FileId,
			Title:  title,
			Artist: artist,
		}); insErr != nil {
			logger.L.Warnf("Failed to insert playlist pending: %v", insErr)
		} else {
			addToPlaylistLabel := localizer.T(&i18n.LocalizeConfig{MessageID: localization.AddToPlaylistButton.ID})
			keyboard := [][]gotgbot.InlineKeyboardButton{
				{{Text: addToPlaylistLabel, CallbackData: fmt.Sprintf("playlist:add:%s", shortID)}},
			}
			_, _, editErr := bot.EditMessageReplyMarkup(&gotgbot.EditMessageReplyMarkupOpts{
				ChatId:      chatID,
				MessageId:   msg.MessageId,
				ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
			})
			if editErr != nil {
				logger.L.Warnf("Failed to add playlist button to message: %v", editErr)
			}
		}
	}

	logger.L.Infof("Audio sent successfully to chat %d (Title: %s, Artist: %s)", chatID, title, artist)

	// Increment songs downloaded counter
	statistics.IncrementSongsDownloaded()

	return ext.EndGroups
}

func buildMusicFileIDCacheKeys(songURL string) []string {
	keys := []string{
		fmt.Sprintf("%x", md5.Sum([]byte(songURL))),
	}
	if videoID := extractYouTubeVideoID(songURL); videoID != "" {
		keys = append(keys, "ytid:"+videoID)
	}
	return uniqueStrings(keys)
}

func getMusicFileIDFromAnyKey(keys []string) (string, bool) {
	for _, key := range keys {
		if key == "" {
			continue
		}
		if fileID, ok := getMusicFileIDCache(key); ok {
			return fileID, true
		}
	}
	return "", false
}

func storeMusicFileIDForAllKeys(keys []string, fileID string) {
	if fileID == "" {
		return
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		storeMusicFileIDCache(key, fileID)
	}
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// buildYtDlpBypassArgs returns yt-dlp args for YouTube bypass.
// web_embedded: no bot-check, fails on non-embeddable videos.
// android: handles non-embeddable videos, occasionally bot-checked on flagged IPs.
// tv_embedded: last resort, limited formats but always accessible.
// OAuth2 token is preferred over cookies when YOUTUBE_OAUTH2_CACHE_DIR is set.
func buildYtDlpBypassArgs() []string {
	logger.L.Infof("buildYtDlpBypassArgs: PotBgutilURL=%q", config.Env.YTDLPPotBgutilBaseURL)
	args := []string{
		"--extractor-args", "youtube:player_client=web,web_embedded,android,tv_embedded",
	}
	if config.Env.YTDLPPotBgutilBaseURL != "" {
		args = append(args,
			"--extractor-args",
			fmt.Sprintf("youtubepot-bgutilhttp:base_url=%s", config.Env.YTDLPPotBgutilBaseURL),
		)
	} else if config.Env.YouTubeOAuth2CacheDir != "" {
		args = append(args,
			"--username", "oauth2",
			"--password", "",
			"--cache-dir", config.Env.YouTubeOAuth2CacheDir,
		)
	} else if config.Env.YouTubeCookiesPath != "" {
		args = append(args, "--cookies", config.Env.YouTubeCookiesPath)
	}
	return args
}

// mustShortID returns a short random id for playlist callback_data (≤64 bytes).
func mustShortID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano()%100000000)
	}
	return base64.URLEncoding.EncodeToString(b)[:8]
}

func sendError(bot *gotgbot.Bot, chatID int64, text string) error {
	_, err := bot.SendMessage(chatID, text, nil)
	return err
}

func escapeMarkdown(text string) string {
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

// isLongHourSong checks if a song duration is >= 1 hour (3600 seconds)
func isLongHourSong(durationStr string) bool {
	if durationStr == "" {
		return false
	}
	
	// Parse duration string like "2:09" (MM:SS) or "1:00:05" (HH:MM:SS)
	parts := strings.Split(durationStr, ":")
	if len(parts) < 2 {
		return false
	}
	
	var totalSeconds int
	if len(parts) == 2 {
		// MM:SS format
		minutes, err1 := strconv.Atoi(parts[0])
		seconds, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil {
			return false
		}
		totalSeconds = minutes*60 + seconds
	} else if len(parts) == 3 {
		// HH:MM:SS format
		hours, err1 := strconv.Atoi(parts[0])
		minutes, err2 := strconv.Atoi(parts[1])
		seconds, err3 := strconv.Atoi(parts[2])
		if err1 != nil || err2 != nil || err3 != nil {
			return false
		}
		totalSeconds = hours*3600 + minutes*60 + seconds
	} else {
		return false
	}
	
	// Check if duration >= 1 hour (3600 seconds)
	return totalSeconds >= 3600
}

func isYouTubeShort(youtubeURL, duration string) bool {
	if strings.Contains(youtubeURL, "/shorts/") {
		return true
	}
	
	if !strings.Contains(youtubeURL, "youtube.com") && !strings.Contains(youtubeURL, "youtu.be") {
		return false
	}
	
	if duration == "" {
		return false 
	}
	
	parts := strings.Split(duration, ":")
	if len(parts) == 2 {
		minutes, err1 := strconv.Atoi(parts[0])
		seconds, err2 := strconv.Atoi(parts[1])
		if err1 == nil && err2 == nil {
			totalSeconds := minutes*60 + seconds
			return totalSeconds <= 60
		}
	} else if len(parts) == 3 {
		hours, err1 := strconv.Atoi(parts[0])
		minutes, err2 := strconv.Atoi(parts[1])
		seconds, err3 := strconv.Atoi(parts[2])
		if err1 == nil && err2 == nil && err3 == nil {
			totalSeconds := hours*3600 + minutes*60 + seconds
			return totalSeconds <= 60
		}
	}
	
	return false 
}

func isYouTubeURL(url string) bool {
	return strings.Contains(url, "youtube.com") || strings.Contains(url, "youtu.be")
}

func extractYouTubeVideoID(url string) string {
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

// resolveDirectAudioURL resolves a source page URL (e.g. YouTube watch URL) into
// a direct media URL that Telegram can fetch server-to-server.
func resolveDirectAudioURL(sourceURL string) (string, error) {
	// Attempt 1: web client audio-only
	primaryArgs := []string{}
	if isYouTubeURL(sourceURL) {
		primaryArgs = buildYtDlpBypassArgs()
	}
	primaryArgs = append(primaryArgs,
		"-f", "bestaudio[ext=m4a]/bestaudio[ext=webm]/bestaudio[vcodec=none]/bestaudio",
		"--no-playlist", "--no-warnings", "-g", sourceURL)
	output, err := exec.Command("yt-dlp", primaryArgs...).CombinedOutput()
	if err == nil {
		if directURL := pickFirstHTTPURL(string(output)); directURL != "" {
			return directURL, nil
		}
	}

	// Attempt 2: tv_embedded client (often has audio-only when web doesn't)
	fallbackArgs := []string{
		"--extractor-args", "youtube:player_client=tv_embedded",
		"-f", "bestaudio[ext=m4a]/bestaudio[vcodec=none]/bestaudio",
		"--no-playlist", "--no-warnings", "-g", sourceURL,
	}
	fallbackOutput, fallbackErr := exec.Command("yt-dlp", fallbackArgs...).CombinedOutput()
	if fallbackErr == nil {
		if directURL := pickFirstHTTPURL(string(fallbackOutput)); directURL != "" {
			return directURL, nil
		}
	}

	return "", fmt.Errorf("yt-dlp -g failed: %v, output=%s", err, strings.TrimSpace(string(output)))
}

func pickFirstHTTPURL(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		parsed, err := url.Parse(line)
		if err != nil {
			continue
		}
		if parsed.Scheme == "http" || parsed.Scheme == "https" {
			return line
		}
	}
	return ""
}
