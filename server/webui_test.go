package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type stubPortSwitcher struct {
	failBind bool
	rebound  bool
	lastPort int
}

func (s *stubPortSwitcher) SwitchPort(newPort int, commitFn func() error) (bool, error) {
	s.lastPort = newPort
	if s.failBind {
		return false, fmt.Errorf("%w %d: busy", ErrLANPortBind, newPort)
	}
	if commitFn != nil {
		if err := commitFn(); err != nil {
			return false, err
		}
	}
	return s.rebound, nil
}

func newTestWebUI(t *testing.T, systemLocale string, switcher LANPortSwitcher) (*WebUIServer, *ConfigStore) {
	t.Helper()
	store, _, err := NewConfigStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	sub, err := fs.Sub(embeddedLocalesFS, localesSubDir)
	if err != nil {
		t.Fatalf("fs.Sub: %v", err)
	}
	loc, err := NewLocalizer(sub, systemLocale)
	if err != nil {
		t.Fatalf("NewLocalizer: %v", err)
	}
	if switcher == nil {
		switcher = &stubPortSwitcher{}
	}
	ui, err := NewWebUIServer(WebUIConfig{
		Store:       store,
		Localizer:   loc,
		LANSwitcher: switcher,
		Version:     "0.1.0-test",
		DetectNetwork: func() LANNetworkInfo {
			return LANNetworkInfo{
				PrimaryIP: "192.168.1.42",
				Others: []NetworkInterfaceIP{
					{Name: "Ethernet", IP: "10.0.0.5"},
				},
			}
		},
	})
	if err != nil {
		t.Fatalf("NewWebUIServer: %v", err)
	}
	return ui, store
}

func TestWebUIRendersSemanticAccessibleHTML(t *testing.T) {
	ui, store := newTestWebUI(t, "uk", nil)
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/", nil)
	rec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()

	requiredSnippets := []string{
		`<html lang="uk">`,
		`192.168.1.42`,
		`Ethernet`,
		`10.0.0.5`,
		store.Token(),
		`type="text"`,
		`aria-live="polite"`,
		`<details class="card security-details">`,
		`<label for="lan-port"`,
		`<label for="token"`,
		`<label for="open-ui-on-start"`,
		`<label for="language"`,
		`Налаштування FlyClip`,
		`English`,
		`Українська`,
	}
	for _, snippet := range requiredSnippets {
		if !strings.Contains(body, snippet) {
			t.Errorf("GET / HTML missing expected snippet %q", snippet)
		}
	}

	// Default 32-char token must NOT render the short-token warning.
	if strings.Contains(body, `<p class="warning">`) {
		t.Fatalf("short-token warning should not be rendered for 32-char token")
	}
}

func TestWebUIBlocksNonLocalhostHostHeader(t *testing.T) {
	ui, _ := newTestWebUI(t, "en", nil)
	req := httptest.NewRequest(http.MethodGet, "http://evil.example:8766/", nil)
	req.Host = "evil.example:8766"
	rec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-localhost Host header, got %d", rec.Code)
	}
}

func TestWebUISaveSettingsAndShortTokenWarning(t *testing.T) {
	switcher := &stubPortSwitcher{rebound: true}
	langChangedCalls := 0
	store, _, err := NewConfigStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	sub, _ := fs.Sub(embeddedLocalesFS, localesSubDir)
	loc, _ := NewLocalizer(sub, "en")

	ui, err := NewWebUIServer(WebUIConfig{
		Store:       store,
		Localizer:   loc,
		LANSwitcher: switcher,
		Version:     "0.1.0",
		DetectNetwork: func() LANNetworkInfo {
			return LANNetworkInfo{PrimaryIP: "192.168.1.10"}
		},
		OnLanguageChanged: func() { langChangedCalls++ },
	})
	if err != nil {
		t.Fatalf("NewWebUIServer: %v", err)
	}

	form := url.Values{
		"csrf_token":       {ui.CSRFToken()},
		"lan_port":         {"9001"},
		"token":            {"  abc12  "},
		"open_ui_on_start": {"1"},
		"language":         {"uk"},
	}
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/settings", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	rec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /settings status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var resp settingsAPIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode JSON response: %v", err)
	}
	if !resp.OK || !resp.Reload {
		t.Fatalf("expected ok=true reload=true, got %+v", resp)
	}
	if langChangedCalls != 1 {
		t.Fatalf("OnLanguageChanged calls = %d, want 1", langChangedCalls)
	}

	got := store.Get()
	if got.LANPort != 9001 || got.Token != "abc12" || !got.OpenUIOnStart || got.Language != "uk" {
		t.Fatalf("unexpected saved config: %+v", got)
	}

	// Re-rendering GET / with 5-char token must show the soft warning in Ukrainian.
	getReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/", nil)
	getRec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(getRec, getReq)
	if !strings.Contains(getRec.Body.String(), `<p class="warning">`) {
		t.Fatalf("expected short-token warning for 5-char token")
	}
}

func TestWebUISaveSettingsValidationAndCSRF(t *testing.T) {
	switcher := &stubPortSwitcher{}
	ui, store := newTestWebUI(t, "en", switcher)
	orig := store.Get()

	// Missing CSRF token.
	form := url.Values{"lan_port": {"8765"}, "token": {"validtoken"}}
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/settings", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	rec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403", rec.Code)
	}

	// Empty token.
	form.Set("csrf_token", ui.CSRFToken())
	form.Set("token", "   ")
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/settings", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	rec = httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty token status = %d, want 400", rec.Code)
	}

	// Port equal to UI port.
	form.Set("token", "good-token")
	form.Set("lan_port", fmt.Sprintf("%d", orig.UIPort))
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/settings", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	rec = httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("lan_port == ui_port status = %d, want 400", rec.Code)
	}

	// Busy LAN port rollback.
	switcher.failBind = true
	form.Set("lan_port", "9999")
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/settings", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	rec = httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("busy port status = %d, want 409", rec.Code)
	}
	if store.Get() != orig {
		t.Fatalf("config was modified despite failed validations: got %+v, want %+v", store.Get(), orig)
	}
}

func TestWebUIRegenerateTokenDoesNotAutoSave(t *testing.T) {
	ui, store := newTestWebUI(t, "en", nil)
	origToken := store.Token()

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/api/token/generate", nil)
	req.Header.Set("X-CSRF-Token", ui.CSRFToken())
	req.Header.Set("Accept", "application/json")
	rec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/token/generate status = %d, want 200", rec.Code)
	}
	var payload struct {
		OK    bool   `json:"ok"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if !payload.OK || len(payload.Token) != 32 || payload.Token == origToken {
		t.Fatalf("unexpected generated token payload: %+v", payload)
	}
	if store.Token() != origToken {
		t.Fatalf("regenerating token must not auto-save to store")
	}
}

func TestWebUIBindsExclusivelyToLoopback(t *testing.T) {
	ui, _ := newTestWebUI(t, "en", nil)
	u, err := ui.Start(0)
	if err != nil {
		t.Fatalf("ui.Start(0): %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = ui.Shutdown(ctx)
	}()

	if !strings.HasPrefix(u, "http://127.0.0.1:") {
		t.Fatalf("WebUI bound to %q, must be strictly 127.0.0.1", u)
	}

	resp, err := http.Get(u + "/")
	if err != nil {
		t.Fatalf("GET %s/: %v", u, err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s/ status = %d, want 200", u, resp.StatusCode)
	}
}

func TestWebUIStaticAssetsAndNoJSFallbacks(t *testing.T) {
	ui, store := newTestWebUI(t, "en", nil)

	for _, asset := range []string{"/static/style.css", "/static/app.js"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766"+asset, nil)
		rec := httptest.NewRecorder()
		ui.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("GET %s status=%d len=%d, want 200 non-empty", asset, rec.Code, rec.Body.Len())
		}
	}

	// No-JS preview token regeneration must render a new token without mutating stored token.
	origToken := store.Token()
	previewForm := url.Values{
		"csrf_token": {ui.CSRFToken()},
		"lan_port":   {"8765"},
		"language":   {"uk"},
	}
	prevReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/token/preview", strings.NewReader(previewForm.Encode()))
	prevReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	prevRec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(prevRec, prevReq)
	if prevRec.Code != http.StatusOK {
		t.Fatalf("POST /token/preview status = %d, want 200", prevRec.Code)
	}
	if store.Token() != origToken {
		t.Fatal("POST /token/preview mutated store token")
	}

	// No-JS settings POST must redirect with PRG (303 See Other).
	saveForm := url.Values{
		"csrf_token": {ui.CSRFToken()},
		"lan_port":   {"8765"},
		"token":      {"manual-token-99"},
		"language":   {"en"},
	}
	saveReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/settings", strings.NewReader(saveForm.Encode()))
	saveReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	saveRec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(saveRec, saveReq)
	if saveRec.Code != http.StatusSeeOther {
		t.Fatalf("no-JS POST /settings status = %d, want 303", saveRec.Code)
	}
	if store.Token() != "manual-token-99" {
		t.Fatalf("saved token = %q, want manual-token-99", store.Token())
	}
}
