package handlers

import (
	"context"
	"crypto/rand"
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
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

	songCacheKey := fmt.Sprintf("%x", md5.Sum([]byte(songURL)))
	if cachedFileID, ok := getMusicFileIDCache(songCacheKey); ok {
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

	// Unique ID per download so concurrent clicks don't share/overwrite the same temp file
	uniqueID := videoID
	if uniqueID == "" {
		uniqueID = fmt.Sprintf("%x", md5.Sum([]byte(songURL)))[:16]
	}
	
	var audioFile string
	var artist, title string 
	
	if videoID != "" {
		cachedFile := filepath.Join(cacheDir, fmt.Sprintf("%s.m4a", videoID))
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
		var output []byte

		// For YouTube URLs: try a direct stream URL extraction first (yt-dlp -g),
		// then fallback to backend streams and finally SoundCloud.
		if isYouTubeURL(songURL) {
			artist, title, _ = getMusicMetaCache(encodedData)
			err = nil

			// 0) Try direct stream URL extraction (yt-dlp -g) with cache.
			// This avoids full media extraction when YouTube is reachable.
			if videoID != "" && audioFile == "" {
				streamCacheKey := "yt_stream:" + videoID
				var directStreamURL string

				if cached, cacheErr := cache.Get(context.Background(), streamCacheKey); cacheErr == nil && cached != "" {
					directStreamURL = cached
					logger.L.Infof("YouTube stream URL from cache for videoID=%s", videoID)
				} else {
					gArgs := append(buildYtDlpBypassArgs(),
						"-f", "bestaudio[ext=m4a]/bestaudio/best",
						"-g",
						"--no-playlist",
						songURL,
					)
					out, gErr := exec.Command("yt-dlp", gArgs...).CombinedOutput()
					if gErr == nil {
						lines := strings.Split(strings.TrimSpace(string(out)), "\n")
						for _, ln := range lines {
							ln = strings.TrimSpace(ln)
							if strings.HasPrefix(ln, "http://") || strings.HasPrefix(ln, "https://") {
								directStreamURL = ln
								break
							}
						}
						if directStreamURL != "" {
							_ = cache.Set(context.Background(), streamCacheKey, directStreamURL, 6*time.Hour)
							logger.L.Infof("YouTube stream URL resolved via yt-dlp -g for videoID=%s", videoID)
						}
					} else {
						logger.L.Warnf("yt-dlp -g failed for videoID=%s: %v, output: %s", videoID, gErr, string(out))
					}
				}

				if directStreamURL != "" {
					dest := filepath.Join(tempDir, "audio"+guessMediaExt(directStreamURL))
					if dlErr := downloadURLToFile(directStreamURL, dest); dlErr == nil {
						audioFile = dest
						logger.L.Infof("YouTube direct stream downloaded for videoID=%s", videoID)
					} else {
						logger.L.Warnf("YouTube direct stream download failed: %v", dlErr)
					}
				}
			}

			// First try your custom backend streams endpoint (direct audio URL).
			// If it fails, fallback to SoundCloud.
			if videoID != "" && audioFile == "" {
				if config.Env.MusicStreamsBackendBaseURL != "" {
					streamURL, backendErr := music.GetBackendAudioStreamURL(config.Env.MusicStreamsBackendBaseURL, videoID)
					if backendErr == nil && streamURL != "" {
						dest := filepath.Join(tempDir, "audio"+guessMediaExt(streamURL))
						if dlErr := downloadURLToFile(streamURL, dest); dlErr == nil {
							audioFile = dest
							logger.L.Infof("Backend: downloaded audio from videoID=%s", videoID)
						} else {
							logger.L.Warnf("Backend download failed: %v", dlErr)
						}
					} else if backendErr != nil {
						logger.L.Warnf("Backend: no stream (videoID=%s): %v", videoID, backendErr)
					}
				}
			}

			type DownloadFunc func(string, string) (string, error)
			gosources := []DownloadFunc{
				// Only SoundCloud.
				// Other sources are currently returning dead/404 endpoints in production and cause delays.
				music.SearchSoundCloudTrackURL,
			}

			if audioFile != "" {
				// Already downloaded via Piped; skip waterfall.
			} else if artist == "" && title == "" {
				err = fmt.Errorf("missing artist/title for waterfall")
			} else {
				runYtDlpResolved := func(targetURL string) ([]byte, error) {
					// Try direct bestaudio m4a first
					out, ytErr := exec.Command("yt-dlp",
						"-f", "bestaudio[ext=m4a]/bestaudio[ext=opus]/bestaudio[ext=webm]/bestaudio/best",
						"--no-playlist", "--embed-metadata", "--no-warnings",
						"-o", audioPath,
						targetURL,
					).CombinedOutput()

					if ytErr == nil {
						return out, nil
					}

					// Fallback conversion to m4a
					out2, ytErr2 := exec.Command("yt-dlp",
						"-f", "bestaudio/best",
						"-x",
						"--audio-format", "m4a",
						"--audio-quality", "128K",
						"--no-playlist", "--embed-metadata", "--no-warnings",
						"-o", audioPath,
						targetURL,
					).CombinedOutput()

					if ytErr2 == nil {
						return out2, nil
					}

					// Prefer the second output (closer to conversion failure)
					return out2, ytErr2
				}

				var lastErr error
				// SoundCloud cache to avoid running yt-dlp scsearch every time.
				// We store the resolved SoundCloud track URL (media page), not the direct mp3.
				scResolvedFromCache := false
				if artist != "" || title != "" {
					scCacheKey := fmt.Sprintf(
						"sc:%s:%s",
						strings.ToLower(strings.TrimSpace(artist)),
						strings.ToLower(strings.TrimSpace(title)),
					)
					if cachedURL, cacheErr := cache.Get(context.Background(), scCacheKey); cacheErr == nil && cachedURL != "" {
						logger.L.Infof("Using cached SoundCloud URL for %q: %s", scCacheKey, cachedURL)
						out, ytErr := runYtDlpResolved(cachedURL)
						if ytErr == nil {
							output = out
							lastErr = nil
							scResolvedFromCache = true
						} else {
							lastErr = ytErr
						}
					}
				}

				if !scResolvedFromCache {
				for _, fn := range gosources {
					resolvedURL, srcErr := fn(artist, title)
					if srcErr != nil || resolvedURL == "" {
						if srcErr != nil {
							lastErr = srcErr
						}
						continue
					}

					if isDirectAudioURL(resolvedURL) {
						dest := filepath.Join(tempDir, "audio"+guessMediaExt(resolvedURL))
						dlErr := downloadURLToFile(resolvedURL, dest)
						if dlErr == nil {
							lastErr = nil
							break
						}
						lastErr = dlErr
						continue
					}

					// Resolved URL is a media page (SoundCloud/Audiomack/etc) => let yt-dlp download it.
					out, ytErr := runYtDlpResolved(resolvedURL)
					if ytErr == nil {
						output = out
						lastErr = nil
						// Cache SoundCloud resolved URL for next time.
						if strings.Contains(strings.ToLower(resolvedURL), "soundcloud.com") && (artist != "" || title != "") {
							scCacheKey := fmt.Sprintf(
								"sc:%s:%s",
								strings.ToLower(strings.TrimSpace(artist)),
								strings.ToLower(strings.TrimSpace(title)),
							)
							_ = cache.Set(context.Background(), scCacheKey, resolvedURL, 24*time.Hour)
						}
						break
					}
					output = out
					lastErr = ytErr
				}
				}

				if lastErr != nil {
					err = lastErr
					if output == nil {
						output = []byte(lastErr.Error())
					}
				}
			}
		} else {
			// SoundCloud etc.: use plain yt-dlp.
			runYtDlp := func(extraArgs ...string) ([]byte, error) {
				args := append([]string{}, extraArgs...)
				args = append(args, "-o", audioPath, songURL)
				return exec.Command("yt-dlp", args...).CombinedOutput()
			}

			// Try bestaudio first, then convert to m4a.
			output, err = runYtDlp(
				"-f", "bestaudio[ext=m4a]/bestaudio[ext=opus]/bestaudio[ext=webm]/bestaudio/best",
				"--no-playlist", "--embed-metadata", "--no-warnings",
			)
			if err != nil {
				logger.L.Warnf("yt-dlp direct download failed, trying with conversion: %v, output: %s", err, string(output))
				output, err = runYtDlp(
					"-f", "bestaudio/best", "-x",
					"--audio-format", "m4a", "--audio-quality", "128K",
					"--no-playlist", "--embed-metadata", "--no-warnings",
				)
			}
		}
		if err != nil {
			logger.L.Errorf("download failed: %v, output: %s", err, string(output))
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
			cachedFile := filepath.Join(cacheDir, fmt.Sprintf("%s.m4a", videoID))
			if strings.HasSuffix(audioFile, ".m4a") {
				if err := copyFile(audioFile, cachedFile); err == nil {
					logger.L.Infof("Cached audio file: %s", cachedFile)
				} else {
					logger.L.Warnf("Failed to cache audio file: %v", err)
				}
			} else {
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
	
	// Extract metadata (artist, title, duration) via yt-dlp (YouTube bypass only for YouTube URLs)
	var durationSec int
	if !isYouTubeURL(songURL) {
		metaArgs := []string{
			"--print", "%(artist)s|%(title)s|%(duration)s",
			"--no-playlist",
			"--no-warnings",
			songURL,
		}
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
		storeMusicFileIDCache(songCacheKey, msg.Audio.FileId)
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

// buildYtDlpBypassArgs returns yt-dlp args for YouTube bypass (multiple clients + headers; use cookies if set).
func buildYtDlpBypassArgs() []string {
	args := []string{
		// Prefer iOS; keep mweb as a fallback client in case iOS doesn't expose the same formats.
		"--extractor-args", "youtube:player_client=ios,mweb",
		"--user-agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"--add-header", "Referer:https://www.youtube.com/",
	}
	if config.Env.YouTubeCookiesPath != "" {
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

func guessMediaExt(mediaURL string) string {
	s := strings.ToLower(mediaURL)
	switch {
	case strings.Contains(s, ".m4a"):
		return ".m4a"
	case strings.Contains(s, ".mp3"):
		return ".mp3"
	case strings.Contains(s, ".aac"):
		return ".aac"
	case strings.Contains(s, ".ogg"):
		return ".ogg"
	default:
		// Spotifydown typically outputs MP3/M4A.
		return ".mp3"
	}
}

func isDirectAudioURL(u string) bool {
	lu := strings.ToLower(u)
	if !strings.HasPrefix(lu, "http://") && !strings.HasPrefix(lu, "https://") {
		return false
	}
	return strings.Contains(lu, ".mp3") ||
		strings.Contains(lu, ".m4a") ||
		strings.Contains(lu, ".aac") ||
		strings.Contains(lu, ".ogg") ||
		strings.Contains(lu, ".wav")
}

func downloadURLToFile(urlStr, destPath string) error {
	client := &http.Client{Timeout: 26 * time.Second}
	req, err := http.NewRequest(http.MethodGet, urlStr, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Bot/1.0)")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		return fmt.Errorf("download status=%d body=%q", resp.StatusCode, string(b))
	}

	tmp := destPath + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, resp.Body)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp, destPath)
}
