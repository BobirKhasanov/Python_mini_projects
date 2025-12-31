package core

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/models"
	"github.com/govdbot/govd/internal/util"
)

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
	case ctx.ChosenInlineResult != nil:
		chatID = ctx.ChosenInlineResult.From.Id
		messageOptions = &gotgbot.SendMediaGroupOpts{
			DisableNotification: true,
		}
	default:
		return nil, fmt.Errorf("failed to get chat id")
	}

	var sentMessages []gotgbot.Message

	// If single video, send with music recognition button (works for both cached and new videos)
	if len(formats) == 1 && formats[0].Format.Type == database.MediaTypeVideo {
		format := formats[0]
		
		util.SendMediaAction(bot, chatID, format.Format.Type)

		// Create keyboard with music download button
		keyboard := [][]gotgbot.InlineKeyboardButton{
			{
				{
					Text:         "🎵 Qo'shiqni yuklab olish",
					CallbackData: "music:recognize",
				},
			},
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

		if options.Delete && ctx.Message != nil {
			go func(m *gotgbot.Message) {
				m.Delete(bot, nil)
			}(ctx.EffectiveMessage)
		}

		sentMessages = append(sentMessages, *msg)
	} else {
		// Multiple media items - send as media group
		mediaGroupChunks := slices.Collect(slices.Chunk(formats, 10))

		for _, chunk := range mediaGroupChunks {
			var inputMediaList []gotgbot.InputMedia
			for i, f := range chunk {
				var caption string
				if i == 0 {
					caption = options.Caption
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
			if err != nil {
				return nil, fmt.Errorf("failed to send media group: %w", err)
			}

			// Note: Media groups don't support reply markup
			// For media groups with videos, we'll send a follow-up message with the button for the first video
			if len(msgs) > 0 && len(chunk) > 0 && chunk[0].Format.Type == database.MediaTypeVideo {
				firstMsg := msgs[0]
				if firstMsg.Video != nil {
					// Send a follow-up message with the music download button
					keyboard := [][]gotgbot.InlineKeyboardButton{
						{
							{
								Text:         "🎵 Qo'shiqni yuklab olish",
								CallbackData: "music:recognize",
							},
						},
					}
					bot.SendMessage(chatID, "🎵 Video ichidagi qo'shiqni yuklab olish uchun tugmani bosing:", &gotgbot.SendMessageOpts{
						ReplyParameters: &gotgbot.ReplyParameters{
							MessageId: firstMsg.MessageId,
						},
						ReplyMarkup: &gotgbot.InlineKeyboardMarkup{InlineKeyboard: keyboard},
					})
				}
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
