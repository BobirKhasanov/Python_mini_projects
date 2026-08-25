package handlers

import (
	"context"
	"crypto/md5"
	"crypto/rand"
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
	"github.com/bogem/id3v2/v2"
	"github.com/govdbot/govd/internal/cache"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/extractors"
	"github.com/govdbot/govd/internal/localization"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/music"
	"github.com/govdbot/govd/internal/publicmedia"
	"github.com/govdbot/govd/internal/statistics"
	"github.com/govdbot/govd/internal/util"
	"github.com/govdbot/govd/internal/util/libav"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// ─── In-memory fallback caches (used when Redis is unavailable) ──────────────

var urlCache = make(map[string]string)
var urlCacheMutex sync.RWMutex

var musicMetaCache = make(map[string]string)
var musicMetaCacheMutex sync.RWMutex

var musicFileIDCache = make(map[string]string)
var musicFileIDCacheMutex sync.RWMutex

const urlCacheTTL = 24 * time.Hour
const musicMetaCachePrefix = "music_meta:"
const musicFileIDCachePrefix = "music_file_id:"

// ─── URL cache ────────────────────────────────────────────────────────────────

func storeURLCache(key, value string) {
	ctx := context.Background()
	if cache.IsRedisAvailable() {
		if err := cache.Set(ctx, key, value, urlCacheTTL); err != nil {
			logger.L.Warnf("Redis URL cache set failed, using in-memory: %v", err)
			urlCacheMutex.Lock()
			urlCache[key] = value
			urlCacheMutex.Unlock()
		}
		return
	}
	urlCacheMutex.Lock()
	urlCache[key] = value
	urlCacheMutex.Unlock()
}

func getURLCache(key string) (string, bool) {
	ctx := context.Background()
	if cache.IsRedisAvailable() {
		if v, err := cache.Get(ctx, key); err == nil {
			return v, true
		}
	}
	urlCacheMutex.RLock()
	v, ok := urlCache[key]
	urlCacheMutex.RUnlock()
	return v, ok
}

// ─── Music metadata cache (artist|title from Shazam/ACRCloud) ────────────────

func storeMusicMetaCache(hash, artist, title string) {
	if hash == "" {
		return
	}

	// Extract artist if it was packed into title ("Artist - Title")
	if artist == "" && strings.Contains(title, " - ") {
		parts := strings.SplitN(title, " - ", 2)
		artist = strings.TrimSpace(parts[0])
		title = strings.TrimSpace(parts[1])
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
		if val, err := cache.Get(ctx, key); err == nil && val != "" {
			parts := strings.SplitN(val, "|", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
			}
			if len(parts) == 1 {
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
	if len(parts) == 2 {
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
	}
	return "", strings.TrimSpace(parts[0]), true
}

// ─── Telegram file_id cache ───────────────────────────────────────────────────

func storeMusicFileIDCache(key, fileID string) {
	if key == "" || fileID == "" {
		return
	}
	ctx := context.Background()
	fullKey := musicFileIDCachePrefix + key
	if cache.IsRedisAvailable() {
		if err := cache.Set(ctx, fullKey, fileID, urlCacheTTL); err != nil {
			logger.L.Warnf("Redis file_id cache set failed, using in-memory: %v", err)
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
		if fileID, err := cache.Get(ctx, fullKey); err == nil && fileID != "" {
			return fileID, true
		}
	}
	musicFileIDCacheMutex.RLock()
	fileID := musicFileIDCache[key]
	musicFileIDCacheMutex.RUnlock()
	return fileID, fileID != ""
}

func buildMusicFileIDCacheKeys(songURL string) []string {
	// Only use URL hash as cache key to ensure each unique URL
	// (different versions/remixes) gets its own cached file_id
	keys := []string{fmt.Sprintf("%x", md5.Sum([]byte(songURL)))}
	return uniqueStrings(keys)
}

func getMusicFileIDFromAnyKey(keys []string) (string, bool) {
	for _, key := range keys {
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
		storeMusicFileIDCache(key, fileID)
	}
}

// ─── Music recognition (async) ────────────────────────────────────────────────

func runMusicRecognitionAsync(bot *gotgbot.Bot, chatID int64, statusMsg *gotgbot.Message, publicFileURL, language string) {
	results, recognizedSong, recognitionErr := music.RecognizeAndSearchWithACRCloud(publicFileURL)
	if recognitionErr != nil {
		logger.L.Warnf("Music recognition failed: %v", recognitionErr)
	}
	if recognitionErr != nil || len(results) == 0 {
		// Increment failure statistics
		statistics.IncrementSongRecognitionFailed()
		
		localizer := localization.New(language)
		title := localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundTitle.ID})
		var body string
		switch {
		case recognitionErr != nil && strings.Contains(recognitionErr.Error(), "timeout"):
			body = localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundTimeout.ID})
		case recognitionErr != nil && (strings.Contains(recognitionErr.Error(), "502") || strings.Contains(recognitionErr.Error(), "temporarily unavailable")):
			body = localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundServiceUnavailable.ID})
		case recognitionErr != nil:
			body = localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundGeneric.ID})
		default:
			body = localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundNoVariants.ID})
		}
		errMsg := title + "\n\n" + body
		if _, _, err := statusMsg.EditText(bot, errMsg, &gotgbot.EditMessageTextOpts{ParseMode: gotgbot.ParseModeMarkdown}); err != nil {
			bot.SendMessage(chatID, errMsg, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
		}
		return
	}
	
	// Increment success statistics
	statistics.IncrementSongRecognitionSuccess()

	statistics.IncrementSongRecognitionSuccess()

	// Filter out songs >= 1 hour and cap at 5 results.
	filtered := make([]*music.SongResult, 0, len(results))
	for _, r := range results {
		if !isLongHourSong(r.Duration) {
			filtered = append(filtered, r)
		}
	}
	if len(filtered) > 5 {
		filtered = filtered[:5]
	}
	results = filtered

	var lines []string
	for i, r := range results {
		line := r.Title
		if r.Artist != "" {
			line = fmt.Sprintf("%s - %s", r.Artist, r.Title)
		}
		if r.Duration != "" {
			line += fmt.Sprintf(" <b>%s</b>", r.Duration)
		}
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, line))
	}

	var resultText string
	if recognizedSong != nil && recognizedSong.Artist != "" && recognizedSong.Title != "" {
		resultText = fmt.Sprintf("🎵<b>%s — %s</b>\n\n", recognizedSong.Artist, recognizedSong.Title)
	} else if recognizedSong != nil && recognizedSong.Title != "" {
		resultText = fmt.Sprintf("🎵<b>%s</b>\n\n", recognizedSong.Title)
	} else {
		resultText = "🎵<b>Topilgan qo'shiqlar:</b>\n\n"
	}
	resultText += strings.Join(lines, "\n")

	var keyboardButtons []gotgbot.InlineKeyboardButton
	for i, r := range results {
		hash := fmt.Sprintf("%x", md5.Sum([]byte(r.URL)))
		storeURLCache(hash, r.URL)
		// Store each version's unique metadata (artist/title from the result itself)
		storeMusicMetaCache(hash, r.Artist, r.Title)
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
	if _, err := bot.SendMessage(chatID, resultText, &gotgbot.SendMessageOpts{
		ParseMode:   gotgbot.ParseModeHTML,
		ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
	}); err != nil {
		logger.L.Errorf("Failed to send song variants: %v", err)
	}
}

// ─── MusicRecognitionHandler ──────────────────────────────────────────────────

func MusicRecognitionHandler(bot *gotgbot.Bot, ctx *ext.Context) error {
	logger.L.Infof("MusicRecognitionHandler called with callback data: %s", func() string {
		if ctx.CallbackQuery != nil {
			return ctx.CallbackQuery.Data
		}
		return "nil"
	}())

	callback := ctx.CallbackQuery
	if callback == nil {
		return ext.EndGroups
	}

	statistics.IncrementAnalyzeSongPresses()

	if _, err := callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "🎵 Qo'shiq aniqlanmoqda..."}); err != nil {
		logger.L.Warnf("failed to answer callback: %v", err)
	}

	msg := ctx.EffectiveMessage
	if msg == nil {
		return ext.EndGroups
	}
	chatID := msg.GetChat().Id

	var video *gotgbot.Video
	if msg.Video != nil {
		video = msg.Video
	} else if msg.Document != nil && strings.HasPrefix(msg.Document.MimeType, "video/") {
		return sendError(bot, chatID, "❌ Bu funksiya faqat videolar uchun!")
	} else {
		return sendError(bot, chatID, "❌ Bu funksiya faqat videolar uchun!")
	}

	statusMsg, err := bot.SendMessage(chatID, "⏳", &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
	if err != nil {
		return ext.EndGroups
	}

	videoFile, err := bot.GetFile(video.FileId, nil)
	if err != nil {
		logger.L.Errorf("Failed to get video file info: %v", err)
		if _, _, editErr := statusMsg.EditText(bot, "❌ Video fayli ma'lumotlari olinmadi", &gotgbot.EditMessageTextOpts{ParseMode: gotgbot.ParseModeMarkdown}); editErr != nil {
			bot.SendMessage(chatID, "❌ Video fayli ma'lumotlari olinmadi", nil)
		}
		return ext.EndGroups
	}

	publicFileURL := fmt.Sprintf("https://api.telegram.org/file/bot%s/%s", config.Env.BotToken, videoFile.FilePath)

	language := resolveLanguage(ctx)

	hasAny := config.Env.ShazamioServiceURL != "" || (config.Env.ACRCloudHost != "" && config.Env.ACRCloudAccessKey != "" && config.Env.ACRCloudSecret != "") || config.Env.AuddToken != ""
	if !hasAny {
		localizer := localization.New(language)
		errMsg := localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundTitle.ID}) + "\n\n" +
			localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundGeneric.ID})
		if _, _, editErr := statusMsg.EditText(bot, errMsg, &gotgbot.EditMessageTextOpts{ParseMode: gotgbot.ParseModeMarkdown}); editErr != nil {
			bot.SendMessage(chatID, errMsg, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
		}
		return ext.EndGroups
	}

	go runMusicRecognitionAsync(bot, chatID, statusMsg, publicFileURL, language)
	return ext.EndGroups
}

// ─── MusicSearchHandler ───────────────────────────────────────────────────────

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
	msg := ctx.EffectiveMessage
	if msg == nil {
		return ext.EndGroups
	}
	chatID := msg.GetChat().Id

	if query == "direct" {
		if _, err := callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "Qo'shiq nomini yuboring"}); err != nil {
			logger.L.Warnf("failed to answer callback: %v", err)
		}
		bot.SendMessage(chatID, "🔍 **Qo'shiq qidirish**\n\nQo'shiq nomi yoki ijrochi ismini yuboring:", &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
		return ext.EndGroups
	}

	if _, err := callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "🔍 Qidirilmoqda..."}); err != nil {
		logger.L.Warnf("failed to answer callback: %v", err)
	}

	statusMsg, err := bot.SendMessage(chatID, "🔍 **Qo'shiq qidirilmoqda...**", &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
	if err != nil {
		return ext.EndGroups
	}

	results, err := music.SearchSong(query)
	if err != nil || len(results) == 0 {
		language := resolveLanguage(ctx)
		localizer := localization.New(language)
		errMsg := localizer.T(&i18n.LocalizeConfig{
			MessageID:    localization.MusicSearchNotFound.ID,
			TemplateData: map[string]interface{}{"Query": escapeMarkdown(query)},
		})
		statusMsg.EditText(bot, errMsg, &gotgbot.EditMessageTextOpts{ParseMode: gotgbot.ParseModeMarkdown})
		return ext.EndGroups
	}

	var lines []string
	lines = append(lines, "🎵 **Topilgan qo'shiqlar:**\n")
	for i, r := range results {
		if i >= 5 {
			break
		}
		line := fmt.Sprintf("%d. %s", i+1, escapeMarkdown(r.Title))
		if r.Artist != "" {
			line += fmt.Sprintf(" - %s", escapeMarkdown(r.Artist))
		}
		if r.Duration != "" {
			line += fmt.Sprintf(" (%s)", r.Duration)
		}
		lines = append(lines, line)
	}
	resultText := strings.Join(lines, "\n") + "\n\n📥 Qo'shiqni yuklab olish uchun raqamni tanlang:"

	var keyboard [][]gotgbot.InlineKeyboardButton
	for i, r := range results {
		if i >= 5 {
			break
		}
		hash := fmt.Sprintf("%x", md5.Sum([]byte(r.URL)))
		storeURLCache(hash, r.URL)
		keyboard = append(keyboard, []gotgbot.InlineKeyboardButton{
			{Text: fmt.Sprintf("%d. %s", i+1, r.Title), CallbackData: fmt.Sprintf("music:download:%s", hash)},
		})
	}

	statusMsg.EditText(bot, resultText, &gotgbot.EditMessageTextOpts{
		ParseMode:   gotgbot.ParseModeMarkdown,
		ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
	})
	return ext.EndGroups
}

// ─── MusicDownloadHandler ─────────────────────────────────────────────────────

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

	// Resolve the song URL from base64 or hash cache.
	var songURL string
	if decoded, err := base64.StdEncoding.DecodeString(encodedData); err == nil {
		s := string(decoded)
		if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
			songURL = s
		}
	}
	if songURL == "" {
		if u, ok := getURLCache(encodedData); ok {
			songURL = u
		}
	}
	if songURL == "" {
		callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "❌ Xatolik: URL topilmadi"})
		return ext.EndGroups
	}

	songCacheKeys := buildMusicFileIDCacheKeys(songURL)

	// ── Fast path: already sent before, re-use Telegram file_id ──────────────
	if cachedFileID, ok := getMusicFileIDFromAnyKey(songCacheKeys); ok {
		callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "📥"})
		msg := ctx.EffectiveMessage
		if msg == nil {
			return ext.EndGroups
		}
		chatID := msg.GetChat().Id
		language := resolveLanguage(ctx)
		localizer := localization.New(language)
		caption := localizer.T(&i18n.LocalizeConfig{MessageID: localization.DownloadedViaBotCaption.ID})
		artist, title, _ := getMusicMetaCache(encodedData)
		if title == "" {
			title = "Qo'shiq"
		}
		sentMsg, err := bot.SendAudio(chatID, gotgbot.InputFileByID(cachedFileID), &gotgbot.SendAudioOpts{
			Title:     title,
			Performer: artist,
			Caption:   caption,
			ParseMode: gotgbot.ParseModeMarkdown,
		})
		if err != nil {
			logger.L.Warnf("Cached file_id send failed, will re-download: %v", err)
		} else {
			attachPlaylistButton(bot, chatID, sentMsg, title, artist, localizer)
			statistics.IncrementSongsDownloaded()
			return ext.EndGroups
		}
	}

	// ── Slow path: need to fetch audio ───────────────────────────────────────
	if _, err := callback.Answer(bot, &gotgbot.AnswerCallbackQueryOpts{Text: "📥 Yuklanmoqda..."}); err != nil {
		logger.L.Warnf("failed to answer callback: %v", err)
	}
	msg := ctx.EffectiveMessage
	if msg == nil {
		return ext.EndGroups
	}
	chatID := msg.GetChat().Id
	language := resolveLanguage(ctx)
	localizer := localization.New(language)
	caption := localizer.T(&i18n.LocalizeConfig{MessageID: localization.DownloadedViaBotCaption.ID})

	statusMsg, err := bot.SendMessage(chatID, "⏳", &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
	if err != nil {
		return ext.EndGroups
	}

	artist, title := resolveMetadata(encodedData)

	// ── Strategy 0: Spotify Download — spotDL to file, then upload ──────────
	// Spotify URLs must be downloaded via spotDL (which fetches from YouTube Music)
	if isSpotifyURL(songURL) {
		audioPath, dlErr := music.DownloadSpotifyTrack(songURL)
		if dlErr != nil {
			logger.L.Warnf("Spotify download via spotDL failed: %v", dlErr)
		} else {
			tmpDir := filepath.Dir(audioPath)
			defer os.Remove(audioPath)
			defer os.RemoveAll(tmpDir)
			
			file, openErr := os.Open(audioPath)
			if openErr != nil {
				logger.L.Warnf("Failed to open Spotify audio file: %v", openErr)
			} else {
				defer file.Close()
				
				opts := buildAudioOpts(title, artist, caption, 0)
				statusMsg.Delete(bot, nil)
				
				sentMsg, sendErr := bot.SendAudio(chatID, gotgbot.InputFileByReader(filepath.Base(audioPath), file), opts)
				if sendErr == nil && sentMsg != nil && sentMsg.Audio != nil && sentMsg.Audio.FileId != "" {
					storeMusicFileIDForAllKeys(songCacheKeys, sentMsg.Audio.FileId)
					attachPlaylistButton(bot, chatID, sentMsg, title, artist, localizer)
					logger.L.Infof("Spotify audio sent to chat %d", chatID)
					statistics.IncrementSongsDownloaded()
					return ext.EndGroups
				}
				logger.L.Warnf("Spotify audio upload failed: %v", sendErr)
			}
			// Recreate status message for fallback
			statusMsg, _ = bot.SendMessage(chatID, "⏳", &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
		}
	}

	// ── Strategy 1: PublishYtStream — resolve yt-dlp URL on-demand ───────────
	// YouTube only. For non-YouTube sources (SoundCloud, etc.) this always
	// resolves via yt-dlp -g, which reliably returns a short preview/segment
	// URL rather than the full track — Telegram then rejects it with
	// "Bad Request: failed to get HTTP URL content" every single time,
	// costing ~10-14s before falling through to Strategy 2 for nothing.
	// Strategy 2's extractor-based resolver already handles those sources
	// correctly and faster, so skip straight to it.
	if isYouTubeURL(songURL) && config.Env.PublicMediaBaseURL != "" {
		proxyURL, proxyErr := publicmedia.PublishYtStream(songURL, 10*time.Minute)
		if proxyErr == nil {
			opts := buildAudioOpts(title, artist, caption, 0)
			statusMsg.Delete(bot, nil)
			sentMsg, sendErr := bot.SendAudio(chatID, gotgbot.InputFileByURL(proxyURL), opts)
			if sendErr == nil {
				if sentMsg != nil && sentMsg.Audio != nil && sentMsg.Audio.FileId != "" {
					storeMusicFileIDForAllKeys(songCacheKeys, sentMsg.Audio.FileId)
					attachPlaylistButton(bot, chatID, sentMsg, title, artist, localizer)
				}
				logger.L.Infof("Audio sent via yt-stream proxy to chat %d", chatID)
				statistics.IncrementSongsDownloaded()
				return ext.EndGroups
			}
			logger.L.Warnf("yt-stream proxy send failed, falling back to local download: %v", sendErr)
			// Recreate status message for the fallback path.
			statusMsg, _ = bot.SendMessage(chatID, "⏳", &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
		} else {
			logger.L.Warnf("PublishYtStream failed: %v", proxyErr)
		}
	}

	// ── Strategy 2: PublishProxy — SoundCloud CDN pass-through ──────────────
	// Resolve a full-length progressive MP3 via the extractor, then let
	// Telegram fetch our short-lived proxy. Do not use yt-dlp -g for
	// SoundCloud: it often returns HLS/preview instead of progressive MP3.
	if !isYouTubeURL(songURL) && config.Env.PublicMediaBaseURL != "" {
		directURL, extTitle, extArtist, extDuration, resolveErr := resolveDirectAudioURLViaExtractor(songURL)
		if resolveErr != nil || directURL == "" {
			if isSoundCloudURL(songURL) {
				logger.L.Warnf("no progressive mp3 for SoundCloud track, skipping yt-dlp -g: %v", resolveErr)
			} else {
				logger.L.Warnf("extractor resolve failed, falling back to yt-dlp -g: %v", resolveErr)
				var ytErr error
				directURL, ytErr = resolveDirectAudioURL(songURL)
				resolveErr = ytErr
				extTitle, extArtist, extDuration = "", "", 0
			}
		}
		// Recognition-cache metadata (from Shazam) wins when present, since
		// it's what the user was shown in the results list — but fall back
		// to the extractor's own metadata (accurate, from the source itself)
		// for anything the cache didn't have. This also fixes duration,
		// which this strategy previously always sent as 0.
		effTitle, effArtist := title, artist
		if effTitle == "" {
			effTitle = extTitle
		}
		if effArtist == "" {
			effArtist = extArtist
		}
		if effTitle == "" {
			effTitle = "Qo'shiq"
		}
		if resolveErr == nil && directURL != "" {
			if proxyURL, proxyErr := publicmedia.PublishProxy(directURL, effTitle, effArtist); proxyErr == nil {
				opts := buildAudioOpts(effTitle, effArtist, caption, extDuration)
				statusMsg.Delete(bot, nil)
				sentMsg, sendErr := bot.SendAudio(chatID, gotgbot.InputFileByURL(proxyURL), opts)
				if sendErr == nil {
					if sentMsg != nil && sentMsg.Audio != nil && sentMsg.Audio.FileId != "" {
						storeMusicFileIDForAllKeys(songCacheKeys, sentMsg.Audio.FileId)
						attachPlaylistButton(bot, chatID, sentMsg, effTitle, effArtist, localizer)
					}
					logger.L.Infof("Audio sent via proxy URL to chat %d", chatID)
					statistics.IncrementSongsDownloaded()
					return ext.EndGroups
				}
				logger.L.Warnf("Proxy send failed, falling back to local download: %v", sendErr)
				statusMsg, _ = bot.SendMessage(chatID, "⏳", &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
			}
		}
	}

	// SoundCloud delivery is CDN pass-through only. yt-dlp local download
	// often resolves HLS/preview instead of a full progressive MP3.
	if isSoundCloudURL(songURL) {
		statusMsg.Delete(bot, nil)
		errMsg := localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundGeneric.ID})
		bot.SendMessage(chatID, errMsg, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
		return ext.EndGroups
	}

	// ── Strategy 3: Local download via yt-dlp + upload ───────────────────────
	audioFile, localArtist, localTitle, durationSec := downloadAudioLocally(songURL, chatID)
	if audioFile == "" {
		statusMsg.Delete(bot, nil)
		errMsg := localizer.T(&i18n.LocalizeConfig{MessageID: localization.MusicNotFoundGeneric.ID})
		bot.SendMessage(chatID, errMsg, &gotgbot.SendMessageOpts{ParseMode: gotgbot.ParseModeMarkdown})
		return ext.EndGroups
	}
	defer os.RemoveAll(filepath.Dir(audioFile))

	// Prefer recognition metadata over yt-dlp tags.
	if localArtist != "" && artist == "" {
		artist = localArtist
	}
	if localTitle != "" && title == "" {
		title = localTitle
	}
	if title == "" {
		title = "Qo'shiq"
	}

	// Strategy 3a: serve the local file via PublishFile (bot-hosted URL).
	if config.Env.PublicMediaBaseURL != "" {
		if publishedURL, pubErr := publicmedia.PublishFile(audioFile); pubErr == nil {
			opts := buildAudioOpts(title, artist, caption, durationSec)
			statusMsg.Delete(bot, nil)
			sentMsg, sendErr := bot.SendAudio(chatID, gotgbot.InputFileByURL(publishedURL), opts)
			if sendErr == nil {
				if sentMsg != nil && sentMsg.Audio != nil && sentMsg.Audio.FileId != "" {
					storeMusicFileIDForAllKeys(songCacheKeys, sentMsg.Audio.FileId)
					attachPlaylistButton(bot, chatID, sentMsg, title, artist, localizer)
				}
				logger.L.Infof("Audio sent via bot-hosted URL to chat %d", chatID)
				statistics.IncrementSongsDownloaded()
				return ext.EndGroups
			}
			logger.L.Warnf("Bot-hosted URL send failed, uploading directly: %v", sendErr)
		}
	}

	// Strategy 3b: direct multipart upload (last resort).
	file, err := os.Open(audioFile)
	if err != nil {
		logger.L.Errorf("Failed to open audio file: %v", err)
		return ext.EndGroups
	}
	defer file.Close()

	statusMsg.Delete(bot, nil)
	opts := buildAudioOpts(title, artist, caption, durationSec)
	sentMsg, err := bot.SendAudio(chatID, gotgbot.InputFileByReader(filepath.Base(audioFile), file), opts)
	if err != nil {
		logger.L.Errorf("Failed to send audio: %v", err)
		bot.SendMessage(chatID, "❌ Qo'shiqni yuborishda xatolik yuz berdi.", nil)
		return ext.EndGroups
	}

	if sentMsg != nil && sentMsg.Audio != nil && sentMsg.Audio.FileId != "" {
		storeMusicFileIDForAllKeys(songCacheKeys, sentMsg.Audio.FileId)
		attachPlaylistButton(bot, chatID, sentMsg, title, artist, localizer)
	}

	logger.L.Infof("Audio uploaded directly to chat %d (title=%s, artist=%s)", chatID, title, artist)
	statistics.IncrementSongsDownloaded()
	return ext.EndGroups
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

// resolveLanguage returns the chat language or "uz" as default.
func resolveLanguage(ctx *ext.Context) string {
	chat, err := util.ChatFromContext(ctx)
	if err != nil || chat == nil || chat.Language == "" || chat.Language == "XX" {
		return "uz"
	}
	return chat.Language
}

// resolveMetadata returns artist/title from recognition cache, falling back to empty strings.
func resolveMetadata(encodedData string) (artist, title string) {
	a, t, ok := getMusicMetaCache(encodedData)
	if ok {
		return a, t
	}
	return "", ""
}

// buildAudioOpts creates SendAudioOpts with the given fields.
func buildAudioOpts(title, artist, caption string, durationSec int) *gotgbot.SendAudioOpts {
	opts := &gotgbot.SendAudioOpts{
		Title:     title,
		Performer: artist,
		Caption:   caption,
		ParseMode: gotgbot.ParseModeMarkdown,
	}
	if durationSec > 0 {
		opts.Duration = int64(durationSec)
	}
	return opts
}

// attachPlaylistButton inserts an "Add to Playlist" button on the sent message.
func attachPlaylistButton(bot *gotgbot.Bot, chatID int64, sentMsg *gotgbot.Message, title, artist string, localizer *localization.Localizer) {
	if sentMsg == nil || sentMsg.Audio == nil || sentMsg.Audio.FileId == "" {
		return
	}
	shortID := mustShortID()
	dbCtx := context.Background()
	if _, err := database.Q().InsertPlaylistPending(dbCtx, database.InsertPlaylistPendingParams{
		ID:     shortID,
		FileID: sentMsg.Audio.FileId,
		Title:  title,
		Artist: artist,
	}); err != nil {
		logger.L.Warnf("InsertPlaylistPending failed: %v", err)
		return
	}
	label := localizer.T(&i18n.LocalizeConfig{MessageID: localization.AddToPlaylistButton.ID})
	keyboard := [][]gotgbot.InlineKeyboardButton{
		{{Text: label, CallbackData: fmt.Sprintf("playlist:add:%s", shortID)}},
	}
	if _, _, err := bot.EditMessageReplyMarkup(&gotgbot.EditMessageReplyMarkupOpts{
		ChatId:      chatID,
		MessageId:   sentMsg.MessageId,
		ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
	}); err != nil {
		logger.L.Warnf("Failed to attach playlist button: %v", err)
	}
}

// downloadAudioLocally downloads audio via yt-dlp to a temp dir and reads metadata.
// Returns (audioFilePath, artist, title, durationSeconds). On failure audioFilePath is "".
func downloadAudioLocally(songURL string, chatID int64) (audioFile, artist, title string, durationSec int) {
	videoID := extractYouTubeVideoID(songURL)

	// Check local cache first (only for YouTube).
	cacheDir := filepath.Join(os.TempDir(), "music_cache")
	os.MkdirAll(cacheDir, 0755)
	if videoID != "" {
		cached := filepath.Join(cacheDir, videoID+".mp3")
		if _, err := os.Stat(cached); err == nil {
			logger.L.Infof("Using cached audio: %s", cached)
			a, t, d := readAudioMetadata(cached)
			return cached, a, t, d
		}
	}

	uniqueID := videoID
	if uniqueID == "" {
		uniqueID = fmt.Sprintf("%x", md5.Sum([]byte(songURL)))[:16]
	}
	tempDir := filepath.Join(os.TempDir(), fmt.Sprintf("music_%d_%s", chatID, uniqueID))
	os.MkdirAll(tempDir, 0755)

	audioPath := filepath.Join(tempDir, "audio.%(ext)s")

	var baseArgs []string
	if isYouTubeURL(songURL) {
		baseArgs = buildYtDlpBypassArgs()
	}
	run := func(extra ...string) ([]byte, error) {
		args := append(append([]string{}, baseArgs...), extra...)
		args = append(args, "-o", audioPath, songURL)
		return exec.Command("yt-dlp", args...).CombinedOutput()
	}

	commonFlags := []string{
		"-f", "bestaudio/best", "-x",
		"--audio-format", "mp3", "--audio-quality", "128K",
		"--no-playlist", "--embed-metadata", "--no-warnings",
	}
	out, err := run(commonFlags...)
	if err != nil {
		logger.L.Warnf("yt-dlp attempt 1 failed (%v), retrying: %s", err, out)
		out, err = run(append([]string{"-f", "best"}, commonFlags[2:]...)...)
	}
	if err != nil {
		logger.L.Errorf("yt-dlp failed: %v, output: %s", err, out)
		os.RemoveAll(tempDir)
		return "", "", "", 0
	}

	// Find the downloaded file.
	files, _ := os.ReadDir(tempDir)
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		name := strings.ToLower(f.Name())
		for _, ext := range []string{".mp3", ".m4a", ".mp4", ".ogg", ".webm", ".opus"} {
			if strings.HasSuffix(name, ext) {
				audioFile = filepath.Join(tempDir, f.Name())
				break
			}
		}
		if audioFile != "" {
			break
		}
	}
	if audioFile == "" {
		logger.L.Errorf("No audio file found after yt-dlp download in %s", tempDir)
		os.RemoveAll(tempDir)
		return "", "", "", 0
	}

	// Cache YouTube mp3 for future requests.
	if videoID != "" && strings.HasSuffix(strings.ToLower(audioFile), ".mp3") {
		cached := filepath.Join(cacheDir, videoID+".mp3")
		if err := copyFile(audioFile, cached); err != nil {
			logger.L.Warnf("Failed to cache mp3: %v", err)
		}
	}

	artist, title, durationSec = readAudioMetadata(audioFile)
	return audioFile, artist, title, durationSec
}

// readAudioMetadata reads ID3 tags and duration from an audio file.
func readAudioMetadata(path string) (artist, title string, durationSec int) {
	if tag, err := id3v2.Open(path, id3v2.Options{Parse: true}); err == nil {
		artist = strings.TrimSpace(tag.Artist())
		title = strings.TrimSpace(tag.Title())
		tag.Close()
		if artist == "NA" {
			artist = ""
		}
		if title == "NA" {
			title = ""
		}
		// Extract artist when packed as "Artist - Title", but keep full title intact if artist is empty
		if artist == "" && strings.Contains(title, " - ") {
			parts := strings.SplitN(title, " - ", 2)
			artist = strings.TrimSpace(parts[0])
			// Do NOT overwrite title = parts[1] so full query is preserved!
		}
	}
	if _, _, d := libav.ExtractVideoMetadata(path); d > 0 {
		durationSec = int(d)
	}
	return
}

// ─── yt-dlp helpers ───────────────────────────────────────────────────────────

func buildYtDlpBypassArgs() []string {
	args := []string{
		"--extractor-args", "youtube:player_client=web,web_embedded,android,tv_embedded",
	}
	if config.Env.YTDLPPotBgutilBaseURL != "" {
		args = append(args,
			"--extractor-args",
			fmt.Sprintf("youtubepot-bgutilhttp:base_url=%s", config.Env.YTDLPPotBgutilBaseURL),
			"--verbose",
		)
	}
	if config.Env.YouTubeOAuth2CacheDir != "" {
		args = append(args, "--username", "oauth2", "--password", "", "--cache-dir", config.Env.YouTubeOAuth2CacheDir)
	} else if config.Env.YouTubeCookiesPath != "" {
		args = append(args, "--cookies", config.Env.YouTubeCookiesPath)
	}
	return args
}

// resolveDirectAudioURLViaExtractor resolves a direct, full-length audio URL
// using the bot's own extractors (SoundCloud, etc.) instead of yt-dlp -g.
// This matters because yt-dlp -g against SoundCloud can resolve to a short
// preview/HLS-segment URL rather than the full progressive MP3 the
// extractor's own API call returns — that mismatch was the root cause of
// the ~15KB "served" payloads that Telegram rejected with
// "Bad Request: failed to get HTTP URL content".
// It also returns the title/artist/duration the extractor resolved — this
// is the source's own accurate metadata, not a guess, and should be
// preferred over recognition-cache metadata when that cache is empty.
// Returns ("", ..., err) if no extractor matches or no audio format is found,
// so callers can fall back to resolveDirectAudioURL (yt-dlp -g).
func resolveDirectAudioURLViaExtractor(sourceURL string) (directURL, title, artist string, durationSec int, err error) {
	extractorCtx := extractors.FromURL(sourceURL)
	if extractorCtx == nil {
		return "", "", "", 0, fmt.Errorf("no extractor matched %s", sourceURL)
	}
	defer extractorCtx.CancelFunc()

	resp, err := extractorCtx.Extractor.GetFunc(extractorCtx)
	if err != nil {
		return "", "", "", 0, fmt.Errorf("extractor GetFunc failed: %w", err)
	}
	if resp == nil || resp.Media == nil || len(resp.Media.Items) == 0 {
		return "", "", "", 0, fmt.Errorf("extractor returned no media for %s", sourceURL)
	}

	format := resp.Media.Items[0].GetDefaultAudioFormat()
	if format == nil || len(format.URL) == 0 {
		return "", "", "", 0, fmt.Errorf("extractor returned no audio format for %s", sourceURL)
	}
	return format.URL[0], format.Title, format.Artist, int(format.Duration), nil
}

func resolveDirectAudioURL(sourceURL string) (string, error) {
	attempt := func(extra ...string) string {
		base := []string{}
		if isYouTubeURL(sourceURL) {
			base = buildYtDlpBypassArgs()
		}
		args := append(base, extra...)
		args = append(args, "-f", "bestaudio[ext=m4a]/bestaudio[ext=webm]/bestaudio[vcodec=none]/bestaudio",
			"--no-playlist", "--no-warnings", "-g", sourceURL)
		out, err := exec.Command("yt-dlp", args...).CombinedOutput()
		if err != nil {
			return ""
		}
		return pickFirstHTTPURL(string(out))
	}

	if u := attempt(); u != "" {
		return u, nil
	}
	if u := attempt("--extractor-args", "youtube:player_client=tv_embedded"); u != "" {
		return u, nil
	}
	return "", fmt.Errorf("yt-dlp -g returned no URL for %s", sourceURL)
}

func pickFirstHTTPURL(output string) string {
	for _, raw := range strings.Split(strings.TrimSpace(output), "\n") {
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

// ─── Utility functions ────────────────────────────────────────────────────────

func isYouTubeURL(u string) bool {
	return strings.Contains(u, "youtube.com") || strings.Contains(u, "youtu.be")
}

func isSoundCloudURL(u string) bool {
	return strings.Contains(u, "soundcloud.com")
}

func isSpotifyURL(u string) bool {
	return strings.Contains(u, "open.spotify.com/track/")
}

func extractYouTubeVideoID(u string) string {
	switch {
	case strings.Contains(u, "youtube.com/watch?v="):
		parts := strings.Split(u, "v=")
		if len(parts) > 1 {
			return strings.Split(parts[1], "&")[0]
		}
	case strings.Contains(u, "youtu.be/"):
		parts := strings.Split(u, "youtu.be/")
		if len(parts) > 1 {
			return strings.Split(parts[1], "?")[0]
		}
	case strings.Contains(u, "youtube.com/embed/"):
		parts := strings.Split(u, "embed/")
		if len(parts) > 1 {
			return strings.Split(parts[1], "?")[0]
		}
	}
	return ""
}

func isLongHourSong(durationStr string) bool {
	if durationStr == "" {
		return false
	}
	parts := strings.Split(durationStr, ":")
	var total int
	switch len(parts) {
	case 2:
		m, e1 := strconv.Atoi(parts[0])
		s, e2 := strconv.Atoi(parts[1])
		if e1 != nil || e2 != nil {
			return false
		}
		total = m*60 + s
	case 3:
		h, e1 := strconv.Atoi(parts[0])
		m, e2 := strconv.Atoi(parts[1])
		s, e3 := strconv.Atoi(parts[2])
		if e1 != nil || e2 != nil || e3 != nil {
			return false
		}
		total = h*3600 + m*60 + s
	default:
		return false
	}
	return total >= 3600
}

func isYouTubeShort(youtubeURL, duration string) bool {
	if strings.Contains(youtubeURL, "/shorts/") {
		return true
	}
	if !isYouTubeURL(youtubeURL) || duration == "" {
		return false
	}
	parts := strings.Split(duration, ":")
	var total int
	switch len(parts) {
	case 2:
		m, e1 := strconv.Atoi(parts[0])
		s, e2 := strconv.Atoi(parts[1])
		if e1 != nil || e2 != nil {
			return false
		}
		total = m*60 + s
	case 3:
		h, e1 := strconv.Atoi(parts[0])
		m, e2 := strconv.Atoi(parts[1])
		s, e3 := strconv.Atoi(parts[2])
		if e1 != nil || e2 != nil || e3 != nil {
			return false
		}
		total = h*3600 + m*60 + s
	}
	return total <= 60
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
	r := strings.NewReplacer(
		"_", "\\_", "*", "\\*", "[", "\\[", "]", "\\]",
		"(", "\\(", ")", "\\)", "~", "\\~", "`", "\\`",
		">", "\\>", "#", "\\#", "+", "\\+", "-", "\\-",
		"=", "\\=", "|", "\\|", "{", "\\{", "}", "\\}",
		".", "\\.", "!", "\\!",
	)
	return r.Replace(text)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
