package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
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
		Store:         store,
		Localizer:     loc,
		LANSwitcher:   switcher,
		Version:       "0.1.0-test",
		DetectNetwork: newTestNetwork,
	})
	if err != nil {
		t.Fatalf("NewWebUIServer: %v", err)
	}
	return ui, store
}

func newTestNetwork() LANNetworkInfo {
	return LANNetworkInfo{
		PrimaryIP: "192.168.1.42",
		Others: []NetworkInterfaceIP{
			{Name: "Ethernet", IP: "10.0.0.5"},
		},
	}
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
		`<section class="card card-security" aria-labelledby="security-heading">`,
		`<h2 id="security-heading">`,
		`<label for="lan-port"`,
		`<label for="token"`,
		`<label for="open-ui-on-start"`,
		`<label for="verbose-log"`,
		`aria-describedby="verbose-log-hint"`,
		`id="nav-log-link"`,
		`href="/log"`,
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

func getWebUIPage(t *testing.T, ui *WebUIServer, path string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766"+path, nil)
	rec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
	}
	return rec.Body.String()
}

// assertInOrder checks that every snippet occurs in body and that they follow each other.
func assertInOrder(t *testing.T, body string, snippets ...string) {
	t.Helper()
	pos := 0
	for _, snippet := range snippets {
		i := strings.Index(body[pos:], snippet)
		if i < 0 {
			t.Fatalf("%q is missing or stands before the previous one in %q", snippet, snippets)
		}
		pos += i + len(snippet)
	}
}

func TestWebUISectionOrderStartsWithPlugin(t *testing.T) {
	for _, tc := range []struct{ lang, plugin, intro, settings, security, removed string }{
		{"uk", "Плагін для SandFly", "Почніть звідси", "Налаштування сервера", "Пам&#39;ятка з безпеки", "Дані для підключення"},
		{"en", "SandFly plugin", "Start here", "Server settings", "Security notes", "Connection details"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			ui, _ := newTestWebUI(t, tc.lang, nil)
			body := getWebUIPage(t, ui, "/")

			assertInOrder(t, body,
				`<h2 id="plugin-heading">`+tc.plugin,
				`<p class="plugin-intro">`+tc.intro,
				`id="pairing-start-btn"`,
				`<h2 id="settings-heading">`+tc.settings,
				`<h2 id="security-heading">`+tc.security,
			)
			if n := strings.Count(body, "<section"); n != 3 {
				t.Errorf("page has %d sections, want 3", n)
			}
			if strings.Contains(body, tc.removed) {
				t.Errorf("page still contains the removed section %q", tc.removed)
			}
		})
	}
}

// The visible section order must come from the markup only, so that it cannot differ from the
// order in which screen readers read the page.
func TestWebUIStylesDoNotReorderSections(t *testing.T) {
	ui, _ := newTestWebUI(t, "en", nil)
	css := getWebUIPage(t, ui, "/static/style.css")
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	reorder := regexp.MustCompile(`(?:^|[\s;{])(?:order|grid-row|grid-column|grid-area|grid-auto-flow)(?:-start|-end)?\s*:|(?:row|column|wrap)-reverse`)
	if m := reorder.FindString(css); m != "" {
		t.Errorf("style.css can change the visible order with %q", strings.TrimSpace(m))
	}
}

func TestWebUIAddressIsInServerSettings(t *testing.T) {
	ui, _ := newTestWebUI(t, "uk", nil)
	body := getWebUIPage(t, ui, "/")

	assertInOrder(t, body,
		`<h2 id="settings-heading">`,
		`<code id="primary-ip"`,
		`data-copy-text="192.168.1.42"`,
		`<details class="sub-details">`,
		`data-copy-text="10.0.0.5"`,
		`</details>`,
		`id="lan-port"`,
		`id="token"`,
		`<h2 id="security-heading">`,
	)
}

func TestWebUIWarnsWithoutNetworkAddress(t *testing.T) {
	const warningID = `id="plugin-no-ip-warning"`
	const describedBy = `aria-describedby="plugin-no-ip-warning plugin-token-note"`

	for lang, text := range map[string]string{
		"uk": "ПК зараз не має мережевої адреси, тому файл flyclip.lua вийде без неї",
		"en": "This PC has no network address right now, so flyclip.lua will not contain one",
	} {
		t.Run(lang, func(t *testing.T) {
			ui, _ := newTestWebUI(t, lang, nil)

			body := getWebUIPage(t, ui, "/")
			if strings.Contains(body, "plugin-no-ip-warning") {
				t.Error("warning is shown although the PC has a network address")
			}

			ui.detectNetwork = func() LANNetworkInfo { return LANNetworkInfo{} }
			body = getWebUIPage(t, ui, "/")
			assertInOrder(t, body,
				`<h2 id="plugin-heading">`,
				warningID,
				text,
				`id="download-plugin-btn"`,
				describedBy,
				`id="pairing-start-btn"`,
				describedBy,
				`<h2 id="settings-heading">`,
			)
			if strings.Contains(body, `id="primary-ip"`) {
				t.Error("page shows an address although the PC has none")
			}
		})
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

	var resp actionAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode JSON response: %v", err)
	}
	if !resp.OK || resp.Reload == "" {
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

	// The warning is for fewer than 16 characters, not bytes. The texts and app.js have the same limit.
	for n, want := range map[int]bool{15: true, 16: false} {
		if _, err := store.Update(func(c *Config) error {
			c.Token = strings.Repeat("ї", n)
			return nil
		}); err != nil {
			t.Fatalf("Update token: %v", err)
		}
		if got := strings.Contains(getWebUIPage(t, ui, "/"), `<p class="warning">`); got != want {
			t.Errorf("warning for a token of %d characters: %v, want %v", n, got, want)
		}
	}
	for _, lang := range loc.Languages() {
		if text := loc.T(lang.Code, "ui.token_short_warning"); !strings.Contains(text, " 16 ") {
			t.Errorf("%s: the warning names another limit: %s", lang.Code, text)
		}
	}
	if !strings.Contains(getWebUIPage(t, ui, "/static/app.js"), "runeCount < 16;") {
		t.Error("app.js has another limit")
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
	if !strings.Contains(rec.Body.String(), `"field":"token"`) {
		t.Errorf("error must name the field token: %s", rec.Body.String())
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
	if !strings.Contains(rec.Body.String(), `"field":"lan_port"`) {
		t.Errorf("error must name the field lan_port: %s", rec.Body.String())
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
	if !strings.Contains(rec.Body.String(), `"field":"lan_port"`) {
		t.Errorf("error must name the field lan_port: %s", rec.Body.String())
	}
	if store.Get() != orig {
		t.Fatalf("config was modified despite failed validations: got %+v, want %+v", store.Get(), orig)
	}
}

func TestWebUIRegenerateTokenDoesNotAutoSave(t *testing.T) {
	ui, store := newTestWebUI(t, "en", nil)
	origToken := store.Token()

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/token/preview", nil)
	req.Header.Set("X-CSRF-Token", ui.CSRFToken())
	req.Header.Set("Accept", "application/json")
	rec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /token/preview status = %d, want 200", rec.Code)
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

	scripts, err := fs.Glob(embeddedWebFS, "web/*.js")
	if err != nil {
		t.Fatal(err)
	}
	assets := []string{"/static/style.css"}
	for _, script := range scripts {
		assets = append(assets, "/static/"+strings.TrimPrefix(script, "web/"))
	}
	for _, asset := range assets {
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
	if prevRec.Code != http.StatusSeeOther {
		t.Fatalf("POST /token/preview status = %d, want 303", prevRec.Code)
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

func TestWebUILocalPluginDownloadAndIPSelection(t *testing.T) {
	ui, store := newTestWebUI(t, "uk", nil)

	// Default download uses PrimaryIP (192.168.1.42) and UK manifest localization.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/download/flyclip.lua", nil)
	rec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /download/flyclip.lua status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="flyclip.lua"` {
		t.Errorf("Content-Disposition = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"-- УВАГА / WARNING:",
		"default = '192.168.1.42',",
		fmt.Sprintf("default = %d,", store.Get().LANPort),
		fmt.Sprintf("default = '%s',", store.Token()),
		"title = 'Надіслати на ПК',",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("local download missing %q", want)
		}
	}

	// Selecting another detected interface IP (10.0.0.5) embeds it.
	reqOther := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/download/flyclip.lua?ip=10.0.0.5", nil)
	recOther := httptest.NewRecorder()
	ui.Handler().ServeHTTP(recOther, reqOther)
	if !strings.Contains(recOther.Body.String(), "default = '10.0.0.5',") {
		t.Error("local download did not apply valid selected adapter IP 10.0.0.5")
	}

	// Spoofed/undetected IP parameter must be ignored and fall back to PrimaryIP.
	reqSpoof := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/download/flyclip.lua?ip=8.8.8.8", nil)
	recSpoof := httptest.NewRecorder()
	ui.Handler().ServeHTTP(recSpoof, reqSpoof)
	if !strings.Contains(recSpoof.Body.String(), "default = '192.168.1.42',") {
		t.Error("local download accepted spoofed IP instead of falling back to PrimaryIP")
	}
}

func TestWebUIPairingControlsARIAAndConfigInvalidation(t *testing.T) {
	switcher := &stubPortSwitcher{rebound: true}
	ui, _ := newTestWebUI(t, "uk", switcher)

	// Index HTML must render plugin card, aria-describedby token note on both buttons, and IP selector.
	idxReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/", nil)
	idxRec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(idxRec, idxReq)
	idxBody := idxRec.Body.String()
	for _, want := range []string{
		`id="plugin-heading"`,
		`id="plugin-ip"`,
		`id="plugin-token-note"`,
		`aria-describedby="plugin-token-note"`,
		`action="/download/flyclip.lua"`,
		`formaction="/pairing/start"`,
	} {
		if !strings.Contains(idxBody, want) {
			t.Errorf("GET / HTML missing %q", want)
		}
	}

	// Downloading the plugin to the PC is the main action: it comes first and is the highlighted button.
	downloadIdx := strings.Index(idxBody, `id="download-plugin-btn" class="btn btn-primary"`)
	wifiIdx := strings.Index(idxBody, `id="pairing-start-btn" class="btn btn-secondary"`)
	if downloadIdx < 0 || wifiIdx < 0 || downloadIdx > wifiIdx {
		t.Errorf("want highlighted PC download before Wi-Fi transfer, got positions download=%d wifi=%d", downloadIdx, wifiIdx)
	}

	// Start pairing without CSRF must fail with 403.
	noCSRF := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/pairing/start", nil)
	noCSRF.Header.Set("Accept", "application/json")
	noCSRFRec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(noCSRFRec, noCSRF)
	if noCSRFRec.Code != http.StatusForbidden {
		t.Fatalf("POST /pairing/start without CSRF status = %d, want 403", noCSRFRec.Code)
	}

	// Start pairing via JSON API with CSRF.
	startReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/pairing/start", nil)
	startReq.Header.Set("X-CSRF-Token", ui.CSRFToken())
	startReq.Header.Set("Accept", "application/json")
	startRec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusOK {
		t.Fatalf("POST /pairing/start status = %d, body = %s", startRec.Code, startRec.Body.String())
	}
	var startResp pairingStatusView
	if err := json.Unmarshal(startRec.Body.Bytes(), &startResp); err != nil {
		t.Fatalf("decode start response: %v", err)
	}
	if !startResp.Status.Active || !isFourDigitPIN(startResp.Status.PIN) || startResp.URL != "http://192.168.1.42:8765" {
		t.Fatalf("unexpected start response: %+v", startResp)
	}

	// Saving ONLY language/open_ui_on_start must NOT close active pairing session.
	saveLangForm := url.Values{
		"csrf_token":       {ui.CSRFToken()},
		"lan_port":         {"8765"},
		"token":            {ui.store.Token()},
		"open_ui_on_start": {"1"},
		"language":         {"en"},
	}
	saveLangReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/settings", strings.NewReader(saveLangForm.Encode()))
	saveLangReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	saveLangReq.Header.Set("Accept", "application/json")
	saveLangRec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(saveLangRec, saveLangReq)
	if saveLangRec.Code != http.StatusOK {
		t.Fatalf("save language status = %d", saveLangRec.Code)
	}
	var saveLangResp actionAnswer
	_ = json.Unmarshal(saveLangRec.Body.Bytes(), &saveLangResp)
	if saveLangResp.PairingClosed || !ui.pairing.Status().Active {
		t.Fatalf("changing only language/open_ui_on_start must keep pairing active: %+v", saveLangResp)
	}

	// Saving a new token MUST automatically close active pairing session.
	saveTokForm := url.Values{
		"csrf_token": {ui.CSRFToken()},
		"lan_port":   {"8765"},
		"token":      {"new-rotated-token-1234"},
		"language":   {"en"},
	}
	saveTokReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/settings", strings.NewReader(saveTokForm.Encode()))
	saveTokReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	saveTokReq.Header.Set("Accept", "application/json")
	saveTokRec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(saveTokRec, saveTokReq)
	var saveTokResp actionAnswer
	_ = json.Unmarshal(saveTokRec.Body.Bytes(), &saveTokResp)
	if !saveTokResp.PairingClosed || ui.pairing.Status().Active {
		t.Fatalf("changing token must auto-close active pairing session: %+v", saveTokResp)
	}

	// No-JS pairing start & cancel forms redirect with 303 and render active panel SSR.
	formStart := url.Values{"csrf_token": {ui.CSRFToken()}}
	fStartReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/pairing/start", strings.NewReader(formStart.Encode()))
	fStartReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	fStartRec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(fStartRec, fStartReq)
	if fStartRec.Code != http.StatusSeeOther || !ui.pairing.Status().Active {
		t.Fatalf("no-JS POST /pairing/start code=%d active=%v", fStartRec.Code, ui.pairing.Status().Active)
	}

	// SSR GET / while active includes spaced digit aria-label on PIN.
	activeRec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(activeRec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/", nil))
	if !strings.Contains(activeRec.Body.String(), ui.pairing.Status().PINSpaced) {
		t.Fatal("SSR active pairing panel missing digit-spaced PIN aria-label")
	}

	fCancelReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/pairing/cancel", strings.NewReader(formStart.Encode()))
	fCancelReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	fCancelRec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(fCancelRec, fCancelReq)
	if fCancelRec.Code != http.StatusSeeOther || ui.pairing.Status().Active {
		t.Fatalf("no-JS POST /pairing/cancel code=%d active=%v", fCancelRec.Code, ui.pairing.Status().Active)
	}
}

// Enter in a form field presses the first submit button of the form, with and without JavaScript.
// It must save the settings, not replace the access token.
func TestWebUIEnterSavesSettings(t *testing.T) {
	ui, _ := newTestWebUI(t, "uk", nil)
	body := getWebUIPage(t, ui, "/")
	_, form, found := strings.Cut(body, `<form id="settings-form" method="post" action="/settings"`)
	if !found {
		t.Fatal("settings form not found")
	}
	form, _, _ = strings.Cut(form, "</form>")
	_, first, found := strings.Cut(form, `<button type="submit"`)
	if !found {
		t.Fatal("settings form has no submit button")
	}
	first, _, _ = strings.Cut(first, ">")
	if strings.Contains(first, "formaction") {
		t.Errorf("the first submit button sends the form elsewhere: %s", first)
	}
	// Hidden: no extra Tab stop and nothing new for screen readers.
	if !strings.HasSuffix(first, " hidden") {
		t.Errorf("the default submit button must be hidden: %s", first)
	}
}

// app.js fills these when the server rejects a value; the description ties the text to the field.
func TestWebUIFieldErrorsAreTiedToFields(t *testing.T) {
	ui, _ := newTestWebUI(t, "uk", nil)
	body := getWebUIPage(t, ui, "/")
	for _, want := range []string{
		`aria-describedby="lan-port-error lan-port-hint"`,
		`<p id="lan-port-error" class="field-error" hidden></p>`,
		`aria-describedby="token-error token-hint token-warning-region"`,
		`<p id="token-error" class="field-error" hidden></p>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / HTML missing %q", want)
		}
	}
}

func TestWebUIPairingDialogMarkup(t *testing.T) {
	ui, _ := newTestWebUI(t, "uk", nil)

	getIndex := func() string {
		t.Helper()
		rec := httptest.NewRecorder()
		ui.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / status = %d, want 200", rec.Code)
		}
		return rec.Body.String()
	}
	openingTag := func(body, prefix string) string {
		t.Helper()
		start := strings.Index(body, prefix)
		if start < 0 {
			t.Fatalf("GET / HTML missing %q", prefix)
		}
		end := strings.Index(body[start:], ">")
		if end < 0 {
			t.Fatalf("unterminated tag %q", prefix)
		}
		return body[start : start+end+1]
	}

	// No transfer: the dialog is rendered closed and the start button is shown.
	idle := getIndex()
	if tag := openingTag(idle, `<dialog id="pairing-dialog"`); strings.Contains(tag, " open") {
		t.Errorf("inactive transfer must render the dialog closed: %s", tag)
	}
	if tag := openingTag(idle, `<button type="submit" id="pairing-start-btn"`); strings.Contains(tag, "hidden") {
		t.Errorf("inactive transfer must show the start button: %s", tag)
	}

	// Active transfer: the dialog is rendered open (the no-JS fallback; app.js reopens it as a
	// modal) with a title and a description that carries the address and the digit-by-digit
	// code, and the start button is hidden, because starting again would replace the code.
	snap, err := ui.pairing.Start()
	if err != nil {
		t.Fatalf("pairing.Start: %v", err)
	}
	active := getIndex()
	dialogTag := openingTag(active, `<dialog id="pairing-dialog"`)
	for _, want := range []string{
		` open`,
		`aria-labelledby="pairing-active-heading"`,
		`aria-describedby="pairing-steps pairing-dialog-desc"`,
	} {
		if !strings.Contains(dialogTag, want) {
			t.Errorf("active dialog tag %s missing %q", dialogTag, want)
		}
	}
	if tag := openingTag(active, `<button type="submit" id="pairing-start-btn"`); !strings.Contains(tag, "hidden") {
		t.Errorf("active transfer must hide the start button: %s", tag)
	}
	if tag := openingTag(active, `<p id="pairing-dialog-desc"`); !strings.Contains(tag, "hidden") {
		t.Errorf("the dialog description must stay out of the reading order: %s", tag)
	}
	for _, want := range []string{
		`<h3 id="pairing-active-heading">Тимчасова передача по Wi-Fi активна</h3>`,
		`<p id="pairing-steps"`,
		`<span id="pairing-desc-url">http://192.168.1.42:8765</span>`,
		`<span id="pairing-desc-pin">Одноразовий код: ` + snap.PINSpaced + `</span>`,
		`id="pairing-dialog-status"`,
	} {
		if !strings.Contains(active, want) {
			t.Errorf("active dialog missing %q", want)
		}
	}

	// The cancel button is a regular-size button at the end of the dialog, after the code and the timer.
	cancelTag := openingTag(active, `<button type="submit" id="pairing-cancel-btn"`)
	if strings.Contains(cancelTag, "btn-compact") || !strings.Contains(cancelTag, `aria-keyshortcuts="Escape"`) {
		t.Errorf("cancel button tag = %s, want a regular-size button with aria-keyshortcuts=\"Escape\"", cancelTag)
	}
	last := -1
	for _, marker := range []string{`id="pairing-pin"`, `id="pairing-remaining"`, `id="pairing-attempts"`, `id="pairing-cancel-btn"`, `</dialog>`} {
		idx := strings.Index(active, marker)
		if idx <= last {
			t.Fatalf("%q (at %d) must come after the previous marker (at %d) in the dialog", marker, idx, last)
		}
		last = idx
	}
}

func TestWebUIHelpDialogMarkup(t *testing.T) {
	for _, tc := range []struct{ lang, button, title, closeText, start, pcWay, wifiWay, check, token, trouble, stale string }{
		{"uk", "Довідка", "Довідка FlyClip", "Закрити", "Крок 1.", "Основний спосіб", "Без кабелю", "Крок 4.", "Крок 5.", "Якщо щось не працює", "Плагін не працює"},
		{"en", "Help", "FlyClip Help", "Close", "Step 1.", "Main way", "Without a cable", "Step 4.", "Step 5.", "If something does not work", "The plugin does not work"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			ui, store := newTestWebUI(t, tc.lang, nil)
			if _, err := store.Update(func(cfg *Config) error { cfg.LANPort = 9123; return nil }); err != nil {
				t.Fatalf("Update: %v", err)
			}
			body := getWebUIPage(t, ui, "/")

			// Without JavaScript the link leads to the help, which is rendered open in the page;
			// the buttons that need app.js stay hidden until it runs.
			assertInOrder(t, body,
				`<div class="meta-bar">`,
				`<a id="help-link" class="btn btn-secondary btn-compact" href="#help-dialog">`,
				`<span>`+tc.button+`</span>`,
				`<button type="button" id="help-btn" class="btn btn-secondary btn-compact" aria-haspopup="dialog" hidden>`,
				`<span>`+tc.button+`</span>`,
				`id="nav-log-link"`,
				`<h2 id="security-heading">`,
				`<dialog id="help-dialog" class="help-dialog" aria-labelledby="help-heading" aria-describedby="help-intro" open>`,
				`<h2 id="help-heading">`+tc.title+`</h2>`,
				`<button type="button" id="help-close-btn" class="btn btn-secondary btn-compact" aria-keyshortcuts="Escape" hidden>`+tc.closeText+`</button>`,
				`<p id="help-intro">`,
				`<h3>`+tc.start,
				`<h4>`+tc.pcWay,
				`<ol><li>`,
				`<h4>`+tc.wifiWay,
				`<h3>`+tc.check,
				`<h3>`+tc.token,
				`<h3>`+tc.trouble,
				`<h4>`+tc.stale,
				`</dialog>`,
				`</main>`,
			)

			_, help, _ := strings.Cut(body, `<dialog id="help-dialog"`)
			if strings.Contains(help, "ui.help_") {
				t.Error("the help shows a locale key instead of its text")
			}
			// The firewall command must open the port that FlyClip really uses.
			if n := strings.Count(help, `<span class="help-lan-port">9123</span>`); n != 2 {
				t.Errorf("the firewall command has the saved LAN port %d times, want 2", n)
			}
		})
	}
}

func TestWebUIPairingQRCode(t *testing.T) {
	ui, store := newTestWebUI(t, "uk", nil)

	get := func(target string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		ui.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766"+target, nil))
		return rec
	}
	status := func(ip string) pairingStatusView {
		t.Helper()
		target := "/api/pairing/status"
		if ip != "" {
			target += "?ip=" + url.QueryEscape(ip)
		}
		rec := get(target)
		var resp pairingStatusView
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode status: %v", err)
		}
		return resp
	}
	qrTag := func(body string) string {
		t.Helper()
		start := strings.Index(body, `<img id="pairing-qr"`)
		if start < 0 {
			t.Fatal("GET / HTML missing the QR image")
		}
		return body[start : start+strings.Index(body[start:], ">")+1]
	}

	// No transfer: no QR code to fetch, the image is hidden and has no address.
	if rec := get("/api/pairing/qr.svg"); rec.Code != http.StatusNotFound {
		t.Fatalf("idle GET /api/pairing/qr.svg status = %d, want 404", rec.Code)
	}
	if st := status(""); st.QRImageURL != "" {
		t.Errorf("idle status must not carry qr_url, got %q", st.QRImageURL)
	}
	idle := get("/").Body.String()
	if !strings.Contains(idle, `<div id="pairing-qr-box" class="pairing-qr-box" hidden>`) {
		t.Error("idle page must render the QR box hidden")
	}
	if strings.Contains(qrTag(idle), "src=") {
		t.Errorf("idle QR image must have no src: %s", qrTag(idle))
	}

	snap, err := ui.pairing.Start()
	if err != nil {
		t.Fatalf("pairing.Start: %v", err)
	}
	session := fmt.Sprint(snap.SessionID)

	// Active transfer: the status names the QR image for the selected IP, and the image encodes
	// the phone page address with the code prefilled.
	st := status("")
	if want := "/api/pairing/qr.svg?ip=192.168.1.42&session=" + session; st.QRImageURL != want {
		t.Fatalf("status qr_url = %q, want %q", st.QRImageURL, want)
	}
	rec := get(st.QRImageURL)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", st.QRImageURL, rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("QR Content-Type = %q, want image/svg+xml", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("QR Cache-Control = %q, want no-store", got)
	}
	wantSVG, err := QRCodeSVG(fmt.Sprintf("http://192.168.1.42:%d/?pin=%s", store.Get().LANPort, snap.PIN))
	if err != nil {
		t.Fatalf("QRCodeSVG: %v", err)
	}
	if rec.Body.String() != wantSVG {
		t.Error("QR image must encode the phone address with ?pin= for the primary IP")
	}

	// Another detected IP is honoured; an unknown one falls back to the primary IP.
	if st := status("10.0.0.5"); st.QRImageURL != "/api/pairing/qr.svg?ip=10.0.0.5&session="+session {
		t.Errorf("qr_url for the second IP = %q", st.QRImageURL)
	}
	otherSVG, _ := QRCodeSVG(fmt.Sprintf("http://10.0.0.5:%d/?pin=%s", store.Get().LANPort, snap.PIN))
	if got := get("/api/pairing/qr.svg?ip=10.0.0.5").Body.String(); got != otherSVG {
		t.Error("QR image for ip=10.0.0.5 must encode that address")
	}
	if got := get("/api/pairing/qr.svg?ip=203.0.113.9").Body.String(); got != wantSVG {
		t.Error("QR image for an unknown ip must fall back to the primary IP")
	}

	// Server-rendered dialog: the QR image comes after the address and the code, before the timer,
	// with a short alt text that does not repeat them.
	active := get("/").Body.String()
	tag := qrTag(active)
	for _, want := range []string{
		`src="/api/pairing/qr.svg?ip=192.168.1.42&amp;session=` + session + `"`,
		`alt="Відскануйте камерою телефона: QR-код відкриває сторінку з уже підставленим кодом"`,
	} {
		if !strings.Contains(tag, want) {
			t.Errorf("active QR image tag %s missing %q", tag, want)
		}
	}
	if strings.Contains(tag, snap.PIN) || strings.Contains(tag, "8765\"") {
		t.Errorf("QR alt text must not repeat the code or the address: %s", tag)
	}
	if strings.Contains(active, `<div id="pairing-qr-box" class="pairing-qr-box" hidden>`) {
		t.Error("active page must show the QR box")
	}
	last := -1
	for _, marker := range []string{`id="pairing-url"`, `id="pairing-pin"`, `id="pairing-qr"`, `id="pairing-remaining"`} {
		idx := strings.Index(active, marker)
		if idx <= last {
			t.Fatalf("%q (at %d) must come after the previous marker (at %d)", marker, idx, last)
		}
		last = idx
	}

	// No LAN IP detected: nothing to put in the QR code.
	ui.detectNetwork = func() LANNetworkInfo { return LANNetworkInfo{} }
	if st := status(""); st.QRImageURL != "" || st.URL != "" {
		t.Errorf("without a LAN IP the status must have no url/qr_url: %+v", st)
	}
	if rec := get("/api/pairing/qr.svg"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /api/pairing/qr.svg without a LAN IP status = %d, want 404", rec.Code)
	}

	// After the transfer closes the QR code is gone.
	ui.detectNetwork = newTestNetwork
	ui.pairing.Cancel()
	if rec := get("/api/pairing/qr.svg?ip=192.168.1.42&session=" + session); rec.Code != http.StatusNotFound {
		t.Errorf("GET QR after cancel status = %d, want 404", rec.Code)
	}
}

func TestWebUIVerboseSettingAndActivityLogPage(t *testing.T) {
	store, _, err := NewConfigStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	sub, _ := fs.Sub(embeddedLocalesFS, localesSubDir)
	loc, _ := NewLocalizer(sub, "uk")

	logger := NewActivityLogger(ActivityLoggerConfig{
		DataDir: store.DataDir(),
		IsVerbose: func() bool {
			return store.Get().VerboseLog
		},
	})

	var openedDirs []string
	ui, err := NewWebUIServer(WebUIConfig{
		Store:       store,
		Localizer:   loc,
		LANSwitcher: &stubPortSwitcher{},
		Logger:      logger,
		MaxLogLines: 3,
		DetectNetwork: func() LANNetworkInfo {
			return LANNetworkInfo{PrimaryIP: "192.168.1.42"}
		},
		OpenFolder: func(dir string) error {
			openedDirs = append(openedDirs, dir)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("NewWebUIServer: %v", err)
	}

	// Ensure header meta-bar does not hide #nav-log-link from assistive technologies.
	reqIdx := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/", nil)
	recIdx := httptest.NewRecorder()
	ui.Handler().ServeHTTP(recIdx, reqIdx)
	if strings.Contains(recIdx.Body.String(), `<div class="meta-bar" aria-hidden="true">`) {
		t.Fatal("meta-bar must not hide the activity log link via aria-hidden")
	}

	// 1. Empty log page renders empty state and disabled Copy button.
	reqEmpty := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/log", nil)
	recEmpty := httptest.NewRecorder()
	ui.Handler().ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusOK {
		t.Fatalf("GET /log empty status = %d, want 200", recEmpty.Code)
	}
	emptyHTML := recEmpty.Body.String()
	for _, want := range []string{
		`<html lang="uk">`,
		`Журнал роботи`,
		`Записів у журналі поки немає.`,
		`id="errors-only"`,
		`id="log-copy-btn"`,
		`id="open-log-folder-btn"`,
		`href="/"`,
	} {
		if !strings.Contains(emptyHTML, want) {
			t.Errorf("empty GET /log missing %q", want)
		}
	}

	// Non-localhost Host header on /log and /api/log must be blocked (403).
	for _, path := range []string{"/log", "/api/log", "/log/open-folder"} {
		reqEvil := httptest.NewRequest(http.MethodGet, "http://192.168.1.42:8766"+path, nil)
		reqEvil.Host = "192.168.1.42:8766"
		recEvil := httptest.NewRecorder()
		ui.Handler().ServeHTTP(recEvil, reqEvil)
		if recEvil.Code != http.StatusForbidden {
			t.Errorf("non-localhost Host on %s status = %d, want 403", path, recEvil.Code)
		}
	}

	// 2. Enable verbose_log via POST /settings without restart.
	saveForm := url.Values{
		"csrf_token":  {ui.CSRFToken()},
		"lan_port":    {"8765"},
		"token":       {store.Token()},
		"verbose_log": {"1"},
		"language":    {"uk"},
	}
	reqSave := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/settings", strings.NewReader(saveForm.Encode()))
	reqSave.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqSave.Header.Set("Accept", "application/json")
	recSave := httptest.NewRecorder()
	ui.Handler().ServeHTTP(recSave, reqSave)
	if recSave.Code != http.StatusOK || !store.Get().VerboseLog {
		t.Fatalf("POST /settings verbose_log failed: code=%d verbose=%t body=%s", recSave.Code, store.Get().VerboseLog, recSave.Body.String())
	}

	// Write 4 entries (MaxLogLines is 3, so oldest line-1 is trimmed; newest line-4 appears at top).
	logger.Warnf("line-1-warn-oldest")
	logger.Infof("line-2-info")
	logger.Errorf("line-3-error")
	logger.Infof("line-4-info-newest")

	reqLog := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/log", nil)
	recLog := httptest.NewRecorder()
	ui.Handler().ServeHTTP(recLog, reqLog)
	logHTML := recLog.Body.String()
	if strings.Contains(logHTML, "line-1-warn-oldest") {
		t.Errorf("expected line-1-warn-oldest to be trimmed by MaxLogLines=3")
	}
	idx4 := strings.Index(logHTML, "line-4-info-newest")
	idx3 := strings.Index(logHTML, "line-3-error")
	idx2 := strings.Index(logHTML, "line-2-info")
	if idx4 < 0 || idx3 <= idx4 || idx2 <= idx3 {
		t.Fatalf("expected newest-first order (line-4 < line-3 < line-2), got idx4=%d idx3=%d idx2=%d", idx4, idx3, idx2)
	}

	// 3. No-JS errors=1 filter shows only [ERROR] entries.
	reqErrOnly := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/log?errors=1", nil)
	recErrOnly := httptest.NewRecorder()
	ui.Handler().ServeHTTP(recErrOnly, reqErrOnly)
	errHTML := recErrOnly.Body.String()
	if !strings.Contains(errHTML, "line-3-error") || strings.Contains(errHTML, "line-4-info-newest") || strings.Contains(errHTML, "line-2-info") {
		t.Fatalf("GET /log?errors=1 should contain only line-3-error, got:\n%s", errHTML)
	}

	// 4. JSON endpoint /api/log?errors=1 matches filtered entries.
	reqAPI := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/api/log?errors=1", nil)
	recAPI := httptest.NewRecorder()
	ui.Handler().ServeHTTP(recAPI, reqAPI)
	if recAPI.Code != http.StatusOK {
		t.Fatalf("GET /api/log?errors=1 status = %d", recAPI.Code)
	}
	var apiResp logAPIResponse
	if err := json.Unmarshal(recAPI.Body.Bytes(), &apiResp); err != nil {
		t.Fatalf("unmarshal /api/log: %v", err)
	}
	if !apiResp.OK || !apiResp.ErrorsOnly || len(apiResp.Entries) != 1 || !strings.Contains(apiResp.Entries[0], "line-3-error") {
		t.Fatalf("unexpected /api/log?errors=1 payload: %+v", apiResp)
	}

	// 5. POST /log/open-folder requires CSRF and invokes OpenFolder with store.DataDir() in both JSON and no-JS modes.
	reqBadCSRF := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/log/open-folder", strings.NewReader("csrf_token=wrong"))
	reqBadCSRF.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqBadCSRF.Header.Set("Accept", "application/json")
	recBadCSRF := httptest.NewRecorder()
	ui.Handler().ServeHTTP(recBadCSRF, reqBadCSRF)
	if recBadCSRF.Code != http.StatusForbidden || len(openedDirs) != 0 {
		t.Fatalf("expected 403 on bad CSRF for /log/open-folder, got code=%d opened=%v", recBadCSRF.Code, openedDirs)
	}

	openForm := url.Values{
		"csrf_token": {ui.CSRFToken()},
		"errors":     {"1"},
	}
	reqOpenNoJS := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/log/open-folder", strings.NewReader(openForm.Encode()))
	reqOpenNoJS.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recOpenNoJS := httptest.NewRecorder()
	ui.Handler().ServeHTTP(recOpenNoJS, reqOpenNoJS)
	if recOpenNoJS.Code != http.StatusSeeOther {
		t.Fatalf("no-JS POST /log/open-folder status = %d, want 303", recOpenNoJS.Code)
	}
	if locHdr := recOpenNoJS.Header().Get("Location"); !strings.HasPrefix(locHdr, "/log?") || !strings.Contains(locHdr, "errors=1") {
		t.Fatalf("unexpected redirect Location = %q", locHdr)
	}
	if len(openedDirs) != 1 || openedDirs[0] != store.DataDir() {
		t.Fatalf("openedDirs = %v, want [%s]", openedDirs, store.DataDir())
	}
}
