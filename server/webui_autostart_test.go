package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

type fakeAutostart struct {
	on     bool
	setErr error
}

func (f *fakeAutostart) Enabled() (bool, error) { return f.on, nil }

func (f *fakeAutostart) SetEnabled(on bool) error {
	if f.setErr != nil {
		return f.setErr
	}
	f.on = on
	return nil
}

func newAutostartTestWebUI(t *testing.T, lang string) (*WebUIServer, *ConfigStore, *fakeAutostart) {
	t.Helper()
	ui, store := newTestWebUI(t, lang, nil)
	fake := &fakeAutostart{}
	ui.settings.autostart = fake
	return ui, store, fake
}

func autostartChecked(t *testing.T, body string) bool {
	t.Helper()
	tag := regexp.MustCompile(`(?s)<input\s+id="start-with-windows".*?>`).FindString(body)
	if tag == "" {
		t.Fatal("the page has no start-with-windows checkbox")
	}
	return strings.Contains(tag, "checked")
}

// autostartForm is the form of a page on which the user has just ticked or unticked the checkbox.
func autostartForm(ui *WebUIServer, on bool) url.Values {
	form := url.Values{"csrf_token": {ui.CSRFToken()}, "lan_port": {"8765"}, "token": {"some-token"}, "language": {"en"}}
	if on {
		form.Set("start_with_windows", "1")
	} else {
		form.Set("was_start_with_windows", "1")
	}
	return form
}

func TestWebUIAutostartMarkup(t *testing.T) {
	for lang, label := range map[string]string{
		"uk": "Запускати FlyClip разом із Windows",
		"en": "Start FlyClip with Windows",
	} {
		ui, _, _ := newAutostartTestWebUI(t, lang)
		body := getWebUIPage(t, ui, "/")
		assertInOrder(t, body,
			`<form id="settings-form"`,
			`id="start-with-windows"`,
			`name="start_with_windows"`,
			`aria-describedby="start-with-windows-hint"`,
			`<label for="start-with-windows">`+label+`</label>`,
			`<p id="start-with-windows-hint"`,
			`id="open-ui-on-start"`,
			`id="save-btn"`,
			`</form>`,
		)
		if autostartChecked(t, body) {
			t.Errorf("%s: autostart must be off by default", lang)
		}
	}
}

func TestWebUIAutostartWithoutJavaScript(t *testing.T) {
	ui, store, fake := newAutostartTestWebUI(t, "en")
	for _, on := range []bool{true, false} {
		if rec := postWebUIForm(ui, "/settings", autostartForm(ui, on)); rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/?status=") {
			t.Fatalf("POST /settings: %d, Location %q", rec.Code, rec.Header().Get("Location"))
		}
		if fake.on != on || store.Get().StartWithWindows != on {
			t.Fatalf("saved %t: autostart = %t, config = %t", on, fake.on, store.Get().StartWithWindows)
		}
		if got := autostartChecked(t, getWebUIPage(t, ui, "/")); got != on {
			t.Fatalf("saved %t, the page shows %t", on, got)
		}
	}

	// A new token without JavaScript re-renders the form: the unsaved choice stays, but is not applied.
	rec := postWebUIForm(ui, "/token/preview", autostartForm(ui, true))
	if !autostartChecked(t, rec.Body.String()) || fake.on {
		t.Fatalf("token preview: autostart = %t, the unsaved choice must only stay on the page", fake.on)
	}
}

func TestWebUIAutostartShowsTheStateInWindows(t *testing.T) {
	ui, store, fake := newAutostartTestWebUI(t, "en")
	postWebUIForm(ui, "/settings", autostartForm(ui, true))
	fake.on = false // turned off in Task Manager
	if !store.Get().StartWithWindows || autostartChecked(t, getWebUIPage(t, ui, "/")) {
		t.Fatal("the checkbox must show the state in Windows, not the one in config.json")
	}
}

func TestWebUIAutostartIsNotChangedByARejectedRequest(t *testing.T) {
	ui, _, fake := newAutostartTestWebUI(t, "en")
	for name, change := range map[string]func(url.Values){
		"wrong CSRF token": func(f url.Values) { f.Set("csrf_token", "wrong") },
		"wrong port":       func(f url.Values) { f.Set("lan_port", "0") },
	} {
		form := autostartForm(ui, true)
		change(form)
		postWebUIForm(ui, "/settings", form)
		if fake.on {
			t.Fatalf("%s: autostart was turned on", name)
		}
	}
}

func TestWebUIAutostartFailureIsReported(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{errors.New("access denied"), "Settings saved. Could not change starting with Windows."},
		{errAutostartPathTooLong, "Settings saved. Starting with Windows was not turned on: the path to FlyClip.exe is too long."},
	} {
		ui, _, fake := newAutostartTestWebUI(t, "en")
		fake.setErr = tc.err

		rec := postWebUIForm(ui, "/settings", autostartForm(ui, true))
		location, err := url.Parse(rec.Header().Get("Location"))
		if err != nil || !strings.HasPrefix(location.Query().Get("error"), tc.want) {
			t.Fatalf("without JavaScript: Location %q does not report the failure (err=%v)", rec.Header().Get("Location"), err)
		}

		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766/settings", strings.NewReader(autostartForm(ui, true).Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		jsonRec := httptest.NewRecorder()
		ui.Handler().ServeHTTP(jsonRec, req)
		var resp settingsAPIResponse
		if err := json.Unmarshal(jsonRec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if !resp.OK || !resp.AutostartFailed || resp.Settings.StartWithWindows || !strings.HasPrefix(resp.Message, tc.want) {
			t.Fatalf("with JavaScript: response %+v does not report the failure", resp)
		}
	}
}
