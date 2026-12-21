package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	shortTokenMinRunes = 8
	uiReadTimeout      = 10 * time.Second
	uiWriteTimeout     = 10 * time.Second
)

//go:embed web/*
var embeddedWebFS embed.FS

// LANPortSwitcher abstracts hot-rebinding of the LAN TCP listener for WebUIServer.
type LANPortSwitcher interface {
	SwitchPort(newPort int, commitFn func() error) (rebound bool, err error)
}

// WebUIConfig configures the localhost-only settings Web UI server.
type WebUIConfig struct {
	Store             *ConfigStore
	Localizer         *Localizer
	LANSwitcher       LANPortSwitcher
	Version           string
	DetectNetwork     func() LANNetworkInfo
	OnLanguageChanged func()
	ExtraRoutes       func(mux *http.ServeMux) // Extension seam for TASK-7.
}

// WebUIServer serves the semantic HTML settings panel strictly on 127.0.0.1:<uiPort>.
type WebUIServer struct {
	store             *ConfigStore
	localizer         *Localizer
	lanSwitcher       LANPortSwitcher
	version           string
	detectNetwork     func() LANNetworkInfo
	onLanguageChanged func()
	csrfToken         string
	tmpl              *template.Template
	mux               *http.ServeMux
	httpServer        *http.Server
	addr              string
}

type otherIPView struct {
	Name     string
	IP       string
	CopyAria string
}

type webUITextView struct {
	PageTitle          string
	Subtitle           string
	VersionLabel       string
	StatusSection      string
	LANIPLabel         string
	LANIPUnavailable   string
	OtherIPsSummary    string
	Copy               string
	CopyIPAria         string
	CopyPortAria       string
	CopyTokenAria      string
	SettingsSection    string
	LANPortLabel       string
	LANPortHint        string
	TokenLabel         string
	TokenHint          string
	TokenRegenerate    string
	TokenShortWarning  string
	OpenUIOnStartLabel string
	LanguageLabel      string
	LanguageAutoOption string
	Save               string
	SecuritySummary    string
	SecurityP1         string
	SecurityP2         string
	SecurityP3         string
}

type webUIFormView struct {
	LANPort       string
	Token         string
	OpenUIOnStart bool
	Language      string
}

type webUIPageData struct {
	Lang               string
	Version            string
	CSRFToken          string
	Network            LANNetworkInfo
	OtherIPs           []otherIPView
	Form               webUIFormView
	ShortToken         bool
	Languages          []LocaleInfo
	FlashMessage       string
	FlashIsError       bool
	T                  webUITextView
	ClientMessagesJSON template.JS
}

type clientMessages struct {
	TokenShortWarning string `json:"tokenShortWarning"`
	TokenRegenerated  string `json:"tokenRegenerated"`
	CopiedIP          string `json:"copiedIP"`
	CopiedPort        string `json:"copiedPort"`
	CopiedToken       string `json:"copiedToken"`
	CopyFailed        string `json:"copyFailed"`
	SaveFailed        string `json:"saveFailed"`
	RequestFailed     string `json:"requestFailed"`
}

type settingsAPIResponse struct {
	OK      bool    `json:"ok"`
	Message string  `json:"message"`
	Reload  bool    `json:"reload,omitempty"`
	Config  *Config `json:"config,omitempty"`
}

// NewWebUIServer constructs a WebUIServer with embedded templates, static assets, and CSRF protection.
func NewWebUIServer(cfg WebUIConfig) (*WebUIServer, error) {
	if cfg.Store == nil {
		return nil, errors.New("WebUIServer requires Store")
	}
	if cfg.Localizer == nil {
		return nil, errors.New("WebUIServer requires Localizer")
	}
	if cfg.LANSwitcher == nil {
		return nil, errors.New("WebUIServer requires LANSwitcher")
	}

	csrfToken, err := GenerateToken()
	if err != nil {
		return nil, fmt.Errorf("generate web ui csrf token: %w", err)
	}

	tmpl, err := template.ParseFS(embeddedWebFS, "web/index.html")
	if err != nil {
		return nil, fmt.Errorf("parse web ui template: %w", err)
	}

	detectNet := cfg.DetectNetwork
	if detectNet == nil {
		detectNet = DetectLANNetworkInfo
	}
	ver := strings.TrimSpace(cfg.Version)
	if ver == "" {
		ver = "dev"
	}

	s := &WebUIServer{
		store:             cfg.Store,
		localizer:         cfg.Localizer,
		lanSwitcher:       cfg.LANSwitcher,
		version:           ver,
		detectNetwork:     detectNet,
		onLanguageChanged: cfg.OnLanguageChanged,
		csrfToken:         csrfToken,
		tmpl:              tmpl,
		mux:               http.NewServeMux(),
	}

	staticSub, err := fs.Sub(embeddedWebFS, "web")
	if err != nil {
		return nil, fmt.Errorf("open embedded web assets: %w", err)
	}
	staticFS := http.StripPrefix("/static/", http.FileServer(http.FS(staticSub)))

	s.mux.HandleFunc("GET /{$}", s.handleIndex)
	s.mux.Handle("GET /static/style.css", staticFS)
	s.mux.Handle("GET /static/app.js", staticFS)
	s.mux.HandleFunc("POST /settings", s.handleSaveSettings)
	s.mux.HandleFunc("POST /api/token/generate", s.handleGenerateTokenJSON)
	s.mux.HandleFunc("POST /token/preview", s.handleGenerateTokenPreview)

	if cfg.ExtraRoutes != nil {
		cfg.ExtraRoutes(s.mux)
	}

	s.httpServer = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: uiReadTimeout,
		ReadTimeout:       uiReadTimeout,
		WriteTimeout:      uiWriteTimeout,
	}

	return s, nil
}

// Handler returns the HTTP handler wrapped with localhost Host-header validation and security headers.
func (s *WebUIServer) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAllowedLocalhostHost(r.Host) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'")
		s.mux.ServeHTTP(w, r)
	})
}

// Start binds strictly to 127.0.0.1:<uiPort> synchronously and begins serving HTTP requests.
func (s *WebUIServer) Start(uiPort int) (string, error) {
	bindAddr := fmt.Sprintf("127.0.0.1:%d", uiPort)
	ln, err := net.Listen("tcp", bindAddr)
	if err != nil {
		return "", fmt.Errorf("listen %s: %w", bindAddr, err)
	}
	s.addr = ln.Addr().String()
	go func() {
		_ = s.httpServer.Serve(ln)
	}()
	return s.URL(), nil
}

// URL returns the http://127.0.0.1:<port> URL of the running Web UI server.
func (s *WebUIServer) URL() string {
	if s.addr != "" {
		return "http://" + s.addr
	}
	return fmt.Sprintf("http://127.0.0.1:%d", s.store.Get().UIPort)
}

// Shutdown gracefully stops the local Web UI HTTP server.
func (s *WebUIServer) Shutdown(ctx context.Context) error {
	if s.httpServer == nil {
		return nil
	}
	return s.httpServer.Shutdown(ctx)
}

// CSRFToken returns the active per-process CSRF token (useful for tests and TASK-7 forms).
func (s *WebUIServer) CSRFToken() string {
	return s.csrfToken
}

func (s *WebUIServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	flashMsg := strings.TrimSpace(r.URL.Query().Get("status"))
	flashErr := strings.TrimSpace(r.URL.Query().Get("error"))
	isErr := false
	if flashErr != "" {
		flashMsg = flashErr
		isErr = true
	}

	form := webUIFormView{
		LANPort:       strconv.Itoa(cfg.LANPort),
		Token:         cfg.Token,
		OpenUIOnStart: cfg.OpenUIOnStart,
		Language:      cfg.Language,
	}
	s.renderIndex(w, http.StatusOK, cfg.Language, form, flashMsg, isErr)
}

func (s *WebUIServer) handleGenerateTokenJSON(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	if !s.validCSRF(r) {
		writeJSONResponse(w, http.StatusForbidden, map[string]any{
			"ok":      false,
			"message": s.localizer.T(cfg.Language, "ui.err_csrf"),
		})
		return
	}
	token, err := GenerateToken()
	if err != nil {
		writeJSONResponse(w, http.StatusInternalServerError, map[string]any{
			"ok":      false,
			"message": s.localizer.T(cfg.Language, "ui.err_save_failed"),
		})
		return
	}
	writeJSONResponse(w, http.StatusOK, map[string]any{
		"ok":    true,
		"token": token,
	})
}

// handleGenerateTokenPreview provides a no-JS fallback for the Regenerate token button:
// it generates a fresh 32-hex token and re-renders the form without saving to config.json.
func (s *WebUIServer) handleGenerateTokenPreview(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	if !s.validCSRF(r) {
		http.Error(w, s.localizer.T(cfg.Language, "ui.err_csrf"), http.StatusForbidden)
		return
	}
	newToken, err := GenerateToken()
	if err != nil {
		s.renderIndex(w, http.StatusInternalServerError, cfg.Language, webUIFormView{
			LANPort:       strconv.Itoa(cfg.LANPort),
			Token:         cfg.Token,
			OpenUIOnStart: cfg.OpenUIOnStart,
			Language:      cfg.Language,
		}, s.localizer.T(cfg.Language, "ui.err_save_failed"), true)
		return
	}

	lanPortStr := strings.TrimSpace(r.FormValue("lan_port"))
	if lanPortStr == "" {
		lanPortStr = strconv.Itoa(cfg.LANPort)
	}
	langPref := strings.TrimSpace(r.FormValue("language"))
	if !s.localizer.IsValidPreference(langPref) {
		langPref = cfg.Language
	}
	form := webUIFormView{
		LANPort:       lanPortStr,
		Token:         newToken,
		OpenUIOnStart: r.FormValue("open_ui_on_start") != "",
		Language:      langPref,
	}
	s.renderIndex(w, http.StatusOK, cfg.Language, form, s.localizer.T(cfg.Language, "ui.msg_token_regenerated"), false)
}

func (s *WebUIServer) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	cur := s.store.Get()
	wantsJSON := strings.Contains(r.Header.Get("Accept"), "application/json")

	if err := r.ParseForm(); err != nil {
		s.respondSettingsError(w, r, wantsJSON, http.StatusBadRequest, s.localizer.T(cur.Language, "ui.err_save_failed"))
		return
	}
	if !s.validCSRF(r) {
		s.respondSettingsError(w, r, wantsJSON, http.StatusForbidden, s.localizer.T(cur.Language, "ui.err_csrf"))
		return
	}

	rawPort := strings.TrimSpace(r.FormValue("lan_port"))
	newPort, err := strconv.Atoi(rawPort)
	if err != nil || newPort < 1 || newPort > 65535 {
		s.respondSettingsError(w, r, wantsJSON, http.StatusBadRequest, s.localizer.T(cur.Language, "ui.err_invalid_port"))
		return
	}
	if newPort == cur.UIPort {
		s.respondSettingsError(w, r, wantsJSON, http.StatusBadRequest, s.localizer.Tf(cur.Language, "ui.err_port_equals_ui", cur.UIPort))
		return
	}

	newToken := strings.TrimSpace(r.FormValue("token"))
	if newToken == "" {
		s.respondSettingsError(w, r, wantsJSON, http.StatusBadRequest, s.localizer.T(cur.Language, "ui.err_empty_token"))
		return
	}

	newLang := NormalizeLocale(r.FormValue("language"))
	if !s.localizer.IsValidPreference(newLang) {
		s.respondSettingsError(w, r, wantsJSON, http.StatusBadRequest, s.localizer.T(cur.Language, "ui.err_invalid_language"))
		return
	}

	openUIOnStart := r.FormValue("open_ui_on_start") != ""
	oldResolvedLang := s.localizer.Resolve(cur.Language)
	newResolvedLang := s.localizer.Resolve(newLang)

	var updated Config
	rebound, switchErr := s.lanSwitcher.SwitchPort(newPort, func() error {
		var saveErr error
		updated, saveErr = s.store.Update(func(c *Config) error {
			c.LANPort = newPort
			c.Token = newToken
			c.OpenUIOnStart = openUIOnStart
			c.Language = newLang
			return nil
		})
		return saveErr
	})
	if switchErr != nil {
		if errors.Is(switchErr, ErrLANPortBind) {
			s.respondSettingsError(w, r, wantsJSON, http.StatusConflict, s.localizer.Tf(cur.Language, "ui.err_port_busy", newPort))
			return
		}
		s.respondSettingsError(w, r, wantsJSON, http.StatusInternalServerError, s.localizer.T(cur.Language, "ui.err_save_failed"))
		return
	}

	langChanged := cur.Language != updated.Language || oldResolvedLang != newResolvedLang
	if langChanged && s.onLanguageChanged != nil {
		s.onLanguageChanged()
	}

	msgKey := "ui.msg_saved"
	var successMsg string
	if rebound {
		successMsg = s.localizer.Tf(updated.Language, "ui.msg_saved_rebound", updated.LANPort)
	} else {
		successMsg = s.localizer.T(updated.Language, msgKey)
	}

	if wantsJSON {
		writeJSONResponse(w, http.StatusOK, settingsAPIResponse{
			OK:      true,
			Message: successMsg,
			Reload:  oldResolvedLang != newResolvedLang,
			Config:  &updated,
		})
		return
	}

	http.Redirect(w, r, "/?status="+url.QueryEscape(successMsg), http.StatusSeeOther)
}

func (s *WebUIServer) respondSettingsError(w http.ResponseWriter, r *http.Request, wantsJSON bool, statusCode int, message string) {
	if wantsJSON {
		writeJSONResponse(w, statusCode, settingsAPIResponse{
			OK:      false,
			Message: message,
		})
		return
	}
	http.Redirect(w, r, "/?error="+url.QueryEscape(message), http.StatusSeeOther)
}

func (s *WebUIServer) renderIndex(w http.ResponseWriter, statusCode int, langPref string, form webUIFormView, flashMsg string, flashIsError bool) {
	resolvedLang := s.localizer.Resolve(langPref)
	netInfo := s.detectNetwork()

	otherIPs := make([]otherIPView, 0, len(netInfo.Others))
	for _, iface := range netInfo.Others {
		otherIPs = append(otherIPs, otherIPView{
			Name:     iface.Name,
			IP:       iface.IP,
			CopyAria: s.localizer.Tf(langPref, "ui.copy_other_ip_aria", iface.Name),
		})
	}

	tView := webUITextView{
		PageTitle:          s.localizer.T(langPref, "ui.page_title"),
		Subtitle:           s.localizer.T(langPref, "ui.subtitle"),
		VersionLabel:       s.localizer.T(langPref, "ui.version_label"),
		StatusSection:      s.localizer.T(langPref, "ui.status_section"),
		LANIPLabel:         s.localizer.T(langPref, "ui.lan_ip_label"),
		LANIPUnavailable:   s.localizer.T(langPref, "ui.lan_ip_unavailable"),
		OtherIPsSummary:    s.localizer.Tf(langPref, "ui.other_ips_summary", len(otherIPs)),
		Copy:               s.localizer.T(langPref, "ui.copy"),
		CopyIPAria:         s.localizer.T(langPref, "ui.copy_ip_aria"),
		CopyPortAria:       s.localizer.T(langPref, "ui.copy_port_aria"),
		CopyTokenAria:      s.localizer.T(langPref, "ui.copy_token_aria"),
		SettingsSection:    s.localizer.T(langPref, "ui.settings_section"),
		LANPortLabel:       s.localizer.T(langPref, "ui.lan_port_label"),
		LANPortHint:        s.localizer.T(langPref, "ui.lan_port_hint"),
		TokenLabel:         s.localizer.T(langPref, "ui.token_label"),
		TokenHint:          s.localizer.T(langPref, "ui.token_hint"),
		TokenRegenerate:    s.localizer.T(langPref, "ui.token_regenerate"),
		TokenShortWarning:  s.localizer.T(langPref, "ui.token_short_warning"),
		OpenUIOnStartLabel: s.localizer.T(langPref, "ui.open_ui_on_start_label"),
		LanguageLabel:      s.localizer.T(langPref, "ui.language_label"),
		LanguageAutoOption: s.localizer.Tf(langPref, "ui.language_auto", s.localizer.SystemLocaleName()),
		Save:               s.localizer.T(langPref, "ui.save"),
		SecuritySummary:    s.localizer.T(langPref, "ui.security_summary"),
		SecurityP1:         s.localizer.T(langPref, "ui.security_p1"),
		SecurityP2:         s.localizer.T(langPref, "ui.security_p2"),
		SecurityP3:         s.localizer.T(langPref, "ui.security_p3"),
	}

	jsPayload, _ := json.Marshal(clientMessages{
		TokenShortWarning: tView.TokenShortWarning,
		TokenRegenerated:  s.localizer.T(langPref, "ui.msg_token_regenerated"),
		CopiedIP:          s.localizer.T(langPref, "ui.msg_copied_ip"),
		CopiedPort:        s.localizer.T(langPref, "ui.msg_copied_port"),
		CopiedToken:       s.localizer.T(langPref, "ui.msg_copied_token"),
		CopyFailed:        s.localizer.T(langPref, "ui.msg_copy_failed"),
		SaveFailed:        s.localizer.T(langPref, "ui.err_save_failed"),
		RequestFailed:     s.localizer.T(langPref, "ui.err_request_failed"),
	})

	data := webUIPageData{
		Lang:               resolvedLang,
		Version:            s.version,
		CSRFToken:          s.csrfToken,
		Network:            netInfo,
		OtherIPs:           otherIPs,
		Form:               form,
		ShortToken:         isShortToken(form.Token),
		Languages:          s.localizer.Languages(),
		FlashMessage:       flashMsg,
		FlashIsError:       flashIsError,
		T:                  tView,
		ClientMessagesJSON: template.JS(jsPayload),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = s.tmpl.Execute(w, data)
}

func (s *WebUIServer) validCSRF(r *http.Request) bool {
	provided := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
	if provided == "" {
		provided = strings.TrimSpace(r.FormValue("csrf_token"))
	}
	if provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(s.csrfToken)) == 1
}

func isShortToken(token string) bool {
	trimmed := strings.TrimSpace(token)
	n := utf8.RuneCountInString(trimmed)
	return n > 0 && n < shortTokenMinRunes
}

func isAllowedLocalhostHost(hostHeader string) bool {
	h := strings.TrimSpace(strings.ToLower(hostHeader))
	if h == "" {
		return false
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

func writeJSONResponse(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}
