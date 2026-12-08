package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kenneth/gemini-web-bridge/internal/config"
	"github.com/kenneth/gemini-web-bridge/internal/hub"
)

func TestHealthEndpoint(t *testing.T) {
	h := hub.New(hub.Options{
		Token:          "health-test-token",
		OriginPatterns: []string{"chrome-extension://" + config.DefaultExtensionID},
	})
	defer h.Close()

	router := newRouter(h, nil, time.Now().Add(-5*time.Second))
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid health JSON: %v", err)
	}
	if body["status"] != "ok" || body["extension_connected"] != false || body["lock_state"] != "IDLE" {
		t.Fatalf("unexpected health payload: %#v", body)
	}
	if uptime, ok := body["uptime_sec"].(float64); !ok || uptime < 5 {
		t.Fatalf("expected uptime_sec >= 5, got %#v", body["uptime_sec"])
	}
}
