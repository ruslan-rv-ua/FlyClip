package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// newExitTestWebUI returns a Web UI whose onExit only counts its calls.
func newExitTestWebUI(t *testing.T, lang string, confirmExit bool) (*WebUIServer, *ConfigStore, *int) {
	t.Helper()
	ui, store := newTestWebUI(t, lang, nil)
	if _, err := store.Update(func(c *Config) error { c.ConfirmExit = confirmExit; return nil }); err != nil {
		t.Fatalf("Update: %v", err)
	}
	calls := 0
	ui.onExit = func() { calls++ }
	return ui, store, &calls
}

func postWebUIForm(ui *WebUIServer, path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8766"+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	ui.Handler().ServeHTTP(rec, req)
	return rec
}

func TestWebUIExitMarkup(t *testing.T) {
	for _, tc := range []struct{ lang, button, title, cancel, warning, label string }{
		{"uk", "Вийти з FlyClip", "Вийти з FlyClip?", "Скасувати", "Обмін буфером із телефоном припиниться, доки ви знову не запустите FlyClip.", "Підтверджувати вихід"},
		{"en", "Exit FlyClip", "Exit FlyClip?", "Cancel", "Clipboard exchange with your phone will stop until you start FlyClip again.", "Confirm exit"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			ui, _ := newTestWebUI(t, tc.lang, nil)
			body := getWebUIPage(t, ui, "/")
			csrf := `<input type="hidden" name="csrf_token" value="` + ui.CSRFToken() + `">`

			// The button is in the page header, so nobody has to go through the page to reach it. In the
			// window the cancel button comes first, so it gets the focus.
			assertInOrder(t, body,
				`<div class="meta-bar">`,
				`id="nav-log-link"`,
				`<form id="exit-form" method="post" action="/exit" data-confirm="1">`,
				csrf,
				`<button type="submit" id="exit-btn" class="btn btn-secondary btn-compact">`,
				`<span>`+tc.button+`</span>`,
				`</header>`,
				`<main>`,
				`<form id="settings-form"`,
				`<label for="confirm-exit">`+tc.label+`</label>`,
				`id="save-btn"`,
				`</form>`,
				`<h2 id="security-heading">`,
				`<dialog id="help-dialog"`,
				`</dialog>`,
				`<dialog id="exit-dialog" class="exit-dialog" role="alertdialog" aria-labelledby="exit-dialog-heading" aria-describedby="exit-dialog-text">`,
				`<h2 id="exit-dialog-heading">`+tc.title+`</h2>`,
				`<p id="exit-dialog-text">`+tc.warning+`</p>`,
				`<form id="exit-confirm-form" method="post" action="/exit"`,
				csrf,
				`<input type="hidden" name="confirmed" value="1">`,
				`<button type="button" id="exit-cancel-btn"`, `>`+tc.cancel+`</button>`,
				`<button type="submit" id="exit-confirm-btn"`, `>`+tc.button+`</button>`,
				`</dialog>`,
				`</main>`,
			)
			// The hint of the setting must call the button by its real name.
			if hint := ui.localizer.T(tc.lang, "ui.confirm_exit_hint"); !strings.Contains(hint, tc.button) {
				t.Errorf("the hint %q does not name the button %q", hint, tc.button)
			}
		})
	}
}

func TestWebUIConfirmExitSetting(t *testing.T) {
	ui, store := newTestWebUI(t, "en", nil)
	checked := func(body string) bool {
		t.Helper()
		tag := regexp.MustCompile(`(?s)<input\s+id="confirm-exit".*?>`).FindString(body)
		if tag == "" {
			t.Fatal("the page has no confirm-exit checkbox")
		}
		return strings.Contains(tag, "checked")
	}
	if !checked(getWebUIPage(t, ui, "/")) {
		t.Fatal("the confirmation must be on by default")
	}

	form := url.Values{"csrf_token": {ui.CSRFToken()}, "lan_port": {"8765"}, "token": {"some-token"}, "language": {"en"}}
	if rec := postWebUIForm(ui, "/settings", form); rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /settings status = %d, want 303", rec.Code)
	}
	if store.Get().ConfirmExit {
		t.Fatal("clearing the checkbox did not turn the confirmation off")
	}
	body := getWebUIPage(t, ui, "/")
	if checked(body) || !strings.Contains(body, `data-confirm="0"`) {
		t.Fatal("the page does not show that the confirmation is off")
	}

	form.Set("confirm_exit", "1")
	// A new token without JavaScript re-renders the form and must keep the unsaved checkbox.
	if rec := postWebUIForm(ui, "/token/preview", form); !checked(rec.Body.String()) || !strings.Contains(rec.Body.String(), `data-confirm="0"`) {
		t.Fatal("the token preview lost the checkbox or took it for the saved setting")
	}
	postWebUIForm(ui, "/settings", form)
	if !store.Get().ConfirmExit {
		t.Fatal("ticking the checkbox did not turn the confirmation on")
	}
}

func TestWebUIExitAsksFirstWhenConfirmationIsOn(t *testing.T) {
	ui, _, calls := newExitTestWebUI(t, "uk", true)
	rec := postWebUIForm(ui, "/exit", url.Values{"csrf_token": {ui.CSRFToken()}})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /exit status = %d, want 200", rec.Code)
	}
	if *calls != 0 {
		t.Fatal("FlyClip closed without the confirmation")
	}
	assertInOrder(t, rec.Body.String(),
		`<html lang="uk">`,
		`<title>Вийти з FlyClip?</title>`,
		`<h1 id="exit-page-heading">Вийти з FlyClip?</h1>`,
		`Обмін буфером із телефоном припиниться`,
		`<form method="post" action="/exit"`,
		`name="csrf_token" value="`+ui.CSRFToken()+`"`,
		`name="confirmed" value="1"`,
		`href="/#exit-btn">Скасувати</a>`,
		`<button type="submit" id="exit-page-confirm"`,
	)

	rec = postWebUIForm(ui, "/exit", url.Values{"csrf_token": {ui.CSRFToken()}, "confirmed": {"1"}})
	assertExitPage(t, rec, "uk", "FlyClip закрито. Цю вкладку можна закрити.")
	if *calls != 1 {
		t.Fatalf("exit calls after the confirmation = %d, want 1", *calls)
	}
}

func TestWebUIExitAtOnceWhenConfirmationIsOff(t *testing.T) {
	ui, _, calls := newExitTestWebUI(t, "en", false)
	rec := postWebUIForm(ui, "/exit", url.Values{"csrf_token": {ui.CSRFToken()}})
	assertExitPage(t, rec, "en", "FlyClip is closed. You can close this tab.")
	if *calls != 1 {
		t.Fatalf("exit calls = %d, want 1", *calls)
	}
}

// assertExitPage checks the last page. It must need nothing more from FlyClip, which is closing.
func assertExitPage(t *testing.T, rec *httptest.ResponseRecorder, lang, message string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /exit status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	assertInOrder(t, body, `<html lang="`+lang+`">`, `<title>`+message+`</title>`, `.btn {`, `<h1 id="exit-page-heading">`+message+`</h1>`)
	if m := regexp.MustCompile(`<(?:link|script|img|form|a) [^>]*>`).FindString(body); m != "" {
		t.Errorf("the last page still needs FlyClip: %s", m)
	}
	nonce := regexp.MustCompile(`<style nonce="([0-9a-f]+)">`).FindStringSubmatch(body)
	if nonce == nil {
		t.Fatal("the last page has no styles of its own")
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "'nonce-"+nonce[1]+"'") {
		t.Errorf("Content-Security-Policy = %q does not allow the styles of the page", csp)
	}
}

func TestWebUIExitRejectsRequestsWithoutToken(t *testing.T) {
	for _, confirmExit := range []bool{true, false} {
		ui, _, calls := newExitTestWebUI(t, "en", confirmExit)
		for _, token := range []string{"", "wrong"} {
			rec := postWebUIForm(ui, "/exit", url.Values{"csrf_token": {token}, "confirmed": {"1"}})
			if loc := rec.Header().Get("Location"); rec.Code != http.StatusSeeOther || !strings.HasPrefix(loc, "/?error=") {
				t.Errorf("POST /exit with token %q: status = %d, Location = %q, want a redirect to the error", token, rec.Code, loc)
			}
		}
		rec := httptest.NewRecorder()
		ui.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766/exit?confirmed=1&csrf_token="+ui.CSRFToken(), nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET /exit status = %d, want 405", rec.Code)
		}
		if *calls != 0 {
			t.Fatalf("a rejected request closed FlyClip (confirmExit=%t)", confirmExit)
		}
	}
}

// The exit stops the very server that answers the request: the whole answer must still arrive.
func TestWebUIExitPageArrivesBeforeTheServerStops(t *testing.T) {
	ui, _, _ := newExitTestWebUI(t, "en", false)
	stopped := make(chan error, 1)
	ui.onExit = func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
			defer cancel()
			stopped <- ui.Shutdown(ctx)
		}()
		time.Sleep(50 * time.Millisecond) // let the shutdown begin while the request is still open
	}
	base, err := ui.Start(0)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	resp, err := http.PostForm(base+"/exit", url.Values{"csrf_token": {ui.CSRFToken()}})
	if err != nil {
		t.Fatalf("POST /exit: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || !strings.HasSuffix(strings.TrimSpace(string(body)), "</html>") {
		t.Fatalf("the last page did not arrive whole: err=%v, %d bytes", err, len(body))
	}
	if err := <-stopped; err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}
