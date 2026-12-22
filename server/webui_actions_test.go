package main

import (
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var messageBanner = regexp.MustCompile(`<p class="status-banner status-(ok|error)">([^<]*)</p>`)

// shownMessage returns the message at the top of a page: a status or an error.
func shownMessage(page string) (status, failure string) {
	banner := messageBanner.FindStringSubmatch(page)
	switch {
	case banner == nil:
		return "", ""
	case banner[1] == "error":
		return "", html.UnescapeString(banner[2])
	default:
		return html.UnescapeString(banner[2]), ""
	}
}

// submit sends a form without JavaScript. It returns the address and the content of the page that the
// browser shows then.
func submit(t *testing.T, ui *WebUIServer, path string, form url.Values) (address, page string) {
	t.Helper()
	rec := postWebUIForm(ui, path, form)
	address = rec.Header().Get("Location")
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(address, "/") {
		t.Fatalf("POST %s: status %d, Location %q, want another page", path, rec.Code, address)
	}
	return address, getWebUIPage(t, ui, address)
}

func submitWithScript(t *testing.T, ui *WebUIServer, path string, form url.Values) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766"+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	rec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)
	var answer map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatalf("POST %s: %v in %s", path, err, rec.Body)
	}
	return rec.Code, answer
}

func readTestLog(t *testing.T, store *ConfigStore) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(store.DataDir(), "flyclip.log"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

func TestTextFromTheAddressIsNotShown(t *testing.T) {
	ui, _ := newTestWebUI(t, "en", nil)
	for _, page := range []string{"/", "/log"} {
		for _, name := range []string{"status", "error", "message"} {
			body := getWebUIPage(t, ui, page+"?"+name+"=Call+this+number")
			if strings.Contains(body, "Call this number") || strings.Contains(body, "status-banner") {
				t.Errorf("%s shows the text of ?%s=", page, name)
			}
		}
	}
}

func TestMessageIsShownOnce(t *testing.T) {
	ui, _ := newTestWebUI(t, "en", nil)
	ui.openFolder = func(string) error { return nil }
	key := url.Values{"csrf_token": {ui.CSRFToken()}}

	for path, want := range map[string]string{
		"/settings":        "Settings saved.",
		"/token/preview":   "New token generated",
		"/pairing/start":   "Wi-Fi",
		"/pairing/cancel":  "Wi-Fi",
		"/log/open-folder": "folder",
	} {
		rec := postWebUIForm(ui, path, key)
		address := rec.Header().Get("Location")
		if rec.Code != http.StatusSeeOther {
			t.Errorf("POST %s: status %d, want 303", path, rec.Code)
			continue
		}
		// Another tab must not take the message.
		getWebUIPage(t, ui, "/")
		getWebUIPage(t, ui, "/log")
		if status, failure := shownMessage(getWebUIPage(t, ui, address)); !strings.Contains(status, want) || failure != "" {
			t.Errorf("POST %s: status %q, error %q, want %q", path, status, failure, want)
		}
		if page := getWebUIPage(t, ui, address); strings.Contains(page, "status-banner") {
			t.Errorf("POST %s: the message is back after a reload", path)
		}
	}
}

// app.js loads the page again in the new language and has to show the message there.
func TestMessageAfterALanguageChange(t *testing.T) {
	ui, _ := newTestWebUI(t, "en", nil)
	_, answer := submitWithScript(t, ui, "/settings", url.Values{
		"csrf_token": {ui.CSRFToken()}, "language": {"uk"}, "was_language": {"en"}, "ip": {"10.0.0.5"},
	})
	address, _ := answer["reload"].(string)
	if address == "" {
		t.Fatalf("answer %v has no address to load", answer)
	}
	page := getWebUIPage(t, ui, address)
	if status, _ := shownMessage(page); status != "Налаштування збережено." || !strings.Contains(page, `<option value="10.0.0.5" selected>`) {
		t.Errorf("status %q, or the PC address is lost", status)
	}
	if strings.Contains(getWebUIPage(t, ui, address), "status-banner") {
		t.Error("the message is back after a reload")
	}
}

// Pages that are never loaded must not fill the memory.
func TestForgottenMessagesAreDropped(t *testing.T) {
	var messages pageMessages
	first := messages.add(pageMessage{answer: actionAnswer{Message: "first"}})
	var last string
	for range maxPageMessages {
		last = messages.add(pageMessage{answer: actionAnswer{Message: "last"}})
	}
	take := func(id string) string {
		return messages.take(httptest.NewRequest(http.MethodGet, "/?message="+id, nil)).answer.Message
	}
	if got := take(first); got != "" || len(messages.waiting) != maxPageMessages {
		t.Errorf("first message = %q, %d waiting", got, len(messages.waiting))
	}
	if got := take(last); got != "last" || len(messages.waiting) != len(messages.order) {
		t.Errorf("last message = %q, %d waiting, %d in order", got, len(messages.waiting), len(messages.order))
	}
}

func TestOneTimeCodeIsNotInTheAddress(t *testing.T) {
	ui, _ := newTestWebUI(t, "en", nil)
	address, page := submit(t, ui, "/pairing/start", url.Values{"csrf_token": {ui.CSRFToken()}})
	snap := ui.pairing.Status()
	query, _ := url.QueryUnescape(address)
	if !snap.Active || strings.Contains(query, snap.PIN) || strings.Contains(query, snap.PINSpaced) {
		t.Errorf("active = %t, address %q", snap.Active, address)
	}
	if status, _ := shownMessage(page); !strings.Contains(status, snap.PINSpaced) {
		t.Errorf("the message %q has no code", status)
	}
}

// Without JavaScript the page is loaded again after an error. What was typed must stay in the form.
func TestRejectedFormKeepsWhatWasTyped(t *testing.T) {
	for _, tc := range []struct{ field, id, value, other, otherValue string }{
		{"lan_port", "lan-port", "8766", "token", "typed-token-1234567"},
		{"lan_port", "lan-port", "abc", "token", "typed-token-1234567"},
		{"token", "token", "", "lan_port", "9009"},
	} {
		ui, store, _ := newAutostartTestWebUI(t, "en")
		before := store.Get()
		tab := openTab(t, ui).set("open_ui_on_start", "1").untick("confirm_exit").set("language", "uk")
		tab.set(tc.field, tc.value).set(tc.other, tc.otherValue)
		// Another tab saves something in the meantime: it is not a change made in this one.
		openTab(t, ui).set("verbose_log", "1").mustSave()
		before.VerboseLog = true

		_, page := submit(t, ui, "/settings", tab.form)
		_, failure := shownMessage(page)
		if failure == "" || store.Get() != before {
			t.Fatalf("%s = %q: error %q, settings %+v", tc.field, tc.value, failure, store.Get())
		}
		tab.show(page)
		for name, want := range map[string]string{
			tc.field: tc.value, tc.other: tc.otherValue, "open_ui_on_start": "1", "confirm_exit": "", "language": "uk",
			"verbose_log": "1", "was_verbose_log": "1", "was_token": before.Token, "was_lan_port": "8765", "was_language": "",
		} {
			if got := tab.form.Get(name); got != want {
				t.Errorf("%s = %q: %s on the page = %q, want %q", tc.field, tc.value, name, got, want)
			}
		}
		for id, wrong := range map[string]bool{"lan-port": tc.id == "lan-port", "token": tc.id == "token"} {
			input := regexp.MustCompile(`(?s)<input\s+id="` + id + `".*?>`).FindString(page)
			if marked := strings.Contains(input, `aria-invalid="true"`) && strings.Contains(input, "autofocus"); marked != wrong {
				t.Errorf("%s = %q: field %s marked = %t", tc.field, tc.value, id, marked)
			}
			text := `<p id="` + id + `-error" class="field-error">` + html.EscapeString(failure) + `</p>`
			if strings.Contains(page, text) != wrong {
				t.Errorf("%s = %q: wrong error text at the field %s", tc.field, tc.value, id)
			}
		}

		// With the field corrected, all of it is saved.
		tab.set(tc.field, "9010").mustSave()
		if got := store.Get(); !got.OpenUIOnStart || got.ConfirmExit || got.Language != "uk" || !got.VerboseLog {
			t.Errorf("saved settings = %+v", got)
		}
	}
}

func TestChosenPCAddressIsKept(t *testing.T) {
	const chosen = `<option value="10.0.0.5" selected>`
	ui, _, _ := newExitTestWebUI(t, "en", true)
	page := getWebUIPage(t, ui, "/?ip=10.0.0.5")

	// The list belongs to the form that downloads the plugin and starts the transfer.
	_, form, _ := strings.Cut(page, `<form id="plugin-form" method="get" action="/download/flyclip.lua"`)
	form, _, _ = strings.Cut(form, "</form>")
	assertInOrder(t, form,
		`<select id="plugin-ip" name="ip"`, chosen,
		`<noscript><button type="submit" id="plugin-ip-btn"`, `formaction="/#plugin-ip"`,
		`<button type="submit" id="download-plugin-btn"`,
		`<button type="submit" id="pairing-start-btn"`, `formmethod="post" formaction="/pairing/start"`, `name="csrf_token" value="`+ui.CSRFToken()+`"`,
	)
	if strings.Count(form, `name="csrf_token"`) != 1 || strings.Contains(form, `<input type="hidden" name="csrf_token"`) {
		t.Error("the download must not put the form key in the address")
	}

	for _, id := range []string{"settings-form", "pairing-cancel-form", "exit-form", "exit-confirm-form"} {
		_, form, _ := strings.Cut(page, `<form id="`+id+`"`)
		form, _, _ = strings.Cut(form, "</form>")
		if !strings.Contains(form, `<input type="hidden" name="ip" value="10.0.0.5">`) {
			t.Errorf("%s does not send the chosen address", id)
		}
	}
	for _, path := range []string{"/settings", "/token/preview", "/pairing/start", "/pairing/cancel"} {
		if _, page := submit(t, ui, path, url.Values{"csrf_token": {ui.CSRFToken()}, "ip": {"10.0.0.5"}}); !strings.Contains(page, chosen) {
			t.Errorf("POST %s loses the chosen address", path)
		}
	}
	if _, page := submit(t, ui, "/settings", url.Values{"csrf_token": {ui.CSRFToken()}, "ip": {"10.0.0.5"}, "lan_port": {"0"}}); !strings.Contains(page, chosen) {
		t.Error("an error loses the chosen address")
	}
	if rec := postWebUIForm(ui, "/exit", url.Values{"csrf_token": {ui.CSRFToken()}, "ip": {"10.0.0.5"}}); !strings.Contains(rec.Body.String(), `href="/?ip=10.0.0.5#exit-btn"`) {
		t.Error("the way back from the exit page loses the chosen address")
	}
	if address, _ := submit(t, ui, "/pairing/cancel", url.Values{"csrf_token": {ui.CSRFToken()}, "ip": {"203.0.113.9"}}); strings.Contains(address, "203") {
		t.Errorf("an address that this PC does not have got into %q", address)
	}
}

// The key is out of date when FlyClip was started again and the tab stayed open.
func TestOutdatedFormKey(t *testing.T) {
	all, _ := newTestWebUI(t, "en", nil)
	for path, a := range all.actions {
		ui, store, exits := newExitTestWebUI(t, "en", false)
		opened := 0
		ui.openFolder = func(string) error { opened++; return nil }
		if path == "/pairing/cancel" {
			if _, err := ui.pairing.Start(); err != nil {
				t.Fatal(err)
			}
		}
		before, active := store.Get(), ui.pairing.Status().Active
		want := ui.localizer.T("en", "ui.err_csrf")

		for _, key := range []string{"", "key-of-the-previous-run"} {
			form := url.Values{"csrf_token": {key}, "token": {"token-from-elsewhere"}, "was_token": {""}, "confirmed": {"1"}}
			logged := strings.Count(readTestLog(t, store), "rejected POST "+path+" ")

			address, body := submit(t, ui, path, form)
			if _, failure := shownMessage(body); failure != want {
				t.Errorf("POST %s without JavaScript: error %q, want %q", path, failure, want)
			}
			if at, _, _ := strings.Cut(address, "?"); at != a.page {
				t.Errorf("POST %s leads to %s, want %s", path, at, a.page)
			}
			// It could come from another site, which must not fill in the form.
			if strings.Contains(body, "token-from-elsewhere") {
				t.Errorf("POST %s: the page shows a token sent with a wrong key", path)
			}
			if code, answer := submitWithScript(t, ui, path, form); code != http.StatusForbidden || answer["ok"] != false || answer["message"] != want {
				t.Errorf("POST %s with JavaScript: status %d, answer %v", path, code, answer)
			}
			if got := strings.Count(readTestLog(t, store), "rejected POST "+path+" "); got != logged+2 {
				t.Errorf("POST %s: %d new lines in the log, want 2", path, got-logged)
			}
		}
		if store.Get() != before || ui.pairing.Status().Active != active || *exits != 0 || opened != 0 {
			t.Errorf("POST %s did something in spite of the wrong key", path)
		}
	}
}
