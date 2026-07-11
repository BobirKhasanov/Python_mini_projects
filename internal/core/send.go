package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/cache"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/localization"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/models"
	"github.com/govdbot/govd/internal/util"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// storeCaption stores caption in cache for later retrieval
func storeCaption(messageID int64, caption string) {
	if caption == "" {
		return
	}
	ctx := context.Background()
	key := fmt.Sprintf("caption:%d", messageID)
	// Store for 7 days
	if err := cache.Set(ctx, key, caption, 7*24*time.Hour); err != nil {
		logger.L.Warnf("Failed to store caption in cache: %v", err)
	}
}

// GetCaption retrieves caption from cache (exported for handlers)
func GetCaption(messageID int64) (string, error) {
	ctx := context.Background()
	key := fmt.Sprintf("caption:%d", messageID)
	return cache.Get(ctx, key)
}

func SendFormats(
	bot *gotgbot.Bot,
	ctx *ext.Context,
	extractorCtx *models.ExtractorContext,
	media *models.Media,
	formats []*models.DownloadedFormat,
	options *models.SendFormatsOptions,
) ([]gotgbot.Message, error) {
	var chatID int64
	var messageOptions *gotgbot.SendMediaGroupOpts

	chat := extractorCtx.Chat

	if chat.Type == database.ChatTypeGroup {
		if len(formats) > int(chat.MediaAlbumLimit) {
			return nil, util.ErrMediaAlbumLimitExceeded
		}
		if !chat.Nsfw && media.NSFW {
			return nil, util.ErrNSFWNotAllowed
		}
	}

	switch {
	case ctx.Message != nil:
		chatID = ctx.EffectiveMessage.Chat.Id
		messageOptions = &gotgbot.SendMediaGroupOpts{
			ReplyParameters: &gotgbot.ReplyParameters{
				MessageId:                ctx.EffectiveMessage.MessageId,
				AllowSendingWithoutReply: true,
			},
		}
	case ctx.CallbackQuery != nil:
		chatID = ctx.CallbackQuery.Message.GetChat().Id
	case ctx.InlineQuery != nil:
		chatID = ctx.InlineQuery.From.Id
	case ctx.CallbackQuery != nil:
    	chatID = ctx.CallbackQuery.Message.GetChat().Id
    	messageOptions = &gotgbot.SendMediaGroupOpts{}
	case ctx.InlineQuery != nil:
    	chatID = ctx.InlineQuery.From.Id
    	messageOptions = &gotgbot.SendMediaGroupOpts{}
	case ctx.ChosenInlineResult != nil:
		chatID = ctx.ChosenInlineResult.From.Id
		messageOptions = &gotgbot.SendMediaGroupOpts{
			DisableNotification: true,
		}
	default:
		return nil, fmt.Errorf("failed to get chat id")
	}

	var sentMessages []gotgbot.Message

	// TikTok and Pinterest: use govd-style sending for multi-item media groups (chunk by 10, no 50MB cap)
	useGovdStyle := extractorCtx.Extractor.ID == "tiktok" || extractorCtx.Extractor.ID == "pinterest"

	// If single video, always send with music recognition + caption buttons (for all extractors)
	if len(formats) == 1 && formats[0].Format.Type == database.MediaTypeVideo {
		format := formats[0]
		
		util.SendMediaAction(bot, chatID, format.Format.Type)

		// Create keyboard with music download and caption buttons
		localizer := localization.New(chat.Language)
		downloadMusicButton := localizer.T(&i18n.LocalizeConfig{
			MessageID: localization.DownloadMusicButton.ID,
		})
		getCaptionButton := localizer.T(&i18n.LocalizeConfig{
			MessageID: localization.GetCaptionButton.ID,
		})
		
		keyboard := [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         downloadMusicButton,
					CallbackData: "music:recognize",
				},
			},
		}
		
		// Add caption button if caption exists
		if media.Caption != "" {
			keyboard = append(keyboard, []gotgbot.InlineKeyboardButton{
				{
					Text:         getCaptionButton,
					CallbackData: fmt.Sprintf("caption:get:%d", 0), // Will be updated with message ID
				},
			})
		}

		var msg *gotgbot.Message
		var err error

		// If video is cached (has FileID), send using FileID
		if format.Format.FileID != "" {
			msg, err = bot.SendVideo(
				chatID,
				gotgbot.InputFileByID(format.Format.FileID),
				&gotgbot.SendVideoOpts{
					Width:             int64(format.Format.Width),
					Height:            int64(format.Format.Height),
					Duration:          int64(format.Format.Duration),
					Caption:           options.Caption,
					SupportsStreaming: true,
					ParseMode:         gotgbot.ParseModeHTML,
					HasSpoiler:        options.IsSpoiler,
					ReplyMarkup:       gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
					ReplyParameters:   messageOptions.ReplyParameters,
				},
			)
		} else {
			// New video - send from file
			inputMedia, err := format.Format.GetInputMedia(
				format.FilePath, format.ThumbnailFilePath,
				options.Caption, options.IsSpoiler,
			)
			if err != nil {
				return nil, fmt.Errorf("failed to get input media: %w", err)
			}

			videoMedia, ok := inputMedia.(*gotgbot.InputMediaVideo)
			if !ok {
				return nil, fmt.Errorf("expected video media")
			}

			// Use InputFileByReader - the library will handle file closing
			fileObj, err := os.Open(format.FilePath)
			if err != nil {
				return nil, fmt.Errorf("failed to open file: %w", err)
			}
			// Don't defer close - let gotgbot handle it after sending
			fileInputMedia := gotgbot.InputFileByReader(
				filepath.Base(format.FilePath),
				fileObj,
			)

			var thumbInputMedia gotgbot.InputFile
			if format.ThumbnailFilePath != "" {
				thumbObj, err := os.Open(format.ThumbnailFilePath)
				if err == nil {
					// Don't defer close - let gotgbot handle it
					thumbInputMedia = gotgbot.InputFileByReader(
						filepath.Base(format.ThumbnailFilePath),
						thumbObj,
					)
				}
			}

			msg, err = bot.SendVideo(
				chatID,
				fileInputMedia,
				&gotgbot.SendVideoOpts{
					Thumbnail:         thumbInputMedia,
					Width:             videoMedia.Width,
					Height:            videoMedia.Height,
					Duration:          videoMedia.Duration,
					Caption:           options.Caption,
					SupportsStreaming: true,
					ParseMode:         gotgbot.ParseModeHTML,
					HasSpoiler:        options.IsSpoiler,
					ReplyMarkup:       gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
					ReplyParameters:   messageOptions.ReplyParameters,
				},
			)
		}
		
		if err != nil {
			return nil, fmt.Errorf("failed to send video: %w", err)
		}

		// Store caption in cache if it exists
		if media.Caption != "" && msg != nil {
			storeCaption(msg.MessageId, media.Caption)
		}
		
		// Update keyboard with actual message ID for caption button
		if media.Caption != "" && msg != nil && len(keyboard) > 1 {
			keyboard[1][0].CallbackData = fmt.Sprintf("caption:get:%d", msg.MessageId)
			_, _, err = bot.EditMessageReplyMarkup(
				&gotgbot.EditMessageReplyMarkupOpts{
					ChatId:      chatID,
					MessageId:   msg.MessageId,
					ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
				},
			)
			if err != nil {
				// Log error but don't fail - caption button might not work but media is sent
				logger.L.Warnf("Failed to update caption button callback data: %v", err)
			}
		}

		if options.Delete && ctx.Message != nil {
			go func(m *gotgbot.Message) {
				m.Delete(bot, nil)
			}(ctx.EffectiveMessage)
		}

		sentMessages = append(sentMessages, *msg)
	} else {
		localizer := localization.New(chat.Language)
		carouselCaption := localizer.T(&i18n.LocalizeConfig{
			MessageID: localization.DownloadedViaBotCaption.ID,
		})

		if useGovdStyle {
			// govd-style: chunk by 10 only, no 50MB limit — for TikTok/Pinterest large videos
			mediaGroupChunks := slices.Collect(slices.Chunk(formats, 10))
			for _, chunk := range mediaGroupChunks {
				var inputMediaList []gotgbot.InputMedia
				for i, f := range chunk {
					var caption string
					if i == 0 {
						caption = carouselCaption
					}
					inputMedia, err := f.Format.GetInputMedia(
						f.FilePath, f.ThumbnailFilePath,
						caption, options.IsSpoiler,
					)
					if err != nil {
						return nil, fmt.Errorf("failed to get input media: %w", err)
					}
					inputMediaList = append(inputMediaList, inputMedia)
				}
				util.SendMediaAction(bot, chatID, chunk[0].Format.Type)
				msgs, err := bot.SendMediaGroup(chatID, inputMediaList, messageOptions)
				if err != nil {
					return nil, fmt.Errorf("failed to send media group: %w", err)
				}
				if options.Delete && ctx.Message != nil {
					go func(messages []gotgbot.Message) {
						for _, m := range messages {
							m.Delete(bot, nil)
						}
					}(msgs)
				}
				sentMessages = append(sentMessages, msgs...)
			}
		} else {
			// Multiple media items - send as media group with 10-item and 50MB batch limits
			const batchSize = 10
			const maxBatchSizeBytes = 48 * 1024 * 1024 // 48 MB (safety margin below 50MB limit)

			var batches [][]*models.DownloadedFormat
			var currentBatch []*models.DownloadedFormat
			var currentBatchSize int64

			for _, f := range formats {
				var fileSize int64
				if f.FilePath != "" {
					if info, err := os.Stat(f.FilePath); err == nil {
						fileSize = info.Size()
					} else if f.Format != nil {
						fileSize = f.Format.FileSize
					}
				} else if f.Format != nil {
					fileSize = f.Format.FileSize
				}

				if currentBatchSize+fileSize > maxBatchSizeBytes && len(currentBatch) > 0 {
					batches = append(batches, currentBatch)
					currentBatch = []*models.DownloadedFormat{f}
					currentBatchSize = fileSize
				} else if len(currentBatch) >= batchSize {
					batches = append(batches, currentBatch)
					currentBatch = []*models.DownloadedFormat{f}
					currentBatchSize = fileSize
				} else {
					currentBatch = append(currentBatch, f)
					currentBatchSize += fileSize
				}
			}
			if len(currentBatch) > 0 {
				batches = append(batches, currentBatch)
			}
			if len(batches) == 0 {
				batches = slices.Collect(slices.Chunk(formats, batchSize))
			}

			for _, chunk := range batches {
			var inputMediaList []gotgbot.InputMedia
			for i, f := range chunk {
				var caption string
				// Add carousel caption to first item of each batch
				if i == 0 {
					caption = carouselCaption
				}
				inputMedia, err := f.Format.GetInputMedia(
					f.FilePath, f.ThumbnailFilePath,
					caption, options.IsSpoiler,
				)
				if err != nil {
					return nil, fmt.Errorf("failed to get input media: %w", err)
				}
				inputMediaList = append(inputMediaList, inputMedia)
			}

			util.SendMediaAction(bot, chatID, chunk[0].Format.Type)

			msgs, err := bot.SendMediaGroup(
				chatID,
				inputMediaList,
				messageOptions,
			)
			
			// Store caption and add caption button to first message if caption exists
			if err == nil && len(msgs) > 0 && media.Caption != "" {
				storeCaption(msgs[0].MessageId, media.Caption)
				
				// Add caption button to first message
				localizer := localization.New(chat.Language)
				getCaptionButton := localizer.T(&i18n.LocalizeConfig{
					MessageID: localization.GetCaptionButton.ID,
				})
				keyboard := [][]gotgbot.InlineKeyboardButton{
					{
						{
							Text:         getCaptionButton,
							CallbackData: fmt.Sprintf("caption:get:%d", msgs[0].MessageId),
						},
					},
				}
				
				_, _, editErr := bot.EditMessageReplyMarkup(
					&gotgbot.EditMessageReplyMarkupOpts{
						ChatId:      chatID,
						MessageId:   msgs[0].MessageId,
						ReplyMarkup: gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
					},
				)
				if editErr != nil {
					logger.L.Warnf("Failed to add caption button to media group: %v", editErr)
				}
			}
			
			if err != nil {
				// If error is "Request Entity Too Large", try splitting this batch further
				errStr := strings.ToLower(err.Error())
				if strings.Contains(errStr, "entity too large") || strings.Contains(errStr, "413") || strings.Contains(errStr, "request entity too large") {
					// Split this batch in half and retry recursively
					if len(chunk) > 1 {
						half := len(chunk) / 2
						firstHalf := chunk[:half]
						secondHalf := chunk[half:]

						// Send first half with caption
						sentMsgs1, err1 := sendMediaGroupBatch(bot, chatID, firstHalf, carouselCaption, options.IsSpoiler, messageOptions, true)
						if err1 != nil {
							return nil, fmt.Errorf("failed to send split batch: %w", err1)
						}
						sentMessages = append(sentMessages, sentMsgs1...)

						// Send second half with caption
						sentMsgs2, err2 := sendMediaGroupBatch(bot, chatID, secondHalf, carouselCaption, options.IsSpoiler, messageOptions, true)
						if err2 != nil {
							return nil, fmt.Errorf("failed to send split batch: %w", err2)
						}
						sentMessages = append(sentMessages, sentMsgs2...)
						continue
					}
				}
				return nil, fmt.Errorf("failed to send media group: %w", err)
			}

			// delete original messages if needed
			if options.Delete {
				go func(messages []gotgbot.Message) {
					for _, m := range messages {
						m.Delete(bot, nil)
					}
				}(msgs)
			}

			sentMessages = append(sentMessages, msgs...)
			}
		}
	}
	if len(sentMessages) == 0 {
		return nil, fmt.Errorf("no messages sent")
	}

	if extractorCtx.Chat.DeleteLinks && ctx.Message != nil {
		go func(m *gotgbot.Message) {
			m.Delete(bot, nil)
		}(ctx.EffectiveMessage)
	}

	if !options.IsStored && config.Env.Caching {
		err := StoreMedia(
			extractorCtx.Context,
			extractorCtx.Extractor,
			media, sentMessages,
			formats,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to cache formats: %w", err)
		}
	}
	return sentMessages, nil
}

// sendMediaGroupBatch sends a single batch of media items as a media group
func sendMediaGroupBatch(
	bot *gotgbot.Bot,
	chatID int64,
	chunk []*models.DownloadedFormat,
	caption string,
	isSpoiler bool,
	messageOptions *gotgbot.SendMediaGroupOpts,
	includeCaption bool,
) ([]gotgbot.Message, error) {
	var inputMediaList []gotgbot.InputMedia
	for i, f := range chunk {
		var cap string
		if i == 0 && includeCaption {
			cap = caption
		}
		inputMedia, err := f.Format.GetInputMedia(
			f.FilePath, f.ThumbnailFilePath,
			cap, isSpoiler,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to get input media: %w", err)
		}
		inputMediaList = append(inputMediaList, inputMedia)
	}

	msgs, err := bot.SendMediaGroup(
		chatID,
		inputMediaList,
		messageOptions,
	)
	if err != nil {
		return nil, err
	}

	return msgs, nil
}

func SendInlineFormats(
	bot *gotgbot.Bot,
	ctx *ext.Context,
	extractorCtx *models.ExtractorContext,
	media *models.Media,
	formats []*models.DownloadedFormat,
	options *models.SendFormatsOptions,
) error {
	messages, err := SendFormats(
		bot, ctx, extractorCtx,
		media, formats,
		&models.SendFormatsOptions{
			Caption:  options.Caption,
			IsStored: options.IsStored,
			Delete:   true,
		},
	)
	if err != nil {
		return err
	}

	msg := messages[0]
	format := formats[0]
	fileID := util.GetMessageFileID(&msg)
	format.Format.FileID = fileID

	inputMedia, err := format.Format.GetInputMedia(
		format.FilePath, format.ThumbnailFilePath,
		options.Caption, options.IsSpoiler,
	)
	if err != nil {
		return err
	}

	_, _, err = bot.EditMessageMedia(
		inputMedia,
		&gotgbot.EditMessageMediaOpts{
			InlineMessageId: ctx.ChosenInlineResult.InlineMessageId,
		},
	)
	if err != nil {
		return err
	}

	return nil
}
