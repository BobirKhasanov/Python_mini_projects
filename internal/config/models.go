package config

import (
	"regexp"
	"time"

	"go.uber.org/zap/zapcore"
)

type EnvConfig struct {
	DatabaseURL string // Full database URL (e.g., from Railway)
	DBHost      string
	DBPort      int
	DBName      string
	DBUser      string
	DBPassword  string

	BotAPIURL         string
	BotToken          string
	ConcurrentUpdates int

	DownloadsDirectory string

	Proxy string

	MaxDuration  time.Duration
	MaxFileSize  int64
	RepoURL      string
	ProfilerPort int
	MetricsPort  int
	LogLevel     zapcore.Level
	Whitelist    []int64
	Caching      bool
	Admins       []int64

	CaptionsHeader      string
	CaptionsDescription string

	DefaultCaptions        bool
	DefaultSilent          bool
	DefaultNSFW            bool
	DefaultMediaAlbumLimit int32
	DefaultLanguage        string
	DefaultDeleteLinks     bool

	AutomaticLanguageDetection bool

	NotificationChannelID int64

	// Music recognition APIs
	ShazamioServiceURL string // HTTP endpoint for Shazamio (FastAPI) recognition; used first when set
	ACRCloudHost       string
	ACRCloudAccessKey  string
	ACRCloudSecret     string
	AuddToken          string
	FastSaverAPIToken  string

	// Instagram download APIs
	SaverAPIKey          string
	InstagramCookies     string // Instagram cookies: path to file, or Netscape content (env), or base64-encoded content
	InstagramCookiesPath string // Resolved path to cookie file for yt-dlp (set in loadFromEnv)
	IGramAPIKey          string // IGram API key for stories and posts
	IGramTimestamp       string // IGram API timestamp
	IGramHostname        string // IGram API hostname

	// YouTube download APIs
	YouTubeCookies        string // YouTube cookies: path to file, or Netscape content (env), or base64-encoded content
	YouTubeCookiesPath    string // Resolved path to cookie file for yt-dlp (set in loadFromEnv)
	YouTubeOAuth2CacheDir string // Directory where yt-dlp stores the OAuth2 token cache; enables --username oauth2 auth
	CobaltAPIURL          string
	// YTDLP_POT_BGUTIL_BASEURL: base URL for bgutil PO token provider (e.g. http://bgutil-pot:4416) to bypass bot detection
	YTDLPPotBgutilBaseURL string

	// Upstash Redis
	UpstashRedisURL   string
	UpstashRedisToken string

	// Public media proxy for Telegram remote fetch
	PublicMediaBaseURL string // Public base URL, e.g. https://your-app.up.railway.app
	PublicMediaPort    int    // Local listen port for media endpoint
	PublicMediaTTL     time.Duration

	// Monetag rewarded ads Mini App
	MonetagZoneID string
	MonetagSDKURL string
}

type ExtractorConfig struct {
	Proxy         string           `yaml:"proxy"`
	DownloadProxy string           `yaml:"download_proxy"`
	EdgeProxy     string           `yaml:"edge_proxy"`
	DisableProxy  bool             `yaml:"disable_proxy"`
	IgnoreRegex   []*regexp.Regexp `yaml:"ignore_regex"`
	Impersonate   bool             `yaml:"impersonate"`
	IsDisabled    bool             `yaml:"disabled"`
	Instance      []string         `yaml:"instance"`
}
