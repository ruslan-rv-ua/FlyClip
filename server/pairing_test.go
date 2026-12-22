package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock(start time.Time) *fakeClock {
	return &fakeClock{now: start}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newTestPairing(t *testing.T, sysLocale string, pin string, clock *fakeClock) (*PairingService, *ConfigStore) {
	t.Helper()
	store, _, err := NewConfigStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	loc := newTestLocalizer(t, sysLocale)
	cfg := PairingConfig{
		Store:     store,
		Localizer: loc,
		DetectNetwork: func() LANNetworkInfo {
			return LANNetworkInfo{
				PrimaryIP: "192.168.1.50",
				Others:    []NetworkInterfaceIP{{Name: "VPN", IP: "10.8.0.2"}},
			}
		},
	}
	if clock != nil {
		cfg.Now = clock.Now
	}
	if pin != "" {
		cfg.GeneratePIN = func() (string, error) { return pin, nil }
	}
	svc, err := NewPairingService(cfg)
	if err != nil {
		t.Fatalf("NewPairingService: %v", err)
	}
	return svc, store
}

func TestPairingDisabledByDefaultReturns403(t *testing.T) {
	svc, _ := newTestPairing(t, "uk", "4821", nil)

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/"},
		{http.MethodPost, "/download/flyclip.lua"},
		{http.MethodGet, "/anything"},
	} {
		req := httptest.NewRequest(tc.method, "http://192.168.1.50:8765"+tc.path, nil)
		rec := httptest.NewRecorder()
		svc.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s status = %d, want 403", tc.method, tc.path, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s %s Cache-Control = %q, want no-store", tc.method, tc.path, got)
		}
		if !strings.Contains(rec.Body.String(), "Передача плагіна по Wi-Fi недоступна") {
			t.Errorf("%s %s expected localized 403 HTML page, got: %s", tc.method, tc.path, rec.Body.String())
		}
	}
}

func TestPairingPINRandomGenerationFormat(t *testing.T) {
	svc, _ := newTestPairing(t, "en", "", nil)
	for i := 0; i < 25; i++ {
		snap, err := svc.Start()
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		if !isFourDigitPIN(snap.PIN) {
			t.Fatalf("generated PIN %q is not 4 ASCII digits", snap.PIN)
		}
		if len(snap.PINSpaced) != 7 {
			t.Fatalf("PINSpaced %q unexpected length", snap.PINSpaced)
		}
	}
}

func TestPairingActiveFormAndSingleUseDownload(t *testing.T) {
	clock := newFakeClock(time.Date(2026, 12, 21, 14, 0, 0, 0, time.UTC))
	svc, store := newTestPairing(t, "en", "0429", clock)

	snap, err := svc.Start()
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !snap.Active || snap.PIN != "0429" || snap.PINSpaced != "0 4 2 9" || snap.RemainingSeconds != 300 || snap.AttemptsRemaining != 3 {
		t.Fatalf("unexpected start snapshot: %+v", snap)
	}

	// GET / returns accessible HTML form localized via Accept-Language (since PC language is Auto "").
	getReq := httptest.NewRequest(http.MethodGet, "http://192.168.1.99:8765/", nil)
	getReq.Header.Set("Accept-Language", "uk-UA,uk;q=0.9,en;q=0.8")
	getRec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", getRec.Code)
	}
	body := getRec.Body.String()
	for _, want := range []string{
		`<html lang="uk">`,
		`action="/download/flyclip.lua"`,
		`inputmode="numeric"`,
		`pattern="[0-9]{4}"`,
		`maxlength="4"`,
		`autocomplete="one-time-code"`,
		`required`,
		`autofocus`,
		`aria-describedby="pairing-token-note"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / HTML missing %q", want)
		}
	}

	// /favicon.ico must NOT consume attempts.
	favReq := httptest.NewRequest(http.MethodGet, "http://192.168.1.99:8765/favicon.ico", nil)
	favRec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(favRec, favReq)
	if favRec.Code != http.StatusNoContent {
		t.Fatalf("GET /favicon.ico status = %d, want 204", favRec.Code)
	}
	if st := svc.Status(); st.AttemptsRemaining != 3 {
		t.Fatalf("favicon request reduced attempts to %d", st.AttemptsRemaining)
	}

	// Valid POST /download/flyclip.lua downloads personalized flyclip.lua using phone-reached Host IP and closes session.
	form := url.Values{"pin": {"0429"}}
	postReq := httptest.NewRequest(http.MethodPost, "http://192.168.1.99:8765/download/flyclip.lua", strings.NewReader(form.Encode()))
	postReq.Host = "192.168.1.99:8765"
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postReq.Header.Set("Accept-Language", "uk-UA")
	postRec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(postRec, postReq)

	if postRec.Code != http.StatusOK {
		t.Fatalf("POST /download/flyclip.lua status = %d, want 200, body = %s", postRec.Code, postRec.Body.String())
	}
	if got := postRec.Header().Get("Content-Disposition"); got != `attachment; filename="flyclip.lua"` {
		t.Errorf("Content-Disposition = %q", got)
	}
	if got := postRec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	if got := postRec.Header().Get("Content-Type"); got != "application/octet-stream" {
		t.Errorf("Content-Type = %q", got)
	}

	luaBody := postRec.Body.String()
	for _, want := range []string{
		"-- УВАГА / WARNING:",
		"default = '192.168.1.99',",
		fmt.Sprintf("default = %d,", store.Get().LANPort),
		fmt.Sprintf("default = '%s',", store.Token()),
		"title = 'Надіслати на ПК',",
	} {
		if !strings.Contains(luaBody, want) {
			t.Errorf("downloaded flyclip.lua missing %q", want)
		}
	}

	// Session must be closed immediately (single-use).
	st := svc.Status()
	if st.Active || st.LastOutcome != PairingOutcomeDownloaded {
		t.Fatalf("expected inactive downloaded session, got %+v", st)
	}

	// Second attempt with the same PIN must return 403.
	postReq2 := httptest.NewRequest(http.MethodPost, "http://192.168.1.99:8765/download/flyclip.lua", strings.NewReader(form.Encode()))
	postReq2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postRec2 := httptest.NewRecorder()
	svc.Handler().ServeHTTP(postRec2, postReq2)
	if postRec2.Code != http.StatusForbidden {
		t.Fatalf("second download status = %d, want 403", postRec2.Code)
	}
}

func TestPairingFormPrefillsPINFromQRWithoutUsingAttempts(t *testing.T) {
	svc, _ := newTestPairing(t, "en", "0429", nil)
	logger := NewActivityLogger(ActivityLoggerConfig{
		DataDir:   t.TempDir(),
		IsVerbose: func() bool { return true },
	})
	svc.logger = logger
	if _, err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}

	getForm := func(query string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "http://192.168.1.50:8765/"+query, nil)
		rec := httptest.NewRecorder()
		svc.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /%s status = %d, want 200", query, rec.Code)
		}
		return rec.Body.String()
	}
	pinInputTag := func(body string) string {
		t.Helper()
		start := strings.Index(body, "<input")
		if start < 0 {
			t.Fatalf("PIN input missing: %s", body)
		}
		end := strings.Index(body[start:], ">")
		if end < 0 {
			t.Fatalf("unterminated PIN input: %s", body)
		}
		return body[start : start+end+1]
	}

	// Opened from the QR code: the code is in the field, the hint says so, focus stays on the field.
	prefilled := getForm("?pin=0429")
	input := pinInputTag(prefilled)
	for _, want := range []string{`value="0429"`, `autofocus`, `aria-describedby="pin-hint"`} {
		if !strings.Contains(input, want) {
			t.Errorf("prefilled PIN input %s missing %q", input, want)
		}
	}
	if !strings.Contains(prefilled, "The code is already filled in from the QR code.") {
		t.Error("prefilled form must show the prefilled hint")
	}
	if strings.Contains(prefilled, "4 digits only.") {
		t.Error("prefilled form must not show the manual-entry hint")
	}
	if strings.Count(prefilled, "autofocus") != 1 {
		t.Error("only the PIN field may have autofocus")
	}

	// Anything but exactly 4 digits is ignored: empty field and the usual hint.
	for _, query := range []string{"", "?pin=12", "?pin=abcd", "?pin=12345", "?pin=%3Cb%3E", "?pin="} {
		body := getForm(query)
		if strings.Contains(pinInputTag(body), "value=") {
			t.Errorf("GET /%s must not prefill the PIN field: %s", query, pinInputTag(body))
		}
		if !strings.Contains(body, "4 digits only.") {
			t.Errorf("GET /%s must show the manual-entry hint", query)
		}
	}

	// Opening the page, even with a wrong code in the address, neither checks the code nor uses attempts.
	getForm("?pin=9999")
	if st := svc.Status(); !st.Active || st.AttemptsRemaining != 3 {
		t.Fatalf("GET with ?pin= must not use attempts or close the session: %+v", st)
	}

	// The code itself never reaches the activity log.
	entries, err := logger.ReadEntries(300, false)
	if err != nil {
		t.Fatalf("ReadEntries: %v", err)
	}
	sawPrefill := false
	for _, e := range entries {
		if strings.Contains(e, "0429") || strings.Contains(e, "9999") {
			t.Errorf("log entry leaks the PIN: %q", e)
		}
		if strings.Contains(e, "opened Wi-Fi PIN form (code prefilled from QR)") {
			sawPrefill = true
		}
	}
	if !sawPrefill {
		t.Errorf("log must note that the form was opened with a prefilled code; entries=%v", entries)
	}

	// The file is still sent only by the form POST.
	form := url.Values{"pin": {"0429"}}
	postReq := httptest.NewRequest(http.MethodPost, "http://192.168.1.50:8765/download/flyclip.lua", strings.NewReader(form.Encode()))
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postRec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK || svc.Status().Active {
		t.Fatalf("POST after prefilled GET: status=%d active=%v", postRec.Code, svc.Status().Active)
	}
}

func TestPairingThreeFailedAttemptsAutoCloses(t *testing.T) {
	svc, _ := newTestPairing(t, "en", "1357", nil)
	if _, err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}

	sendWrong := func(pin string) *httptest.ResponseRecorder {
		form := url.Values{"pin": {pin}}
		req := httptest.NewRequest(http.MethodPost, "http://192.168.1.50:8765/download/flyclip.lua", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		svc.Handler().ServeHTTP(rec, req)
		return rec
	}

	rec1 := sendWrong("0000")
	if rec1.Code != http.StatusUnauthorized || !strings.Contains(rec1.Body.String(), `role="alert"`) || !strings.Contains(rec1.Body.String(), "2") {
		t.Fatalf("attempt 1: code=%d body=%s", rec1.Code, rec1.Body.String())
	}

	rec2 := sendWrong("9999")
	if rec2.Code != http.StatusUnauthorized || !strings.Contains(rec2.Body.String(), "1") {
		t.Fatalf("attempt 2: code=%d body=%s", rec2.Code, rec2.Body.String())
	}

	rec3 := sendWrong("1111")
	if rec3.Code != http.StatusForbidden || !strings.Contains(rec3.Body.String(), "3 wrong code attempts") {
		t.Fatalf("attempt 3: code=%d body=%s", rec3.Code, rec3.Body.String())
	}

	st := svc.Status()
	if st.Active || st.LastOutcome != PairingOutcomeLocked {
		t.Fatalf("expected locked inactive session, got %+v", st)
	}

	// Even the previously valid PIN must now fail with 403.
	rec4 := sendWrong("1357")
	if rec4.Code != http.StatusForbidden {
		t.Fatalf("post-lockout valid PIN status = %d, want 403", rec4.Code)
	}
}

func TestPairingExpiresAfterFiveMinutes(t *testing.T) {
	clock := newFakeClock(time.Date(2026, 12, 21, 14, 0, 0, 0, time.UTC))
	svc, _ := newTestPairing(t, "en", "7777", clock)
	if _, err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}

	clock.Advance(4*time.Minute + 59*time.Second)
	st := svc.Status()
	if !st.Active || st.RemainingSeconds != 1 {
		t.Fatalf("at 4m59s expected active with 1s remaining, got %+v", st)
	}

	clock.Advance(1 * time.Second)
	st = svc.Status()
	if st.Active || st.LastOutcome != PairingOutcomeExpired {
		t.Fatalf("at 5m00s expected expired inactive session, got %+v", st)
	}

	req := httptest.NewRequest(http.MethodGet, "http://192.168.1.50:8765/", nil)
	rec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expired GET / status = %d, want 403", rec.Code)
	}
}

func TestPairingCancelAndConcurrentSingleWinner(t *testing.T) {
	svc, _ := newTestPairing(t, "en", "2468", nil)
	if _, err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !svc.Cancel() {
		t.Fatal("Cancel() returned false on active session")
	}
	if svc.Cancel() {
		t.Fatal("second Cancel() should return false")
	}
	if st := svc.Status(); st.Active || st.LastOutcome != PairingOutcomeCancelled {
		t.Fatalf("expected cancelled state, got %+v", st)
	}

	// Start fresh and race 12 concurrent VerifyAndConsume calls with the correct PIN.
	if _, err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	var winners atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if res := svc.VerifyAndConsume("2468"); res.OK {
				winners.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := winners.Load(); got != 1 {
		t.Fatalf("concurrent winners = %d, want strictly 1", got)
	}
}

func TestPairingLanguagePriorityExplicitPCVsAcceptLanguage(t *testing.T) {
	svc, store := newTestPairing(t, "en", "5555", nil)
	if _, err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}

	// Explicitly set PC language to Ukrainian -> must win even if phone sends Accept-Language: en-US.
	if _, err := store.Update(func(c *Config) error {
		c.Language = "uk"
		return nil
	}); err != nil {
		t.Fatalf("store.Update: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "http://192.168.1.50:8765/", nil)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	rec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `<html lang="uk">`) {
		t.Fatalf("explicit PC language uk must override Accept-Language en-US")
	}
}

func TestResolvePhoneRequestHost(t *testing.T) {
	detect := func() LANNetworkInfo {
		return LANNetworkInfo{PrimaryIP: "192.168.1.50"}
	}

	reqIP := httptest.NewRequest(http.MethodPost, "http://10.0.0.8:8765/download/flyclip.lua", nil)
	reqIP.Host = "10.0.0.8:8765"
	if got := resolvePhoneRequestHost(reqIP, detect); got != "10.0.0.8" {
		t.Errorf("resolvePhoneRequestHost(IP) = %q, want 10.0.0.8", got)
	}

	reqMDNS := httptest.NewRequest(http.MethodPost, "http://my-pc.local:8765/download/flyclip.lua", nil)
	reqMDNS.Host = "my-pc.local:8765"
	if got := resolvePhoneRequestHost(reqMDNS, detect); got != "my-pc.local" {
		t.Errorf("resolvePhoneRequestHost(mDNS) = %q, want my-pc.local", got)
	}

	// Loopback Host falls back to PrimaryIP.
	reqLoop := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8765/download/flyclip.lua", nil)
	reqLoop.Host = "127.0.0.1:8765"
	if got := resolvePhoneRequestHost(reqLoop, detect); got != "192.168.1.50" {
		t.Errorf("resolvePhoneRequestHost(loopback) = %q, want 192.168.1.50", got)
	}
}

func TestPairingEndToEndOverLANManagerTCP(t *testing.T) {
	svc, store := newTestPairing(t, "uk", "6104", nil)
	clip := &mockClipboard{text: "hello-lan"}

	mgr, err := NewLANManager(store.Token, clip)
	if err != nil {
		t.Fatalf("NewLANManager: %v", err)
	}
	mgr.listenHost = "127.0.0.1"
	mgr.SetHTTPHandler(svc.Handler())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := mgr.Start(ctx, 0); err != nil {
		t.Fatalf("mgr.Start: %v", err)
	}
	defer func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer shutCancel()
		_ = mgr.Shutdown(shutCtx)
	}()

	addr := fmt.Sprintf("127.0.0.1:%d", mgr.Port())
	baseURL := "http://" + addr
	client := &http.Client{Timeout: 3 * time.Second}

	// 1. Before activation, HTTP GET / returns 403 Forbidden.
	resp, err := client.Get(baseURL + "/")
	if err != nil {
		t.Fatalf("GET / before start: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET / before start status = %d, want 403", resp.StatusCode)
	}

	// 2. Activate Wi-Fi pairing.
	if _, err := svc.Start(); err != nil {
		t.Fatalf("svc.Start: %v", err)
	}

	// 3. NDJSON clipboard API still works simultaneously on the exact same TCP port.
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial NDJSON: %v", err)
	}
	_, _ = fmt.Fprintf(conn, `{"op":"get","token":%q}`+"\n", store.Token())
	line, err := bufio.NewReader(conn).ReadString('\n')
	_ = conn.Close()
	if err != nil {
		t.Fatalf("read NDJSON: %v", err)
	}
	var ndResp lanResponse
	if err := json.Unmarshal([]byte(line), &ndResp); err != nil || !ndResp.OK || ndResp.Text == nil || *ndResp.Text != "hello-lan" {
		t.Fatalf("unexpected NDJSON response while pairing active: %q", line)
	}

	// 4. Phone fetches form and downloads personalized flyclip.lua with PIN.
	resp, err = client.Get(baseURL + "/")
	if err != nil {
		t.Fatalf("GET / active: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / active status = %d, want 200", resp.StatusCode)
	}

	form := url.Values{"pin": {"6104"}}
	resp, err = client.PostForm(baseURL+"/download/flyclip.lua", form)
	if err != nil {
		t.Fatalf("POST /download/flyclip.lua: %v", err)
	}
	downloaded, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST download status = %d, want 200", resp.StatusCode)
	}
	if !strings.Contains(string(downloaded), store.Token()) {
		t.Fatal("downloaded flyclip.lua does not contain active server token")
	}

	// 5. After single download, HTTP returns 403 again.
	resp, err = client.Get(baseURL + "/")
	if err != nil {
		t.Fatalf("GET / after download: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET / after download status = %d, want 403", resp.StatusCode)
	}
}
