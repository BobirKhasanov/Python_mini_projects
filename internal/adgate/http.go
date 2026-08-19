package adgate

import (
	_ "embed"
	"encoding/json"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/govdbot/govd/internal/config"
	"github.com/govdbot/govd/internal/logger"
)

//go:embed ads.html
var adsHTML string

var adsPage = template.Must(template.New("ads").Parse(adsHTML))

type completeRequest struct {
	Token    string `json:"token"`
	InitData string `json:"init_data"`
}

func RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/ads", serveAdsPage)
	mux.HandleFunc("/ads/complete", serveAdsComplete)
}

func serveAdsPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimSpace(r.URL.Query().Get("t"))
	zoneID := strings.TrimSpace(config.Env.MonetagZoneID)
	sdkURL := strings.TrimSpace(config.Env.MonetagSDKURL)
	if sdkURL == "" {
		sdkURL = "https://libtl.com/sdk.js"
	}
	if token != "" {
		chatID := int64(0)
		if pending, err := GetPendingByToken(r.Context(), token); err == nil {
			chatID = pending.ChatID
		}
		RecordWatchClick(r.Context(), chatID, token)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = adsPage.Execute(w, map[string]any{
		"ZoneID":     zoneID,
		"SDKURL":     sdkURL,
		"ZoneIDJSON": jsonString(zoneID),
		"TokenJSON":  jsonString(token),
	})
}

func serveAdsComplete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req completeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid request"})
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	if req.Token == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing token"})
		return
	}

	userID, err := VerifyInitData(req.InitData, config.Env.BotToken, time.Hour)
	if err != nil {
		logger.L.Warnf("ad gate: init data rejected: %v", err)
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "unauthorized"})
		return
	}

	ctx := r.Context()
	pending, err := GetPendingByToken(ctx, req.Token)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "expired or invalid token"})
		return
	}
	if pending.ChatID != userID {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "token mismatch"})
		return
	}

	if err := RecordAdWatched(ctx, pending.ChatID); err != nil {
		logger.L.Warnf("ad gate: failed to record watched ad for %d: %v", pending.ChatID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to unlock"})
		return
	}
	RecordReward(ctx, pending.ChatID, pending.Token)

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	notifyRewarded(pending.ChatID)
}

func jsonString(s string) template.JS {
	b, _ := json.Marshal(s)
	return template.JS(b)
}

func writeJSON(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
