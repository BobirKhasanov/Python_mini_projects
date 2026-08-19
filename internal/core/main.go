package core

import (
	"context"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/adgate"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/localization"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/models"
	"github.com/govdbot/govd/internal/util"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

var (
	cacheCleanupMu    sync.Mutex
	lastCacheCleanup  time.Time
	cacheCleanupEvery = 24 * time.Hour
	cacheTTL          = 365 * 24 * time.Hour // 1 year
)

func HandleDownloadTask(
	bot *gotgbot.Bot,
	ctx *ext.Context,
	extractorCtx *models.ExtractorContext,
) error {
	defer extractorCtx.FilesTracker.Cleanup()

	key := extractorCtx.Key()

	acquireQueue(key)
	defer releaseQueue(key)

	message := ctx.EffectiveMessage
	chatID := message.GetChat().Id

	// Show ⏳ while downloading (same as music); delete when done or on error
	var statusMsg *gotgbot.Message
	if sent, err := bot.SendMessage(chatID, "⏳", &gotgbot.SendMessageOpts{}); err == nil {
		statusMsg = sent
	} else {
		logger.L.Warnf("failed to send status message: %v", err)
	}
	defer func() {
		if statusMsg != nil {
			statusMsg.Delete(bot, nil)
		}
	}()

	isSpoiler := util.HasHashtagEntity(message, "spoiler") ||
		util.HasHashtagEntity(message, "nsfw")

	taskResult, err := executeDownload(extractorCtx, false)
	if err != nil {
		return err
	}

	// Use localized caption based on chat language
	chat := extractorCtx.Chat
	localizer := localization.New(chat.Language)
	caption := localizer.T(&i18n.LocalizeConfig{
		MessageID: localization.DownloadedViaBotCaption.ID,
	})

	sentMessages, err := SendFormats(
		bot, ctx, extractorCtx,
		taskResult.Media, taskResult.Formats,
		&models.SendFormatsOptions{
			Caption:   caption,
			IsSpoiler: isSpoiler,
			IsStored:  taskResult.IsStored,
		},
	)
	if err != nil {
		return err
	}

	// Send notification to channel if configured
	go func() {
		if notifyErr := SendNotification(bot, ctx, extractorCtx, taskResult.Media); notifyErr != nil {
			// Log error but don't fail the download
			logger.L.Warnf("failed to send notification: %v", notifyErr)
		}
	}()

	// Send auto-send ad if active (after successful media download)
	if len(sentMessages) > 0 && extractorCtx.Chat != nil {
		chatID := sentMessages[0].Chat.Id
		chatLang := extractorCtx.Chat.Language
		go func() {
			logger.L.Debugf("Attempting to send auto-send ad to chat %d (lang=%s) after successful media download", chatID, chatLang)
			if autoSendErr := SendAutoSendAd(bot, chatID, chatLang); autoSendErr != nil {
				logger.L.Warnf("failed to send auto-send ad to chat %d: %v", chatID, autoSendErr)
			} else {
				logger.L.Debugf("Auto-send ad sent successfully to chat %d", chatID)
			}
		}()
	} else if len(sentMessages) == 0 {
		logger.L.Debugf("No messages sent, skipping auto-send ad (sentMessages length: %d)", len(sentMessages))
	}

	if len(sentMessages) > 0 && extractorCtx.Chat != nil {
		adgate.RecordDownload(context.Background(), extractorCtx.Chat.ChatID, extractorCtx.Chat.Type == database.ChatTypePrivate)
	}

	return nil
}

// performs the actual download operation
// this function is wrapped by singleflight
// to prevent duplicate downloads
func executeDownload(extractorCtx *models.ExtractorContext, isInline bool) (*models.TaskResult, error) {
	if config.Env.Caching {
		maybeCleanupExpiredMedia()
		task, err := taskFromDatabase(extractorCtx)
		if err == nil {
			if isInline && len(task.Media.Items) > 1 {
				return nil, util.ErrInlineMediaAlbum
			}
			err = checkAlbumLimit(
				len(task.Media.Items),
				extractorCtx.Chat,
			)
			if err != nil {
				return nil, err
			}
			extractorCtx.Debugf("media found in database")
			return task, nil
		}
	}
	resp, err := extractorCtx.Extractor.GetFunc(extractorCtx)
	if err != nil {
		return nil, err
	}
	if resp.Media == nil || len(resp.Media.Items) == 0 {
		// no media extracted (e.g. text only post)
		return nil, ErrNoMedia
	}

	if isInline && len(resp.Media.Items) > 1 {
		return nil, util.ErrInlineMediaAlbum
	}
	err = checkAlbumLimit(
		len(resp.Media.Items),
		extractorCtx.Chat,
	)
	if err != nil {
		return nil, err
	}

	formats, err := downloadMediaFormats(extractorCtx, resp.Media)
	if err != nil {
		return nil, err
	}

	return &models.TaskResult{
		Media:   resp.Media,
		Formats: formats,
	}, nil
}

func taskFromDatabase(ctx *models.ExtractorContext) (*models.TaskResult, error) {
	mediaRow, err := database.Q().GetMediaByContentID(
		ctx.Context,
		database.GetMediaByContentIDParams{
			ExtractorID: ctx.Extractor.ID,
			ContentID:   ctx.ContentID,
		},
	)
	if err != nil {
		return nil, err
	}

	media, err := ParseStoredMedia(ctx.Context, ctx.Extractor, &mediaRow)
	if err != nil {
		return nil, err
	}

	formats := make([]*models.DownloadedFormat, 0, len(media.Items))
	for i, item := range media.Items {
		formats = append(formats, &models.DownloadedFormat{
			Format: item.Formats[0],
			Index:  i,
		})
	}

	return &models.TaskResult{
		Media:    media,
		Formats:  formats,
		IsStored: true,
	}, nil
}

func checkAlbumLimit(n int, chat *database.GetOrCreateChatRow) error {
	if chat.Type == database.ChatTypeGroup {
		if n > int(chat.MediaAlbumLimit) {
			return util.ErrMediaAlbumLimitExceeded
		}
	}
	// global limit
	// TODO: make this configurable
	if n > 30 {
		return util.ErrMediaAlbumGlobalLimitExceeded
	}
	return nil
}

func validateFormat(fmt *models.MediaFormat) error {
	if util.ExceedsMaxFileSize(fmt.FileSize) {
		return util.ErrFileTooLarge
	}
	if util.ExceedsMaxDuration(fmt.Duration) {
		return util.ErrDurationTooLong
	}
	return nil
}

func maybeCleanupExpiredMedia() {
	cacheCleanupMu.Lock()
	defer cacheCleanupMu.Unlock()

	if !config.Env.Caching {
		return
	}

	now := time.Now()
	if !lastCacheCleanup.IsZero() && now.Sub(lastCacheCleanup) < cacheCleanupEvery {
		return
	}

	lastCacheCleanup = now

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := database.Q().DeleteExpiredMedia(ctx); err != nil {
			logger.L.Warnf("failed to delete expired cached media: %v", err)
		} else {
			logger.L.Debugf("expired cached media cleanup completed")
		}
	}()
}
