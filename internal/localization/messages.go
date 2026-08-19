package localization

import "github.com/nicksnyder/go-i18n/v2/i18n"

var (
	Language = &i18n.Message{
		ID:    "Language",
		Other: "english",
	}
	StartMessage = &i18n.Message{
		ID:    "StartMessage",
		Other: "welcome {{.Name}} to @savefasterbot, an open-source telegram bot for downloading content from various social platforms",
	}
	AddButton = &i18n.Message{
		ID:    "AddButton",
		Other: "add to a group",
	}
	ErrorMessage = &i18n.Message{
		ID:    "ErrorMessage",
		Other: "an error occurred, please try again later",
	}
	ErrorVideoTooLarge50MB = &i18n.Message{
		ID:    "ErrorVideoTooLarge50MB",
		Other: "The video you want to save is larger than 50 MB. Therefore, this video is not available for download.",
	}
	AddedToGroupMessage = &i18n.Message{
		ID:    "AddedToGroupMessage",
		Other: "thank you for adding me! use /settings command to configure the bot for this group",
	}
	SettingsButton = &i18n.Message{
		ID:    "SettingsButton",
		Other: "settings",
	}
	LanguageButton = &i18n.Message{
		ID:    "LanguageButton",
		Other: "language",
	}
	PrivateSettingsMessage = &i18n.Message{
		ID:    "PrivateSettingsMessage",
		Other: "use the buttons below to change your personal bot settings",
	}
	GroupSettingsMessage = &i18n.Message{
		ID:    "GroupSettingsMessage",
		Other: "use the buttons below to change this group's bot settings",
	}
	BackButton = &i18n.Message{
		ID:    "BackButton",
		Other: "back",
	}
	SelectLanguageMessage = &i18n.Message{
		ID:    "SelectLanguageMessage",
		Other: "select your preferred language",
	}
	ChooseLanguageButton = &i18n.Message{
		ID:    "ChooseLanguageButton",
		Other: "choose language",
	}
	CaptionsSettingsMessage = &i18n.Message{
		ID:    "CaptionsSettingsMessage",
		Other: "when enabled, adds original description to downloaded content, if available",
	}
	NsfwSettingsMessage = &i18n.Message{
		ID:    "NsfwSettingsMessage",
		Other: "when enabled, allows downloading nsfw content in this chat\n\nwarning: such content may violate telegram's terms of service and result in group restrictions",
	}
	SilentModeSettingsMessage = &i18n.Message{
		ID:    "SilentModeSettingsMessage",
		Other: "when enabled, the bot will not send error messages",
	}
	MediaAlbumSettingsMessage = &i18n.Message{
		ID:    "MediaAlbumSettingsMessage",
		Other: "select maximum number of files allowed in a single media album",
	}
	InlineLoadingMessage = &i18n.Message{
		ID:    "InlineLoadingMessage",
		Other: "loading... please wait",
	}
	InlineProcessingMessage = &i18n.Message{
		ID:    "InlineProcessingMessage",
		Other: "shared a media! processing download... please wait",
	}
	InlineShareMessage = &i18n.Message{
		ID:    "InlineShareMessage",
		Other: "share this media",
	}
	NoPermission = &i18n.Message{
		ID:    "NoPermission",
		Other: "you don't have permissions to perform this action",
	}
	CloseButton = &i18n.Message{
		ID:    "CloseButton",
		Other: "close",
	}
	MediaAlbumButton = &i18n.Message{
		ID:    "MediaAlbumButton",
		Other: "media album",
	}
	SilentModeButton = &i18n.Message{
		ID:    "SilentModeButton",
		Other: "silent mode",
	}
	CaptionsButton = &i18n.Message{
		ID:    "CaptionsButton",
		Other: "captions",
	}
	NsfwButton = &i18n.Message{
		ID:    "NsfwButton",
		Other: "nsfw",
	}
	ExtractorsButton = &i18n.Message{
		ID:    "ExtractorsButton",
		Other: "extractors",
	}
	DisabledExtractorsSettingsMessage = &i18n.Message{
		ID:    "DisabledExtractorsSettingsMessage",
		Other: "select which extractors should be disabled. links from disabled extractors will be ignored by the bot",
	}
	DeleteLinksButton = &i18n.Message{
		ID:    "DeleteProcessedButton",
		Other: "links",
	}
	DeleteLinksSettingsMessage = &i18n.Message{
		ID:    "DeleteProcessedSettingsMessage",
		Other: "when enabled, deletes the user's original message after successfully processing the link",
	}
	SupportedExtractorsMessage = &i18n.Message{
		ID:    "SupportedExtractorsMessage",
		Other: "list of supported extractors by the bot",
	}
	EnabledButton = &i18n.Message{
		ID:    "EnabledButton",
		Other: "enabled",
	}
	DisabledButton = &i18n.Message{
		ID:    "DisabledButton",
		Other: "disabled",
	}
	ErrorUnavailable = &i18n.Message{
		ID:    "ErrorUnavailable",
		Other: "this content is unavailable",
	}
	ErrorTimeout = &i18n.Message{
		ID:    "ErrorTimeout",
		Other: "timeout error when downloading. try again later",
	}
	ErrorUnsupportedImageFormat = &i18n.Message{
		ID:    "ErrorUnsupportedImageFormat",
		Other: "unsupported image format",
	}
	ErrorUnsupportedExtractorType = &i18n.Message{
		ID:    "ErrorUnsupportedExtractorType",
		Other: "unsupported extractor type",
	}
	ErrorMediaAlbumLimitExceeded = &i18n.Message{
		ID:    "ErrorMediaAlbumLimitExceeded",
		Other: "media album limit exceeds the maximum allowed for this group. change /settings to increase the limit",
	}
	ErrorMediaAlbumGlobalLimitExceeded = &i18n.Message{
		ID:    "ErrorMediaAlbumGlobalLimitExceeded",
		Other: "media album limit exceeds the maximum allowed for this instance",
	}
	ErrorGeoRestrictedContent = &i18n.Message{
		ID:    "ErrorGeoRestrictedContent",
		Other: "this content has geo-restrictions and cannot be accessed from the server's location",
	}
	ErrorNSFWNotAllowed = &i18n.Message{
		ID:    "ErrorNSFWNotAllowed",
		Other: "this content is marked as nsfw and can't be downloaded in this group. change /settings to allow nsfw content or use the bot privately",
	}
	ErrorInlineMediaAlbum = &i18n.Message{
		ID:    "ErrorInlineMediaAlbum",
		Other: "you can't download media albums in inline mode. use the bot in a group or private chat",
	}
	ErrorAuthenticationNeeded = &i18n.Message{
		ID:    "ErrorAuthenticationNeeded",
		Other: "this instance is not authenticated with this service",
	}
	ErrorFileTooLarge = &i18n.Message{
		ID:    "ErrorFileTooLarge",
		Other: "this file is too large and exceeds the maximum allowed size for this instance",
	}
	ErrorTelegramFileTooLarge = &i18n.Message{
		ID:    "ErrorTelegramFileTooLarge",
		Other: "this file is too large for telegram and exceeds the maximum allowed size",
	}
	ErrorDurationTooLong = &i18n.Message{
		ID:    "ErrorDurationTooLong",
		Other: "this video is too long and exceeds the maximum allowed duration for this instance",
	}
	ErrorPaidContent = &i18n.Message{
		ID:    "ErrorPaidContent",
		Other: "this content is paid and requires a subscription to access",
	}
	ErrorAgeRestricted = &i18n.Message{
		ID:    "ErrorAgeRestricted",
		Other: "this content is age-restricted and cannot be accessed",
	}
	ErrorPermissionDenied = &i18n.Message{
		ID:    "ErrorPermissionDenied",
		Other: "the bot does not have sufficient permissions to send this media. please grant the necessary permissions and try again",
	}
	LanguageSelectionMessage = &i18n.Message{
		ID:    "LanguageSelectionMessage",
		Other: "🌐 Choose your language",
	}
	WelcomeMessage = &i18n.Message{
		ID:    "WelcomeMessage",
		Other: "🔥 Assalomu alaykum. @savefasterbot ga Xush kelibsiz. Bot orqali quyidagilarni yuklab olishingiz mumkin:\n\n• 9GAG\n• Instagram - post va IGTV\n• Pinterest - suv belgisiz video va rasmlar\n• Reddit\n• SoundCloud\n• Threads\n• TikTok - suv belgisiz video\n\n🚀 Yuklab olmoqchi bo'lgan videoga havolani yuboring!",
	}
	DownloadedViaBotCaption = &i18n.Message{
		ID:    "DownloadedViaBotCaption",
		Other: "📥 @savefasterbot orqali yuklab olindi.",
	}
	DownloadMusicButton = &i18n.Message{
		ID:    "DownloadMusicButton",
		Other: "🎵 Qo'shiqni yuklab olish",
	}
	GetCaptionButton = &i18n.Message{
		ID:    "GetCaptionButton",
		Other: "📝 Post matnini olish",
	}
	MusicNotFoundTitle = &i18n.Message{
		ID:    "MusicNotFoundTitle",
		Other: "❌ **Qo'shiq topilmadi**",
	}
	MusicNotFoundTimeout = &i18n.Message{
		ID:    "MusicNotFoundTimeout",
		Other: "Qo'shiqni aniqlash vaqti tugadi.\n\nVideo juda katta yoki xizmat sekin ishlamoqda.\n\nIltimos, qayta urinib ko'ring.",
	}
	MusicNotFoundServiceUnavailable = &i18n.Message{
		ID:    "MusicNotFoundServiceUnavailable",
		Other: "Musiqa aniqlash xizmati vaqtincha ishlamayapti.\n\nIltimos, bir necha daqiqa o'tgach qayta urinib ko'ring.",
	}
	MusicNotFoundGeneric = &i18n.Message{
		ID:    "MusicNotFoundGeneric",
		Other: "Qo'shiq varianti topilmadi yoki xatolik yuz berdi.\n\nBoshqa video bilan urinib ko'ring.",
	}
	MusicNotFoundNoVariants = &i18n.Message{
		ID:    "MusicNotFoundNoVariants",
		Other: "Qo'shiq varianti topilmadi.\n\nBoshqa video bilan urinib ko'ring.",
	}
	MusicSearchNotFound = &i18n.Message{
		ID:    "MusicSearchNotFound",
		Other: "❌ **Qo'shiq topilmadi**\n\n\"%s\" uchun natijalar topilmadi.",
	}
	AddToPlaylistButton = &i18n.Message{
		ID:    "AddToPlaylistButton",
		Other: "Add to playlist",
	}
	RemoveFromPlaylistButton = &i18n.Message{
		ID:    "RemoveFromPlaylistButton",
		Other: "Remove from playlist",
	}
	PlaylistEmpty = &i18n.Message{
		ID:    "PlaylistEmpty",
		Other: "Your playlist is empty. Add songs using the \"Add to playlist\" button when you download music.",
	}
	AddedToPlaylist = &i18n.Message{
		ID:    "AddedToPlaylist",
		Other: "Added to playlist",
	}
	PlaylistTitle = &i18n.Message{
		ID:    "PlaylistTitle",
		Other: "Your playlist",
	}
	PlaylistTotalCount = &i18n.Message{
		ID:    "PlaylistTotalCount",
		Other: "Total: %d",
	}

	// Premium
	PremiumTitle = &i18n.Message{
		ID:    "PremiumTitle",
		Other: "⭐ Premium subscription",
	}
	PremiumBenefit1 = &i18n.Message{
		ID:    "PremiumBenefit1",
		Other: "✅ No ads in the bot",
	}
	PremiumBenefit2 = &i18n.Message{
		ID:    "PremiumBenefit2",
		Other: "✅ No mandatory subscriptions",
	}
	PremiumBenefit3 = &i18n.Message{
		ID:    "PremiumBenefit3",
		Other: "✅ No broadcast messages and notifications",
	}
	PremiumEnjoy = &i18n.Message{
		ID:    "PremiumEnjoy",
		Other: "Use the bot conveniently!",
	}
	PremiumButton = &i18n.Message{
		ID:    "PremiumButton",
		Other: "⭐ 99 - 1 month",
	}
	ThankYouPremium = &i18n.Message{
		ID:    "ThankYouPremium",
		Other: "Thank you! You are now a premium user. Ads will not be shown.",
	}
	AlreadyPremium = &i18n.Message{
		ID:    "AlreadyPremium",
		Other: "You already have an active premium subscription.",
	}

	// Donate
	DonateMessage = &i18n.Message{
		ID:    "DonateMessage",
		Other: "Support the bot development with Telegram Stars. Thank you!",
	}
	TopDonatorsTitle = &i18n.Message{
		ID:    "TopDonatorsTitle",
		Other: "Top donators:",
	}
	DonateButton = &i18n.Message{
		ID:    "DonateButton",
		Other: "⭐ Donate",
	}
	ThankYouDonate = &i18n.Message{
		ID:    "ThankYouDonate",
		Other: "Thank you for your donation!",
	}

	AdGateMessage = &i18n.Message{
		ID:    "AdGateMessage",
		Other: "To continue, watch an ad or buy Premium.",
	}
	WatchAdButton = &i18n.Message{
		ID:    "WatchAdButton",
		Other: "👉 Watch ad",
	}
	BuyPremiumButton = &i18n.Message{
		ID:    "BuyPremiumButton",
		Other: "⭐ Buy Premium",
	}
	SkipButton = &i18n.Message{
		ID:    "SkipButton",
		Other: "Skip",
	}
	AdGateSkipped = &i18n.Message{
		ID:    "AdGateSkipped",
		Other: "Skipped. Send the link again when you want to download.",
	}
	AdGateUnlocked = &i18n.Message{
		ID:    "AdGateUnlocked",
		Other: "✅ Unlocked. Sending your download...",
	}
	AdGateNotConfigured = &i18n.Message{
		ID:    "AdGateNotConfigured",
		Other: "The ads Mini App is not configured yet.",
	}
)
