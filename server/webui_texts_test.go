package main

import (
	"encoding/json"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// newPageTestWebUI returns a Web UI in the given language with settings that do not change between runs.
func newPageTestWebUI(t *testing.T, lang string, change func(*Config)) *WebUIServer {
	t.Helper()
	ui, store := newTestWebUI(t, "en", nil)
	if _, err := store.Update(func(cfg *Config) error {
		cfg.Language = lang
		cfg.Token = "a token with <signs> & \"quotes\""
		if change != nil {
			change(cfg)
		}
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	ui.pairing.generatePIN = func() (string, error) { return "4821", nil }
	return ui
}

// allPages returns every page of FlyClip in every state, in the given language.
func allPages(t *testing.T, lang string) map[string]string {
	t.Helper()
	pages := map[string]string{}
	add := func(name string, handler http.Handler, r *http.Request, wantStatus int) {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if rec.Code != wantStatus {
			t.Errorf("%s: status %d, want %d", name, rec.Code, wantStatus)
		}
		pages[name] = rec.Body.String()
	}
	get := func(name string, ui *WebUIServer, path string) {
		t.Helper()
		add(name, ui.Handler(), httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766"+path, nil), http.StatusOK)
	}
	network := func(info LANNetworkInfo) func() LANNetworkInfo { return func() LANNetworkInfo { return info } }
	noNetwork, oneAddress := network(LANNetworkInfo{}), network(LANNetworkInfo{PrimaryIP: "192.168.1.42"})
	startPairing := func(ui *WebUIServer) {
		t.Helper()
		if _, err := ui.pairing.Start(); err != nil {
			t.Fatal(err)
		}
	}

	get("settings", newPageTestWebUI(t, lang, nil), "/")
	get("settings-other-address", newPageTestWebUI(t, lang, nil), "/?ip=10.0.0.5")

	ui := newPageTestWebUI(t, lang, nil)
	ui.detectNetwork = oneAddress
	get("settings-one-address", ui, "/")
	startPairing(ui)
	get("settings-transfer", ui, "/")

	ui = newPageTestWebUI(t, lang, nil)
	ui.detectNetwork = noNetwork
	get("settings-no-address", ui, "/")
	startPairing(ui)
	get("settings-transfer-no-address", ui, "/")

	ui = newPageTestWebUI(t, lang, func(cfg *Config) {
		cfg.Token = "short"
		cfg.OpenUIOnStart, cfg.VerboseLog, cfg.ConfirmExit = !cfg.OpenUIOnStart, !cfg.VerboseLog, !cfg.ConfirmExit
	})
	get("settings-short-token", ui, "/")

	for field, value := range map[string]string{"lan_port": "0", "token": ""} {
		ui = newPageTestWebUI(t, lang, nil)
		form := url.Values{"csrf_token": {ui.csrfToken}, field: {value}}
		answer := postWebUIForm(ui, "/settings", form)
		get("settings-error-"+field, ui, answer.Header().Get("Location"))
	}

	ui = newPageTestWebUI(t, lang, nil)
	answer := postWebUIForm(ui, "/settings", url.Values{"csrf_token": {ui.csrfToken}})
	get("settings-saved", ui, answer.Header().Get("Location"))

	ui = newPageTestWebUI(t, lang, nil)
	get("log-empty", ui, "/log")
	get("log-empty-errors", ui, "/log?errors=1")
	ui.logger.Warnf("a warning with <signs>")
	get("log", ui, "/log")
	get("log-no-errors-yet", ui, "/log?errors=1")
	ui.logger.Errorf("an error")
	get("log-errors", ui, "/log?errors=1")
	get("log-verbose", newPageTestWebUI(t, lang, func(cfg *Config) { cfg.VerboseLog = true }), "/log")

	ui = newPageTestWebUI(t, lang, func(cfg *Config) { cfg.ConfirmExit = true })
	form := url.Values{"csrf_token": {ui.csrfToken}, "ip": {"10.0.0.5"}}
	pages["exit-question"] = postWebUIForm(ui, "/exit", form).Body.String()
	form.Set("confirmed", "1")
	pages["exit-done"] = postWebUIForm(ui, "/exit", form).Body.String()

	ui = newPageTestWebUI(t, lang, nil)
	phone := ui.pairing.Handler()
	phoneGet := func(path string) *http.Request {
		return httptest.NewRequest(http.MethodGet, "http://192.168.1.42:8765"+path, nil)
	}
	wrongPIN := func() *http.Request {
		r := httptest.NewRequest(http.MethodPost, "http://192.168.1.42:8765/download/flyclip.lua", strings.NewReader("pin=0000"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return r
	}
	add("phone-closed", phone, phoneGet("/"), http.StatusForbidden)
	startPairing(ui)
	add("phone-form", phone, phoneGet("/"), http.StatusOK)
	add("phone-form-from-qr", phone, phoneGet("/?pin=4821"), http.StatusOK)
	add("phone-wrong-pin-1", phone, wrongPIN(), http.StatusUnauthorized)
	add("phone-wrong-pin-2", phone, wrongPIN(), http.StatusUnauthorized)
	add("phone-locked", phone, wrongPIN(), http.StatusForbidden)
	return pages
}

// TestPagesInAllLanguages puts together every page and checks that it is whole and has texts, not keys.
func TestPagesInAllLanguages(t *testing.T) {
	keyShown := regexp.MustCompile(`\b(ui|pairing|plugin|tray|error|lang)\.[a-z0-9_]+`)
	// A text with a place for a value that the template does not give, or the other way round.
	badValue := regexp.MustCompile(`%!|%[dsv]`)
	for _, language := range newEmbeddedLocalizer(t).Languages() {
		t.Run(language.Code, func(t *testing.T) {
			for name, body := range allPages(t, language.Code) {
				if !strings.HasSuffix(strings.TrimSpace(body), "</html>") {
					t.Errorf("%s is not whole", name)
				}
				if !strings.Contains(body, `<html lang="`+language.Code+`">`) {
					t.Errorf("%s is not in the language %s", name, language.Code)
				}
				if found := keyShown.FindAllString(body, -1); found != nil {
					t.Errorf("%s shows keys instead of texts: %q", name, found)
				}
				if found := badValue.FindAllString(body, -1); found != nil {
					t.Errorf("%s: a text and its values do not match: %q", name, found)
				}
			}
		})
	}
}

// TestTextKeysMatchLocales checks that every key in the templates and in the Go code is in every locale
// file, and that the files have no other keys.
func TestTextKeysMatchLocales(t *testing.T) {
	templates, err := fs.Glob(embeddedWebFS, "web/*.html")
	if err != nil {
		t.Fatal(err)
	}
	code, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	inTemplate := regexp.MustCompile(`\bt "([^"]*)"`)
	inCode := regexp.MustCompile(`"((?:ui|pairing|plugin|tray|error|lang)\.[a-z0-9_]+)"`)
	usedIn := map[string]string{} // key -> a file that uses it
	for _, name := range slices.Concat(templates, code) {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, pattern := range []*regexp.Regexp{inTemplate, inCode} {
			for _, match := range pattern.FindAllStringSubmatch(string(source), -1) {
				usedIn[match[1]] = name
			}
		}
	}

	localizer := newEmbeddedLocalizer(t)
	for _, language := range localizer.Languages() {
		texts := localizer.bundles[language.Code]
		for key, name := range usedIn {
			if strings.TrimSpace(texts[key]) == "" {
				t.Errorf("%s.json has no text for %q, which %s uses", language.Code, key, name)
			}
		}
		for key := range texts {
			if usedIn[key] == "" {
				t.Errorf("%s.json: nothing uses %q", language.Code, key)
			}
		}
	}
}

// TestScriptTexts checks that the pages give their scripts exactly the texts that those take from msg.
func TestScriptTexts(t *testing.T) {
	scripts, err := fs.Glob(embeddedWebFS, "web/*.js")
	if err != nil {
		t.Fatal(err)
	}
	taken := map[string]bool{}
	for _, name := range scripts {
		source, err := embeddedWebFS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range regexp.MustCompile(`\bmsg\.(\w+)`).FindAllStringSubmatch(string(source), -1) {
			taken[match[1]] = true
		}
	}
	want := slices.Sorted(maps.Keys(taken))

	for _, language := range newEmbeddedLocalizer(t).Languages() {
		ui := newPageTestWebUI(t, language.Code, nil)
		for _, path := range []string{"/", "/log"} {
			_, rest, _ := strings.Cut(getWebUIPage(t, ui, path), `<script id="i18n-data" type="application/json">`)
			data, _, _ := strings.Cut(rest, "</script>")
			var texts map[string]string
			if err := json.Unmarshal([]byte(data), &texts); err != nil {
				t.Errorf("%s in %s: %v in %s", path, language.Code, err, data)
				continue
			}
			if got := slices.Sorted(maps.Keys(texts)); !slices.Equal(got, want) {
				t.Errorf("%s in %s gives the scripts %q, and they take %q", path, language.Code, got, want)
			}
		}
	}
}

func TestPageErrorIsLogged(t *testing.T) {
	ui, store := newTestWebUI(t, "en", nil)
	broken, err := newPage(ui.localizer, `<p>half a page</p>{{.NoSuchField}}`)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	broken.write(rec, ui.logger, "en", http.StatusOK, webUIPageData{})
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "half a page") {
		t.Errorf("a page with an error: status %d, body %q", rec.Code, rec.Body)
	}
	if log := readTestLog(t, store); !strings.Contains(log, "ERROR") || !strings.Contains(log, "NoSuchField") {
		t.Errorf("the log does not tell about the error: %q", log)
	}
}
