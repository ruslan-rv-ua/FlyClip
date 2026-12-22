package main

import (
	"encoding/json"
	"html"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
)

// browserTab is a settings page open in a browser. It sends its form as a browser without JavaScript
// does: every field with the value it has in this tab, and nothing for an unticked checkbox.
type browserTab struct {
	t    *testing.T
	ui   *WebUIServer
	form url.Values
}

func openTab(t *testing.T, ui *WebUIServer) *browserTab {
	t.Helper()
	tab := &browserTab{t: t, ui: ui}
	tab.show(getWebUIPage(t, ui, "/"))
	return tab
}

var (
	formControl = regexp.MustCompile(`(?s)<input\s.*?>|<select\s.*?</select>`)
	formOption  = regexp.MustCompile(`<option value="([^"]*)"\s*(selected)?`)
	tagName     = regexp.MustCompile(`\sname="([^"]*)"`)
	tagValue    = regexp.MustCompile(`\svalue="([^"]*)"`)
	tagChecked  = regexp.MustCompile(`\schecked>`)
)

// show reads the settings form of page.
func (tab *browserTab) show(page string) {
	tab.t.Helper()
	_, form, found := strings.Cut(page, `<form id="settings-form"`)
	if !found {
		tab.t.Fatal("the page has no settings form")
	}
	form, _, _ = strings.Cut(form, "</form>")
	tab.form = url.Values{}
	for _, control := range formControl.FindAllString(form, -1) {
		name := tagName.FindStringSubmatch(control)[1]
		if strings.HasPrefix(control, "<select") {
			options := formOption.FindAllStringSubmatch(control, -1)
			value := options[0][1]
			for _, option := range options {
				if option[2] != "" {
					value = option[1]
				}
			}
			tab.form.Set(name, html.UnescapeString(value))
			continue
		}
		if strings.Contains(control, `type="checkbox"`) && !tagChecked.MatchString(control) {
			continue
		}
		tab.form.Set(name, html.UnescapeString(tagValue.FindStringSubmatch(control)[1]))
	}
}

func (tab *browserTab) set(name, value string) *browserTab {
	tab.form.Set(name, value)
	return tab
}

func (tab *browserTab) untick(name string) *browserTab {
	tab.form.Del(name)
	return tab
}

// save sends the form without JavaScript and shows the page that the browser is sent to.
func (tab *browserTab) save() (status, failure string) {
	tab.t.Helper()
	rec := postWebUIForm(tab.ui, "/settings", tab.form)
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || rec.Code != http.StatusSeeOther {
		tab.t.Fatalf("POST /settings: %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
	tab.show(getWebUIPage(tab.t, tab.ui, "/"))
	return location.Query().Get("status"), location.Query().Get("error")
}

func (tab *browserTab) mustSave() {
	tab.t.Helper()
	if status, failure := tab.save(); failure != "" || status == "" {
		tab.t.Fatalf("save: status %q, error %q", status, failure)
	}
}

// saveWithScript sends the form as app.js does and leaves the tab as it was.
func (tab *browserTab) saveWithScript() settingsAPIResponse {
	tab.t.Helper()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/settings", strings.NewReader(tab.form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	rec := httptest.NewRecorder()
	tab.ui.Handler().ServeHTTP(rec, req)
	var resp settingsAPIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		tab.t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return resp
}

func TestOldTabKeepsTheTokenAndPortChangedElsewhere(t *testing.T) {
	ui, store, _ := newAutostartTestWebUI(t, "en")
	oldTab, newTab := openTab(t, ui), openTab(t, ui)

	newTab.set("lan_port", "9001").set("token", "token-from-the-new-tab").mustSave()
	oldTab.set("language", "uk").mustSave()

	want := store.Get()
	want.LANPort, want.Token, want.Language = 9001, "token-from-the-new-tab", "uk"
	if got := store.Get(); got != want {
		t.Fatalf("saved settings = %+v, want %+v", got, want)
	}
	if oldTab.form.Get("lan_port") != "9001" || oldTab.form.Get("token") != "token-from-the-new-tab" {
		t.Errorf("the old tab still shows the old settings: %v", oldTab.form)
	}
}

func TestOldTabKeepsCheckboxesChangedElsewhere(t *testing.T) {
	ui, store, _ := newAutostartTestWebUI(t, "en")
	oldTab, newTab := openTab(t, ui), openTab(t, ui)

	newTab.set("open_ui_on_start", "1").set("verbose_log", "1").untick("confirm_exit").mustSave()
	oldTab.set("token", "token-from-the-old-tab").mustSave()
	if got := store.Get(); !got.OpenUIOnStart || !got.VerboseLog || got.ConfirmExit || got.Token != "token-from-the-old-tab" {
		t.Fatalf("saved settings = %+v", got)
	}

	// The old tab shows them now, so they can be turned back there.
	oldTab.untick("open_ui_on_start").untick("verbose_log").set("confirm_exit", "1").mustSave()
	if got := store.Get(); got.OpenUIOnStart || got.VerboseLog || !got.ConfirmExit {
		t.Fatalf("saved settings after turning them back = %+v", got)
	}
}

func TestOldTabKeepsTheAutostartStateOfWindows(t *testing.T) {
	ui, _, autostart := newAutostartTestWebUI(t, "en")
	openTab(t, ui).set("start_with_windows", "1").mustSave()
	if !autostart.on {
		t.Fatal("autostart was not turned on")
	}

	tab := openTab(t, ui)
	autostart.on = false // turned off in Task Manager
	tab.set("language", "uk").mustSave()
	if autostart.on {
		t.Fatal("saving the language turned autostart on again")
	}
	if tab.form.Has("start_with_windows") {
		t.Error("the tab still shows that autostart is on")
	}

	tab.set("start_with_windows", "1").mustSave()
	if !autostart.on {
		t.Error("autostart can't be turned on again from this tab")
	}
}

func TestLastSaveOfTheSameSettingWins(t *testing.T) {
	ui, store, _ := newAutostartTestWebUI(t, "en")
	first, second := openTab(t, ui), openTab(t, ui)
	second.set("token", "from-the-second-tab").set("lan_port", "9002").set("open_ui_on_start", "1").mustSave()
	first.set("token", "from-the-first-tab").set("lan_port", "9001").set("open_ui_on_start", "1").mustSave()
	if got := store.Get(); got.Token != "from-the-first-tab" || got.LANPort != 9001 || !got.OpenUIOnStart {
		t.Fatalf("saved settings = %+v", got)
	}
}

func TestRejectedSaveChangesNothing(t *testing.T) {
	for field, value := range map[string]string{"lan_port": "70000", "token": "  "} {
		ui, store, autostart := newAutostartTestWebUI(t, "en")
		before := store.Get()
		tab := openTab(t, ui).set("language", "uk").set("start_with_windows", "1").set(field, value)

		if resp := tab.saveWithScript(); resp.OK || resp.Field != field || resp.Message == "" {
			t.Errorf("%s = %q: response %+v must name the field", field, value, resp)
		}
		if _, failure := tab.save(); failure == "" {
			t.Errorf("%s = %q was not rejected without JavaScript", field, value)
		}
		if store.Get() != before || autostart.on {
			t.Errorf("%s = %q: settings changed to %+v, autostart = %t", field, value, store.Get(), autostart.on)
		}
	}
}

// With JavaScript the page stays open, so the answer must have everything it shows.
func TestSaveAnswersWithTheSettingsInUse(t *testing.T) {
	ui, _, autostart := newAutostartTestWebUI(t, "en")
	oldTab := openTab(t, ui)
	openTab(t, ui).set("lan_port", "9001").set("token", "new-token").set("verbose_log", "1").untick("confirm_exit").mustSave()
	autostart.on = true

	resp := oldTab.set("open_ui_on_start", "1").saveWithScript()
	want := webUIFormView{
		LANPort: "9001", Token: "new-token", StartWithWindows: true, OpenUIOnStart: true, VerboseLog: true,
	}
	if !resp.OK || resp.Settings == nil || *resp.Settings != want {
		t.Fatalf("settings in the answer = %+v, want %+v", resp.Settings, want)
	}
	if resp.Reload {
		t.Error("the page is loaded again although its language is right")
	}
}

// Another tab may have changed the language: a message in it does not belong on this page.
func TestOldTabIsLoadedAgainInTheNewLanguage(t *testing.T) {
	ui, _, _ := newAutostartTestWebUI(t, "en")
	oldTab := openTab(t, ui)
	openTab(t, ui).set("language", "uk").mustSave()
	if resp := oldTab.set("open_ui_on_start", "1").saveWithScript(); !resp.OK || !resp.Reload {
		t.Fatalf("response %+v must ask for a reload", resp)
	}
}

// Without JavaScript the token button loads the page again, with a new token that is not saved.
func TestNewTokenFromTheButtonInAnOldTab(t *testing.T) {
	ui, store, _ := newAutostartTestWebUI(t, "en")
	oldTab := openTab(t, ui)
	openTab(t, ui).set("lan_port", "9001").set("verbose_log", "1").set("token", "from-the-new-tab").mustSave()

	rec := postWebUIForm(ui, "/token/preview", oldTab.set("open_ui_on_start", "1").untick("confirm_exit").form)
	oldTab.show(rec.Body.String())
	want := maps.Clone(oldTab.form)
	token := oldTab.form.Get("token")
	if store.Token() != "from-the-new-tab" || len(token) != 32 {
		t.Fatalf("saved token = %q, token on the page = %q", store.Token(), token)
	}
	if oldTab.form.Get("lan_port") != "9001" || !oldTab.form.Has("verbose_log") ||
		!oldTab.form.Has("open_ui_on_start") || oldTab.form.Has("confirm_exit") {
		t.Fatalf("the page must show the settings in use and the choices made on it: %v", want)
	}

	oldTab.mustSave()
	if got := store.Get(); got.Token != token || got.LANPort != 9001 || !got.VerboseLog || !got.OpenUIOnStart || got.ConfirmExit {
		t.Fatalf("saved settings = %+v", got)
	}
}

// A language that the page can't show, written into config.json by hand, is not a choice of the user.
func TestUnknownLanguageInConfigIsLeftAlone(t *testing.T) {
	for saved, shown := range map[string]string{"de": "", "uk-UA": "uk"} {
		ui, store, _ := newAutostartTestWebUI(t, "uk")
		if _, err := store.Update(func(c *Config) error { c.Language = saved; return nil }); err != nil {
			t.Fatal(err)
		}
		tab := openTab(t, ui)
		if got := tab.form.Get("language"); got != shown {
			t.Errorf("language %q is shown as %q, want %q", saved, got, shown)
		}
		if resp := tab.set("open_ui_on_start", "1").saveWithScript(); !resp.OK || resp.Reload || resp.Settings.Language != shown {
			t.Errorf("language %q: response %+v, settings %+v", saved, resp, resp.Settings)
		}
		if got := store.Get().Language; got != saved {
			t.Errorf("language %q became %q", saved, got)
		}
	}
}

// The browser must not put old values back into a page that it loads again: they would look like
// changes made by the user.
func TestBrowserDoesNotRestoreTheSettingsForm(t *testing.T) {
	ui, _ := newTestWebUI(t, "en", nil)
	form := regexp.MustCompile(`<form id="settings-form"[^>]*>`).FindString(getWebUIPage(t, ui, "/"))
	if !strings.Contains(form, `autocomplete="off"`) {
		t.Errorf("%s has no autocomplete=\"off\"", form)
	}
}

func TestTokenWithSpacesInConfigIsTheSameOnBothSides(t *testing.T) {
	dataDir := t.TempDir()
	const config = `{"lan_port": 8765, "ui_port": 8766, "token": " \t my token \n", "language": "en"}`
	if err := os.WriteFile(ConfigPath(dataDir), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	store, _, err := NewConfigStore(dataDir)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	if got := store.Token(); got != "my token" {
		t.Errorf("token on the PC = %q", got)
	}
	plugin, err := PersonalizePlugin(newTestLocalizer(t, "en"), PluginPersonalizationParams{Port: 8765, Token: store.Token()})
	if err != nil || !strings.Contains(plugin, "default = '"+store.Token()+"',") {
		t.Errorf("the plugin has another token than the PC (err=%v)", err)
	}
}
