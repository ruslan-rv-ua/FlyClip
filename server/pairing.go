package main

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"html/template"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	defaultPairingTTL         = 5 * time.Minute
	defaultPairingMaxAttempts = 3
	pairingPINLength          = 4
	maxPairingFormBodyBytes   = 4096
)

// PairingOutcome records why the most recent Wi-Fi pairing session ended.
type PairingOutcome string

const (
	PairingOutcomeNone          PairingOutcome = ""
	PairingOutcomeDownloaded    PairingOutcome = "downloaded"
	PairingOutcomeCancelled     PairingOutcome = "cancelled"
	PairingOutcomeExpired       PairingOutcome = "expired"
	PairingOutcomeLocked        PairingOutcome = "locked"
	PairingOutcomeConfigChanged PairingOutcome = "config_changed"
)

// PairingSnapshot describes the current state of the temporary Wi-Fi pairing session.
type PairingSnapshot struct {
	Active            bool           `json:"active"`
	SessionID         uint64         `json:"session_id"`
	PIN               string         `json:"pin,omitempty"`
	PINSpaced         string         `json:"pin_spaced,omitempty"`
	RemainingSeconds  int            `json:"remaining_seconds"`
	AttemptsRemaining int            `json:"attempts_remaining"`
	LastOutcome       PairingOutcome `json:"last_outcome,omitempty"`
}

type pairingVerifyResult struct {
	OK                bool
	Closed            bool
	Locked            bool
	AttemptsRemaining int
}

// PairingConfig configures a PairingService instance.
type PairingConfig struct {
	Store         *ConfigStore
	Localizer     *Localizer
	Logger        *ActivityLogger
	DetectNetwork func() LANNetworkInfo
	TTL           time.Duration
	MaxAttempts   int
	Now           func() time.Time
	GeneratePIN   func() (string, error)
}

// PairingService manages the temporary single-use 5-minute Wi-Fi plugin transfer session
// and serves the accessible phone HTML form and download endpoint on the LAN TCP port.
type PairingService struct {
	store         *ConfigStore
	localizer     *Localizer
	logger        *ActivityLogger
	detectNetwork func() LANNetworkInfo
	ttl           time.Duration
	maxAttempts   int
	now           func() time.Time
	generatePIN   func() (string, error)

	formTmpl   *template.Template
	closedTmpl *template.Template

	mu           sync.Mutex
	active       bool
	sessionID    uint64
	pin          string
	expiresAt    time.Time
	attemptsUsed int
	lastOutcome  PairingOutcome
}

type pairingFormPageData struct {
	Lang         string
	PageTitle    string
	Heading      string
	Intro        string
	PINLabel     string
	PINHint      string
	PINValue     string
	SubmitLabel  string
	TokenNote    string
	ErrorMessage string
}

type pairingClosedPageData struct {
	Lang      string
	PageTitle string
	Heading   string
	Body      string
}

var pairingFormHTML = template.Must(template.New("pairing-form").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.PageTitle}}</title>
  <style>
    :root { color-scheme: light dark; --bg:#f4f7fb; --card:#ffffff; --text:#0f172a; --muted:#475569; --border:#cbd5e1; --accent:#2563eb; --btn-bg:#2563eb; --btn-text:#ffffff; --err-bg:#fef2f2; --err-border:#dc2626; --err-text:#991b1b; }
    @media (prefers-color-scheme: dark) {
      :root { --bg:#0b101b; --card:#131a29; --text:#f1f5f9; --muted:#94a3b8; --border:#334155; --accent:#3b82f6; --err-bg:#361017; --err-border:#f87171; --err-text:#fecaca; }
    }
    * { box-sizing: border-box; }
    body { margin:0; min-height:100vh; padding:1.25rem 1rem; font-family:system-ui,-apple-system,Roboto,sans-serif; line-height:1.5; background:var(--bg); color:var(--text); display:grid; place-items:center; }
    main { width:100%; max-width:26rem; background:var(--card); border:1px solid var(--border); border-radius:0.9rem; padding:1.35rem; }
    h1 { margin:0 0 0.5rem; font-size:1.35rem; line-height:1.25; }
    p { margin:0 0 0.9rem; color:var(--muted); font-size:0.96rem; }
    .alert { margin:0 0 1rem; padding:0.75rem 0.9rem; border-radius:0.6rem; border:1px solid var(--err-border); border-left:4px solid var(--err-border); background:var(--err-bg); color:var(--err-text); font-weight:600; }
    label { display:block; font-weight:600; margin-bottom:0.35rem; }
    input[type="text"] { width:100%; min-height:3.25rem; padding:0.6rem 0.9rem; font-size:1.6rem; font-family:ui-monospace,SFMono-Regular,Consolas,monospace; letter-spacing:0.35em; text-align:center; color:var(--text); background:var(--bg); border:2px solid var(--border); border-radius:0.6rem; }
    input[type="text"]:focus, button:focus-visible { outline:3px solid var(--accent); outline-offset:2px; border-color:var(--accent); }
    .hint { margin:0.4rem 0 1rem; font-size:0.88rem; color:var(--muted); }
    button { width:100%; min-height:3.1rem; padding:0.7rem 1rem; font:inherit; font-size:1.02rem; font-weight:600; color:var(--btn-text); background:var(--btn-bg); border:none; border-radius:0.6rem; cursor:pointer; }
    .note { margin:1rem 0 0; font-size:0.86rem; color:var(--muted); }
  </style>
</head>
<body>
  <main>
    <h1>{{.Heading}}</h1>
    <p>{{.Intro}}</p>
    {{- if .ErrorMessage}}
    <p class="alert" role="alert">{{.ErrorMessage}}</p>
    {{- end}}
    <form method="post" action="/download/flyclip.lua">
      <label for="pin">{{.PINLabel}}</label>
      <input
        id="pin"
        name="pin"
        type="text"
        inputmode="numeric"
        pattern="[0-9]{4}"
        maxlength="4"
        {{- if .PINValue}}
        value="{{.PINValue}}"
        {{- end}}
        autocomplete="one-time-code"
        required
        autofocus
        aria-describedby="pin-hint">
      <p id="pin-hint" class="hint">{{.PINHint}}</p>
      <button type="submit" aria-describedby="pairing-token-note">{{.SubmitLabel}}</button>
      <p id="pairing-token-note" class="note">{{.TokenNote}}</p>
    </form>
  </main>
</body>
</html>
`))

var pairingClosedHTML = template.Must(template.New("pairing-closed").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.PageTitle}}</title>
  <style>
    :root { color-scheme: light dark; --bg:#f4f7fb; --card:#ffffff; --text:#0f172a; --muted:#475569; --border:#cbd5e1; }
    @media (prefers-color-scheme: dark) {
      :root { --bg:#0b101b; --card:#131a29; --text:#f1f5f9; --muted:#94a3b8; --border:#334155; }
    }
    * { box-sizing: border-box; }
    body { margin:0; min-height:100vh; padding:1.25rem 1rem; font-family:system-ui,-apple-system,Roboto,sans-serif; line-height:1.5; background:var(--bg); color:var(--text); display:grid; place-items:center; }
    main { width:100%; max-width:26rem; background:var(--card); border:1px solid var(--border); border-radius:0.9rem; padding:1.35rem; }
    h1 { margin:0 0 0.6rem; font-size:1.3rem; line-height:1.25; }
    p { margin:0; color:var(--muted); font-size:0.96rem; }
  </style>
</head>
<body>
  <main>
    <h1>{{.Heading}}</h1>
    <p>{{.Body}}</p>
  </main>
</body>
</html>
`))

// NewPairingService constructs a PairingService with safe defaults (5 min TTL, 3 attempts, crypto/rand PIN).
func NewPairingService(cfg PairingConfig) (*PairingService, error) {
	if cfg.Store == nil {
		return nil, errors.New("PairingService requires Store")
	}
	if cfg.Localizer == nil {
		return nil, errors.New("PairingService requires Localizer")
	}

	detectNet := cfg.DetectNetwork
	if detectNet == nil {
		detectNet = DetectLANNetworkInfo
	}
	ttl := cfg.TTL
	if ttl <= 0 {
		ttl = defaultPairingTTL
	}
	maxAttempts := cfg.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultPairingMaxAttempts
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	genPIN := cfg.GeneratePIN
	if genPIN == nil {
		genPIN = generatePairingPIN
	}

	return &PairingService{
		store:         cfg.Store,
		localizer:     cfg.Localizer,
		logger:        cfg.Logger,
		detectNetwork: detectNet,
		ttl:           ttl,
		maxAttempts:   maxAttempts,
		now:           nowFn,
		generatePIN:   genPIN,
		formTmpl:      pairingFormHTML,
		closedTmpl:    pairingClosedHTML,
	}, nil
}

// Start opens a fresh 5-minute temporary Wi-Fi pairing session with a random 4-digit PIN.
func (s *PairingService) Start() (PairingSnapshot, error) {
	pin, err := s.generatePIN()
	if err != nil {
		return PairingSnapshot{}, fmt.Errorf("generate pairing PIN: %w", err)
	}
	if !isFourDigitPIN(pin) {
		return PairingSnapshot{}, errors.New("invalid generated PIN format")
	}

	s.mu.Lock()
	now := s.now()
	s.sessionID++
	sessionID := s.sessionID
	s.active = true
	s.pin = pin
	s.expiresAt = now.Add(s.ttl)
	s.attemptsUsed = 0
	s.lastOutcome = PairingOutcomeNone
	snap := s.snapshotLocked(now)
	s.mu.Unlock()

	s.logger.Infof("pairing: session=%d started (ttl=%s)", sessionID, s.ttl)
	return snap, nil
}

// Cancel immediately closes an active pairing session (initiated by the user).
func (s *PairingService) Cancel() bool {
	return s.cancelWithOutcome(PairingOutcomeCancelled)
}

// CancelForConfigChange closes any active pairing session when LAN port or token changes.
func (s *PairingService) CancelForConfigChange() bool {
	return s.cancelWithOutcome(PairingOutcomeConfigChanged)
}

func (s *PairingService) cancelWithOutcome(outcome PairingOutcome) bool {
	s.mu.Lock()
	now := s.now()
	expired := s.expireIfNeededLocked(now)
	expiredSessionID := s.sessionID
	if !s.active {
		s.mu.Unlock()
		if expired {
			s.logger.Infof("pairing: session=%d expired", expiredSessionID)
		}
		return false
	}
	sessionID := s.sessionID
	s.active = false
	s.pin = ""
	s.expiresAt = time.Time{}
	s.attemptsUsed = 0
	s.lastOutcome = outcome
	s.mu.Unlock()

	s.logger.Infof("pairing: session=%d closed (reason=%s)", sessionID, outcome)
	return true
}

// Status returns the current pairing session snapshot, automatically expiring it if TTL elapsed.
func (s *PairingService) Status() PairingSnapshot {
	s.mu.Lock()
	now := s.now()
	expired := s.expireIfNeededLocked(now)
	sessionID := s.sessionID
	snap := s.snapshotLocked(now)
	s.mu.Unlock()

	if expired {
		s.logger.Infof("pairing: session=%d expired", sessionID)
	}
	return snap
}

// VerifyAndConsume atomically verifies pin against the active session.
// On success, the session is closed immediately (single-use).
// On failure, failed attempts increment and the session auto-closes at maxAttempts.
func (s *PairingService) VerifyAndConsume(provided string) pairingVerifyResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.expireIfNeededLocked(now)
	if !s.active {
		return pairingVerifyResult{Closed: true}
	}

	candidate := strings.TrimSpace(provided)
	if len(candidate) == len(s.pin) && subtle.ConstantTimeCompare([]byte(candidate), []byte(s.pin)) == 1 {
		s.active = false
		s.pin = ""
		s.expiresAt = time.Time{}
		s.attemptsUsed = 0
		s.lastOutcome = PairingOutcomeDownloaded
		return pairingVerifyResult{OK: true}
	}

	s.attemptsUsed++
	if s.attemptsUsed >= s.maxAttempts {
		s.active = false
		s.pin = ""
		s.expiresAt = time.Time{}
		s.attemptsUsed = 0
		s.lastOutcome = PairingOutcomeLocked
		return pairingVerifyResult{
			Closed:            true,
			Locked:            true,
			AttemptsRemaining: 0,
		}
	}

	return pairingVerifyResult{
		AttemptsRemaining: s.maxAttempts - s.attemptsUsed,
	}
}

func (s *PairingService) expireIfNeededLocked(now time.Time) bool {
	if s.active && !now.Before(s.expiresAt) {
		s.active = false
		s.pin = ""
		s.expiresAt = time.Time{}
		s.attemptsUsed = 0
		s.lastOutcome = PairingOutcomeExpired
		return true
	}
	return false
}

func (s *PairingService) snapshotLocked(now time.Time) PairingSnapshot {
	if !s.active {
		return PairingSnapshot{
			Active:      false,
			SessionID:   s.sessionID,
			LastOutcome: s.lastOutcome,
		}
	}

	rem := s.expiresAt.Sub(now)
	remSec := int((rem + time.Second - 1) / time.Second)
	if remSec < 0 {
		remSec = 0
	}
	attemptsRem := s.maxAttempts - s.attemptsUsed
	if attemptsRem < 0 {
		attemptsRem = 0
	}

	return PairingSnapshot{
		Active:            true,
		SessionID:         s.sessionID,
		PIN:               s.pin,
		PINSpaced:         spaceDigits(s.pin),
		RemainingSeconds:  remSec,
		AttemptsRemaining: attemptsRem,
	}
}

// Handler returns the page that LANServer shows to browsers on the LAN port. It answers everything
// with 403 unless a transfer is active.
func (s *PairingService) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'")

		cfg := s.store.Get()
		lang := s.localizer.ResolveHTTP(cfg.Language, r.Header.Get("Accept-Language"))
		clientAddr := r.RemoteAddr
		routeName := safePairingRoute(r.URL.Path)

		if !s.Status().Active {
			if routeName != "/favicon.ico" {
				s.logger.Warnf("pairing: client=%s HTTP %s %s rejected (session inactive)", clientAddr, r.Method, routeName)
			}
			s.renderClosedPage(w, r, lang, "pairing.closed_body")
			return
		}

		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		switch r.URL.Path {
		case "/":
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				s.logger.Warnf("pairing: client=%s HTTP %s / rejected (405 Method Not Allowed)", clientAddr, r.Method)
				w.Header().Set("Allow", "GET, HEAD")
				http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
				return
			}
			// The QR code in the Web UI opens /?pin=NNNN: only fill in the form here. The code is not
			// checked and no attempt is used until the form is submitted, and it is never logged.
			prefill := strings.TrimSpace(r.URL.Query().Get("pin"))
			if !isFourDigitPIN(prefill) {
				prefill = ""
			}
			if prefill != "" {
				s.logger.Infof("pairing: client=%s opened Wi-Fi PIN form (code prefilled from QR)", clientAddr)
			} else {
				s.logger.Infof("pairing: client=%s opened Wi-Fi PIN form", clientAddr)
			}
			s.renderPrefilledFormPage(w, r, lang, prefill)

		case "/download/flyclip.lua":
			if r.Method != http.MethodPost {
				s.logger.Warnf("pairing: client=%s HTTP %s /download/flyclip.lua rejected (405 Method Not Allowed)", clientAddr, r.Method)
				w.Header().Set("Allow", "POST")
				http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
				return
			}
			s.handleDownloadPost(w, r, cfg, lang, clientAddr)

		default:
			s.logger.Warnf("pairing: client=%s HTTP %s %s rejected (404 Not Found)", clientAddr, r.Method, routeName)
			http.NotFound(w, r)
		}
	})
}

func (s *PairingService) handleDownloadPost(w http.ResponseWriter, r *http.Request, cfg Config, lang string, clientAddr string) {
	r.Body = http.MaxBytesReader(w, r.Body, maxPairingFormBodyBytes)
	if err := r.ParseForm(); err != nil {
		// Still count malformed submissions against the 3-attempt limit to prevent bypass.
		res := s.VerifyAndConsume("")
		s.logFailedPIN(clientAddr, res, true)
		s.respondFailedPIN(w, r, lang, res)
		return
	}

	res := s.VerifyAndConsume(r.FormValue("pin"))
	if !res.OK {
		s.logFailedPIN(clientAddr, res, false)
		s.respondFailedPIN(w, r, lang, res)
		return
	}

	host := resolvePhoneRequestHost(r, s.detectNetwork)
	script, err := PersonalizePlugin(s.localizer, PluginPersonalizationParams{
		Host:       host,
		Port:       cfg.LANPort,
		Token:      cfg.Token,
		LangPref:   lang,
		VerboseLog: cfg.VerboseLog,
	})
	if err != nil {
		s.logger.Errorf("pairing: client=%s plugin personalization failed: %v", clientAddr, err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	s.logger.Infof("pairing: client=%s pin=ok type=flyclip.lua bytes=%d result=downloaded", clientAddr, len(script))
	writePluginAttachment(w, script)
}

func (s *PairingService) logFailedPIN(clientAddr string, res pairingVerifyResult, malformed bool) {
	kind := "invalid PIN"
	if malformed {
		kind = "malformed PIN form"
	}
	if res.Locked {
		s.logger.Warnf("pairing: client=%s pin=invalid (%s); session locked after max attempts", clientAddr, kind)
		return
	}
	if res.Closed {
		s.logger.Warnf("pairing: client=%s pin=rejected (%s); session already closed", clientAddr, kind)
		return
	}
	s.logger.Warnf("pairing: client=%s pin=invalid (%s, attempts_remaining=%d)", clientAddr, kind, res.AttemptsRemaining)
}

func safePairingRoute(path string) string {
	switch path {
	case "/", "/download/flyclip.lua", "/favicon.ico":
		return path
	default:
		return "<unknown-path>"
	}
}

func (s *PairingService) respondFailedPIN(w http.ResponseWriter, r *http.Request, lang string, res pairingVerifyResult) {
	if res.Locked {
		s.renderClosedPage(w, r, lang, "pairing.locked_body")
		return
	}
	if res.Closed {
		s.renderClosedPage(w, r, lang, "pairing.closed_body")
		return
	}
	errMsg := s.localizer.Tf(lang, "pairing.err_invalid_pin", res.AttemptsRemaining)
	s.renderFormPage(w, r, http.StatusUnauthorized, lang, errMsg)
}

func (s *PairingService) renderFormPage(w http.ResponseWriter, r *http.Request, statusCode int, lang, errMsg string) {
	s.renderForm(w, r, statusCode, lang, errMsg, "")
}

// renderPrefilledFormPage renders the PIN form with pin already in the field (opened from the QR
// code), or the empty form when pin is "". Focus stays on the PIN field either way.
func (s *PairingService) renderPrefilledFormPage(w http.ResponseWriter, r *http.Request, lang, pin string) {
	s.renderForm(w, r, http.StatusOK, lang, "", pin)
}

func (s *PairingService) renderForm(w http.ResponseWriter, r *http.Request, statusCode int, lang, errMsg, prefillPIN string) {
	hintKey := "pairing.pin_hint"
	if prefillPIN != "" {
		hintKey = "pairing.pin_hint_prefilled"
	}
	data := pairingFormPageData{
		Lang:         lang,
		PageTitle:    s.localizer.T(lang, "pairing.page_title"),
		Heading:      s.localizer.T(lang, "pairing.heading"),
		Intro:        s.localizer.T(lang, "pairing.intro"),
		PINLabel:     s.localizer.T(lang, "pairing.pin_label"),
		PINHint:      s.localizer.T(lang, hintKey),
		PINValue:     prefillPIN,
		SubmitLabel:  s.localizer.T(lang, "pairing.submit"),
		TokenNote:    s.localizer.T(lang, "pairing.token_note"),
		ErrorMessage: errMsg,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statusCode)
	if r.Method == http.MethodHead {
		return
	}
	_ = s.formTmpl.Execute(w, data)
}

func (s *PairingService) renderClosedPage(w http.ResponseWriter, r *http.Request, lang, bodyKey string) {
	data := pairingClosedPageData{
		Lang:      lang,
		PageTitle: s.localizer.T(lang, "pairing.closed_title"),
		Heading:   s.localizer.T(lang, "pairing.closed_heading"),
		Body:      s.localizer.T(lang, bodyKey),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	if r.Method == http.MethodHead {
		return
	}
	_ = s.closedTmpl.Execute(w, data)
}

// writePluginAttachment writes a personalized flyclip.lua file as a non-cacheable binary attachment
// so mobile browsers preserve the exact .lua filename without appending .txt.
func writePluginAttachment(w http.ResponseWriter, script string) {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="flyclip.lua"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(script))
}

func generatePairingPIN() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%04d", n.Int64()), nil
}

func isFourDigitPIN(pin string) bool {
	if len(pin) != pairingPINLength {
		return false
	}
	for i := 0; i < len(pin); i++ {
		if pin[i] < '0' || pin[i] > '9' {
			return false
		}
	}
	return true
}

// spaceDigits separates each character with a space (e.g. "4821" -> "4 8 2 1")
// so screen readers announce the 4-digit PIN digit by digit.
func spaceDigits(pin string) string {
	if len(pin) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(len(pin)*2 - 1)
	for i := 0; i < len(pin); i++ {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteByte(pin[i])
	}
	return b.String()
}

// resolvePhoneRequestHost extracts the reachable PC host/IP that the phone actually connected to
// (preferring r.Host if it is a usable LAN IPv4 or safe LAN hostname, then connection LocalAddr,
// and finally PrimaryIP from DetectLANNetworkInfo).
func resolvePhoneRequestHost(r *http.Request, detectNet func() LANNetworkInfo) string {
	if host := extractUsableHostHeader(r.Host); host != "" {
		return host
	}
	if localAddr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok && localAddr != nil {
		if tcpAddr, ok := localAddr.(*net.TCPAddr); ok && isUsableLANIPv4(tcpAddr.IP) {
			return tcpAddr.IP.To4().String()
		}
	}
	if detectNet != nil {
		return detectNet().PrimaryIP
	}
	return ""
}

func extractUsableHostHeader(rawHost string) string {
	h := strings.TrimSpace(rawHost)
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	if h == "" {
		return ""
	}
	if ip := net.ParseIP(h); ip != nil {
		if isUsableLANIPv4(ip) {
			return ip.To4().String()
		}
		return ""
	}
	lower := strings.ToLower(h)
	if lower == "localhost" {
		return ""
	}
	if isSafeLANHostname(h) {
		return h
	}
	return ""
}

func isSafeLANHostname(host string) bool {
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return false
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '.' {
			return false
		}
	}
	return true
}
