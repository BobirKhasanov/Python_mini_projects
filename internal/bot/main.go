package bot

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/govdbot/govd/internal/adgate"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/monitoring"
	"go.uber.org/zap/exp/zapslog"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/callbackquery"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/choseninlineresult"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/inlinequery"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/message"
	botHandlers "github.com/govdbot/govd/internal/bot/handlers"
	botSettings "github.com/govdbot/govd/internal/bot/handlers/settings"
)

var allowedUpdates = []string{
	"message",
	"callback_query",
	"inline_query",
	"chosen_inline_result",
	"my_chat_member",
	"pre_checkout_query",
}

func Start() {
	bot := createBot()
	adgate.SetRewardedHandler(func(chatID int64) {
		botHandlers.ResumeGatedDownload(bot, chatID)
	})
	dispatcher := newDispatcher()

	// Check Instagram cookie status and log it
	monitoring.LogCookieStatus()

	// Start Instagram cookie monitoring (checks daily and alerts admins)
	ctx := context.Background()
	monitoring.StartCookieMonitoring(ctx, bot, config.Env.Admins)

	// prometheus monitoring
	go monitorDispatcherBuffer(dispatcher)

	updater := ext.NewUpdater(dispatcher, &ext.UpdaterOpts{
		Logger: slog.New(zapslog.NewHandler(logger.L.Desugar().Core())),
	})

	logger.L.Debugf("starting updates polling. allowed updates: %v", allowedUpdates)
	err := updater.StartPolling(bot, &ext.PollingOpts{
		DropPendingUpdates: true,
		GetUpdatesOpts: &gotgbot.GetUpdatesOpts{
			Timeout: 9,
			RequestOpts: &gotgbot.RequestOpts{
				Timeout: 0, // No timeout for long polling (recommended)
			},
			AllowedUpdates: allowedUpdates,
		},
	})
	if err != nil {
		logger.L.Fatalf("failed to start polling: %v", err)
	}

	logger.L.Infof("bot started with username: %s", bot.Username)
}

func createBot() *gotgbot.Bot {
	var b *gotgbot.Bot
	var err error

	for i := range 10 {
		b, err = gotgbot.NewBot(config.Env.BotToken, &gotgbot.BotOpts{
			BotClient: NewBotClient(),
		})
		if err == nil {
			return b
		}
		logger.L.Errorf("failed to create bot (attempt %d/10): %v", i+1, err)
		time.Sleep(3 * time.Second)
	}
	logger.L.Fatalf("failed to create bot: %v", err)
	return nil
}

func newDispatcher() *ext.Dispatcher {
	dp := ext.NewDispatcher(&ext.DispatcherOpts{
		Processor: metricsProcessor{processor: ext.BaseProcessor{}},
		Error: func(_ *gotgbot.Bot, _ *ext.Context, err error) ext.DispatcherAction {
			logger.L.Errorf("an error occurred while handling update: %v", err)
			return ext.DispatcherActionNoop
		},
		Panic: func(_ *gotgbot.Bot, _ *ext.Context, r any) {
			logger.L.Errorf(
				"panic occurred while handling update: %v\n%s",
				r, debug.Stack(),
			)
		},
		UnhandledErrFunc: func(e error) {
			logger.L.Errorf("unhandled error occurred: %v", e)
		},
		MaxRoutines: config.Env.ConcurrentUpdates,
	})
	return registerHandlers(dp)
}

func registerHandlers(dispatcher *ext.Dispatcher) *ext.Dispatcher {
	// url - group 1 so admin input handlers (group 0 and above) can see messages first.
	dispatcher.AddHandlerToGroup(handlers.NewMessage(
		botHandlers.URLFilter,
		botHandlers.URLHandler,
	), 1)

	// inline
	dispatcher.AddHandler(handlers.NewInlineQuery(
		inlinequery.All,
		botHandlers.InlineHandler,
	))
	dispatcher.AddHandler(handlers.NewChosenInlineResult(
		choseninlineresult.All,
		botHandlers.InlineResultHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Equal("inline:loading"),
		botHandlers.InlineLoadingHandler,
	))

	// start
	dispatcher.AddHandler(handlers.NewCommand(
		"start",
		botHandlers.StartHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Equal("start"),
		botHandlers.StartHandler,
	))

	// language selection
	dispatcher.AddHandler(handlers.NewCommand(
		"lang",
		botHandlers.LangHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Equal("language:select"),
		botHandlers.LanguageSelectHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("language:set:"),
		botHandlers.LanguageSetHandler,
	))

	// extractors
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Equal("extractors"),
		botHandlers.ExtractorsHandler,
	))

	// added to group
	dispatcher.AddHandler(handlers.NewMyChatMember(
		nil,
		botHandlers.AddedToGroupHandler,
	))

	// settings
	dispatcher.AddHandler(handlers.NewCommand(
		"settings",
		botSettings.SettingsHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Equal("settings"),
		botSettings.SettingsHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("settings.options"),
		botSettings.SettingsOptionsHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("settings.toggle"),
		botSettings.SettingsToggleHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("settings.select"),
		botSettings.SettingsSelectHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("settings.many"),
		botSettings.SettingsManyHandler,
	))

	// other - close handler with high priority
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("close"),
		botHandlers.CloseHandler,
	), -20) // Higher priority than whitelist
	dispatcher.AddHandler(handlers.NewCommand(
		"derr",
		botHandlers.DecodeErrorHandler,
	))
	dispatcher.AddHandlerToGroup(handlers.NewMessage(
		message.All,
		botHandlers.OldMessagesHandler,
	), -100)
	dispatcher.AddHandler(handlers.NewCommand(
		"stats",
		botHandlers.StatsHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("stats"),
		botHandlers.StatsCallbackHandler,
	))

	// donate & premium (Telegram Stars)
	dispatcher.AddHandler(handlers.NewCommand(
		"donate",
		botHandlers.DonateHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("donate:"),
		botHandlers.DonateAmountHandler,
	))
	dispatcher.AddHandler(handlers.NewCommand(
		"premium",
		botHandlers.PremiumHandler,
	))
	dispatcher.AddHandler(handlers.NewPreCheckoutQuery(
		nil,
		botHandlers.PreCheckoutHandler,
	))
	dispatcher.AddHandler(handlers.NewMessage(
		botHandlers.SuccessfulPaymentFilter,
		botHandlers.SuccessfulPaymentHandler,
	))

	// admin panel - register with high priority to run before whitelist
	dispatcher.AddHandler(handlers.NewCommand(
		"admin",
		botHandlers.AdminPanelHandler,
	))
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:panel"),
		botHandlers.AdminPanelHandler,
	), -20) // Higher priority than whitelist

	// Statistics
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:stats"),
		botHandlers.AdminStatsHandler,
	), -20) // Higher priority than whitelist

	// Playlist statistics
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:playlist_stats"),
		botHandlers.AdminPlaylistStatsHandler,
	), -20) // Higher priority than whitelist

	// Payments (Donations / Premium stats — current month only)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:payments"),
		botHandlers.AdminPaymentsHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:payments:donate"),
		botHandlers.AdminPaymentsDonateHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:payments:premium"),
		botHandlers.AdminPaymentsPremiumHandler,
	), -20)

	// Admin grant/revoke premium by Telegram ID
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:premium"),
		botHandlers.AdminPremiumHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:premium:add"),
		botHandlers.AdminPremiumAddHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:premium:remove"),
		botHandlers.AdminPremiumRemoveHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Prefix("admin:premium:duration:"),
		botHandlers.AdminPremiumDurationHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Prefix("admin:premium:revoke:"),
		botHandlers.AdminPremiumRevokeCallbackHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewMessage(
		message.Text,
		botHandlers.HandleAdminPremiumInput,
	), 8)

	// Refresh
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:refresh"),
		botHandlers.AdminRefreshHandler,
	), -20) // Higher priority than whitelist

	// User Search
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:usersearch"),
		botHandlers.AdminUserSearchHandler,
	), -20) // Higher priority than whitelist
	dispatcher.AddHandlerToGroup(handlers.NewMessage(
		message.Text,
		botHandlers.HandleUserSearchInput,
	), 10) // Higher priority to catch user search input

	// Broadcast
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:broadcast"),
		botHandlers.AdminBroadcastHandler,
	), -20) // Higher priority than whitelist

	// Auto-send ad
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:autosend"),
		botHandlers.AdminAutoSendAdHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Prefix("admin:autosend:audience:"),
		botHandlers.AdminAutoSendAdAudienceHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:autosend:set"),
		botHandlers.AdminAutoSendAdSetHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:autosend:edit"),
		botHandlers.AdminAutoSendAdEditHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:autosend:delete"),
		botHandlers.AdminAutoSendAdDeleteHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:autosend:toggle"),
		botHandlers.AdminAutoSendAdToggleHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:adgate"),
		botHandlers.AdminAdGateHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:adgate:toggle"),
		botHandlers.AdminAdGateToggleHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Prefix("admin:adgate:mode:"),
		botHandlers.AdminAdGateModeHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Prefix("admin:adgate:n:"),
		botHandlers.AdminAdGateNHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewMessage(
		message.Text,
		botHandlers.HandleAdGateNInput,
	), 9)
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Equal("adgate:skip"),
		botHandlers.AdGateSkipHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Equal("adgate:premium"),
		botHandlers.AdGatePremiumHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Equal("adgate:noapp"),
		botHandlers.AdGateNoAppHandler,
	))
	// Handle auto-send ad input (admin sending messages to set/edit ad)
	// Use very high priority (60) to catch before broadcast (50) and other handlers
	dispatcher.AddHandlerToGroup(handlers.NewMessage(
		message.All,
		botHandlers.HandleAutoSendAdInput,
	), 60)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Prefix("admin:broadcast:audience:"),
		botHandlers.AdminBroadcastAudienceHandler,
	), -20)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:broadcast:preview"),
		botHandlers.AdminBroadcastPreviewHandler,
	), -20) // Higher priority than whitelist
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:broadcast:confirm"),
		botHandlers.AdminBroadcastConfirmHandler,
	), -20) // Higher priority than whitelist
	dispatcher.AddHandlerToGroup(handlers.NewCallback(
		callbackquery.Equal("admin:broadcast:cancel"),
		botHandlers.AdminBroadcastCancelHandler,
	), -20) // Higher priority than whitelist
	// Removed admin:broadcast:remove_media and admin:broadcast:clear_buttons handlers
	// Broadcast now accepts any message directly
	// Use very high priority (50) to ensure it runs before other message handlers
	// Use message.All to catch ALL message types (text, media, etc.)
	dispatcher.AddHandlerToGroup(handlers.NewMessage(
		message.All,
		botHandlers.HandleBroadcastInput,
	), 50) // Very high priority to catch broadcast input before other handlers

	// music recognition
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Equal("music:recognize"),
		botHandlers.MusicRecognitionHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("music:search:"),
		botHandlers.MusicSearchHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("music:download:"),
		botHandlers.MusicDownloadHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("caption:get:"),
		botHandlers.CaptionDownloadHandler,
	))

	// playlist
	dispatcher.AddHandler(handlers.NewCommand(
		"playlist",
		botHandlers.PlaylistHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("playlist:add:"),
		botHandlers.PlaylistAddHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("playlist:remove:"),
		botHandlers.PlaylistRemoveHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("playlist:send:"),
		botHandlers.PlaylistSendHandler,
	))
	dispatcher.AddHandler(handlers.NewCallback(
		callbackquery.Prefix("playlist:page:"),
		botHandlers.PlaylistPageHandler,
	))

	// whitelist
	if len(config.Env.Whitelist) > 0 {
		dispatcher.AddHandlerToGroup(handlers.NewMessage(
			message.All,
			botHandlers.WhitelistHandler,
		), -10)
		dispatcher.AddHandlerToGroup(handlers.NewCallback(
			callbackquery.All,
			botHandlers.WhitelistHandler,
		), -10)
		dispatcher.AddHandlerToGroup(handlers.NewInlineQuery(
			inlinequery.All,
			botHandlers.WhitelistHandler,
		), -10)
	}

	return dispatcher
}
