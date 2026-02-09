package statistics

import (
	"context"
	"sync"
	"time"

	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
)

var (
	autosendStats     *AutoSendAdStatistics
	autosendStatsLock sync.RWMutex
)

type AutoSendAdStatistics struct {
	AdsSent      int64
	AdsSentToday int64
	AdsSentWeek  int64
	AdsSentMonth int64
	AdsFailed    int64
	UpdatedAt    time.Time
	mu           sync.RWMutex
}

// InitAutoSendAdStatistics initializes the auto-send ad statistics system
func InitAutoSendAdStatistics() {
	autosendStats = &AutoSendAdStatistics{}
	
	// Load initial stats from database
	loadAutoSendAdStats()
	
	// Start background goroutine to update stats every second
	go updateAutoSendAdStatsLoop()
}

// loadAutoSendAdStats loads statistics from database
func loadAutoSendAdStats() {
	ctx := context.Background()
	stats, err := database.Q().GetAutoSendAdStatistics(ctx)
	if err != nil {
		logger.L.Warnf("Failed to load auto-send ad statistics: %v", err)
		return
	}
	
	autosendStatsLock.Lock()
	defer autosendStatsLock.Unlock()
	
	autosendStats.mu.Lock()
	defer autosendStats.mu.Unlock()
	
	autosendStats.AdsSent = stats.AdsSent
	autosendStats.AdsSentToday = stats.AdsSentToday
	autosendStats.AdsSentWeek = stats.AdsSentWeek
	autosendStats.AdsSentMonth = stats.AdsSentMonth
	autosendStats.AdsFailed = stats.AdsFailed
	if stats.UpdatedAt.Valid {
		autosendStats.UpdatedAt = stats.UpdatedAt.Time
	}
}

// updateAutoSendAdStatsLoop updates stats from database every second
func updateAutoSendAdStatsLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	
	for range ticker.C {
		loadAutoSendAdStats()
	}
}

// IncrementAutoSendAdSent increments the ads sent counter
func IncrementAutoSendAdSent() {
	ctx := context.Background()
	if err := database.Q().IncrementAutoSendAdSent(ctx); err != nil {
		logger.L.Warnf("Failed to increment auto-send ad sent: %v", err)
		return
	}
	
	autosendStatsLock.Lock()
	defer autosendStatsLock.Unlock()
	
	autosendStats.mu.Lock()
	autosendStats.AdsSent++
	autosendStats.AdsSentToday++
	autosendStats.AdsSentWeek++
	autosendStats.AdsSentMonth++
	autosendStats.UpdatedAt = time.Now()
	autosendStats.mu.Unlock()
}

// IncrementAutoSendAdFailed increments the ads failed counter
func IncrementAutoSendAdFailed() {
	ctx := context.Background()
	if err := database.Q().IncrementAutoSendAdFailed(ctx); err != nil {
		logger.L.Warnf("Failed to increment auto-send ad failed: %v", err)
		return
	}
	
	autosendStatsLock.Lock()
	defer autosendStatsLock.Unlock()
	
	autosendStats.mu.Lock()
	autosendStats.AdsFailed++
	autosendStats.UpdatedAt = time.Now()
	autosendStats.mu.Unlock()
}

// GetAutoSendAdStatistics returns the current auto-send ad statistics
func GetAutoSendAdStatistics() AutoSendAdStatistics {
	autosendStatsLock.RLock()
	defer autosendStatsLock.RUnlock()
	
	autosendStats.mu.RLock()
	defer autosendStats.mu.RUnlock()
	
	return AutoSendAdStatistics{
		AdsSent:      autosendStats.AdsSent,
		AdsSentToday: autosendStats.AdsSentToday,
		AdsSentWeek:  autosendStats.AdsSentWeek,
		AdsSentMonth: autosendStats.AdsSentMonth,
		AdsFailed:    autosendStats.AdsFailed,
		UpdatedAt:    autosendStats.UpdatedAt,
	}
}
