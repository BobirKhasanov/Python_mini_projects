package config

import (
	"encoding/base64"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/logger"
	"github.com/joho/godotenv"
	"go.uber.org/zap"
)

var Env = GetDefaultConfig()

func loadFromEnv() {
	godotenv.Load()
	// Check for DATABASE_URL first (Railway and other platforms provide this)
	if dbURL := getEnvString("DATABASE_URL"); dbURL != "" {
		Env.DatabaseURL = dbURL
		parseDatabaseURL(dbURL)
	} else {
		// Fall back to individual DB_* environment variables
		parseEnvString("DB_HOST", &Env.DBHost, false)
		parseEnvInt("DB_PORT", &Env.DBPort, false)
		parseEnvString("DB_NAME", &Env.DBName, false)
		parseEnvString("DB_USER", &Env.DBUser, false)
		parseEnvString("DB_PASSWORD", &Env.DBPassword, false)
	}
	parseEnvString("BOT_TOKEN", &Env.BotToken, true)
	parseEnvString("BOT_API_URL", &Env.BotAPIURL, false)
	parseEnvInt("CONCURRENT_UPDATES", &Env.ConcurrentUpdates, false)
	parseEnvString("DOWNLOADS_DIR", &Env.DownloadsDirectory, false)
	parseEnvString("PROXY", &Env.Proxy, false)
	parseEnvDuration("MAX_DURATION", &Env.MaxDuration, false)
	parseEnvInt64("MAX_FILE_SIZE", &Env.MaxFileSize, false)
	parseEnvString("REPO_URL", &Env.RepoURL, false)
	parseEnvInt("PROFILER_PORT", &Env.ProfilerPort, false)
	parseEnvInt("METRICS_PORT", &Env.MetricsPort, false)
	parseEnvLevel("LOG_LEVEL", &Env.LogLevel, false)
	parseEnvInt64Slice("WHITELIST", &Env.Whitelist, false)
	parseEnvInt64Slice("ADMINS", &Env.Admins, false)
	parseEnvBool("CACHING", &Env.Caching, false)
	parseEnvString("CAPTIONS_HEADER", &Env.CaptionsHeader, false)
	parseEnvString("CAPTIONS_DESCRIPTION", &Env.CaptionsDescription, false)
	parseEnvBool("DEFAULT_ENABLE_CAPTIONS", &Env.DefaultCaptions, false)
	parseEnvBool("DEFAULT_ENABLE_SILENT", &Env.DefaultSilent, false)
	parseEnvBool("DEFAULT_ENABLE_NSFW", &Env.DefaultNSFW, false)
	parseEnvInt32Range("DEFAULT_MEDIA_ALBUM_LIMIT", &Env.DefaultMediaAlbumLimit, 1, 20, false)
	parseEnvLanguage("DEFAULT_LANGUAGE", &Env.DefaultLanguage, false)
	parseEnvBool("DEFAULT_DELETE_LINKS", &Env.DefaultDeleteLinks, false)
	parseEnvBool("AUTOMATIC_LANGUAGE_DETECTION", &Env.AutomaticLanguageDetection, false)
	parseEnvInt64("NOTIFICATION_CHANNEL_ID", &Env.NotificationChannelID, false)

	// Music recognition APIs
	parseEnvString("SHAZAMIO_SERVICE_URL", &Env.ShazamioServiceURL, false)
	parseEnvString("ACRCLOUD_HOST", &Env.ACRCloudHost, false)
	parseEnvString("ACRCLOUD_ACCESS_KEY", &Env.ACRCloudAccessKey, false)
	parseEnvString("ACRCLOUD_SECRET", &Env.ACRCloudSecret, false)
	parseEnvString("AUDD_TOKEN", &Env.AuddToken, false)
	parseEnvString("FASTSAVERAPI_TOKEN", &Env.FastSaverAPIToken, false)

	// Instagram download APIs
	parseEnvString("SAVER_API_KEY", &Env.SaverAPIKey, false)
	parseEnvString("INSTAGRAM_COOKIES", &Env.InstagramCookies, false)
	resolveInstagramCookiesPath()
	parseEnvString("IGRAM_API_KEY", &Env.IGramAPIKey, false)
	parseEnvString("IGRAM_TIMESTAMP", &Env.IGramTimestamp, false)
	parseEnvString("IGRAM_HOSTNAME", &Env.IGramHostname, false)

	// YouTube download APIs
	parseEnvString("COBALT_API_URL", &Env.CobaltAPIURL, false)
	parseEnvString("YOUTUBE_COOKIES", &Env.YouTubeCookies, false)
	resolveYouTubeCookiesPath()
	parseEnvString("YOUTUBE_OAUTH2_CACHE_DIR", &Env.YouTubeOAuth2CacheDir, false)
	parseEnvString("YTDLP_POT_BGUTIL_BASEURL", &Env.YTDLPPotBgutilBaseURL, false)

	// Public media proxy for Telegram remote fetch
	parseEnvString("PUBLIC_MEDIA_BASE_URL", &Env.PublicMediaBaseURL, false)
	parseEnvInt("PUBLIC_MEDIA_PORT", &Env.PublicMediaPort, false)
	parseEnvDuration("PUBLIC_MEDIA_TTL", &Env.PublicMediaTTL, false)

	// Monetag rewarded ads Mini App
	parseEnvString("MONETAG_ZONE_ID", &Env.MonetagZoneID, false)
	parseEnvString("MONETAG_SDK_URL", &Env.MonetagSDKURL, false)

	// Upstash Redis
	parseEnvString("UPSTASH_REDIS_REST_URL", &Env.UpstashRedisURL, false)
	parseEnvString("UPSTASH_REDIS_REST_TOKEN", &Env.UpstashRedisToken, false)
}

func GetDefaultConfig() *EnvConfig {
	return &EnvConfig{
		DBHost: "db",
		DBPort: 5432,
		DBName: "govd",
		DBUser: "govd",

		BotAPIURL:         gotgbot.DefaultAPIURL,
		ConcurrentUpdates: ext.DefaultMaxRoutines,

		DownloadsDirectory: "downloads",

		MaxDuration: time.Hour,
		MaxFileSize: 1000 * 1024 * 1024, // 1GB
		RepoURL:     "https://github.com/govdbot/govd",
		LogLevel:    zap.InfoLevel,
		Caching:     true,

		CaptionsHeader:      "<a href='{{url}}'>source</a> - @{{username}}",
		CaptionsDescription: "<blockquote expandable>{{text}}</blockquote>",

		DefaultCaptions:        true,
		DefaultSilent:          false,
		DefaultNSFW:            false,
		DefaultMediaAlbumLimit: 10,
		DefaultLanguage:        "uz",
		DefaultDeleteLinks:     false,

		AutomaticLanguageDetection: true,

		PublicMediaPort: 8090,
		PublicMediaTTL:  20 * time.Minute,
		MonetagSDKURL:   "https://libtl.com/sdk.js",
	}
}

func getEnvString(env string) string {
	if value := os.Getenv(env); value != "" {
		return value
	}
	return ""
}

func parseDatabaseURL(dbURL string) {
	// Parse DATABASE_URL format: postgresql://user:password@host:port/database
	parsedURL, err := url.Parse(dbURL)
	if err != nil {
		logger.L.Fatalf("failed to parse DATABASE_URL: %v", err)
	}

	// Extract host
	Env.DBHost = parsedURL.Hostname()
	if Env.DBHost == "" {
		logger.L.Fatalf("DATABASE_URL missing host")
	}

	// Extract port
	port := parsedURL.Port()
	if port == "" {
		Env.DBPort = 5432 // Default PostgreSQL port
	} else {
		if parsedPort, err := strconv.Atoi(port); err == nil {
			Env.DBPort = parsedPort
		} else {
			logger.L.Fatalf("DATABASE_URL has invalid port: %s", port)
		}
	}

	// Extract database name
	Env.DBName = strings.TrimPrefix(parsedURL.Path, "/")
	if Env.DBName == "" {
		logger.L.Fatalf("DATABASE_URL missing database name")
	}

	// Extract user and password
	if parsedURL.User != nil {
		Env.DBUser = parsedURL.User.Username()
		if password, ok := parsedURL.User.Password(); ok {
			Env.DBPassword = password
		}
	}

	if Env.DBUser == "" {
		logger.L.Fatalf("DATABASE_URL missing user")
	}
}

// resolveYouTubeCookiesPath sets Env.YouTubeCookiesPath for yt-dlp.
// YOUTUBE_COOKIES can be: (1) path to a Netscape cookie file, or (2) raw Netscape content (with newlines), or (3) base64-encoded Netscape content.
func resolveYouTubeCookiesPath() {
	s := strings.TrimSpace(Env.YouTubeCookies)
	if s == "" {
		return
	}
	// Literal \n in env (e.g. from .env) -> real newline
	content := strings.ReplaceAll(s, "\\n", "\n")

	// If it looks like an existing file path, use it
	if !strings.Contains(content, "\n") {
		if path, err := filepath.Abs(s); err == nil {
			if _, err := os.Stat(path); err == nil {
				Env.YouTubeCookiesPath = path
				return
			}
		}
	}

	// If content has newlines and looks like Netscape cookies, write to temp file
	if strings.Contains(content, "\n") && (strings.Contains(content, "youtube.com") || strings.Contains(content, "# Netscape")) {
		f, err := os.CreateTemp("", "youtube_cookies_*.txt")
		if err != nil {
			logger.L.Warnf("Failed to create temp file for YouTube cookies: %v", err)
			return
		}
		if _, err := f.WriteString(content); err != nil {
			f.Close()
			os.Remove(f.Name())
			logger.L.Warnf("Failed to write YouTube cookies temp file: %v", err)
			return
		}
		if err := f.Close(); err != nil {
			os.Remove(f.Name())
			return
		}
		Env.YouTubeCookiesPath = f.Name()
		logger.L.Infof("YouTube cookies loaded from env (%d bytes) -> %s", len(content), Env.YouTubeCookiesPath)
		return
	}

	// Try base64: paste base64-encoded Netscape file (e.g. for Railway/GitHub secrets)
	if decoded, err := base64.StdEncoding.DecodeString(s); err == nil && len(decoded) > 100 {
		decStr := string(decoded)
		if strings.Contains(decStr, "youtube.com") || strings.Contains(decStr, "Netscape") {
			f, err := os.CreateTemp("", "youtube_cookies_*.txt")
			if err != nil {
				logger.L.Warnf("Failed to create temp file for YouTube cookies (base64): %v", err)
				return
			}
			if _, err := f.Write(decoded); err != nil {
				f.Close()
				os.Remove(f.Name())
				return
			}
			if err := f.Close(); err != nil {
				os.Remove(f.Name())
				return
			}
			Env.YouTubeCookiesPath = f.Name()
			logger.L.Infof("YouTube cookies loaded from env (base64, %d bytes) -> %s", len(decoded), Env.YouTubeCookiesPath)
			return
		}
	}

	// Fallback: treat as file path (e.g. relative)
	Env.YouTubeCookiesPath = s
}

// resolveInstagramCookiesPath sets Env.InstagramCookiesPath for yt-dlp.
// INSTAGRAM_COOKIES can be: (1) path to a Netscape cookie file, or (2) raw Netscape content, or (3) base64-encoded content.
func resolveInstagramCookiesPath() {
	s := strings.TrimSpace(Env.InstagramCookies)
	if s == "" {
		return
	}
	content := strings.ReplaceAll(s, "\\n", "\n")

	if !strings.Contains(content, "\n") {
		if path, err := filepath.Abs(s); err == nil {
			if _, err := os.Stat(path); err == nil {
				Env.InstagramCookiesPath = path
				return
			}
		}
	}

	if strings.Contains(content, "\n") && (strings.Contains(content, "instagram.com") || strings.Contains(content, "# Netscape")) {
		f, err := os.CreateTemp("", "instagram_cookies_*.txt")
		if err != nil {
			logger.L.Warnf("Failed to create temp file for Instagram cookies: %v", err)
			return
		}
		if _, err := f.WriteString(content); err != nil {
			f.Close()
			os.Remove(f.Name())
			logger.L.Warnf("Failed to write Instagram cookies temp file: %v", err)
			return
		}
		if err := f.Close(); err != nil {
			os.Remove(f.Name())
			return
		}
		Env.InstagramCookiesPath = f.Name()
		logger.L.Infof("Instagram cookies loaded from env (%d bytes) -> %s", len(content), Env.InstagramCookiesPath)
		return
	}

	if decoded, err := base64.StdEncoding.DecodeString(s); err == nil && len(decoded) > 100 {
		decStr := string(decoded)
		if strings.Contains(decStr, "instagram.com") || strings.Contains(decStr, "Netscape") {
			f, err := os.CreateTemp("", "instagram_cookies_*.txt")
			if err != nil {
				logger.L.Warnf("Failed to create temp file for Instagram cookies (base64): %v", err)
				return
			}
			if _, err := f.Write(decoded); err != nil {
				f.Close()
				os.Remove(f.Name())
				return
			}
			if err := f.Close(); err != nil {
				os.Remove(f.Name())
				return
			}
			Env.InstagramCookiesPath = f.Name()
			logger.L.Infof("Instagram cookies loaded from env (base64, %d bytes) -> %s", len(decoded), Env.InstagramCookiesPath)
			return
		}
	}

	Env.InstagramCookiesPath = s
}
