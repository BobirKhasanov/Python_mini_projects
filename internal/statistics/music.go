package statistics

import (
	"context"
	"sync"
	"time"

	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
)

var (
	musicStats     *MusicStatistics
	musicStatsLock sync.RWMutex
	statsUpdateCh chan struct{}
)

type MusicStatistics struct {
	AnalyzeSongPresses     int64
	SongRecognitionSuccess int64
	SongRecognitionFailed  int64
	SongsDownloaded        int64
	CaptionButtonPresses   int64
	UpdatedAt              time.Time
	mu                     sync.RWMutex
}

// InitMusicStatistics initializes the music statistics system
func InitMusicStatistics() {
	musicStats = &MusicStatistics{}
	statsUpdateCh = make(chan struct{}, 1)
	
	// Load initial stats from database
	loadMusicStats()
	
	// Start background goroutine to update stats every second
	go updateStatsLoop()
	
	// Start daily reset scheduler (resets at midnight)
	go dailyResetScheduler()
}

// loadMusicStats loads statistics from database
func loadMusicStats() {
	ctx := context.Background()
	stats, err := database.Q().GetMusicStatistics(ctx)
	if err != nil {
		logger.L.Warnf("Failed to load music statistics: %v", err)
		return
	}
	
	musicStatsLock.Lock()
	defer musicStatsLock.Unlock()
	
	musicStats.mu.Lock()
	defer musicStats.mu.Unlock()
	
	musicStats.AnalyzeSongPresses = stats.AnalyzeSongPresses
	musicStats.SongRecognitionSuccess = stats.SongRecognitionSuccess
	musicStats.SongRecognitionFailed = stats.SongRecognitionFailed
	musicStats.SongsDownloaded = stats.SongsDownloaded
	musicStats.CaptionButtonPresses = stats.CaptionButtonPresses
	if stats.UpdatedAt.Valid {
		musicStats.UpdatedAt = stats.UpdatedAt.Time
	}
}

// updateStatsLoop updates stats from database every second
func updateStatsLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	
	for range ticker.C {
		loadMusicStats()
		// Signal that stats were updated
		select {
		case statsUpdateCh <- struct{}{}:
		default:
		}
	}
}

// IncrementAnalyzeSongPresses increments the analyze song presses counter
func IncrementAnalyzeSongPresses() {
	ctx := context.Background()
	if err := database.Q().IncrementAnalyzeSongPresses(ctx); err != nil {
		logger.L.Warnf("Failed to increment analyze song presses: %v", err)
		return
	}
	
	musicStatsLock.Lock()
	defer musicStatsLock.Unlock()
	
	musicStats.mu.Lock()
	musicStats.AnalyzeSongPresses++
	musicStats.UpdatedAt = time.Now()
	musicStats.mu.Unlock()
}

// IncrementSongRecognitionSuccess increments the successful recognition counter
func IncrementSongRecognitionSuccess() {
	ctx := context.Background()
	if err := database.Q().IncrementSongRecognitionSuccess(ctx); err != nil {
		logger.L.Warnf("Failed to increment song recognition success: %v", err)
		return
	}
	
	musicStatsLock.Lock()
	defer musicStatsLock.Unlock()
	
	musicStats.mu.Lock()
	musicStats.SongRecognitionSuccess++
	musicStats.UpdatedAt = time.Now()
	musicStats.mu.Unlock()
}

// IncrementSongRecognitionFailed increments the failed recognition counter
func IncrementSongRecognitionFailed() {
	ctx := context.Background()
	if err := database.Q().IncrementSongRecognitionFailed(ctx); err != nil {
		logger.L.Warnf("Failed to increment song recognition failed: %v", err)
		return
	}
	
	musicStatsLock.Lock()
	defer musicStatsLock.Unlock()
	
	musicStats.mu.Lock()
	musicStats.SongRecognitionFailed++
	musicStats.UpdatedAt = time.Now()
	musicStats.mu.Unlock()
}

// IncrementSongsDownloaded increments the songs downloaded counter
func IncrementSongsDownloaded() {
	ctx := context.Background()
	if err := database.Q().IncrementSongsDownloaded(ctx); err != nil {
		logger.L.Warnf("Failed to increment songs downloaded: %v", err)
		return
	}
	
	musicStatsLock.Lock()
	defer musicStatsLock.Unlock()
	
	musicStats.mu.Lock()
	musicStats.SongsDownloaded++
	musicStats.UpdatedAt = time.Now()
	musicStats.mu.Unlock()
}

// GetMusicStatistics returns the current music statistics
func GetMusicStatistics() MusicStatistics {
	musicStatsLock.RLock()
	defer musicStatsLock.RUnlock()
	
	musicStats.mu.RLock()
	defer musicStats.mu.RUnlock()
	
	return MusicStatistics{
		AnalyzeSongPresses:     musicStats.AnalyzeSongPresses,
		SongRecognitionSuccess: musicStats.SongRecognitionSuccess,
		SongRecognitionFailed:  musicStats.SongRecognitionFailed,
		SongsDownloaded:        musicStats.SongsDownloaded,
		CaptionButtonPresses:   musicStats.CaptionButtonPresses,
		UpdatedAt:              musicStats.UpdatedAt,
	}
}

// StatsUpdateChannel returns a channel that receives updates when stats change
func StatsUpdateChannel() <-chan struct{} {
	return statsUpdateCh
}

// IncrementCaptionButtonPresses increments the caption button presses counter
func IncrementCaptionButtonPresses(ctx context.Context) {
	if err := database.Q().IncrementCaptionButtonPresses(ctx); err != nil {
		logger.L.Warnf("Failed to increment caption button presses: %v", err)
		return
	}
	
	musicStatsLock.Lock()
	defer musicStatsLock.Unlock()
	
	musicStats.mu.Lock()
	musicStats.CaptionButtonPresses++
	musicStats.UpdatedAt = time.Now()
	musicStats.mu.Unlock()
}

// dailyResetScheduler resets statistics daily at midnight Latvian (Europe/Riga) time
func dailyResetScheduler() {
	rigaLocation, err := time.LoadLocation("Europe/Riga")
	if err != nil {
		logger.L.Warnf("Failed to load Europe/Riga timezone for music stats reset, using UTC: %v", err)
		rigaLocation = time.UTC
	}
	for {
		now := time.Now()
		nowInRiga := now.In(rigaLocation)
		// Next midnight in Riga
		nextMidnight := time.Date(nowInRiga.Year(), nowInRiga.Month(), nowInRiga.Day()+1, 0, 0, 0, 0, rigaLocation)
		durationUntilMidnight := nextMidnight.Sub(now)
		if durationUntilMidnight <= 0 {
			durationUntilMidnight += 24 * time.Hour
		}
		logger.L.Infof("Music statistics will reset at midnight Riga (in %v)", durationUntilMidnight)
		
		// Wait until midnight
		time.Sleep(durationUntilMidnight)
		
		// Reset statistics
		ctx := context.Background()
		if err := database.Q().ResetMusicStatistics(ctx); err != nil {
			logger.L.Errorf("Failed to reset music statistics: %v", err)
		} else {
			logger.L.Infof("Music statistics reset at midnight (Riga)")
			
			// Reload stats after reset
			loadMusicStats()
			
			// Signal update
			select {
			case statsUpdateCh <- struct{}{}:
			default:
			}
		}
	}
}
