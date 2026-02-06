package youtube

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/govdbot/govd/internal/database"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/models"
	"github.com/govdbot/govd/internal/util"
)

// YtDlpFormat represents a format from yt-dlp JSON output
type YtDlpFormat struct {
	FormatID     string `json:"format_id"`
	Ext          string `json:"ext"`
	Width        int    `json:"width,omitempty"`
	Height       int    `json:"height,omitempty"`
	FPS          int    `json:"fps,omitempty"`
	VCodec       string `json:"vcodec,omitempty"`
	ACodec       string `json:"acodec,omitempty"`
	Filesize     int64  `json:"filesize,omitempty"`
	FilesizeApprox int64 `json:"filesize_approx,omitempty"`
	Bitrate      int    `json:"tbr,omitempty"`
	VBR          float64 `json:"vbr,omitempty"`
	ABR          float64 `json:"abr,omitempty"`
	Format       string `json:"format"`
	URL          string `json:"url,omitempty"`
}

// YtDlpInfo represents video info from yt-dlp JSON output
type YtDlpInfo struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Duration    float64       `json:"duration"`
	Uploader    string        `json:"uploader"`
	Thumbnail   string        `json:"thumbnail,omitempty"`
	Formats     []YtDlpFormat `json:"formats"`
	WebpageURL  string        `json:"webpage_url"`
}

// buildYtDlpArgs builds yt-dlp command arguments with options to bypass bot detection
func buildYtDlpArgs(playerClient string, baseArgs ...string) []string {
	args := make([]string, 0, len(baseArgs)+10)
	
	// Use specified player client to bypass bot detection
	if playerClient != "" {
		args = append(args, "--extractor-args", fmt.Sprintf("youtube:player_client=%s", playerClient))
	}
	
	// Add JavaScript runtime support (try node first, then deno)
	// Check if node is available
	if _, err := exec.LookPath("node"); err == nil {
		args = append(args, "--js-runtimes", "node")
		logger.L.Debugf("[youtube] Using node as JavaScript runtime")
	} else if _, err := exec.LookPath("deno"); err == nil {
		args = append(args, "--js-runtimes", "deno")
		logger.L.Debugf("[youtube] Using deno as JavaScript runtime")
	}
	
	// Use a modern browser user agent to appear more legitimate
	args = append(args, "--user-agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	
	// Add referer to make requests look more legitimate
	args = append(args, "--add-header", "Referer:https://www.youtube.com/")
	
	// Add base arguments
	args = append(args, baseArgs...)
	
	return args
}

// GetVideoFromYtDlp uses yt-dlp to get YouTube video information and formats
// Tries multiple player clients as fallback if one fails
func GetVideoFromYtDlp(ctx *models.ExtractorContext) (*models.Media, error) {
	videoURL := ctx.ContentURL

	logger.L.Infof("[youtube] Using yt-dlp to get video info for: %s", videoURL)

	// Try multiple player clients in order of reliability
	// YouTube is actively blocking bots, so we need to try different clients
	playerClients := []string{
		"android",      // Mobile app client (most reliable)
		"ios",          // iOS app client
		"android_embedded", // Android embedded player
		"web",          // Web client (fallback)
		"mweb",         // Mobile web
	}

	var lastErr error
	for _, client := range playerClients {
		logger.L.Debugf("[youtube] Trying player client: %s", client)
		
		// Use yt-dlp to get video information as JSON
		cmd := exec.Command("yt-dlp",
			buildYtDlpArgs(client,
				"--dump-json",
				"--no-playlist",
				"--no-warnings",
				videoURL,
			)...,
		)

		output, err := cmd.CombinedOutput()
		if err != nil {
			// Check if it's a bot detection error
			outputStr := string(output)
			if strings.Contains(outputStr, "Sign in to confirm you're not a bot") ||
				strings.Contains(outputStr, "bot") {
				logger.L.Debugf("[youtube] Player client %s blocked by YouTube, trying next...", client)
				lastErr = fmt.Errorf("yt-dlp failed with client %s: %w, output: %s", client, err, outputStr)
				continue
			}
			// Other errors, return immediately
			return nil, fmt.Errorf("yt-dlp failed: %w, output: %s", err, outputStr)
		}

		var info YtDlpInfo
		if err := json.Unmarshal(output, &info); err != nil {
			lastErr = fmt.Errorf("failed to parse yt-dlp JSON: %w", err)
			continue
		}

		if info.ID == "" {
			lastErr = fmt.Errorf("invalid video info from yt-dlp")
			continue
		}

		// Check for age restriction
		if strings.Contains(strings.ToLower(info.Title), "inappropriate") {
			return nil, util.ErrAgeRestricted
		}

		// Parse formats and create MediaFormat objects
		formats := parseYtDlpFormats(&info, videoURL)
		if len(formats) == 0 {
			lastErr = fmt.Errorf("no formats found")
			continue
		}

		media := ctx.NewMedia()
		item := media.NewItem()
		item.AddFormats(formats...)

		// Set caption if available
		if info.Title != "" {
			caption := info.Title
			if info.Uploader != "" {
				caption = fmt.Sprintf("%s\n\n👤 %s", caption, info.Uploader)
			}
			media.SetCaption(caption)
		}

		logger.L.Infof("[youtube] Successfully parsed %d formats using yt-dlp with client: %s", len(formats), client)

		return media, nil
	}

	// All player clients failed
	return nil, fmt.Errorf("all player clients failed, last error: %w", lastErr)
}

// parseYtDlpFormats converts yt-dlp formats to MediaFormat objects
func parseYtDlpFormats(info *YtDlpInfo, videoURL string) []*models.MediaFormat {
	formats := make([]*models.MediaFormat, 0)

	for _, f := range info.Formats {
		// Skip formats without video or audio codec (usually metadata formats)
		if f.VCodec == "none" && f.ACodec == "none" {
			continue
		}

		// Skip formats with very low quality or broken formats
		if f.FormatID == "" {
			continue
		}

		mediaType := database.MediaTypeVideo
		videoCodec := parseCodec(f.VCodec)
		audioCodec := parseCodec(f.ACodec)

		// Determine media type
		if f.VCodec == "none" || f.VCodec == "" {
			mediaType = database.MediaTypeAudio
		}

		// Get file size
		fileSize := f.Filesize
		if fileSize == 0 {
			fileSize = f.FilesizeApprox
		}

		// Calculate bitrate
		bitrate := int64(f.Bitrate * 1000) // Convert kbps to bps
		if bitrate == 0 {
			if f.VBR > 0 && f.ABR > 0 {
				bitrate = int64((f.VBR + f.ABR) * 1000)
			} else if f.VBR > 0 {
				bitrate = int64(f.VBR * 1000)
			} else if f.ABR > 0 {
				bitrate = int64(f.ABR * 1000)
			}
		}

		// Create format URL - we'll use a special scheme that indicates yt-dlp download
		// Format: "ytdlp://video_url|format_id" (using | as separator to avoid issues with : in URLs)
		formatURL := fmt.Sprintf("ytdlp://%s|%s", videoURL, f.FormatID)

		mediaFormat := &models.MediaFormat{
			FormatID:   f.FormatID,
			Type:       mediaType,
			VideoCodec: videoCodec,
			AudioCodec: audioCodec,
			Width:      int32(f.Width),
			Height:     int32(f.Height),
			Bitrate:    bitrate,
			Duration:   int32(info.Duration),
			FileSize:   fileSize,
			Title:      info.Title,
			Artist:     info.Uploader,
			URL:        []string{formatURL},
			DownloadSettings: &models.DownloadSettings{
				ChunkSize: 10 * 1024 * 1024, // 10 MB
			},
		}

		// Add thumbnail if available
		if info.Thumbnail != "" {
			mediaFormat.ThumbnailURL = []string{info.Thumbnail}
		}

		formats = append(formats, mediaFormat)
	}

	return formats
}

// parseCodec converts yt-dlp codec string to database codec type
func parseCodec(codec string) database.MediaCodec {
	if codec == "none" || codec == "" {
		return ""
	}

	codecLower := strings.ToLower(codec)

	switch {
	case strings.Contains(codecLower, "avc") || strings.Contains(codecLower, "h.264") || strings.Contains(codecLower, "h264"):
		return database.MediaCodecAvc
	case strings.Contains(codecLower, "hevc") || strings.Contains(codecLower, "h.265") || strings.Contains(codecLower, "h265"):
		return database.MediaCodecHevc
	case strings.Contains(codecLower, "vp9"):
		return database.MediaCodecVp9
	case strings.Contains(codecLower, "vp8"):
		return database.MediaCodecVp8
	case strings.Contains(codecLower, "aac"):
		return database.MediaCodecAac
	case strings.Contains(codecLower, "mp3"):
		return database.MediaCodecMp3
	case strings.Contains(codecLower, "opus"):
		return database.MediaCodecOpus
	case strings.Contains(codecLower, "vorbis"):
		return database.MediaCodecVorbis
	case strings.Contains(codecLower, "flac"):
		return database.MediaCodecFlac
	default:
		return database.MediaCodecAvc // Default fallback
	}
}

// DownloadYtDlpFormat downloads a video using yt-dlp for a specific format
func DownloadYtDlpFormat(videoURL, formatID, outputPath string) error {
	logger.L.Infof("[youtube] Downloading format %s from %s to %s", formatID, videoURL, outputPath)

	// Ensure output directory exists
	outputDir := filepath.Dir(outputPath)
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// Use yt-dlp to download the specific format
	// Try android client first (most reliable), fallback to ios if needed
	playerClients := []string{"android", "ios", "web"}
	var lastErr error
	
	for _, client := range playerClients {
		logger.L.Debugf("[youtube] Downloading with player client: %s", client)
		cmd := exec.Command("yt-dlp",
			buildYtDlpArgs(client,
				"-f", formatID,
				"--no-playlist",
				"--no-warnings",
				"--embed-metadata",
				"-o", outputPath,
				videoURL,
			)...,
		)

		output, err := cmd.CombinedOutput()
		if err != nil {
			outputStr := string(output)
			if strings.Contains(outputStr, "Sign in to confirm you're not a bot") ||
				strings.Contains(outputStr, "bot") {
				logger.L.Debugf("[youtube] Player client %s blocked, trying next...", client)
				lastErr = fmt.Errorf("yt-dlp download failed with client %s: %w, output: %s", client, err, outputStr)
				continue
			}
			return fmt.Errorf("yt-dlp download failed: %w, output: %s", err, outputStr)
		}
		
		// Success
		return nil
	}
	
	return fmt.Errorf("all player clients failed for download, last error: %w", lastErr)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("yt-dlp download failed: %w, output: %s", err, string(output))
	}

	return nil
}

// ParseYtDlpURL parses a ytdlp:// URL and returns video URL and format ID
func ParseYtDlpURL(url string) (videoURL, formatID string, err error) {
	if !strings.HasPrefix(url, "ytdlp://") {
		return "", "", fmt.Errorf("not a ytdlp URL: %s", url)
	}

	// Format: ytdlp://video_url|format_id
	rest := strings.TrimPrefix(url, "ytdlp://")
	lastPipe := strings.LastIndex(rest, "|")
	if lastPipe == -1 {
		return "", "", fmt.Errorf("invalid ytdlp URL format (missing | separator): %s", url)
	}

	videoURL = rest[:lastPipe]
	formatID = rest[lastPipe+1:]

	return videoURL, formatID, nil
}

