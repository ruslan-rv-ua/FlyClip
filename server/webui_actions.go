package main

import (
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// The steps that all actions of the pages share: the check of the form key, the refusal, the log line
// and the answer. An action itself only does its work and says how it ended.

// action is what a button on a page does in FlyClip.
type action struct {
	page string // the page with the button
	run  func(form url.Values) actionResult
}

// actionResult is how an action ended.
type actionResult struct {
	answer actionAnswer
	status int        // the HTTP status for app.js, 0 means 200
	err    error      // the reason of a failure, for the log; nil if the action has logged it
	edits  url.Values // the settings form as it was sent, if the page must go on showing what is in it
	reload bool       // app.js must load the page again to show it correctly
	// respond sends a page of its own in place of the page with the button.
	respond func(w http.ResponseWriter)
}

// actionAnswer is what app.js gets.
type actionAnswer struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
	IsError bool   `json:"is_error,omitempty"` // Message tells about a problem, maybe in spite of OK
	Field   string `json:"field,omitempty"`    // the form field that Message is about
	Reload  string `json:"reload,omitempty"`   // the address to load, which also shows Message

	Settings      *webUIFormView `json:"settings,omitempty"` // all settings in use after the save
	PairingClosed bool           `json:"pairing_closed,omitempty"`
	Token         string         `json:"token,omitempty"` // a new token, not saved yet
	*pairingStatusView
}

func failedAction(status int, message string, err error) actionResult {
	return actionResult{answer: actionAnswer{Message: message, IsError: true}, status: status, err: err}
}

// actionHandler runs an action. app.js asks for JSON and stays on the page. Otherwise the browser goes
// back to the page, so a reload does not repeat the action.
func (s *WebUIServer) actionHandler(path string, a action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var result actionResult
		if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
			s.logger.Warnf("webui: rejected POST %s (invalid CSRF token)", path)
			// The form may come from another site, so nothing of it is shown.
			result = failedAction(http.StatusForbidden, s.localizer.T(s.store.Get().Language, "ui.err_csrf"), nil)
		} else {
			result = a.run(r.PostForm)
		}
		if result.err != nil {
			s.logger.Errorf("webui: POST %s failed: %v", path, result.err)
		}

		if result.respond != nil {
			result.respond(w)
			return
		}
		answer := result.answer
		if strings.Contains(r.Header.Get("Accept"), "application/json") {
			if result.reload {
				answer.Reload = s.pageAddress(a.page, r.PostForm, s.messages.add(pageMessage{answer: answer}))
			}
			writeJSONResponse(w, max(result.status, http.StatusOK), answer)
			return
		}
		id := s.messages.add(pageMessage{answer: answer, edits: result.edits})
		http.Redirect(w, r, s.pageAddress(a.page, r.PostForm, id), http.StatusSeeOther)
	}
}

// pageAddress returns the address of a page that shows the same as before the action, and the message.
func (s *WebUIServer) pageAddress(page string, form url.Values, messageID string) string {
	query := url.Values{}
	if messageID != "" {
		query.Set("message", messageID)
	}
	if page == "/log" {
		if isErrorsOnlyParam(form.Get("errors")) {
			query.Set("errors", "1")
		}
	} else {
		network := s.detectNetwork()
		if ip := selectPluginIP(network, form.Get("ip")); ip != network.PrimaryIP {
			query.Set("ip", ip)
		}
	}
	if len(query) == 0 {
		return page
	}
	return page + "?" + query.Encode()
}

func (s *WebUIServer) validCSRF(r *http.Request) bool {
	provided := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
	if provided == "" {
		provided = strings.TrimSpace(r.PostForm.Get("csrf_token"))
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(s.csrfToken)) == 1
}

// pageMessage is the result of an action that waits for the page to be loaded.
type pageMessage struct {
	answer actionAnswer
	edits  url.Values
}

// maxPageMessages is far more than browsers can be loading at a time.
const maxPageMessages = 20

// pageMessages keeps the messages until their pages are loaded. The address has only the random number
// of a message. So nobody can make up a message in a link, the browser history gets no one-time codes,
// and each message is shown once, in the tab where the button was pressed.
type pageMessages struct {
	mu      sync.Mutex
	waiting map[string]pageMessage
	order   []string // the numbers, the oldest first
}

func (m *pageMessages) add(message pageMessage) (id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.order) == maxPageMessages { // the page of the oldest one was never loaded
		delete(m.waiting, m.order[0])
		m.order = m.order[1:]
	}
	if m.waiting == nil {
		m.waiting = map[string]pageMessage{}
	}
	id = rand.Text()
	m.waiting[id] = message
	m.order = append(m.order, id)
	return id
}

// take returns the message for a page and forgets it. There is none for an unknown number.
func (m *pageMessages) take(r *http.Request) pageMessage {
	id := r.URL.Query().Get("message")
	m.mu.Lock()
	defer m.mu.Unlock()
	message, found := m.waiting[id]
	if found {
		delete(m.waiting, id)
		for i, other := range m.order {
			if other == id {
				m.order = append(m.order[:i], m.order[i+1:]...)
				break
			}
		}
	}
	return message
}
