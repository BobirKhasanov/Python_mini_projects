package publicmedia

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

type mediaEntry struct {
	Path      string
	ExpiresAt time.Time
}

type proxyEntry struct {
	RemoteURL string
	ExpiresAt time.Time
}

var (
	mu         sync.RWMutex
	entries    = make(map[string]mediaEntry)
	proxyMu    sync.RWMutex
	proxyEntries = make(map[string]proxyEntry)
	baseDir    = filepath.Join(os.TempDir(), "bot_public_audio")
	started    bool
	startMu    sync.Mutex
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

func PublishProxy(remoteURL string) (string, error) {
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
		ExpiresAt: time.Now().Add(5 * time.Minute),
	}
	proxyMu.Unlock()

	base := strings.TrimRight(config.Env.PublicMediaBaseURL, "/")
	return fmt.Sprintf("%s/media/stream/%s", base, id), nil
}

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

	resp, err := http.Get(entry.RemoteURL)
	if err != nil {
		http.Error(w, "upstream error", 502)
		return
	}
	defer resp.Body.Close()

	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	io.Copy(w, resp.Body)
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
