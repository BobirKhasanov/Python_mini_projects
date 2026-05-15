package main

import (
	"net/http"
	_ "net/http/pprof" // profiler
	"github.com/govdbot/govd/internal/bot"
	"github.com/govdbot/govd/internal/cache"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/localization"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/publicmedia"
	"github.com/govdbot/govd/internal/statistics"
	"github.com/govdbot/govd/internal/util"
	"github.com/govdbot/govd/internal/util/download"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	logger.Init()
	defer logger.L.Sync()

	config.Load()
	logger.SetLevel(config.Env.LogLevel)

	if !util.CheckFFmpeg() {
		logger.L.Fatal("ffmpeg binary not found in PATH")
	}

	// Check yt-dlp and update to latest before serving (adapts to YouTube changes).
	ytDlpExists, ytDlpVersion := util.CheckYtDlp()
	if ytDlpExists {
		logger.L.Infof("yt-dlp found: version %s", ytDlpVersion)
		if err := util.UpdateYtDlp(); err != nil {
			logger.L.Warnf("Failed to update yt-dlp (continuing with current version): %v", err)
		} else {
			if _, v := util.CheckYtDlp(); v != "" {
				logger.L.Infof("yt-dlp ready: version %s", v)
			}
		}
	} else {
		logger.L.Warn("yt-dlp not found in PATH - YouTube downloads may not work")
	}

	if len(config.Env.Admins) > 0 {
		logger.L.Infof("admins: %v", config.Env.Admins)
	}
	if len(config.Env.Whitelist) > 0 {
		config.Env.Whitelist = append(config.Env.Whitelist, config.Env.Admins...)
		logger.L.Infof("whitelist is enabled: %v", config.Env.Whitelist)
	}

	if config.Env.ProfilerPort > 0 {
		go func() {
			logger.L.Infof("starting profiler on port %d", config.Env.ProfilerPort)
			if err := http.ListenAndServe("0.0.0.0:6060", nil); err != nil {
				logger.L.Fatalf("failed to start profiler: %v", err)
			}
		}()
	}

	if config.Env.MetricsPort > 0 {
		go func() {
			logger.L.Infof("starting prometheus metrics on port %d", config.Env.MetricsPort)
			http.Handle("/metrics", promhttp.Handler())
			if err := http.ListenAndServe("0.0.0.0:8080", nil); err != nil {
				logger.L.Fatalf("failed to start metrics server: %v", err)
			}
		}()
	}

	localization.Init()
	database.Init()
	cache.InitRedis()

	// publicmedia.Start() launches the HTTP server that serves:
	//   /media/audio/   — bot-hosted local files (PublishFile)
	//   /media/stream/  — simple CDN proxy (PublishProxy)
	//   /media/ytstream/ — on-demand yt-dlp streaming proxy (PublishYtStream)
	//                      resolves a fresh signed URL at fetch time, so YouTube
	//                      signed URLs never expire before Telegram can pull them.
	publicmedia.Start()

	download.EnsureDownloadDir()
	util.CleanupDownloadsJob()
	statistics.InitMusicStatistics()
	statistics.InitAutoSendAdStatistics()

	go bot.Start()
	select {}
}
