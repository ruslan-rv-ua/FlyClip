package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"maps"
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

// staticFiles are the files that the pages load. The templates beside them are not served.
var staticFiles = []string{"style.css", "app.js", "dialog.js", "messages.js", "action.js"}

//go:embed web/*
var embeddedWebFS embed.FS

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
	OnExit            func() // Shuts FlyClip down, like Exit in the tray menu.
}

// WebUIServer serves the semantic HTML settings panel strictly on 127.0.0.1:<uiPort>.
type WebUIServer struct {
	store         *ConfigStore
	localizer     *Localizer
	settings      *Settings
	pairing       *PairingService
	logger        *ActivityLogger
	version       string
	maxLogLines   int
	detectNetwork func() LANNetworkInfo
	openFolder    func(dir string) error
	onExit        func()
	csrfToken     string
	actions       map[string]action // by the path of their POST requests
	messages      pageMessages
	indexPage     *page
	logPage       *page
	exitPage      *page
	mux           *http.ServeMux
	httpServer    *http.Server
	addr          string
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

// webUIFormView holds the values of the settings form. The JSON names are the names of the fields.
type webUIFormView struct {
	LANPort          string `json:"lan_port"`
	Token            string `json:"token"`
	StartWithWindows bool   `json:"start_with_windows"` // the real state in Windows
	OpenUIOnStart    bool   `json:"open_ui_on_start"`
	VerboseLog       bool   `json:"verbose_log"`
	ConfirmExit      bool   `json:"confirm_exit"`
	Language         string `json:"language"` // as the list of languages shows it
}

type webUIPageData struct {
	Version          string
	CSRFToken        string
	Network          LANNetworkInfo
	PluginIPOptions  []pluginIPOption
	SelectedPluginIP string
	SavedLANPort     int
	SavedConfirmExit bool
	Pairing          pairingView
	Form             webUIFormView
	Saved            webUIFormView // what is in use; the form differs from it after "Regenerate token"
	ShortToken       bool
	Languages        []LocaleInfo
	SystemLanguage   string // the name of the language that "Auto" stands for
	FlashMessage     string
	FlashIsError     bool
	ErrorField       string // the form field that the message is about
}

// webUIExitPageData fills exit.html: the question before the exit, or the last page after it.
type webUIExitPageData struct {
	Closed     bool
	CancelURL  string
	SelectedIP string
	CSRFToken  string
	StyleNonce string
	Styles     template.CSS
}

type webUILogPageData struct {
	Version        string
	CSRFToken      string
	VerboseEnabled bool
	ErrorsOnly     bool
	HasEntries     bool
	EntryCount     int
	MaxLines       int
	CountSummary   string
	EmptyMessage   string
	LogText        string
	FlashMessage   string
	FlashIsError   bool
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

// pairingStatusView is the state of the Wi-Fi transfer for app.js.
type pairingStatusView struct {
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

	indexPage, err := newEmbeddedPage(cfg.Localizer, "index.html", "script-texts.html")
	if err != nil {
		return nil, err
	}
	logPage, err := newEmbeddedPage(cfg.Localizer, "log.html", "script-texts.html")
	if err != nil {
		return nil, err
	}
	exitPage, err := newEmbeddedPage(cfg.Localizer, "exit.html")
	if err != nil {
		return nil, err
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
		store:     cfg.Store,
		localizer: cfg.Localizer,
		settings: &Settings{
			store:             cfg.Store,
			languages:         cfg.Localizer,
			lan:               cfg.LANSwitcher,
			autostart:         autostart,
			pairing:           pairing,
			onLanguageChanged: cfg.OnLanguageChanged,
			logger:            logger,
		},
		pairing:       pairing,
		logger:        logger,
		version:       ver,
		maxLogLines:   maxLogLines,
		detectNetwork: detectNet,
		openFolder:    openFolder,
		onExit:        cfg.OnExit,
		csrfToken:     csrfToken,
		indexPage:     indexPage,
		logPage:       logPage,
		exitPage:      exitPage,
		mux:           http.NewServeMux(),
	}

	staticSub, err := fs.Sub(embeddedWebFS, "web")
	if err != nil {
		return nil, fmt.Errorf("open embedded web assets: %w", err)
	}
	staticFS := http.StripPrefix("/static/", http.FileServer(http.FS(staticSub)))

	s.mux.HandleFunc("GET /{$}", s.handleIndex)
	for _, name := range staticFiles {
		s.mux.Handle("GET /static/"+name, staticFS)
	}
	s.mux.HandleFunc("GET /download/flyclip.lua", s.handleDownloadPlugin)
	s.mux.HandleFunc("GET /api/pairing/status", s.handlePairingStatusJSON)
	s.mux.HandleFunc("GET /api/pairing/qr.svg", s.handlePairingQRSVG)
	s.mux.HandleFunc("GET /log", s.handleLogPage)
	s.mux.HandleFunc("GET /api/log", s.handleLogJSON)

	s.actions = map[string]action{
		"/settings":        {page: "/", run: s.saveSettings},
		"/token/preview":   {page: "/", run: s.previewToken},
		"/pairing/start":   {page: "/", run: s.startPairing},
		"/pairing/cancel":  {page: "/", run: s.cancelPairing},
		"/exit":            {page: "/", run: s.exit},
		"/log/open-folder": {page: "/log", run: s.openLogFolder},
	}
	for path, a := range s.actions {
		s.mux.HandleFunc("POST "+path, s.actionHandler(path, a))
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
	s.renderIndex(w, r.URL.Query().Get("ip"), s.messages.take(r))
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
	writeJSONResponse(w, http.StatusOK, actionAnswer{OK: true, pairingStatusView: s.pairingStatus(cfg, snap, selectedIP)})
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

func (s *WebUIServer) startPairing(form url.Values) actionResult {
	cfg := s.store.Get()
	snap, err := s.pairing.Start()
	if err != nil {
		return failedAction(http.StatusInternalServerError, s.localizer.T(cfg.Language, "ui.err_pairing_start"), err)
	}
	return actionResult{answer: actionAnswer{
		OK:                true,
		Message:           s.localizer.Tf(cfg.Language, "ui.msg_pairing_started", snap.PINSpaced),
		pairingStatusView: s.pairingStatus(cfg, snap, selectPluginIP(s.detectNetwork(), form.Get("ip"))),
	}}
}

func (s *WebUIServer) cancelPairing(form url.Values) actionResult {
	cfg := s.store.Get()
	s.pairing.Cancel()
	return actionResult{answer: actionAnswer{
		OK:                true,
		Message:           s.localizer.T(cfg.Language, "ui.msg_pairing_cancelled"),
		pairingStatusView: s.pairingStatus(cfg, s.pairing.Status(), selectPluginIP(s.detectNetwork(), form.Get("ip"))),
	}}
}

func (s *WebUIServer) pairingStatus(cfg Config, snap PairingSnapshot, selectedIP string) *pairingStatusView {
	resp := &pairingStatusView{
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

// previewToken makes a new token and puts it into the form. It is saved with the other settings.
func (s *WebUIServer) previewToken(form url.Values) actionResult {
	lang := s.store.Get().Language
	token, err := GenerateToken()
	if err != nil {
		result := failedAction(http.StatusInternalServerError, s.localizer.T(lang, "ui.err_save_failed"), err)
		result.edits = form
		return result
	}
	edits := maps.Clone(form)
	edits.Set("token", token)
	return actionResult{
		answer: actionAnswer{OK: true, Message: s.localizer.T(lang, "ui.msg_token_regenerated"), Token: token},
		edits:  edits,
	}
}

// formView returns the settings in use as the form shows them.
func (s *WebUIServer) formView(cfg Config) webUIFormView {
	return webUIFormView{
		LANPort:          strconv.Itoa(cfg.LANPort),
		Token:            cfg.Token,
		StartWithWindows: s.settings.AutostartOn(),
		OpenUIOnStart:    cfg.OpenUIOnStart,
		VerboseLog:       cfg.VerboseLog,
		ConfirmExit:      cfg.ConfirmExit,
		Language:         s.listedLanguage(cfg.Language),
	}
}

// listedLanguage returns the entry of the list of languages that is shown for a saved language. The
// list has no entry for an unknown one, written into config.json by hand, and then shows its first.
func (s *WebUIServer) listedLanguage(saved string) string {
	if !s.localizer.IsValidPreference(saved) {
		return ""
	}
	return NormalizeLocale(saved)
}

// editedField returns the value of a field of the settings form, "" for an unticked checkbox, and
// whether the user changed it. The page may be old, and the settings may have been changed since in
// another tab or in Windows. So the form also sends the value that each field had at first, in a
// hidden field with the prefix was_. Without that one, a field counts as changed if it is sent.
func editedField(form url.Values, name string) (value string, edited bool) {
	value = strings.TrimSpace(form.Get(name))
	if !form.Has("was_" + name) {
		return value, form.Has(name)
	}
	return value, value != strings.TrimSpace(form.Get("was_"+name))
}

// settingsChange returns what the user changed in the form.
func settingsChange(form url.Values) SettingsChange {
	text := func(name string) *string {
		if value, edited := editedField(form, name); edited {
			return &value
		}
		return nil
	}
	checkbox := func(name string) *bool {
		if value, edited := editedField(form, name); edited {
			return new(value != "")
		}
		return nil
	}
	change := SettingsChange{
		Token:            text("token"),
		Language:         text("language"),
		StartWithWindows: checkbox("start_with_windows"),
		OpenUIOnStart:    checkbox("open_ui_on_start"),
		VerboseLog:       checkbox("verbose_log"),
		ConfirmExit:      checkbox("confirm_exit"),
	}
	if port := text("lan_port"); port != nil {
		number, err := strconv.Atoi(*port)
		if err != nil {
			number = 0 // not a port either, so it is rejected like any other wrong number
		}
		change.LANPort = &number
	}
	return change
}

// keepEdits puts what the user changed in the form, right or wrong, over the settings in use.
func (v *webUIFormView) keepEdits(form url.Values) {
	change := settingsChange(form)
	if port, edited := editedField(form, "lan_port"); edited {
		v.LANPort = port
	}
	setIfGiven(&v.Token, change.Token)
	setIfGiven(&v.Language, change.Language)
	setIfGiven(&v.StartWithWindows, change.StartWithWindows)
	setIfGiven(&v.OpenUIOnStart, change.OpenUIOnStart)
	setIfGiven(&v.VerboseLog, change.VerboseLog)
	setIfGiven(&v.ConfirmExit, change.ConfirmExit)
}

// settingsError explains why the settings were not saved: the answer, the form field it is about, if
// any, and the text for the user.
func (s *WebUIServer) settingsError(err error, change SettingsChange, cur Config) (statusCode int, field, message string) {
	switch {
	case errors.Is(err, ErrPortOutOfRange):
		return http.StatusBadRequest, "lan_port", s.localizer.T(cur.Language, "ui.err_invalid_port")
	case errors.Is(err, ErrPortsEqual):
		return http.StatusBadRequest, "lan_port", s.localizer.Tf(cur.Language, "ui.err_port_equals_ui", cur.UIPort)
	case errors.Is(err, ErrLANPortBind):
		return http.StatusConflict, "lan_port", s.localizer.Tf(cur.Language, "ui.err_port_busy", *change.LANPort)
	case errors.Is(err, ErrEmptyToken):
		return http.StatusBadRequest, "token", s.localizer.T(cur.Language, "ui.err_empty_token")
	case errors.Is(err, ErrUnknownLanguage):
		return http.StatusBadRequest, "", s.localizer.T(cur.Language, "ui.err_invalid_language")
	default:
		return http.StatusInternalServerError, "", s.localizer.T(cur.Language, "ui.err_save_failed")
	}
}

func (s *WebUIServer) saveSettings(form url.Values) actionResult {
	cur := s.store.Get()
	change := settingsChange(form)
	result, err := s.settings.Change(change)
	if err != nil {
		status, field, message := s.settingsError(err, change, cur)
		failed := failedAction(status, message, nil) // Settings has logged it
		failed.answer.Field = field
		failed.edits = form
		return failed
	}

	lang := result.Config.Language
	message := s.localizer.T(lang, "ui.msg_saved")
	if result.PortChanged {
		message = s.localizer.Tf(lang, "ui.msg_saved_rebound", result.Config.LANPort)
	}
	if result.PairingClosed {
		message += " " + s.localizer.T(lang, "ui.msg_pairing_closed_by_config")
	}
	if errors.Is(result.AutostartErr, errAutostartPathTooLong) {
		message += " " + s.localizer.T(lang, "ui.err_autostart_path")
	} else if result.AutostartErr != nil {
		message += " " + s.localizer.T(lang, "ui.err_autostart")
	}

	// The page is in the language it was loaded with, which another tab may have changed since.
	pageLang := s.listedLanguage(cur.Language)
	if form.Has("was_language") {
		pageLang = form.Get("was_language")
	}
	settings := s.formView(result.Config)
	return actionResult{
		answer: actionAnswer{
			OK:            true,
			Message:       message,
			IsError:       result.AutostartErr != nil,
			Settings:      &settings,
			PairingClosed: result.PairingClosed,
		},
		reload: s.localizer.Resolve(pageLang) != s.localizer.Resolve(settings.Language),
	}
}

func (s *WebUIServer) renderIndex(w http.ResponseWriter, requestedIP string, message pageMessage) {
	savedCfg := s.store.Get()
	langPref := savedCfg.Language
	netInfo := s.detectNetwork()
	saved := s.formView(savedCfg)
	form := saved
	if message.edits != nil {
		form.keepEdits(message.edits)
	}

	pluginIPOptions := buildPluginIPOptions(netInfo)
	selectedPluginIP := selectPluginIP(netInfo, requestedIP)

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

	data := webUIPageData{
		Version:          s.version,
		CSRFToken:        s.csrfToken,
		Network:          netInfo,
		PluginIPOptions:  pluginIPOptions,
		SelectedPluginIP: selectedPluginIP,
		SavedLANPort:     savedCfg.LANPort,
		SavedConfirmExit: savedCfg.ConfirmExit,
		Pairing:          pView,
		Form:             form,
		Saved:            saved,
		ShortToken:       isShortToken(form.Token),
		Languages:        s.localizer.Languages(),
		SystemLanguage:   s.localizer.SystemLocaleName(),
		FlashMessage:     message.answer.Message,
		FlashIsError:     message.answer.IsError,
		ErrorField:       message.answer.Field,
	}

	s.indexPage.write(w, s.logger, langPref, http.StatusOK, data)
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
	errorsOnly := isErrorsOnlyParam(r.URL.Query().Get("errors"))

	message := s.messages.take(r).answer
	entries, countSummary, emptyMsg, readErr := s.buildLogViewState(cfg, errorsOnly)
	if readErr != nil && message.Message == "" {
		message.Message = s.localizer.T(cfg.Language, "ui.err_log_read")
		message.IsError = true
	}

	data := webUILogPageData{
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
		FlashMessage:   message.Message,
		FlashIsError:   message.IsError,
	}

	s.logPage.write(w, s.logger, cfg.Language, http.StatusOK, data)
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

func (s *WebUIServer) openLogFolder(url.Values) actionResult {
	lang := s.store.Get().Language
	dataDir := s.store.DataDir()
	err := os.MkdirAll(dataDir, 0o700)
	if err == nil {
		err = s.openFolder(dataDir)
	}
	if err != nil {
		return failedAction(http.StatusInternalServerError, s.localizer.T(lang, "ui.err_log_folder_open"), fmt.Errorf("open %s: %w", dataDir, err))
	}
	s.logger.Infof("webui: opened log folder in File Explorer")
	return actionResult{answer: actionAnswer{OK: true, Message: s.localizer.T(lang, "ui.msg_log_folder_opened")}}
}

// exit shuts FlyClip down from the settings page. The saved setting alone decides whether to ask
// first, so an outdated page cannot skip the question; app.js asks in a dialog and sends confirmed=1,
// and without it the question is a page of its own.
func (s *WebUIServer) exit(form url.Values) actionResult {
	cfg := s.store.Get()
	if cfg.ConfirmExit && form.Get("confirmed") == "" {
		return actionResult{respond: func(w http.ResponseWriter) { s.renderExitPage(w, cfg.Language, form, false) }}
	}
	return actionResult{respond: func(w http.ResponseWriter) {
		s.logger.Infof("webui: exit requested from the settings page")
		// The browser must not keep this connection: the shutdown waits until it is done.
		w.Header().Set("Connection", "close")
		s.renderExitPage(w, cfg.Language, form, true)
		if s.onExit != nil {
			// Only starts the shutdown, which lets this response finish first.
			s.onExit()
		}
	}}
}

func (s *WebUIServer) renderExitPage(w http.ResponseWriter, langPref string, form url.Values, closed bool) {
	data := webUIExitPageData{
		Closed:     closed,
		CancelURL:  s.pageAddress("/", form, "") + "#exit-btn",
		SelectedIP: selectPluginIP(s.detectNetwork(), form.Get("ip")),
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
	s.exitPage.write(w, s.logger, langPref, http.StatusOK, data)
}

func writeJSONResponse(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}
