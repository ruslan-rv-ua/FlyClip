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
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	shortTokenMinRunes = 16
	uiReadTimeout      = 10 * time.Second
	uiWriteTimeout     = 10 * time.Second
)

//go:embed web/*
var embeddedWebFS embed.FS

// LANPortSwitcher abstracts hot-rebinding of the LAN TCP listener for WebUIServer.
type LANPortSwitcher interface {
	SwitchPort(newPort int, commitFn func() error) (rebound bool, err error)
}

// AutostartSwitch abstracts the "start with Windows" entry for WebUIServer.
type AutostartSwitch interface {
	Enabled() (bool, error)
	SetEnabled(on bool) error
}

// noAutostart stands in when WebUIConfig has no AutostartSwitch, so nothing reaches the registry.
type noAutostart struct{}

func (noAutostart) Enabled() (bool, error) { return false, nil }

func (noAutostart) SetEnabled(on bool) error {
	if on {
		return errors.New("autostart is not available")
	}
	return nil
}

// WebUIConfig configures the localhost-only settings Web UI server.
type WebUIConfig struct {
	Store             *ConfigStore
	Localizer         *Localizer
	LANSwitcher       LANPortSwitcher
	Pairing           *PairingService
	Logger            *ActivityLogger
	Version           string
	MaxLogLines       int
	DetectNetwork     func() LANNetworkInfo
	OpenFolder        func(dir string) error
	OnLanguageChanged func()
	Autostart         AutostartSwitch
	OnExit            func()                   // Shuts FlyClip down, like Exit in the tray menu.
	ExtraRoutes       func(mux *http.ServeMux) // Extension seam for extra local routes.
}

// WebUIServer serves the semantic HTML settings panel strictly on 127.0.0.1:<uiPort>.
type WebUIServer struct {
	store             *ConfigStore
	localizer         *Localizer
	lanSwitcher       LANPortSwitcher
	pairing           *PairingService
	logger            *ActivityLogger
	version           string
	maxLogLines       int
	detectNetwork     func() LANNetworkInfo
	openFolder        func(dir string) error
	onLanguageChanged func()
	onExit            func()
	autostart         AutostartSwitch
	csrfToken         string
	tmpl              *template.Template
	logTmpl           *template.Template
	exitTmpl          *template.Template
	mux               *http.ServeMux
	httpServer        *http.Server
	addr              string
}

type otherIPView struct {
	Name     string
	IP       string
	CopyAria string
}

type pluginIPOption struct {
	IP    string
	Label string
}

type pairingView struct {
	Active             bool
	SessionID          uint64
	URL                string
	URLUnavailable     string
	QRImageURL         string
	PIN                string
	PINSpaced          string
	PINAria            string
	RemainingSeconds   int
	RemainingFormatted string
	AttemptsRemaining  int
}

type webUITextView struct {
	PageTitle             string
	Subtitle              string
	VersionLabel          string
	NavLog                string
	HelpButton            string
	HelpTitle             string
	HelpIntro             string
	HelpClose             string
	LANIPLabel            string
	LANIPUnavailable      string
	OtherIPsSummary       string
	Copy                  string
	CopyIPAria            string
	CopyPortAria          string
	CopyTokenAria         string
	SettingsSection       string
	LANPortLabel          string
	LANPortHint           string
	TokenLabel            string
	TokenHint             string
	TokenRegenerate       string
	TokenShortWarning     string
	StartWithWindowsLabel string
	StartWithWindowsHint  string
	OpenUIOnStartLabel    string
	VerboseLogLabel       string
	VerboseLogHint        string
	ConfirmExitLabel      string
	ConfirmExitHint       string
	LanguageLabel         string
	LanguageAutoOption    string
	Save                  string
	PluginSection         string
	PluginIntro           string
	PluginIPLabel         string
	PluginIPHint          string
	PluginNoIPWarning     string
	PluginDownloadPC      string
	PluginWiFiStart       string
	PluginWiFiCancel      string
	PluginTokenNote       string
	PairingActiveHeading  string
	PairingActiveSteps    string
	PairingURLLabel       string
	PairingCopyURLAria    string
	PairingPINLabel       string
	PairingCopyPINAria    string
	PairingQRAlt          string
	PairingRemainingLabel string
	PairingAttemptsLabel  string
	SecuritySection       string
	SecurityP1            string
	SecurityP2            string
	SecurityP3            string
	ExitWarning           string
	ExitButton            string
	ExitConfirmTitle      string
	ExitCancel            string
}

// helpBlock is one headed part of the help. Fields are filled in this order on the page; empty ones
// are left out. In helpContent the texts are locale keys, in webUIPageData they are translated.
type helpBlock struct {
	Title        string
	Intro        string
	Steps        []string // numbered list
	Points       []string // bulleted list
	FirewallPort int      // shows the command that opens this LAN port in the firewall
	Note         string
	Parts        []helpBlock // subsections, one heading level lower
}

// helpContent returns the structure of the help with locale keys instead of texts.
func helpContent(lanPort int) []helpBlock {
	return []helpBlock{
		{
			Title:  "ui.help_need_title",
			Points: []string{"ui.help_need_pc", "ui.help_need_phone", "ui.help_need_network"},
		},
		{
			Title: "ui.help_get_title",
			Intro: "ui.help_get_intro",
			Parts: []helpBlock{
				{
					Title: "ui.help_get_pc_title",
					Steps: []string{"ui.help_get_pc_1", "ui.help_get_pc_2"},
				},
				{
					Title: "ui.help_get_wifi_title",
					Intro: "ui.help_get_wifi_intro",
					Steps: []string{"ui.help_get_wifi_1", "ui.help_get_wifi_2", "ui.help_get_wifi_3"},
					Note:  "ui.help_get_wifi_qr",
				},
			},
		},
		{
			Title: "ui.help_import_title",
			Steps: []string{"ui.help_import_1", "ui.help_import_2", "ui.help_import_3"},
		},
		{
			Title: "ui.help_check_title",
			Steps: []string{"ui.help_check_1", "ui.help_check_2", "ui.help_check_3"},
			Note:  "ui.help_check_paste",
		},
		{
			Title: "ui.help_token_title",
			Intro: "ui.help_token_intro",
			Steps: []string{"ui.help_token_1", "ui.help_token_2"},
		},
		{
			Title: "ui.help_trouble_title",
			Parts: []helpBlock{
				{
					Title:  "ui.help_nopc_title",
					Intro:  "ui.help_nopc_intro",
					Points: []string{"ui.help_nopc_1", "ui.help_nopc_2", "ui.help_nopc_3"},
				},
				{
					Title: "ui.help_address_title",
					Steps: []string{"ui.help_address_1", "ui.help_address_2", "ui.help_address_3"},
					Note:  "ui.help_address_result",
				},
				{
					Title:        "ui.help_firewall_title",
					Steps:        []string{"ui.help_firewall_1", "ui.help_firewall_2", "ui.help_firewall_3"},
					FirewallPort: lanPort,
				},
				{
					Title:  "ui.help_pin_title",
					Points: []string{"ui.help_pin_1", "ui.help_pin_2"},
				},
				{
					Title:  "ui.help_networks_title",
					Points: []string{"ui.help_networks_1", "ui.help_networks_2"},
				},
				{
					Title:  "ui.help_stale_title",
					Intro:  "ui.help_stale_intro",
					Points: []string{"ui.help_stale_1", "ui.help_stale_2", "ui.help_stale_3"},
				},
			},
		},
	}
}

// translateHelp replaces the locale keys in blocks with texts in the given language.
func (s *WebUIServer) translateHelp(langPref string, blocks []helpBlock) []helpBlock {
	text := func(key string) string {
		if key == "" {
			return ""
		}
		return s.localizer.T(langPref, key)
	}
	texts := func(keys []string) []string {
		out := make([]string, len(keys))
		for i, key := range keys {
			out[i] = text(key)
		}
		return out
	}
	out := make([]helpBlock, len(blocks))
	for i, b := range blocks {
		out[i] = helpBlock{
			Title:        text(b.Title),
			Intro:        text(b.Intro),
			Steps:        texts(b.Steps),
			Points:       texts(b.Points),
			FirewallPort: b.FirewallPort,
			Note:         text(b.Note),
			Parts:        s.translateHelp(langPref, b.Parts),
		}
	}
	return out
}

type webUIFormView struct {
	LANPort          string
	Token            string
	StartWithWindows bool
	OpenUIOnStart    bool
	VerboseLog       bool
	ConfirmExit      bool
	Language         string
}

type webUIPageData struct {
	Lang               string
	Version            string
	CSRFToken          string
	Network            LANNetworkInfo
	OtherIPs           []otherIPView
	PluginIPOptions    []pluginIPOption
	SelectedPluginIP   string
	DownloadPluginURL  string
	SavedLANPort       int
	SavedConfirmExit   bool
	Pairing            pairingView
	Form               webUIFormView
	ShortToken         bool
	Languages          []LocaleInfo
	FlashMessage       string
	FlashIsError       bool
	T                  webUITextView
	Help               []helpBlock
	ClientMessagesJSON template.JS
}

// webUIExitPageData fills exit.html: the question before the exit, or the last page after it.
type webUIExitPageData struct {
	Lang       string
	Closed     bool
	Title      string
	Text       string
	CancelText string
	ExitText   string
	CSRFToken  string
	StyleNonce string
	Styles     template.CSS
}

type clientMessages struct {
	TokenShortWarning string `json:"tokenShortWarning"`
	TokenRegenerated  string `json:"tokenRegenerated"`
	CopiedIP          string `json:"copiedIP"`
	CopiedPort        string `json:"copiedPort"`
	CopiedToken       string `json:"copiedToken"`
	CopiedURL         string `json:"copiedURL"`
	CopiedPIN         string `json:"copiedPIN"`
	CopiedLog         string `json:"copiedLog"`
	CopyFailed        string `json:"copyFailed"`
	SaveFailed        string `json:"saveFailed"`
	PairingStartFail  string `json:"pairingStartFailed"`
	OpenFolderFailed  string `json:"openFolderFailed"`
	RequestFailed     string `json:"requestFailed"`
}

type webUILogTextView struct {
	PageTitle       string
	Heading         string
	Subtitle        string
	VersionLabel    string
	BackSettings    string
	SectionHeading  string
	VerboseBadgeOn  string
	VerboseBadgeOff string
	ErrorsOnly      string
	Refresh         string
	Copy            string
	CopyAria        string
	OpenFolder      string
}

type webUILogPageData struct {
	Lang               string
	Version            string
	CSRFToken          string
	VerboseEnabled     bool
	ErrorsOnly         bool
	HasEntries         bool
	EntryCount         int
	MaxLines           int
	CountSummary       string
	EmptyMessage       string
	LogText            string
	FlashMessage       string
	FlashIsError       bool
	T                  webUILogTextView
	ClientMessagesJSON template.JS
}

type logAPIResponse struct {
	OK             bool     `json:"ok"`
	Message        string   `json:"message,omitempty"`
	ErrorsOnly     bool     `json:"errors_only"`
	VerboseEnabled bool     `json:"verbose_enabled"`
	Entries        []string `json:"entries"`
	LogText        string   `json:"log_text"`
	CountSummary   string   `json:"count_summary"`
	EmptyMessage   string   `json:"empty_message"`
}

type settingsAPIResponse struct {
	OK            bool    `json:"ok"`
	Message       string  `json:"message"`
	Field         string  `json:"field,omitempty"` // the form field an error is about
	Reload        bool    `json:"reload,omitempty"`
	PairingClosed bool    `json:"pairing_closed,omitempty"`
	Config        *Config `json:"config,omitempty"`
	// AutostartOn is the real state in Windows after the save.
	AutostartOn     bool `json:"autostart_on"`
	AutostartFailed bool `json:"autostart_failed,omitempty"`
}

type pairingAPIResponse struct {
	OK             bool            `json:"ok"`
	Message        string          `json:"message,omitempty"`
	Status         PairingSnapshot `json:"status"`
	URL            string          `json:"url,omitempty"`
	URLUnavailable string          `json:"url_unavailable,omitempty"`
	QRImageURL     string          `json:"qr_url,omitempty"`
	PINAria        string          `json:"pin_aria,omitempty"`
	LANPort        int             `json:"lan_port"`
	OutcomeMessage string          `json:"outcome_message,omitempty"`
	OutcomeIsError bool            `json:"outcome_is_error,omitempty"`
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
	logTmpl, err := template.ParseFS(embeddedWebFS, "web/log.html")
	if err != nil {
		return nil, fmt.Errorf("parse web ui log template: %w", err)
	}

	exitTmpl, err := template.ParseFS(embeddedWebFS, "web/exit.html")
	if err != nil {
		return nil, fmt.Errorf("parse web ui exit template: %w", err)
	}

	detectNet := cfg.DetectNetwork
	if detectNet == nil {
		detectNet = DetectLANNetworkInfo
	}
	logger := cfg.Logger
	if logger == nil {
		logger = NewActivityLogger(ActivityLoggerConfig{
			DataDir: cfg.Store.DataDir(),
			IsVerbose: func() bool {
				return cfg.Store.Get().VerboseLog
			},
		})
	}
	openFolder := cfg.OpenFolder
	if openFolder == nil {
		openFolder = OpenLocalPath
	}
	maxLogLines := cfg.MaxLogLines
	if maxLogLines <= 0 {
		maxLogLines = DefaultLogViewLines
	}
	pairing := cfg.Pairing
	if pairing == nil {
		pairing, err = NewPairingService(PairingConfig{
			Store:         cfg.Store,
			Localizer:     cfg.Localizer,
			Logger:        logger,
			DetectNetwork: detectNet,
		})
		if err != nil {
			return nil, fmt.Errorf("init default pairing service: %w", err)
		}
	}
	autostart := cfg.Autostart
	if autostart == nil {
		autostart = noAutostart{}
	}
	ver := strings.TrimSpace(cfg.Version)
	if ver == "" {
		ver = "dev"
	}

	s := &WebUIServer{
		store:             cfg.Store,
		localizer:         cfg.Localizer,
		lanSwitcher:       cfg.LANSwitcher,
		pairing:           pairing,
		logger:            logger,
		version:           ver,
		maxLogLines:       maxLogLines,
		detectNetwork:     detectNet,
		openFolder:        openFolder,
		onLanguageChanged: cfg.OnLanguageChanged,
		onExit:            cfg.OnExit,
		autostart:         autostart,
		csrfToken:         csrfToken,
		tmpl:              tmpl,
		logTmpl:           logTmpl,
		exitTmpl:          exitTmpl,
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
	s.mux.HandleFunc("GET /download/flyclip.lua", s.handleDownloadPlugin)
	s.mux.HandleFunc("POST /settings", s.handleSaveSettings)
	s.mux.HandleFunc("POST /api/token/generate", s.handleGenerateTokenJSON)
	s.mux.HandleFunc("POST /token/preview", s.handleGenerateTokenPreview)
	s.mux.HandleFunc("GET /api/pairing/status", s.handlePairingStatusJSON)
	s.mux.HandleFunc("GET /api/pairing/qr.svg", s.handlePairingQRSVG)
	s.mux.HandleFunc("POST /api/pairing/start", s.handlePairingStartJSON)
	s.mux.HandleFunc("POST /api/pairing/cancel", s.handlePairingCancelJSON)
	s.mux.HandleFunc("POST /pairing/start", s.handlePairingStartForm)
	s.mux.HandleFunc("POST /pairing/cancel", s.handlePairingCancelForm)
	s.mux.HandleFunc("GET /log", s.handleLogPage)
	s.mux.HandleFunc("GET /api/log", s.handleLogJSON)
	s.mux.HandleFunc("POST /log/open-folder", s.handleOpenLogFolder)
	s.mux.HandleFunc("POST /exit", s.handleExit)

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
			s.logger.Warnf("webui: rejected request from %s with non-localhost Host header", r.RemoteAddr)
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
	selectedIP := strings.TrimSpace(r.URL.Query().Get("ip"))
	isErr := false
	if flashErr != "" {
		flashMsg = flashErr
		isErr = true
	}

	form := webUIFormView{
		LANPort:          strconv.Itoa(cfg.LANPort),
		Token:            cfg.Token,
		StartWithWindows: s.autostartEnabled(),
		OpenUIOnStart:    cfg.OpenUIOnStart,
		VerboseLog:       cfg.VerboseLog,
		ConfirmExit:      cfg.ConfirmExit,
		Language:         cfg.Language,
	}
	s.renderIndex(w, http.StatusOK, cfg.Language, form, selectedIP, flashMsg, isErr)
}

func (s *WebUIServer) handleDownloadPlugin(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	netInfo := s.detectNetwork()
	host := selectPluginIP(netInfo, r.URL.Query().Get("ip"))

	script, err := PersonalizePlugin(s.localizer, PluginPersonalizationParams{
		Host:       host,
		Port:       cfg.LANPort,
		Token:      cfg.Token,
		LangPref:   cfg.Language,
		VerboseLog: cfg.VerboseLog,
	})
	if err != nil {
		s.logger.Errorf("webui: plugin personalization failed: %v", err)
		http.Error(w, s.localizer.T(cfg.Language, "ui.err_download_failed"), http.StatusInternalServerError)
		return
	}
	s.logger.Infof("webui: personalized flyclip.lua downloaded on PC (bytes=%d, verbose=%t)", len(script), cfg.VerboseLog)
	writePluginAttachment(w, script)
}

func (s *WebUIServer) handlePairingStatusJSON(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	snap := s.pairing.Status()
	selectedIP := selectPluginIP(s.detectNetwork(), r.URL.Query().Get("ip"))
	writeJSONResponse(w, http.StatusOK, s.buildPairingAPIResponse(cfg, snap, selectedIP, ""))
}

// handlePairingQRSVG serves the QR code for the active Wi-Fi transfer: the phone page address on the
// selected LAN IP with the one-time code prefilled. Without an active session or a LAN IP there is
// nothing to scan, so it answers 404 (the dialog hides the image then).
func (s *WebUIServer) handlePairingQRSVG(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	snap := s.pairing.Status()
	selectedIP := selectPluginIP(s.detectNetwork(), r.URL.Query().Get("ip"))
	if !snap.Active || snap.PIN == "" || selectedIP == "" {
		http.NotFound(w, r)
		return
	}
	svg, err := QRCodeSVG(pairingPhoneQRURL(selectedIP, cfg.LANPort, snap.PIN))
	if err != nil {
		s.logger.Errorf("webui: pairing QR code generation failed: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(svg))
}

// pairingQRImageURL is the Web UI address of the QR image; the session number keeps the browser
// from showing a QR code of an earlier transfer.
func pairingQRImageURL(selectedIP string, sessionID uint64) string {
	q := url.Values{}
	q.Set("ip", selectedIP)
	q.Set("session", strconv.FormatUint(sessionID, 10))
	return "/api/pairing/qr.svg?" + q.Encode()
}

func (s *WebUIServer) handlePairingStartJSON(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	if !s.validCSRF(r) {
		writeJSONResponse(w, http.StatusForbidden, map[string]any{
			"ok":      false,
			"message": s.localizer.T(cfg.Language, "ui.err_csrf"),
		})
		return
	}
	_ = r.ParseForm()
	selectedIP := selectPluginIP(s.detectNetwork(), r.FormValue("ip"))

	snap, err := s.pairing.Start()
	if err != nil {
		writeJSONResponse(w, http.StatusInternalServerError, map[string]any{
			"ok":      false,
			"message": s.localizer.T(cfg.Language, "ui.err_pairing_start"),
		})
		return
	}

	msg := s.localizer.Tf(cfg.Language, "ui.msg_pairing_started", snap.PINSpaced)
	writeJSONResponse(w, http.StatusOK, s.buildPairingAPIResponse(cfg, snap, selectedIP, msg))
}

func (s *WebUIServer) handlePairingCancelJSON(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	if !s.validCSRF(r) {
		writeJSONResponse(w, http.StatusForbidden, map[string]any{
			"ok":      false,
			"message": s.localizer.T(cfg.Language, "ui.err_csrf"),
		})
		return
	}
	s.pairing.Cancel()
	snap := s.pairing.Status()
	selectedIP := selectPluginIP(s.detectNetwork(), r.URL.Query().Get("ip"))
	msg := s.localizer.T(cfg.Language, "ui.msg_pairing_cancelled")
	writeJSONResponse(w, http.StatusOK, s.buildPairingAPIResponse(cfg, snap, selectedIP, msg))
}

func (s *WebUIServer) handlePairingStartForm(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	if !s.validCSRF(r) {
		http.Redirect(w, r, "/?error="+url.QueryEscape(s.localizer.T(cfg.Language, "ui.err_csrf")), http.StatusSeeOther)
		return
	}
	selectedIP := selectPluginIP(s.detectNetwork(), r.FormValue("ip"))
	snap, err := s.pairing.Start()
	if err != nil {
		http.Redirect(w, r, "/?error="+url.QueryEscape(s.localizer.T(cfg.Language, "ui.err_pairing_start")), http.StatusSeeOther)
		return
	}
	msg := s.localizer.Tf(cfg.Language, "ui.msg_pairing_started", snap.PINSpaced)
	q := url.Values{}
	q.Set("status", msg)
	if selectedIP != "" {
		q.Set("ip", selectedIP)
	}
	http.Redirect(w, r, "/?"+q.Encode(), http.StatusSeeOther)
}

func (s *WebUIServer) handlePairingCancelForm(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	if !s.validCSRF(r) {
		http.Redirect(w, r, "/?error="+url.QueryEscape(s.localizer.T(cfg.Language, "ui.err_csrf")), http.StatusSeeOther)
		return
	}
	s.pairing.Cancel()
	msg := s.localizer.T(cfg.Language, "ui.msg_pairing_cancelled")
	http.Redirect(w, r, "/?status="+url.QueryEscape(msg), http.StatusSeeOther)
}

func (s *WebUIServer) buildPairingAPIResponse(cfg Config, snap PairingSnapshot, selectedIP, msg string) pairingAPIResponse {
	resp := pairingAPIResponse{
		OK:      true,
		Message: msg,
		Status:  snap,
		LANPort: cfg.LANPort,
	}
	if selectedIP != "" {
		resp.URL = fmt.Sprintf("http://%s:%d", selectedIP, cfg.LANPort)
		if snap.Active {
			resp.QRImageURL = pairingQRImageURL(selectedIP, snap.SessionID)
		}
	} else {
		resp.URLUnavailable = s.localizer.Tf(cfg.Language, "ui.pairing_url_unavailable", cfg.LANPort)
	}
	if snap.Active && snap.PINSpaced != "" {
		resp.PINAria = s.localizer.Tf(cfg.Language, "ui.pairing_pin_aria", snap.PINSpaced)
	}
	if !snap.Active {
		resp.OutcomeMessage, resp.OutcomeIsError = s.pairingOutcomeMessage(cfg.Language, snap.LastOutcome)
	}
	return resp
}

func (s *WebUIServer) pairingOutcomeMessage(langPref string, outcome PairingOutcome) (string, bool) {
	switch outcome {
	case PairingOutcomeDownloaded:
		return s.localizer.T(langPref, "ui.msg_pairing_downloaded"), false
	case PairingOutcomeCancelled:
		return s.localizer.T(langPref, "ui.msg_pairing_cancelled"), false
	case PairingOutcomeExpired:
		return s.localizer.T(langPref, "ui.msg_pairing_expired"), false
	case PairingOutcomeLocked:
		return s.localizer.T(langPref, "ui.msg_pairing_locked"), true
	case PairingOutcomeConfigChanged:
		return s.localizer.T(langPref, "ui.msg_pairing_closed_by_config"), false
	default:
		return "", false
	}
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
			LANPort:          strconv.Itoa(cfg.LANPort),
			Token:            cfg.Token,
			StartWithWindows: s.autostartEnabled(),
			OpenUIOnStart:    cfg.OpenUIOnStart,
			VerboseLog:       cfg.VerboseLog,
			ConfirmExit:      cfg.ConfirmExit,
			Language:         cfg.Language,
		}, "", s.localizer.T(cfg.Language, "ui.err_save_failed"), true)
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
		LANPort:          lanPortStr,
		Token:            newToken,
		StartWithWindows: r.FormValue("start_with_windows") != "",
		OpenUIOnStart:    r.FormValue("open_ui_on_start") != "",
		VerboseLog:       r.FormValue("verbose_log") != "",
		ConfirmExit:      r.FormValue("confirm_exit") != "",
		Language:         langPref,
	}
	s.renderIndex(w, http.StatusOK, cfg.Language, form, "", s.localizer.T(cfg.Language, "ui.msg_token_regenerated"), false)
}

func (s *WebUIServer) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	cur := s.store.Get()
	wantsJSON := strings.Contains(r.Header.Get("Accept"), "application/json")

	if err := r.ParseForm(); err != nil {
		s.respondSettingsError(w, r, wantsJSON, http.StatusBadRequest, "", s.localizer.T(cur.Language, "ui.err_save_failed"))
		return
	}
	if !s.validCSRF(r) {
		s.logger.Warnf("webui: rejected POST /settings (invalid CSRF token)")
		s.respondSettingsError(w, r, wantsJSON, http.StatusForbidden, "", s.localizer.T(cur.Language, "ui.err_csrf"))
		return
	}

	rawPort := strings.TrimSpace(r.FormValue("lan_port"))
	newPort, err := strconv.Atoi(rawPort)
	if err != nil || newPort < 1 || newPort > 65535 {
		s.respondSettingsError(w, r, wantsJSON, http.StatusBadRequest, "lan_port", s.localizer.T(cur.Language, "ui.err_invalid_port"))
		return
	}
	if newPort == cur.UIPort {
		s.respondSettingsError(w, r, wantsJSON, http.StatusBadRequest, "lan_port", s.localizer.Tf(cur.Language, "ui.err_port_equals_ui", cur.UIPort))
		return
	}

	newToken := strings.TrimSpace(r.FormValue("token"))
	if newToken == "" {
		s.respondSettingsError(w, r, wantsJSON, http.StatusBadRequest, "token", s.localizer.T(cur.Language, "ui.err_empty_token"))
		return
	}

	newLang := NormalizeLocale(r.FormValue("language"))
	if !s.localizer.IsValidPreference(newLang) {
		s.respondSettingsError(w, r, wantsJSON, http.StatusBadRequest, "", s.localizer.T(cur.Language, "ui.err_invalid_language"))
		return
	}

	startWithWindows := r.FormValue("start_with_windows") != ""
	openUIOnStart := r.FormValue("open_ui_on_start") != ""
	verboseLog := r.FormValue("verbose_log") != ""
	confirmExit := r.FormValue("confirm_exit") != ""
	oldResolvedLang := s.localizer.Resolve(cur.Language)
	newResolvedLang := s.localizer.Resolve(newLang)

	var updated Config
	rebound, switchErr := s.lanSwitcher.SwitchPort(newPort, func() error {
		var saveErr error
		updated, saveErr = s.store.Update(func(c *Config) error {
			c.LANPort = newPort
			c.Token = newToken
			c.StartWithWindows = startWithWindows
			c.OpenUIOnStart = openUIOnStart
			c.VerboseLog = verboseLog
			c.ConfirmExit = confirmExit
			c.Language = newLang
			return nil
		})
		return saveErr
	})
	if switchErr != nil {
		s.logger.Errorf("settings: save or port switch failed (lan_port=%d): %v", newPort, switchErr)
		if errors.Is(switchErr, ErrLANPortBind) {
			s.respondSettingsError(w, r, wantsJSON, http.StatusConflict, "lan_port", s.localizer.Tf(cur.Language, "ui.err_port_busy", newPort))
			return
		}
		s.respondSettingsError(w, r, wantsJSON, http.StatusInternalServerError, "", s.localizer.T(cur.Language, "ui.err_save_failed"))
		return
	}

	if !cur.VerboseLog && updated.VerboseLog {
		s.logger.Infof("settings: verbose diagnostic logging enabled")
	} else if cur.VerboseLog && !updated.VerboseLog {
		s.logger.InfoAlwaysf("settings: verbose diagnostic logging disabled")
	}
	s.logger.Infof(
		"settings: saved (lan_port=%d, rebound=%t, token_changed=%t, start_with_windows=%t, open_ui_on_start=%t, verbose_log=%t, confirm_exit=%t, language=%q)",
		updated.LANPort,
		rebound,
		cur.Token != updated.Token,
		updated.StartWithWindows,
		updated.OpenUIOnStart,
		updated.VerboseLog,
		updated.ConfirmExit,
		updated.Language,
	)

	autostartErr := s.autostart.SetEnabled(startWithWindows)
	if autostartErr != nil {
		s.logger.Errorf("settings: failed to change autostart (on=%t): %v", startWithWindows, autostartErr)
	}

	langChanged := cur.Language != updated.Language || oldResolvedLang != newResolvedLang
	if langChanged && s.onLanguageChanged != nil {
		s.onLanguageChanged()
	}

	pairingClosed := false
	if (cur.LANPort != updated.LANPort || cur.Token != updated.Token) && s.pairing != nil {
		pairingClosed = s.pairing.CancelForConfigChange()
	}

	msgKey := "ui.msg_saved"
	var successMsg string
	if rebound {
		successMsg = s.localizer.Tf(updated.Language, "ui.msg_saved_rebound", updated.LANPort)
	} else {
		successMsg = s.localizer.T(updated.Language, msgKey)
	}
	if pairingClosed {
		successMsg = successMsg + " " + s.localizer.T(updated.Language, "ui.msg_pairing_closed_by_config")
	}

	if autostartErr != nil {
		key := "ui.err_autostart"
		if errors.Is(autostartErr, errAutostartPathTooLong) {
			key = "ui.err_autostart_path"
		}
		successMsg = successMsg + " " + s.localizer.T(updated.Language, key)
	}

	if wantsJSON {
		writeJSONResponse(w, http.StatusOK, settingsAPIResponse{
			OK:              true,
			Message:         successMsg,
			Reload:          oldResolvedLang != newResolvedLang,
			PairingClosed:   pairingClosed,
			Config:          &updated,
			AutostartOn:     s.autostartEnabled(),
			AutostartFailed: autostartErr != nil,
		})
		return
	}

	param := "status"
	if autostartErr != nil {
		param = "error"
	}
	http.Redirect(w, r, "/?"+param+"="+url.QueryEscape(successMsg), http.StatusSeeOther)
}

// autostartEnabled reads the state from Windows each time: the user can also change it there.
func (s *WebUIServer) autostartEnabled() bool {
	on, err := s.autostart.Enabled()
	if err != nil {
		s.logger.Errorf("webui: failed to read the autostart state: %v", err)
	}
	return on
}

func (s *WebUIServer) respondSettingsError(w http.ResponseWriter, r *http.Request, wantsJSON bool, statusCode int, field, message string) {
	if wantsJSON {
		writeJSONResponse(w, statusCode, settingsAPIResponse{
			OK:      false,
			Message: message,
			Field:   field,
		})
		return
	}
	http.Redirect(w, r, "/?error="+url.QueryEscape(message), http.StatusSeeOther)
}

func (s *WebUIServer) renderIndex(w http.ResponseWriter, statusCode int, langPref string, form webUIFormView, requestedIP, flashMsg string, flashIsError bool) {
	resolvedLang := s.localizer.Resolve(langPref)
	netInfo := s.detectNetwork()
	savedCfg := s.store.Get()

	otherIPs := make([]otherIPView, 0, len(netInfo.Others))
	for _, iface := range netInfo.Others {
		otherIPs = append(otherIPs, otherIPView{
			Name:     iface.Name,
			IP:       iface.IP,
			CopyAria: s.localizer.Tf(langPref, "ui.copy_other_ip_aria", iface.Name),
		})
	}

	pluginIPOptions := buildPluginIPOptions(netInfo)
	selectedPluginIP := selectPluginIP(netInfo, requestedIP)
	downloadURL := "/download/flyclip.lua"
	if selectedPluginIP != "" && selectedPluginIP != netInfo.PrimaryIP {
		downloadURL = "/download/flyclip.lua?ip=" + url.QueryEscape(selectedPluginIP)
	}

	snap := s.pairing.Status()
	pView := pairingView{
		Active:             snap.Active,
		SessionID:          snap.SessionID,
		PIN:                snap.PIN,
		PINSpaced:          snap.PINSpaced,
		RemainingSeconds:   snap.RemainingSeconds,
		RemainingFormatted: formatCountdownMMSS(snap.RemainingSeconds),
		AttemptsRemaining:  snap.AttemptsRemaining,
	}
	if selectedPluginIP != "" {
		pView.URL = fmt.Sprintf("http://%s:%d", selectedPluginIP, savedCfg.LANPort)
		if snap.Active {
			pView.QRImageURL = pairingQRImageURL(selectedPluginIP, snap.SessionID)
		}
	} else {
		pView.URLUnavailable = s.localizer.Tf(langPref, "ui.pairing_url_unavailable", savedCfg.LANPort)
	}
	if snap.Active && snap.PINSpaced != "" {
		pView.PINAria = s.localizer.Tf(langPref, "ui.pairing_pin_aria", snap.PINSpaced)
	}

	tView := webUITextView{
		PageTitle:             s.localizer.T(langPref, "ui.page_title"),
		Subtitle:              s.localizer.T(langPref, "ui.subtitle"),
		VersionLabel:          s.localizer.T(langPref, "ui.version_label"),
		NavLog:                s.localizer.T(langPref, "ui.nav_log"),
		HelpButton:            s.localizer.T(langPref, "ui.help_button"),
		HelpTitle:             s.localizer.T(langPref, "ui.help_title"),
		HelpIntro:             s.localizer.T(langPref, "ui.help_intro"),
		HelpClose:             s.localizer.T(langPref, "ui.help_close"),
		LANIPLabel:            s.localizer.T(langPref, "ui.lan_ip_label"),
		LANIPUnavailable:      s.localizer.T(langPref, "ui.lan_ip_unavailable"),
		OtherIPsSummary:       s.localizer.Tf(langPref, "ui.other_ips_summary", len(otherIPs)),
		Copy:                  s.localizer.T(langPref, "ui.copy"),
		CopyIPAria:            s.localizer.T(langPref, "ui.copy_ip_aria"),
		CopyPortAria:          s.localizer.T(langPref, "ui.copy_port_aria"),
		CopyTokenAria:         s.localizer.T(langPref, "ui.copy_token_aria"),
		SettingsSection:       s.localizer.T(langPref, "ui.settings_section"),
		LANPortLabel:          s.localizer.T(langPref, "ui.lan_port_label"),
		LANPortHint:           s.localizer.T(langPref, "ui.lan_port_hint"),
		TokenLabel:            s.localizer.T(langPref, "ui.token_label"),
		TokenHint:             s.localizer.T(langPref, "ui.token_hint"),
		TokenRegenerate:       s.localizer.T(langPref, "ui.token_regenerate"),
		TokenShortWarning:     s.localizer.T(langPref, "ui.token_short_warning"),
		StartWithWindowsLabel: s.localizer.T(langPref, "ui.start_with_windows_label"),
		StartWithWindowsHint:  s.localizer.T(langPref, "ui.start_with_windows_hint"),
		OpenUIOnStartLabel:    s.localizer.T(langPref, "ui.open_ui_on_start_label"),
		VerboseLogLabel:       s.localizer.T(langPref, "ui.verbose_log_label"),
		VerboseLogHint:        s.localizer.T(langPref, "ui.verbose_log_hint"),
		ConfirmExitLabel:      s.localizer.T(langPref, "ui.confirm_exit_label"),
		ConfirmExitHint:       s.localizer.T(langPref, "ui.confirm_exit_hint"),
		LanguageLabel:         s.localizer.T(langPref, "ui.language_label"),
		LanguageAutoOption:    s.localizer.Tf(langPref, "ui.language_auto", s.localizer.SystemLocaleName()),
		Save:                  s.localizer.T(langPref, "ui.save"),
		PluginSection:         s.localizer.T(langPref, "ui.plugin_section"),
		PluginIntro:           s.localizer.T(langPref, "ui.plugin_intro"),
		PluginIPLabel:         s.localizer.T(langPref, "ui.plugin_ip_label"),
		PluginIPHint:          s.localizer.T(langPref, "ui.plugin_ip_hint"),
		PluginNoIPWarning:     s.localizer.T(langPref, "ui.plugin_no_ip_warning"),
		PluginDownloadPC:      s.localizer.T(langPref, "ui.plugin_download_pc"),
		PluginWiFiStart:       s.localizer.T(langPref, "ui.plugin_wifi_start"),
		PluginWiFiCancel:      s.localizer.T(langPref, "ui.plugin_wifi_cancel"),
		PluginTokenNote:       s.localizer.T(langPref, "ui.plugin_token_note"),
		PairingActiveHeading:  s.localizer.T(langPref, "ui.pairing_active_heading"),
		PairingActiveSteps:    s.localizer.T(langPref, "ui.pairing_active_steps"),
		PairingURLLabel:       s.localizer.T(langPref, "ui.pairing_url_label"),
		PairingCopyURLAria:    s.localizer.T(langPref, "ui.pairing_copy_url_aria"),
		PairingPINLabel:       s.localizer.T(langPref, "ui.pairing_pin_label"),
		PairingCopyPINAria:    s.localizer.T(langPref, "ui.pairing_copy_pin_aria"),
		PairingQRAlt:          s.localizer.T(langPref, "ui.pairing_qr_alt"),
		PairingRemainingLabel: s.localizer.T(langPref, "ui.pairing_remaining_label"),
		PairingAttemptsLabel:  s.localizer.T(langPref, "ui.pairing_attempts_label"),
		SecuritySection:       s.localizer.T(langPref, "ui.security_section"),
		SecurityP1:            s.localizer.T(langPref, "ui.security_p1"),
		SecurityP2:            s.localizer.T(langPref, "ui.security_p2"),
		SecurityP3:            s.localizer.T(langPref, "ui.security_p3"),
		ExitWarning:           s.localizer.T(langPref, "ui.exit_warning"),
		ExitButton:            s.localizer.T(langPref, "ui.exit_button"),
		ExitConfirmTitle:      s.localizer.T(langPref, "ui.exit_confirm_title"),
		ExitCancel:            s.localizer.T(langPref, "ui.exit_cancel"),
	}

	jsPayload := s.buildClientMessagesJSON(langPref)

	data := webUIPageData{
		Lang:               resolvedLang,
		Version:            s.version,
		CSRFToken:          s.csrfToken,
		Network:            netInfo,
		OtherIPs:           otherIPs,
		PluginIPOptions:    pluginIPOptions,
		SelectedPluginIP:   selectedPluginIP,
		DownloadPluginURL:  downloadURL,
		SavedLANPort:       savedCfg.LANPort,
		SavedConfirmExit:   savedCfg.ConfirmExit,
		Pairing:            pView,
		Form:               form,
		ShortToken:         isShortToken(form.Token),
		Languages:          s.localizer.Languages(),
		FlashMessage:       flashMsg,
		FlashIsError:       flashIsError,
		T:                  tView,
		Help:               s.translateHelp(langPref, helpContent(savedCfg.LANPort)),
		ClientMessagesJSON: template.JS(jsPayload),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = s.tmpl.Execute(w, data)
}

func buildPluginIPOptions(netInfo LANNetworkInfo) []pluginIPOption {
	if netInfo.PrimaryIP == "" && len(netInfo.Others) == 0 {
		return nil
	}
	opts := make([]pluginIPOption, 0, 1+len(netInfo.Others))
	if netInfo.PrimaryIP != "" {
		opts = append(opts, pluginIPOption{
			IP:    netInfo.PrimaryIP,
			Label: netInfo.PrimaryIP,
		})
	}
	for _, iface := range netInfo.Others {
		label := iface.IP
		if iface.Name != "" {
			label = fmt.Sprintf("%s (%s)", iface.IP, iface.Name)
		}
		opts = append(opts, pluginIPOption{
			IP:    iface.IP,
			Label: label,
		})
	}
	return opts
}

// selectPluginIP validates requestedIP against currently detected active LAN IPs,
// falling back to PrimaryIP so external links cannot inject arbitrary hosts.
func selectPluginIP(netInfo LANNetworkInfo, requestedIP string) string {
	req := strings.TrimSpace(requestedIP)
	if req != "" {
		if req == netInfo.PrimaryIP {
			return req
		}
		for _, iface := range netInfo.Others {
			if req == iface.IP {
				return req
			}
		}
	}
	return netInfo.PrimaryIP
}

func formatCountdownMMSS(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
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

func (s *WebUIServer) buildClientMessagesJSON(langPref string) template.JS {
	jsPayload, _ := json.Marshal(clientMessages{
		TokenShortWarning: s.localizer.T(langPref, "ui.token_short_warning"),
		TokenRegenerated:  s.localizer.T(langPref, "ui.msg_token_regenerated"),
		CopiedIP:          s.localizer.T(langPref, "ui.msg_copied_ip"),
		CopiedPort:        s.localizer.T(langPref, "ui.msg_copied_port"),
		CopiedToken:       s.localizer.T(langPref, "ui.msg_copied_token"),
		CopiedURL:         s.localizer.T(langPref, "ui.msg_copied_url"),
		CopiedPIN:         s.localizer.T(langPref, "ui.msg_copied_pin"),
		CopiedLog:         s.localizer.T(langPref, "ui.msg_copied_log"),
		CopyFailed:        s.localizer.T(langPref, "ui.msg_copy_failed"),
		SaveFailed:        s.localizer.T(langPref, "ui.err_save_failed"),
		PairingStartFail:  s.localizer.T(langPref, "ui.err_pairing_start"),
		OpenFolderFailed:  s.localizer.T(langPref, "ui.err_log_folder_open"),
		RequestFailed:     s.localizer.T(langPref, "ui.err_request_failed"),
	})
	return template.JS(jsPayload)
}

func isErrorsOnlyParam(raw string) bool {
	v := strings.TrimSpace(strings.ToLower(raw))
	return v == "1" || v == "true" || v == "on"
}

func (s *WebUIServer) buildLogViewState(cfg Config, errorsOnly bool) ([]string, string, string, error) {
	entries, err := s.logger.ReadEntries(s.maxLogLines, errorsOnly)
	if err != nil {
		return nil, "", "", err
	}
	if entries == nil {
		entries = []string{}
	}
	countSummary := ""
	if len(entries) > 0 {
		countSummary = s.localizer.Tf(cfg.Language, "ui.log_count", len(entries), s.maxLogLines)
	}
	emptyKey := "ui.log_empty"
	if errorsOnly {
		emptyKey = "ui.log_empty_errors"
	}
	emptyMsg := s.localizer.T(cfg.Language, emptyKey)
	return entries, countSummary, emptyMsg, nil
}

func (s *WebUIServer) handleLogPage(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	resolvedLang := s.localizer.Resolve(cfg.Language)
	errorsOnly := isErrorsOnlyParam(r.URL.Query().Get("errors"))

	flashMsg := strings.TrimSpace(r.URL.Query().Get("status"))
	flashErr := strings.TrimSpace(r.URL.Query().Get("error"))
	isErr := false
	if flashErr != "" {
		flashMsg = flashErr
		isErr = true
	}

	entries, countSummary, emptyMsg, readErr := s.buildLogViewState(cfg, errorsOnly)
	if readErr != nil && flashMsg == "" {
		flashMsg = s.localizer.T(cfg.Language, "ui.err_log_read")
		isErr = true
	}

	data := webUILogPageData{
		Lang:           resolvedLang,
		Version:        s.version,
		CSRFToken:      s.csrfToken,
		VerboseEnabled: cfg.VerboseLog,
		ErrorsOnly:     errorsOnly,
		HasEntries:     len(entries) > 0,
		EntryCount:     len(entries),
		MaxLines:       s.maxLogLines,
		CountSummary:   countSummary,
		EmptyMessage:   emptyMsg,
		LogText:        strings.Join(entries, "\n"),
		FlashMessage:   flashMsg,
		FlashIsError:   isErr,
		T: webUILogTextView{
			PageTitle:       s.localizer.T(cfg.Language, "ui.log_page_title"),
			Heading:         s.localizer.T(cfg.Language, "ui.log_heading"),
			Subtitle:        s.localizer.T(cfg.Language, "ui.log_subtitle"),
			VersionLabel:    s.localizer.T(cfg.Language, "ui.version_label"),
			BackSettings:    s.localizer.T(cfg.Language, "ui.log_back_settings"),
			SectionHeading:  s.localizer.T(cfg.Language, "ui.log_section_heading"),
			VerboseBadgeOn:  s.localizer.T(cfg.Language, "ui.log_verbose_badge_on"),
			VerboseBadgeOff: s.localizer.T(cfg.Language, "ui.log_verbose_badge_off"),
			ErrorsOnly:      s.localizer.T(cfg.Language, "ui.log_errors_only"),
			Refresh:         s.localizer.T(cfg.Language, "ui.log_refresh"),
			Copy:            s.localizer.T(cfg.Language, "ui.log_copy"),
			CopyAria:        s.localizer.T(cfg.Language, "ui.log_copy_aria"),
			OpenFolder:      s.localizer.T(cfg.Language, "ui.log_open_folder"),
		},
		ClientMessagesJSON: s.buildClientMessagesJSON(cfg.Language),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = s.logTmpl.Execute(w, data)
}

func (s *WebUIServer) handleLogJSON(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	errorsOnly := isErrorsOnlyParam(r.URL.Query().Get("errors"))

	entries, countSummary, emptyMsg, err := s.buildLogViewState(cfg, errorsOnly)
	if err != nil {
		writeJSONResponse(w, http.StatusInternalServerError, logAPIResponse{
			OK:      false,
			Message: s.localizer.T(cfg.Language, "ui.err_log_read"),
		})
		return
	}

	writeJSONResponse(w, http.StatusOK, logAPIResponse{
		OK:             true,
		ErrorsOnly:     errorsOnly,
		VerboseEnabled: cfg.VerboseLog,
		Entries:        entries,
		LogText:        strings.Join(entries, "\n"),
		CountSummary:   countSummary,
		EmptyMessage:   emptyMsg,
	})
}

func (s *WebUIServer) handleOpenLogFolder(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	wantsJSON := strings.Contains(r.Header.Get("Accept"), "application/json")

	if err := r.ParseForm(); err != nil {
		s.respondOpenLogFolder(w, r, wantsJSON, false, http.StatusBadRequest, s.localizer.T(cfg.Language, "ui.err_log_folder_open"), true)
		return
	}
	errorsOnly := isErrorsOnlyParam(r.FormValue("errors"))

	if !s.validCSRF(r) {
		s.logger.Warnf("webui: rejected POST /log/open-folder (invalid CSRF token)")
		s.respondOpenLogFolder(w, r, wantsJSON, errorsOnly, http.StatusForbidden, s.localizer.T(cfg.Language, "ui.err_csrf"), true)
		return
	}

	dataDir := s.store.DataDir()
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		s.logger.Errorf("webui: failed to prepare log folder %s: %v", dataDir, err)
		s.respondOpenLogFolder(w, r, wantsJSON, errorsOnly, http.StatusInternalServerError, s.localizer.T(cfg.Language, "ui.err_log_folder_open"), true)
		return
	}

	if err := s.openFolder(dataDir); err != nil {
		s.logger.Errorf("webui: failed to open log folder %s: %v", dataDir, err)
		s.respondOpenLogFolder(w, r, wantsJSON, errorsOnly, http.StatusInternalServerError, s.localizer.T(cfg.Language, "ui.err_log_folder_open"), true)
		return
	}

	s.logger.Infof("webui: opened log folder in File Explorer")
	s.respondOpenLogFolder(w, r, wantsJSON, errorsOnly, http.StatusOK, s.localizer.T(cfg.Language, "ui.msg_log_folder_opened"), false)
}

func (s *WebUIServer) respondOpenLogFolder(w http.ResponseWriter, r *http.Request, wantsJSON, errorsOnly bool, statusCode int, message string, isError bool) {
	if wantsJSON {
		writeJSONResponse(w, statusCode, map[string]any{
			"ok":      !isError,
			"message": message,
		})
		return
	}
	q := url.Values{}
	if errorsOnly {
		q.Set("errors", "1")
	}
	if isError {
		q.Set("error", message)
	} else {
		q.Set("status", message)
	}
	http.Redirect(w, r, "/log?"+q.Encode(), http.StatusSeeOther)
}

// handleExit shuts FlyClip down from the settings page. The saved setting alone decides whether to
// ask first, so an outdated page cannot skip the question; app.js asks in a dialog and sends
// confirmed=1, and without it the question is a page of its own.
func (s *WebUIServer) handleExit(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	if !s.validCSRF(r) {
		s.logger.Warnf("webui: rejected POST /exit (invalid CSRF token)")
		http.Redirect(w, r, "/?error="+url.QueryEscape(s.localizer.T(cfg.Language, "ui.err_csrf")), http.StatusSeeOther)
		return
	}
	if cfg.ConfirmExit && r.FormValue("confirmed") == "" {
		s.renderExitPage(w, cfg.Language, false)
		return
	}

	s.logger.Infof("webui: exit requested from the settings page")
	// The browser must not keep this connection: the shutdown waits until it is done.
	w.Header().Set("Connection", "close")
	s.renderExitPage(w, cfg.Language, true)
	if s.onExit != nil {
		// Only starts the shutdown, which lets this response finish first.
		s.onExit()
	}
}

func (s *WebUIServer) renderExitPage(w http.ResponseWriter, langPref string, closed bool) {
	titleKey, textKey := "ui.exit_confirm_title", "ui.exit_warning"
	if closed {
		titleKey, textKey = "ui.exit_done_title", "ui.exit_done_text"
	}
	data := webUIExitPageData{
		Lang:       s.localizer.Resolve(langPref),
		Closed:     closed,
		Title:      s.localizer.T(langPref, titleKey),
		Text:       s.localizer.T(langPref, textKey),
		CancelText: s.localizer.T(langPref, "ui.exit_cancel"),
		ExitText:   s.localizer.T(langPref, "ui.exit_button"),
		CSRFToken:  s.csrfToken,
	}
	// Without a nonce or the styles the page is plain, but it still works.
	if nonce, err := GenerateToken(); err == nil {
		if css, err := embeddedWebFS.ReadFile("web/style.css"); err == nil {
			data.StyleNonce = nonce
			data.Styles = template.CSS(css)
			w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'nonce-"+nonce+"'")
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = s.exitTmpl.Execute(w, data)
}

func writeJSONResponse(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}
