package music

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

// RecognizeAndSearchWithACRCloud downloads the file from fileURL, then recognizes and searches for variants.
// Called only when the user presses "Qo'shiqni yuklab olish". Returns variants to show; user picks one or more → bot downloads.
// fileURL should be a publicly accessible URL (e.g. Telegram file URL).
func RecognizeAndSearchWithACRCloud(fileURL string) ([]*SongResult, *SongResult, error) {
	tempDir := filepath.Join(os.TempDir(), fmt.Sprintf("music_recognition_%d", time.Now().UnixNano()))
	os.MkdirAll(tempDir, 0755)
	defer os.RemoveAll(tempDir)

	videoPath := filepath.Join(tempDir, "video.mp4")
	logger.L.Infof("Downloading file for music recognition: %s", fileURL)

	resp, err := http.Get(fileURL)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to download video: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("failed to download video: status %d", resp.StatusCode)
	}

	f, err := os.Create(videoPath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	_, err = io.Copy(f, resp.Body)
	f.Close()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to save video: %w", err)
	}

	return RecognizeSongAndSearch(videoPath)
}

// RecognizeSongAndSearch recognizes the song from a local file (video or audio), then searches YouTube for variants.
// Used only when the user presses "Qo'shiqni yuklab olish". Returns variants to show and the recognized song info.
func RecognizeSongAndSearch(filePath string) ([]*SongResult, *SongResult, error) {
	recognizedSong, err := RecognizeSong(filePath)
	if err != nil {
		return nil, nil, err
	}
	return searchYouTubeForRecognizedSong(recognizedSong)
}

// searchYouTubeForRecognizedSong searches YouTube for the recognized song and filters results.
func searchYouTubeForRecognizedSong(recognizedSong *RecognizedSong) ([]*SongResult, *SongResult, error) {
	var searchQuery string
	if recognizedSong.Artist != "" && recognizedSong.Title != "" {
		searchQuery = fmt.Sprintf("%s - %s", recognizedSong.Artist, recognizedSong.Title)
	} else if recognizedSong.Title != "" {
		searchQuery = recognizedSong.Title
	} else {
		searchQuery = recognizedSong.Artist
	}
	logger.L.Infof("Searching YouTube for: %s", searchQuery)

	queries := buildYouTubeSearchQueries(searchQuery)
	var (
		results []*SongResult
		err     error
	)

	for i, q := range queries {
		if i > 0 {
			logger.L.Infof("Retrying YouTube search with cleaned query: %s", q)
		}

		// Use yt-dlp to search YouTube (more reliable than HTML parsing)
		results, err = searchYouTubeWithYtDlp(q)
		if err != nil {
			logger.L.Warnf("YouTube search failed for query=%q: %v, falling back to HTML parsing", q, err)
			// Fallback to HTML parsing
			results, err = searchYouTube(q)
			if err != nil {
				logger.L.Warnf("HTML fallback search failed for query=%q: %v", q, err)
				continue
			}
		}
		if len(results) > 0 {
			break
		}
	}
	if err != nil && len(results) == 0 {
		return nil, nil, fmt.Errorf("failed to search YouTube: %w", err)
	}

	// Create recognized song result
	recognizedResult := &SongResult{
		Title:    recognizedSong.Title,
		Artist:   recognizedSong.Artist,
		Duration: FormatDuration(recognizedSong.Duration),
		URL:      "", // Recognition APIs don't provide direct URL
		Source:   recognizedSong.Source, // Use actual source (acrcloud or audd)
	}

	// Filter out hour loops and unrelated results
	// Keep a copy of original results so we can fall back if filtering is too strict.
	originalResults := results
	filteredResults := make([]*SongResult, 0, len(results))
	recognizedTitleLower := strings.ToLower(recognizedSong.Title)
	recognizedArtistLower := strings.ToLower(recognizedSong.Artist)
	
	for _, result := range results {
		titleLower := strings.ToLower(result.Title)
		artistLower := strings.ToLower(result.Artist)
		combinedLower := strings.ToLower(result.Artist + " " + result.Title)
		
		// Skip hour loops in title or artist
		if strings.Contains(titleLower, "hour loop") || 
		   strings.Contains(artistLower, "hour loop") ||
		   strings.Contains(combinedLower, "1 hour loop") ||
		   strings.Contains(combinedLower, "2 hour loop") ||
		   strings.Contains(combinedLower, "3 hour loop") ||
		   strings.Contains(combinedLower, "1h loop") ||
		   strings.Contains(combinedLower, "2h loop") ||
		   strings.Contains(combinedLower, "3h loop") {
			continue
		}
		
		// Filter out results that don't contain key words from recognized song
		// Check if title or artist contains significant words from recognized song
		if recognizedTitleLower != "" && recognizedArtistLower != "" {
			// Extract key words from recognized title (ignore common words)
			titleWords := extractKeywords(recognizedTitleLower)
			artistWords := extractKeywords(recognizedArtistLower)
			
			// Check if result matches at least one key word from title or artist
			matchesTitle := false
			matchesArtist := false
			
			if len(titleWords) > 0 {
				for _, word := range titleWords {
					if strings.Contains(titleLower, word) || strings.Contains(artistLower, word) {
						matchesTitle = true
						break
					}
				}
			}
			
			if len(artistWords) > 0 {
				for _, word := range artistWords {
					if strings.Contains(titleLower, word) || strings.Contains(artistLower, word) {
						matchesArtist = true
						break
					}
				}
			}
			
			// Include if matches title or artist keywords (be lenient to allow covers/remixes)
			if len(titleWords) > 0 && !matchesTitle && len(artistWords) > 0 && !matchesArtist {
				// Skip if doesn't match any keywords at all
				continue
			}
		}
		
		filteredResults = append(filteredResults, result)
	}
	results = filteredResults

	// If filters remove everything, fall back to unfiltered search results.
	// This prevents false "no variants found" when recognition metadata is noisy
	// (e.g. slowed/reverb edits, title punctuation differences).
	if len(results) == 0 && len(originalResults) > 0 {
		results = originalResults
	}

	// Limit results to 5
	if len(results) > 5 {
		results = results[:5]
	}

	logger.L.Infof("Found %d YouTube variants for recognized song", len(results))

	return results, recognizedResult, nil
}

func buildYouTubeSearchQueries(query string) []string {
	clean := strings.TrimSpace(query)
	if clean == "" {
		return []string{query}
	}

	queries := []string{clean}

	// Remove parenthesized tags such as "(Slowed+Reverb)".
	reParen := regexp.MustCompile(`\s*\([^)]*\)`)
	noParen := strings.TrimSpace(reParen.ReplaceAllString(clean, ""))
	if noParen != "" && noParen != clean {
		queries = append(queries, noParen)
	}

	// Remove common remix/edit tokens that often hurt exact-match search.
	reNoise := regexp.MustCompile(`(?i)\b(slowed|reverb|sped up|nightcore|bass boosted|remix|edit)\b`)
	noNoise := strings.TrimSpace(reNoise.ReplaceAllString(noParen, ""))
	noNoise = strings.Join(strings.Fields(noNoise), " ")
	if noNoise != "" && noNoise != clean && noNoise != noParen {
		queries = append(queries, noNoise)
	}

	return queries
}

// buildYtDlpArgs builds yt-dlp command arguments with options to bypass bot detection.
// Search uses the web client only — mweb does not support ytsearch5: queries.
// OAuth2 token is preferred over cookies when YOUTUBE_OAUTH2_CACHE_DIR is set.
func buildYtDlpArgs(baseArgs ...string) []string {
	args := make([]string, 0, len(baseArgs)+10)

	args = append(args, "--extractor-args", "youtube:player_client=web")

	// Add JavaScript runtime support (try node first, then deno)
	if _, err := exec.LookPath("node"); err == nil {
		args = append(args, "--js-runtimes", "node")
	} else if _, err := exec.LookPath("deno"); err == nil {
		args = append(args, "--js-runtimes", "deno")
	}

	// Use a desktop Chrome UA matching the web client.
	args = append(args, "--user-agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")

	// Add referer to make requests look more legitimate
	args = append(args, "--add-header", "Referer:https://www.youtube.com/")

	if config.Env.YouTubeOAuth2CacheDir != "" {
		args = append(args,
			"--username", "oauth2",
			"--password", "",
			"--cache-dir", config.Env.YouTubeOAuth2CacheDir,
		)
	} else if config.Env.YouTubeCookiesPath != "" {
		args = append(args, "--cookies", config.Env.YouTubeCookiesPath)
	}

	// Add base arguments
	args = append(args, baseArgs...)

	return args
}

// searchYouTubeWithYtDlp searches YouTube using yt-dlp
func searchYouTubeWithYtDlp(query string) ([]*SongResult, error) {
	// Use yt-dlp to search and get video info
	// yt-dlp --flat-playlist --print "%(id)s|%(title)s|%(duration)s" "ytsearch5:query"
	searchQuery := fmt.Sprintf("ytsearch5:%s", query)
	cmd := exec.Command("yt-dlp",
		buildYtDlpArgs(
			"--flat-playlist",
			"--print", "%(id)s|%(title)s|%(duration)s",
			searchQuery,
		)...,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("yt-dlp search failed: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	results := make([]*SongResult, 0, len(lines))

	for _, line := range lines {
		parts := strings.Split(line, "|")
		if len(parts) < 2 {
			continue
		}

		videoID := parts[0]
		title := parts[1]
		duration := ""
		if len(parts) >= 3 && parts[2] != "NA" && parts[2] != "" {
			// yt-dlp returns duration in seconds (may be float like "237.0" or int like "237")
			// Parse as float first, then convert to int seconds
			if secondsFloat, err := strconv.ParseFloat(parts[2], 64); err == nil {
				seconds := int(secondsFloat)
				duration = FormatDuration(seconds)
			} else {
				// If parsing fails, try as integer
				if seconds, err := strconv.Atoi(parts[2]); err == nil {
					duration = FormatDuration(seconds)
				} else {
					// If already in MM:SS format, use as-is
					duration = parts[2]
				}
			}
		}

		// Skip hour loops (e.g., "1 Hour Loop", "2 Hour Loop", etc.)
		titleLower := strings.ToLower(title)
		if strings.Contains(titleLower, "hour loop") || 
		   strings.Contains(titleLower, "1h loop") || 
		   strings.Contains(titleLower, "2h loop") ||
		   strings.Contains(titleLower, "3h loop") {
			continue
		}

		// Parse title to extract artist and song name
		artist := ""
		songTitle := title
		if strings.Contains(title, " - ") {
			titleParts := strings.SplitN(title, " - ", 2)
			if len(titleParts) == 2 {
				artist = strings.TrimSpace(titleParts[0])
				songTitle = strings.TrimSpace(titleParts[1])
			}
		}

		results = append(results, &SongResult{
			Title:    songTitle,
			Artist:   artist,
			Duration: duration,
			URL:      fmt.Sprintf("https://www.youtube.com/watch?v=%s", videoID),
			Source:   "youtube",
		})
	}

	return results, nil
}

// extractKeywords extracts significant words from a string (removes common words)
func extractKeywords(text string) []string {
	// Common words to ignore
	commonWords := map[string]bool{
		"the": true, "a": true, "an": true, "and": true, "or": true, "but": true,
		"in": true, "on": true, "at": true, "to": true, "for": true, "of": true,
		"with": true, "by": true, "from": true, "as": true, "is": true, "are": true,
	}
	
	// Split by spaces and non-alphanumeric characters
	words := make([]string, 0)
	currentWord := ""
	for _, char := range text {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') {
			currentWord += string(char)
		} else {
			if len(currentWord) > 2 && !commonWords[currentWord] {
				words = append(words, currentWord)
			}
			currentWord = ""
		}
	}
	if len(currentWord) > 2 && !commonWords[currentWord] {
		words = append(words, currentWord)
	}
	
	// Limit to first 3-4 most significant words
	if len(words) > 4 {
		words = words[:4]
	}
	
	return words
}

