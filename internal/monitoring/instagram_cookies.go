package monitoring

import (
	"bufio"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

const (
	// Alert when cookies expire in less than this duration
	cookieExpiryWarningThreshold = 7 * 24 * time.Hour // 7 days
)

// InstagramCookie represents a parsed Instagram cookie
type InstagramCookie struct {
	Domain  string
	Name    string
	Value   string
	Expires int64
}

// CheckInstagramCookieExpiry checks if Instagram cookies are about to expire
// and returns a warning message if they are
func CheckInstagramCookieExpiry() (expiresIn time.Duration, warning string, err error) {
	if config.Env.InstagramCookies == "" {
		return 0, "", fmt.Errorf("no Instagram cookies configured")
	}

	cookies, err := parseNetscapeCookies(config.Env.InstagramCookies)
	if err != nil {
		return 0, "", fmt.Errorf("failed to parse cookies: %w", err)
	}

	// Find the sessionid cookie (most important)
	var sessionCookie *InstagramCookie
	for _, cookie := range cookies {
		if cookie.Name == "sessionid" {
			sessionCookie = &cookie
			break
		}
	}

	if sessionCookie == nil {
		return 0, "", fmt.Errorf("sessionid cookie not found")
	}

	// Check if session cookie is about to expire
	if sessionCookie.Expires == 0 {
		// Session cookie (expires when browser closes) - treat as valid
		return time.Hour * 24 * 365, "", nil
	}

	expiryTime := time.Unix(sessionCookie.Expires, 0)
	expiresIn = time.Until(expiryTime)

	if expiresIn < 0 {
		warning = fmt.Sprintf("⚠️ Instagram cookies EXPIRED %v ago!\n\nPlease update INSTAGRAM_COOKIES in Railway.", -expiresIn.Round(time.Hour))
		return expiresIn, warning, nil
	}

	if expiresIn < cookieExpiryWarningThreshold {
		warning = fmt.Sprintf("⚠️ Instagram cookies will expire in %v\n\nPlease update INSTAGRAM_COOKIES in Railway soon.", expiresIn.Round(time.Hour))
		return expiresIn, warning, nil
	}

	return expiresIn, "", nil
}

// LogCookieStatus logs the Instagram cookie status on startup
func LogCookieStatus() {
	expiresIn, warning, err := CheckInstagramCookieExpiry()
	
	if err != nil {
		logger.L.Warnf("Instagram cookie check failed: %v", err)
		return
	}

	if warning != "" {
		logger.L.Warnf("Instagram cookies: %s", strings.ReplaceAll(warning, "\n", " "))
	} else {
		logger.L.Infof("Instagram cookies valid for %v", expiresIn.Round(time.Hour*24))
	}
}

// SendCookieExpiryAlert sends a Telegram alert to admins if cookies are about to expire
func SendCookieExpiryAlert(bot *gotgbot.Bot, adminIDs []int64) {
	expiresIn, warning, err := CheckInstagramCookieExpiry()
	
	if err != nil {
		logger.L.Debugf("Cookie check skipped: %v", err)
		return
	}

	if warning == "" {
		logger.L.Debugf("Instagram cookies valid for %v, no alert needed", expiresIn.Round(time.Hour*24))
		return
	}

	// Send alert to all admins
	for _, adminID := range adminIDs {
		_, err := bot.SendMessage(adminID, warning, &gotgbot.SendMessageOpts{
			ParseMode: "HTML",
		})
		if err != nil {
			logger.L.Warnf("Failed to send cookie expiry alert to admin %d: %v", adminID, err)
		} else {
			logger.L.Infof("Sent cookie expiry alert to admin %d", adminID)
		}
	}
}

// parseNetscapeCookies parses Netscape format cookies
func parseNetscapeCookies(cookieContent string) ([]InstagramCookie, error) {
	var cookies []InstagramCookie
	scanner := bufio.NewScanner(strings.NewReader(cookieContent))

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		
		// Skip comments and empty lines
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Parse Netscape cookie format:
		// domain flag path secure expiration name value
		fields := strings.Split(line, "\t")
		if len(fields) < 7 {
			continue
		}

		expires, err := strconv.ParseInt(fields[4], 10, 64)
		if err != nil {
			// Invalid expiration, skip
			continue
		}

		cookie := InstagramCookie{
			Domain:  fields[0],
			Name:    fields[5],
			Value:   fields[6],
			Expires: expires,
		}

		cookies = append(cookies, cookie)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading cookies: %w", err)
	}

	return cookies, nil
}

// StartCookieMonitoring starts a background goroutine that checks cookie expiry daily
func StartCookieMonitoring(ctx context.Context, bot *gotgbot.Bot, adminIDs []int64) {
	go func() {
		// Check immediately on startup
		SendCookieExpiryAlert(bot, adminIDs)

		// Then check every 24 hours
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				SendCookieExpiryAlert(bot, adminIDs)
			}
		}
	}()
}
