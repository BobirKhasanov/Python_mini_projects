package handlers

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/govdbot/govd/internal/logger"
	"github.com/govdbot/govd/internal/util"
)

const spotdlTimeout = 120 * time.Second

// isSpotifyURL returns true if url is a Spotify track, album, or playlist link.
func isSpotifyURL(url string) bool {
	url = strings.TrimSpace(strings.ToLower(url))
	return strings.Contains(url, "open.spotify.com/track/") ||
		strings.Contains(url, "open.spotify.com/album/") ||
		strings.Contains(url, "open.spotify.com/playlist/")
}

// HandleSpotifyURL runs spotDL to download the song(s) from the Spotify URL and sends audio to the chat.
func HandleSpotifyURL(bot *gotgbot.Bot, ctx *ext.Context, spotifyURL string) error {
	chat, err := util.ChatFromContext(ctx)
	if err != nil || chat == nil {
		return err
	}
	chatID := chat.ChatID

	if err := util.SendTypingAction(bot, chatID); err != nil {
		logger.L.Debugf("SendTypingAction: %v", err)
	}

	statusMsg, err := bot.SendMessage(chatID, "⏳ Spotify orqali yuklanmoqda...", nil)
	if err != nil {
		return err
	}
	defer func() { statusMsg.Delete(bot, nil) }()

	tempDir := filepath.Join(os.TempDir(), fmt.Sprintf("spotdl_%d_%d", chatID, time.Now().UnixNano()))
	if err := os.MkdirAll(tempDir, 0755); err != nil {
		logger.L.Warnf("spotDL temp dir: %v", err)
		_, _ = bot.SendMessage(chatID, "❌ Xatolik: vaqtinchalik papka yaratib bo‘lmadi.", nil)
		return err
	}
	defer os.RemoveAll(tempDir)

	// spotdl download <url> --output "{artist} - {title}.{output-ext}" (output to tempDir)
	dlCtx, cancel := context.WithTimeout(context.Background(), spotdlTimeout)
	defer cancel()
	cmd := exec.CommandContext(dlCtx, "spotdl", "download", spotifyURL,
		"--output", filepath.Join(tempDir, "{artist} - {title}.{output-ext}"),
	)
	cmd.Dir = tempDir

	if err := cmd.Run(); err != nil {
		if dlCtx.Err() == context.DeadlineExceeded {
			_, _ = bot.SendMessage(chatID, "❌ Yuklash vaqti tugadi. Qayta urinib ko‘ring.", nil)
			return fmt.Errorf("spotdl timeout")
		}
		logger.L.Warnf("spotDL failed: %v", err)
		_, _ = bot.SendMessage(chatID, "❌ Spotify yuklab olish amalga oshmadi. Linkni tekshiring yoki keyinroq urinib ko‘ring.", nil)
		return err
	}

	// Find downloaded audio file(s)
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		_, _ = bot.SendMessage(chatID, "❌ Fayl topilmadi.", nil)
		return err
	}

	var audioFiles []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		if strings.HasSuffix(name, ".mp3") || strings.HasSuffix(name, ".m4a") || strings.HasSuffix(name, ".opus") {
			audioFiles = append(audioFiles, filepath.Join(tempDir, e.Name()))
		}
	}

	if len(audioFiles) == 0 {
		_, _ = bot.SendMessage(chatID, "❌ Audio fayl topilmadi.", nil)
		return fmt.Errorf("no audio file after spotdl")
	}

	// Send first file (or all for playlist — cap at 10 to avoid flood)
	sent := 0
	for i, path := range audioFiles {
		if sent >= 10 {
			break
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		opts := &gotgbot.SendAudioOpts{}
		_, err = bot.SendAudio(chatID, gotgbot.InputFileByReader(filepath.Base(path), f), opts)
		f.Close()
		if err != nil {
			logger.L.Warnf("SendAudio spotDL file %d: %v", i, err)
			continue
		}
		sent++
	}

	if sent == 0 {
		_, _ = bot.SendMessage(chatID, "❌ Audio yuborish amalga oshmadi.", nil)
		return fmt.Errorf("failed to send any audio")
	}

	if len(audioFiles) > 1 && sent < len(audioFiles) {
		_, _ = bot.SendMessage(chatID, fmt.Sprintf("📥 %d qo‘shiq yuborildi (jami %d ta).", sent, len(audioFiles)), nil)
	}
	return nil
}
