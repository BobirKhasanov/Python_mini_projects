package publicmedia

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/govdbot/govd/internal/adgate"
	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

type mediaEntry struct {
	Path      string
	ExpiresAt time.Time
}

type proxyEntry struct {
	RemoteURL string
	Title     string
	Artist    string
	ExpiresAt time.Time
}

// streamEntry holds a source page URL (e.g. YouTube watch URL) that is resolved
// on-demand via yt-dlp -g when Telegram CDN actually pulls the bytes.
type streamEntry struct {
	SourceURL string
	ExpiresAt time.Time
}

var (
	mu      sync.RWMutex
	entries = make(map[string]mediaEntry)

	proxyMu      sync.RWMutex
	proxyEntries = make(map[string]proxyEntry)

	streamMu      sync.RWMutex
	streamEntries = make(map[string]streamEntry)

	baseDir = filepath.Join(os.TempDir(), "bot_public_audio")
	started bool
	startMu sync.Mutex
)

func Start() {
	startMu.Lock()
	defer startMu.Unlock()
	if started {
		return
	}
	if strings.TrimSpace(config.Env.PublicMediaBaseURL) == "" {
		return
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		logger.L.Warnf("public media: failed to create base dir: %v", err)
		return
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/media/audio/", serveAudio)
	mux.HandleFunc("/media/stream/", serveProxy)
	mux.HandleFunc("/media/ytstream/", serveYtStream)
	adgate.RegisterRoutes(mux)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	go cleanupLoop()
	go func() {
		addr := fmt.Sprintf("0.0.0.0:%d", config.Env.PublicMediaPort)
		logger.L.Infof("public media server listening on %s", addr)
		if err := http.ListenAndServe(addr, mux); err != nil {
			logger.L.Warnf("public media server stopped: %v", err)
		}
	}()
	started = true
}

// PublishFile copies srcPath into the public media dir and returns a URL
// that Telegram can fetch. TTL is config.Env.PublicMediaTTL.
func PublishFile(srcPath string) (string, error) {
	if strings.TrimSpace(config.Env.PublicMediaBaseURL) == "" {
		return "", fmt.Errorf("PUBLIC_MEDIA_BASE_URL is not configured")
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return "", err
	}
	id, err := randomID()
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(srcPath))
	if ext == "" {
		ext = ".m4a"
	}
	dstName := id + ext
	dstPath := filepath.Join(baseDir, dstName)
	if err := copyFile(srcPath, dstPath); err != nil {
		return "", err
	}
	exp := time.Now().Add(config.Env.PublicMediaTTL)
	mu.Lock()
	entries[id] = mediaEntry{Path: dstPath, ExpiresAt: exp}
	mu.Unlock()

	base := strings.TrimRight(config.Env.PublicMediaBaseURL, "/")
	return fmt.Sprintf("%s/media/audio/%s", base, dstName), nil
}

// PublishProxy registers a remote CDN URL behind a short-lived proxy URL.
// Use this for non-YouTube CDN URLs that Telegram can fetch server-to-server.
// title/artist, if non-empty, are embedded as a real ID3v2 tag at the start
// of the streamed response — this is more reliable than relying on
// sendAudio's title/performer params alone, since some source files
// (remixes, slowed/reverb reuploads, etc.) carry missing or wrong embedded
// tags, and Telegram's display can be influenced by what's actually in the
// file's own metadata.
func PublishProxy(remoteURL, title, artist string) (string, error) {
	if strings.TrimSpace(config.Env.PublicMediaBaseURL) == "" {
		return "", fmt.Errorf("PUBLIC_MEDIA_BASE_URL not configured")
	}
	id, err := randomID()
	if err != nil {
		return "", err
	}
	proxyMu.Lock()
	proxyEntries[id] = proxyEntry{
		RemoteURL: remoteURL,
		Title:     title,
		Artist:    artist,
		ExpiresAt: time.Now().Add(5 * time.Minute),
	}
	proxyMu.Unlock()

	base := strings.TrimRight(config.Env.PublicMediaBaseURL, "/")
	return fmt.Sprintf("%s/media/stream/%s", base, id), nil
}

// PublishYtStream registers a source page URL (e.g. YouTube watch URL) and
// returns a proxy URL. When Telegram fetches the URL, the handler resolves a
// fresh CDN URL via yt-dlp -g, buffers the audio in RAM, and serves it with
// a known Content-Length — which Telegram requires for sendAudio by URL.
func PublishYtStream(sourceURL string, ttl time.Duration) (string, error) {
	if strings.TrimSpace(config.Env.PublicMediaBaseURL) == "" {
		return "", fmt.Errorf("PUBLIC_MEDIA_BASE_URL not configured")
	}
	id, err := randomID()
	if err != nil {
		return "", err
	}
	streamMu.Lock()
	streamEntries[id] = streamEntry{
		SourceURL: sourceURL,
		ExpiresAt: time.Now().Add(ttl),
	}
	streamMu.Unlock()

	base := strings.TrimRight(config.Env.PublicMediaBaseURL, "/")
	return fmt.Sprintf("%s/media/ytstream/%s", base, id), nil
}

// serveAudio serves a previously published local audio file.
func serveAudio(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/media/audio/")
	if name == "" || strings.Contains(name, "/") {
		http.NotFound(w, r)
		return
	}
	id := strings.SplitN(name, ".", 2)[0]
	if id == "" {
		http.NotFound(w, r)
		return
	}
	mu.RLock()
	entry, ok := entries[id]
	mu.RUnlock()
	if !ok || time.Now().After(entry.ExpiresAt) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, entry.Path)
}

// serveProxy proxies bytes from a registered remote CDN URL.
// Used for non-YouTube sources whose URLs don't expire quickly.
func serveProxy(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/media/stream/")
	if id == "" {
		http.NotFound(w, r)
		return
	}
	proxyMu.RLock()
	entry, ok := proxyEntries[id]
	proxyMu.RUnlock()
	if !ok || time.Now().After(entry.ExpiresAt) {
		http.NotFound(w, r)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, entry.RemoteURL, nil)
	if err != nil {
		http.Error(w, "bad upstream URL", http.StatusBadGateway)
		return
	}
	if rangeH := r.Header.Get("Range"); rangeH != "" {
		req.Header.Set("Range", rangeH)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible)")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		http.Error(w, "upstream error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	id3Tag := buildID3v2Tag(entry.Title, entry.Artist)

	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	if cl := resp.Header.Get("Content-Length"); cl != "" && len(id3Tag) == 0 {
		// Only pass Content-Length through unmodified when we're not
		// prepending a tag. Once we prepend bytes, a Range request against
		// the origin would also throw off the math, so we drop the header
		// entirely in that case and let the response be chunked instead.
		w.Header().Set("Content-Length", cl)
	}
	if cr := resp.Header.Get("Content-Range"); cr != "" && len(id3Tag) == 0 {
		w.Header().Set("Content-Range", cr)
	}
	w.Header().Set("Accept-Ranges", "bytes")
	w.WriteHeader(resp.StatusCode)

	if len(id3Tag) > 0 {
		w.Write(id3Tag)
	}
	io.Copy(w, resp.Body)
}

// serveYtStream resolves a fresh signed CDN audio URL via yt-dlp -g, downloads
// the full audio into a RAM buffer, then serves it with a known Content-Length.
// Telegram requires Content-Length upfront for sendAudio with a URL.
// YouTube CDN uses chunked encoding with no size header, so we must buffer first.
// No data is written to disk — typical song is 3–8 MB in memory.
func serveYtStream(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/media/ytstream/")
	if id == "" {
		http.NotFound(w, r)
		return
	}
	streamMu.RLock()
	entry, ok := streamEntries[id]
	streamMu.RUnlock()
	if !ok || time.Now().After(entry.ExpiresAt) {
		http.NotFound(w, r)
		return
	}

	// Resolve a fresh direct CDN URL at the moment Telegram requests.
	directURL, err := resolveDirectURL(r.Context(), entry.SourceURL)
	if err != nil {
		logger.L.Errorf("ytstream: yt-dlp -g failed for %s: %v", entry.SourceURL, err)
		http.Error(w, "failed to resolve audio URL", http.StatusBadGateway)
		return
	}

	// Stream from origin straight through to Telegram — do NOT buffer the
	// whole file first. Telegram's own fetch-by-URL has a fairly short
	// timeout; buffering a multi-MB file before writing anything back
	// routinely blows past it, which is why sends were failing with
	// "Bad Request: failed to get HTTP URL content".
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, directURL, nil)
	if err != nil {
		http.Error(w, "bad upstream URL", http.StatusBadGateway)
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible)")

	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		logger.L.Errorf("ytstream: CDN fetch failed: %v", err)
		http.Error(w, "upstream error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "audio/mpeg"
	}

	w.Header().Set("Content-Type", contentType)
	// If the origin gave us a size, pass it straight through — this lets
	// Telegram show progress and avoids chunked-encoding edge cases.
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	w.Header().Set("Accept-Ranges", "none")
	w.WriteHeader(http.StatusOK)

	flusher, canFlush := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	var written int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			wn, writeErr := w.Write(buf[:n])
			written += int64(wn)
			if writeErr != nil {
				logger.L.Warnf("ytstream: write to client failed after %d bytes: %v", written, writeErr)
				return
			}
			if canFlush {
				flusher.Flush()
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				logger.L.Warnf("ytstream: origin read failed after %d bytes: %v", written, readErr)
			}
			break
		}
	}

	logger.L.Infof("ytstream: streamed %d bytes for %s", written, entry.SourceURL)
}

// resolveDirectURL runs yt-dlp -g to get a direct CDN audio URL from sourceURL.
// Tries multiple player clients for reliability.
func resolveDirectURL(ctx context.Context, sourceURL string) (string, error) {
	attempts := [][]string{
		buildResolveArgs(sourceURL, "web,web_embedded,android,tv_embedded"),
		buildResolveArgs(sourceURL, "tv_embedded"),
	}
	for _, args := range attempts {
		out, err := exec.CommandContext(ctx, "yt-dlp", args...).Output()
		if err != nil {
			continue
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "http://") || strings.HasPrefix(line, "https://") {
				return line, nil
			}
		}
	}
	return "", fmt.Errorf("yt-dlp -g returned no HTTP URL for %s", sourceURL)
}

func buildResolveArgs(sourceURL, playerClients string) []string {
	args := []string{
		"--extractor-args", "youtube:player_client=" + playerClients,
		"-f", "bestaudio[ext=m4a]/bestaudio[ext=webm]/bestaudio[vcodec=none]/bestaudio",
		"--no-playlist", "--no-warnings", "-g",
	}
	if config.Env.YTDLPPotBgutilBaseURL != "" {
		args = append(args,
			"--extractor-args",
			fmt.Sprintf("youtubepot-bgutilhttp:base_url=%s", config.Env.YTDLPPotBgutilBaseURL),
		)
	}
	if config.Env.YouTubeOAuth2CacheDir != "" {
		args = append(args, "--username", "oauth2", "--password", "", "--cache-dir", config.Env.YouTubeOAuth2CacheDir)
	} else if config.Env.YouTubeCookiesPath != "" {
		args = append(args, "--cookies", config.Env.YouTubeCookiesPath)
	}
	args = append(args, sourceURL)
	return args
}

func cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()

		var toDelete []string
		mu.Lock()
		for id, entry := range entries {
			if now.After(entry.ExpiresAt) {
				toDelete = append(toDelete, entry.Path)
				delete(entries, id)
			}
		}
		mu.Unlock()
		for _, p := range toDelete {
			_ = os.Remove(p)
		}

		proxyMu.Lock()
		for id, entry := range proxyEntries {
			if now.After(entry.ExpiresAt) {
				delete(proxyEntries, id)
			}
		}
		proxyMu.Unlock()

		streamMu.Lock()
		for id, entry := range streamEntries {
			if now.After(entry.ExpiresAt) {
				delete(streamEntries, id)
			}
		}
		streamMu.Unlock()
	}
}

func randomID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

// ─── Minimal ID3v2.4 tag builder ──────────────────────────────────────────
//
// We build this by hand instead of pulling in an ID3 library because the
// library options here (id3v2) require a seekable file to write into, which
// would force us back into buffering the whole stream — exactly what we're
// trying to avoid. A raw ID3v2.4 tag is just a small header plus one frame
// per field, and can be fully computed from title/artist alone with no
// knowledge of the audio that follows, so it can be written to the response
// before a single byte of audio arrives.

// buildID3v2Tag returns a raw ID3v2.4 tag containing TIT2 (title) and TPE1
// (artist) frames, ready to prepend to a raw MP3 byte stream. Returns nil if
// both title and artist are empty.
func buildID3v2Tag(title, artist string) []byte {
	var frames []byte
	if title != "" {
		frames = append(frames, id3v2Frame("TIT2", title)...)
	}
	if artist != "" {
		frames = append(frames, id3v2Frame("TPE1", artist)...)
	}
	if len(frames) == 0 {
		return nil
	}
	size := synchsafe(len(frames))
	header := []byte{'I', 'D', '3', 4, 0, 0, size[0], size[1], size[2], size[3]}
	return append(header, frames...)
}

// id3v2Frame builds one ID3v2.4 text frame (UTF-8 encoded, encoding byte 0x03).
func id3v2Frame(frameID, text string) []byte {
	content := append([]byte{0x03}, []byte(text)...)
	size := synchsafe(len(content))
	frame := make([]byte, 0, 10+len(content))
	frame = append(frame, []byte(frameID)...)
	frame = append(frame, size[:]...)
	frame = append(frame, 0x00, 0x00) // flags
	frame = append(frame, content...)
	return frame
}

// synchsafe encodes n as a 4-byte ID3v2.4 synchsafe integer (7 bits per byte).
func synchsafe(n int) [4]byte {
	return [4]byte{
		byte((n >> 21) & 0x7F),
		byte((n >> 14) & 0x7F),
		byte((n >> 7) & 0x7F),
		byte(n & 0x7F),
	}
}
