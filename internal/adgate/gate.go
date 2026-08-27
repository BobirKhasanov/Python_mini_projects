package adgate

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	ModeOncePerDay  = "once_per_day"
	ModeAfterN      = "after_n"
	ModeFirstThenN  = "first_then_n"
	EventWatchClick = "watch_click"
	EventReward     = "reward"
	unlockWindow    = 24 * time.Hour
)

func usesNCycle(mode string) bool {
	return mode == ModeAfterN || mode == ModeFirstThenN
}

var (
	rewardMu     sync.Mutex
	onRewarded   func(chatID int64)
	cleanupMu    sync.Mutex
	lastCleanup  time.Time
	cleanupEvery = time.Hour
)

func SetRewardedHandler(fn func(chatID int64)) {
	rewardMu.Lock()
	defer rewardMu.Unlock()
	onRewarded = fn
}

func notifyRewarded(chatID int64) {
	rewardMu.Lock()
	fn := onRewarded
	rewardMu.Unlock()
	if fn != nil {
		go fn(chatID)
	}
}

func MiniAppURL(token string) string {
	base := strings.TrimRight(strings.TrimSpace(config.Env.PublicMediaBaseURL), "/")
	if base == "" || token == "" {
		return ""
	}
	return base + "/ads?t=" + url.QueryEscape(token)
}

func MiniAppConfigured() bool {
	return MiniAppURL("x") != "" && strings.TrimSpace(config.Env.MonetagZoneID) != ""
}

func IsPremium(ctx context.Context, chatID int64) bool {
	until, err := database.Q().GetPremiumUntil(ctx, chatID)
	return err == nil && until.Valid && until.Time.After(time.Now())
}

// getRigaLocation returns the Riga timezone location
func getRigaLocation() *time.Location {
	loc, err := time.LoadLocation("Europe/Riga")
	if err != nil {
		logger.L.Warnf("ad gate: failed to load Riga timezone, using UTC: %v", err)
		return time.UTC
	}
	return loc
}

// checkAndResetDaily checks if the user's counters need to be reset for a new day in Riga time.
// Returns true if a reset was performed, false otherwise.
func checkAndResetDaily(ctx context.Context, chatID int64, user database.GetAdGateUserRow) bool {
	rigaLoc := getRigaLocation()
	currentDateRiga := time.Now().In(rigaLoc)
	currentDate := pgtype.Date{
		Time:  time.Date(currentDateRiga.Year(), currentDateRiga.Month(), currentDateRiga.Day(), 0, 0, 0, 0, time.UTC),
		Valid: true,
	}

	// If last_reset_date is not set or is different from current date, reset
	needsReset := !user.LastResetDate.Valid || user.LastResetDate.Time.Before(currentDate.Time)
	if needsReset {
		if err := database.Q().ResetAdGateUserDaily(ctx, database.ResetAdGateUserDailyParams{
			ChatID:        chatID,
			LastResetDate: currentDate,
		}); err != nil {
			logger.L.Warnf("ad gate: failed to reset daily counters for %d: %v", chatID, err)
			return false
		}
		logger.L.Infof("ad gate: reset daily counters for user %d (Riga date: %s)", chatID, currentDateRiga.Format("2006-01-02"))
		return true
	}
	return false
}

// ShouldBlock reports whether this private-chat user must watch an ad
// (or buy premium) before the download can continue.
func ShouldBlock(ctx context.Context, chatID int64, isPrivate bool) (bool, error) {
	if !isPrivate {
		return false, nil
	}
	if IsPremium(ctx, chatID) {
		return false, nil
	}
	settings, err := database.Q().GetAdGateSettings(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if !settings.Enabled {
		return false, nil
	}

	switch settings.Mode {
	case ModeOncePerDay:
		user, err := database.Q().GetAdGateUser(ctx, chatID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return true, nil
			}
			return false, err
		}
		// Check and reset daily counters if it's a new day in Riga timezone
		if checkAndResetDaily(ctx, chatID, user) {
			// Refetch user data after reset
			user, err = database.Q().GetAdGateUser(ctx, chatID)
			if err != nil {
				return true, nil
			}
		}
		if !user.LastAdWatchedAt.Valid {
			return true, nil
		}
		return time.Since(user.LastAdWatchedAt.Time) >= unlockWindow, nil
	case ModeAfterN:
		user, err := database.Q().GetAdGateUser(ctx, chatID)
		n := settings.FreeDownloads
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return n <= 0, nil
			}
			return false, err
		}
		// Check and reset daily counters if it's a new day in Riga timezone
		if checkAndResetDaily(ctx, chatID, user) {
			// Refetch user data after reset
			user, err = database.Q().GetAdGateUser(ctx, chatID)
			if err != nil {
				return n <= 0, nil
			}
		}
		if user.AdCredits > 0 {
			return false, nil
		}
		return user.DownloadsSinceAd >= n, nil
	case ModeFirstThenN:
		user, err := database.Q().GetAdGateUser(ctx, chatID)
		n := settings.FreeDownloads
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return true, nil
			}
			return false, err
		}
		// Check and reset daily counters if it's a new day in Riga timezone
		if checkAndResetDaily(ctx, chatID, user) {
			// Refetch user data after reset
			user, err = database.Q().GetAdGateUser(ctx, chatID)
			if err != nil {
				return true, nil
			}
		}
		if !user.LastAdWatchedAt.Valid || time.Since(user.LastAdWatchedAt.Time) >= unlockWindow {
			return true, nil
		}
		if user.AdCredits > 0 {
			return false, nil
		}
		return user.DownloadsSinceAd >= n, nil
	default:
		return false, nil
	}
}

func RecordDownload(ctx context.Context, chatID int64, isPrivate bool) {
	if !isPrivate || IsPremium(ctx, chatID) {
		return
	}
	settings, err := database.Q().GetAdGateSettings(ctx)
	if err != nil || !settings.Enabled {
		return
	}
	if usesNCycle(settings.Mode) {
		user, err := database.Q().GetAdGateUser(ctx, chatID)
		if err == nil && user.AdCredits > 0 {
			if err := database.Q().ConsumeAdGateCredit(ctx, chatID); err != nil {
				logger.L.Warnf("ad gate: failed to consume credit for %d: %v", chatID, err)
			}
			if err := database.Q().ResetDownloadsSinceAd(ctx, chatID); err != nil {
				logger.L.Warnf("ad gate: failed to reset cycle for %d: %v", chatID, err)
			}
		} else if err := database.Q().IncrementDownloadsSinceAd(ctx, chatID); err != nil {
			logger.L.Warnf("ad gate: failed to increment cycle for %d: %v", chatID, err)
		}
	}
	if err := database.Q().InsertAdGateDownload(ctx, chatID); err != nil {
		logger.L.Warnf("ad gate: failed to record download for %d: %v", chatID, err)
	}
	maybeCleanup(ctx)
}

func RecordAdWatched(ctx context.Context, chatID int64) error {
	return database.Q().UpsertAdGateUserWatched(ctx, chatID)
}

func RecordWatchClick(ctx context.Context, chatID int64, token string) {
	if err := database.Q().InsertAdGateEvent(ctx, database.InsertAdGateEventParams{
		EventType: EventWatchClick,
		ChatID:    chatID,
		Token:     token,
	}); err != nil {
		logger.L.Warnf("ad gate: failed to record watch click for %d: %v", chatID, err)
	}
}

func RecordReward(ctx context.Context, chatID int64, token string) {
	if err := database.Q().InsertAdGateEvent(ctx, database.InsertAdGateEventParams{
		EventType: EventReward,
		ChatID:    chatID,
		Token:     token,
	}); err != nil {
		logger.L.Warnf("ad gate: failed to record reward for %d: %v", chatID, err)
	}
}

func NewToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func SavePending(ctx context.Context, chatID int64, rawURL, token string, sourceMessageID, gateMessageID int64) error {
	return database.Q().UpsertAdGatePending(ctx, database.UpsertAdGatePendingParams{
		ChatID:          chatID,
		Url:             rawURL,
		Token:           token,
		SourceMessageID: sourceMessageID,
		GateMessageID:   gateMessageID,
	})
}

func GetPendingByToken(ctx context.Context, token string) (database.AdGatePending, error) {
	return database.Q().GetAdGatePendingByToken(ctx, token)
}

func GetPendingByChat(ctx context.Context, chatID int64) (database.AdGatePending, error) {
	return database.Q().GetAdGatePendingByChat(ctx, chatID)
}

func TakePending(ctx context.Context, chatID int64) (database.AdGatePending, error) {
	pending, err := database.Q().GetAdGatePendingByChat(ctx, chatID)
	if err != nil {
		return database.AdGatePending{}, err
	}
	_ = database.Q().DeleteAdGatePending(ctx, chatID)
	return pending, nil
}

func DeletePending(ctx context.Context, chatID int64) error {
	return database.Q().DeleteAdGatePending(ctx, chatID)
}

func maybeCleanup(ctx context.Context) {
	cleanupMu.Lock()
	if time.Since(lastCleanup) < cleanupEvery {
		cleanupMu.Unlock()
		return
	}
	lastCleanup = time.Now()
	cleanupMu.Unlock()
	if err := database.Q().CleanupAdGateDownloads(ctx); err != nil {
		logger.L.Warnf("ad gate: cleanup failed: %v", err)
	}
}
