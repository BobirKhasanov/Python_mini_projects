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

	// Check yt-dlp and update to latest in background (avoid blocking startup; yt-dlp -U can be slow or fail)
	ytDlpExists, ytDlpVersion := util.CheckYtDlp()
	if ytDlpExists {
		logger.L.Infof("yt-dlp found: version %s", ytDlpVersion)
		go func() {
			if err := util.UpdateYtDlp(); err != nil {
				logger.L.Warnf("Failed to update yt-dlp (continuing with current version): %v", err)
			} else {
				if _, v := util.CheckYtDlp(); v != "" {
					logger.L.Infof("yt-dlp updated: version %s", v)
				}
			}
		}()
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
			port := config.Env.ProfilerPort
			logger.L.Infof("starting profiler on port %d", port)
			if err := http.ListenAndServe("0.0.0.0:6060", nil); err != nil {
				logger.L.Fatalf("failed to start profiler: %v", err)
			}
		}()
	}

	if config.Env.MetricsPort > 0 {
		go func() {
			port := config.Env.MetricsPort
			logger.L.Infof("starting prometheus metrics on port %d", port)
			http.Handle("/metrics", promhttp.Handler())
			if err := http.ListenAndServe("0.0.0.0:8080", nil); err != nil {
				logger.L.Fatalf("failed to start metrics server: %v", err)
			}
		}()
	}

	localization.Init()
	database.Init()
	cache.InitRedis()
	download.EnsureDownloadDir()
	util.CleanupDownloadsJob()
	statistics.InitMusicStatistics()
	statistics.InitAutoSendAdStatistics()

	go bot.Start()

	select {}
}
