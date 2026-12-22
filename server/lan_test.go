package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type mockClipboard struct {
	mu     sync.Mutex
	text   string
	getErr error
	setErr error
}

func (m *mockClipboard) GetText() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.getErr != nil {
		return "", m.getErr
	}
	return m.text, nil
}

func (m *mockClipboard) SetText(text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.setErr != nil {
		return m.setErr
	}
	m.text = text
	return nil
}

func startTestLANServer(t *testing.T, cfg LANServerConfig) (string, *LANServer) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}

	srv, err := NewLANServer(cfg)
	if err != nil {
		_ = ln.Close()
		t.Fatalf("NewLANServer: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ctx, ln)
	}()

	t.Cleanup(func() {
		cancel()
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer shutCancel()
		if err := srv.Shutdown(shutCtx); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
		if err := <-errCh; err != nil {
			t.Errorf("Serve returned error: %v", err)
		}
	})

	return ln.Addr().String(), srv
}

// testPhone is the phone's side of one connection to the PC.
type testPhone struct {
	t    *testing.T
	conn net.Conn
	br   *bufio.Reader
	fc   *frameCipher
}

func dialPhone(t *testing.T, addr, token string) *testPhone {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("Dial %s: %v", addr, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	fc, err := newFrameCipher(token)
	if err != nil {
		t.Fatalf("newFrameCipher: %v", err)
	}
	return &testPhone{t: t, conn: conn, br: bufio.NewReader(conn), fc: fc}
}

// sendLine sends a ready line and returns the PC's answer as it came over the network.
func (p *testPhone) sendLine(line string) string {
	p.t.Helper()
	if _, err := io.WriteString(p.conn, line+"\n"); err != nil {
		p.t.Fatalf("WriteString: %v", err)
	}
	answer, err := p.br.ReadString('\n')
	if err != nil {
		p.t.Fatalf("ReadString: %v", err)
	}
	return strings.TrimSuffix(answer, "\n")
}

// call encrypts payload, sends it and returns the answer: decrypted, or as it is if the PC sent it
// unencrypted.
func (p *testPhone) call(payload string) string {
	p.t.Helper()
	return p.open(p.sendLine(string(p.fc.seal([]byte(payload)))))
}

func (p *testPhone) open(answer string) string {
	p.t.Helper()
	if !strings.HasPrefix(answer, framePrefix) {
		return answer
	}
	payload, err := p.fc.open([]byte(answer))
	if err != nil {
		p.t.Fatalf("the answer can't be decrypted: %v", err)
	}
	return string(payload)
}

// sendRawLine sends one line on a connection of its own and returns the raw answer.
func sendRawLine(t *testing.T, addr, line string) string {
	t.Helper()
	p := dialPhone(t, addr, "unused")
	defer func() { _ = p.conn.Close() }()
	return p.sendLine(line)
}

// lanPing sends an encrypted ping and returns the decrypted answer.
func lanPing(t *testing.T, addr, token string) string {
	t.Helper()
	p := dialPhone(t, addr, token)
	defer func() { _ = p.conn.Close() }()
	return p.call(`{"op":"ping"}`)
}

// lanCall runs a whole exchange as the plugin does, a ping and then payload, and returns the
// decrypted answer.
func lanCall(t *testing.T, addr, token, payload string) string {
	t.Helper()
	p := dialPhone(t, addr, token)
	defer func() { _ = p.conn.Close() }()
	if answer := p.call(`{"op":"ping"}`); answer != `{"ok":true}` {
		t.Fatalf("ping = %s", answer)
	}
	return p.call(payload)
}

func TestLANServerOperations(t *testing.T) {
	cb := &mockClipboard{}
	token := "test-token-123"
	addr, _ := startTestLANServer(t, LANServerConfig{
		TokenProvider: func() string { return token },
		Clipboard:     cb,
	})

	if got := lanPing(t, addr, token); got != `{"ok":true}` {
		t.Fatalf("ping response = %s", got)
	}

	// get on empty clipboard must include "text":"" explicitly
	rawEmpty := lanCall(t, addr, token, `{"op":"get"}`)
	if rawEmpty != `{"ok":true,"text":""}` {
		t.Fatalf("empty get response = %s, want %s", rawEmpty, `{"ok":true,"text":""}`)
	}

	// set UTF-8 text (Cyrillic + emoji + newlines)
	wantText := "Привіт, FlyClip! 🚀\nДругий рядок"
	setReq, _ := json.Marshal(map[string]string{
		"op":   "set",
		"text": wantText,
	})
	rawSet := lanCall(t, addr, token, string(setReq))
	if rawSet != `{"ok":true}` {
		t.Fatalf("set response = %s, want {\"ok\":true}", rawSet)
	}

	// get returns exact UTF-8 text
	rawGet := lanCall(t, addr, token, `{"op":"get"}`)
	var getResp lanResponse
	if err := json.Unmarshal([]byte(rawGet), &getResp); err != nil {
		t.Fatalf("unmarshal get: %v", err)
	}
	if !getResp.OK || getResp.Text == nil || *getResp.Text != wantText {
		t.Fatalf("get response = %+v, want text %q", getResp, wantText)
	}

	// set with empty string clears clipboard
	rawClear := lanCall(t, addr, token, `{"op":"set","text":""}`)
	if rawClear != `{"ok":true}` {
		t.Fatalf("clear set response = %s, want {\"ok\":true}", rawClear)
	}
	rawAfterClear := lanCall(t, addr, token, `{"op":"get"}`)
	if rawAfterClear != `{"ok":true,"text":""}` {
		t.Fatalf("get after clear = %s, want empty text", rawAfterClear)
	}

	// set without "text" field returns bad_request
	rawMissingText := lanCall(t, addr, token, `{"op":"set"}`)
	if rawMissingText != `{"ok":false,"error":"bad_request"}` {
		t.Fatalf("set missing text = %s, want bad_request", rawMissingText)
	}
}

func TestLANServerAuthAndLiveTokenUpdate(t *testing.T) {
	store, _, err := NewConfigStore(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	oldToken := store.Token()
	addr, _ := startTestLANServer(t, LANServerConfig{
		TokenProvider: store.Token,
		Clipboard:     &mockClipboard{},
	})

	// The token is used exactly as it is, also with spaces around it.
	for _, badTok := range []string{"wrong-token", " " + oldToken, oldToken + " "} {
		if resp := lanPing(t, addr, badTok); resp != `{"ok":false,"error":"unauthorized"}` {
			t.Fatalf("token %q got %s, want unauthorized", badTok, resp)
		}
	}

	// Live token rotation via ConfigStore takes effect immediately without restarting LANServer.
	if _, err := store.Update(func(c *Config) error {
		c.Token = "rotated-secret-42"
		return nil
	}); err != nil {
		t.Fatalf("Update token: %v", err)
	}

	respOld := lanPing(t, addr, oldToken)
	if respOld != `{"ok":false,"error":"unauthorized"}` {
		t.Fatalf("old token after rotation got %s, want unauthorized", respOld)
	}

	respNew := lanPing(t, addr, "rotated-secret-42")
	if respNew != `{"ok":true}` {
		t.Fatalf("new token after rotation got %s, want ok", respNew)
	}
}

func TestLANServerErrorsLimitsAndTimeout(t *testing.T) {
	cb := &mockClipboard{}
	token := "secret"
	addr, _ := startTestLANServer(t, LANServerConfig{
		TokenProvider:   func() string { return token },
		Clipboard:       cb,
		ConnTimeout:     150 * time.Millisecond,
		MaxPayloadBytes: 128,
	})

	// Malformed JSON
	if resp := lanCall(t, addr, token, "{not-json"); resp != `{"ok":false,"error":"bad_request"}` {
		t.Fatalf("malformed json = %s, want bad_request", resp)
	}

	// Short non-HTTP payload starting with HTTP method initial letter (must not block Peek)
	if resp := sendRawLine(t, addr, "P"); resp != `{"ok":false,"error":"bad_request"}` {
		t.Fatalf("short P payload = %s, want bad_request", resp)
	}

	// Empty line
	if resp := sendRawLine(t, addr, ""); resp != `{"ok":false,"error":"bad_request"}` {
		t.Fatalf("empty line = %s, want bad_request", resp)
	}

	// Not a frame
	if resp := sendRawLine(t, addr, "FC3:AAAA"); resp != `{"ok":false,"error":"bad_request"}` {
		t.Fatalf("not a frame = %s, want bad_request", resp)
	}

	// Unknown operation
	if resp := lanCall(t, addr, token, `{"op":"delete"}`); resp != `{"ok":false,"error":"bad_request"}` {
		t.Fatalf("unknown op = %s, want bad_request", resp)
	}

	// The limit counts the JSON inside the frame, in both directions.
	setOfSize := func(n int) string {
		empty := `{"op":"set","text":""}`
		return fmt.Sprintf(`{"op":"set","text":%q}`, strings.Repeat("a", n-len(empty)))
	}
	if resp := lanCall(t, addr, token, setOfSize(128)); resp != `{"ok":true}` {
		t.Fatalf("set of exactly the limit = %s, want ok", resp)
	}
	for _, n := range []int{129, 200, 5000} {
		if resp := lanCall(t, addr, token, setOfSize(n)); resp != `{"ok":false,"error":"payload_too_large"}` {
			t.Fatalf("set of %d bytes = %s, want payload_too_large", n, resp)
		}
	}
	answerOfSize := func(n int) string { return strings.Repeat("a", n-len(`{"ok":true,"text":""}`)) }
	cb.text = answerOfSize(128)
	if resp := lanCall(t, addr, token, `{"op":"get"}`); len(resp) != 128 {
		t.Fatalf("get of exactly the limit = %s", resp)
	}
	cb.text = answerOfSize(129)
	if resp := lanCall(t, addr, token, `{"op":"get"}`); resp != `{"ok":false,"error":"payload_too_large"}` {
		t.Fatalf("get over the limit = %s, want payload_too_large", resp)
	}

	// Clipboard failure surfaces as clipboard_error
	cb.getErr = errors.New("win32 open failed")
	if resp := lanCall(t, addr, token, `{"op":"get"}`); resp != `{"ok":false,"error":"clipboard_error"}` {
		t.Fatalf("get clipboard error = %s, want clipboard_error", resp)
	}
	cb.getErr = nil
	cb.setErr = errors.New("win32 set failed")
	if resp := lanCall(t, addr, token, `{"op":"set","text":"hi"}`); resp != `{"ok":false,"error":"clipboard_error"}` {
		t.Fatalf("set clipboard error = %s, want clipboard_error", resp)
	}
	cb.setErr = nil

	// An idle connection closes cleanly when ConnTimeout expires, before the ping and after it.
	idle := dialPhone(t, addr, token)
	pinged := dialPhone(t, addr, token)
	if resp := pinged.call(`{"op":"ping"}`); resp != `{"ok":true}` {
		t.Fatalf("ping = %s", resp)
	}
	for name, p := range map[string]*testPhone{"idle": idle, "pinged": pinged} {
		if n, err := p.br.Read(make([]byte, 16)); !errors.Is(err, io.EOF) || n != 0 {
			t.Fatalf("expected server to close the %s connection, read n=%d err=%v", name, n, err)
		}
	}
}

func TestLANServerGivesEachStepItsOwnTime(t *testing.T) {
	addr, _ := startTestLANServer(t, LANServerConfig{
		TokenProvider: func() string { return "secret" },
		Clipboard:     &mockClipboard{text: "hi"},
		ConnTimeout:   400 * time.Millisecond,
	})
	p := dialPhone(t, addr, "secret")
	time.Sleep(250 * time.Millisecond)
	if resp := p.call(`{"op":"ping"}`); resp != `{"ok":true}` {
		t.Fatalf("ping = %s", resp)
	}
	time.Sleep(250 * time.Millisecond)
	if resp := p.call(`{"op":"get"}`); resp != `{"ok":true,"text":"hi"}` {
		t.Fatalf("get = %s", resp)
	}
}

func TestLANServerHTTPFallback403(t *testing.T) {
	addr, _ := startTestLANServer(t, LANServerConfig{
		TokenProvider: func() string { return "secret" },
		Clipboard:     &mockClipboard{},
		HTTPHandler:   nil,
	})

	client := &http.Client{Timeout: 2 * time.Second}

	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodGet, path: "/"},
		{method: http.MethodPost, path: "/download/flyclip.lua", body: "pin=1234"},
		{method: http.MethodHead, path: "/"},
	} {
		req, err := http.NewRequest(tc.method, "http://"+addr+tc.path, strings.NewReader(tc.body))
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", tc.method, tc.path, err)
		}
		_, _ = io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s %s status = %d, want 403", tc.method, tc.path, resp.StatusCode)
		}
	}
}

func TestLANServerHTTPAndClipboardShareThePort(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<form>PIN</form>")
	})
	mux.HandleFunc("POST /download/flyclip.lua", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if r.FormValue("pin") != "4242" {
			http.Error(w, "invalid pin", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="flyclip.lua"`)
		_, _ = io.WriteString(w, "-- personalized flyclip.lua\n")
	})

	cb := &mockClipboard{text: "hello from pc"}
	addr, _ := startTestLANServer(t, LANServerConfig{
		TokenProvider: func() string { return "tok-1" },
		Clipboard:     cb,
		HTTPHandler:   mux,
	})

	client := &http.Client{Timeout: 2 * time.Second}

	// HTTP GET /
	resp, err := client.Get("http://" + addr + "/")
	if err != nil {
		t.Fatalf("HTTP GET /: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "<form>PIN</form>" {
		t.Fatalf("GET / got status=%d body=%q", resp.StatusCode, string(body))
	}

	// HTTP POST /download/flyclip.lua with valid PIN
	form := url.Values{"pin": {"4242"}}
	postResp, err := client.PostForm("http://"+addr+"/download/flyclip.lua", form)
	if err != nil {
		t.Fatalf("HTTP POST /download/flyclip.lua: %v", err)
	}
	postBody, _ := io.ReadAll(postResp.Body)
	_ = postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK || !strings.Contains(string(postBody), "personalized flyclip.lua") {
		t.Fatalf("POST got status=%d body=%q", postResp.StatusCode, string(postBody))
	}

	// The clipboard exchange on the exact same port still works seamlessly
	getResp := lanCall(t, addr, "tok-1", `{"op":"get"}`)
	if getResp != `{"ok":true,"text":"hello from pc"}` {
		t.Fatalf("get = %s, want hello from pc", getResp)
	}
}

func TestLANServerConcurrentClients(t *testing.T) {
	cb := &mockClipboard{text: "initial"}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})

	addr, _ := startTestLANServer(t, LANServerConfig{
		TokenProvider: func() string { return "concurrent-tok" },
		Clipboard:     cb,
		HTTPHandler:   mux,
	})

	var wg sync.WaitGroup
	client := &http.Client{Timeout: 2 * time.Second}

	for i := range 20 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			if id%2 == 0 {
				resp := lanCall(t, addr, "concurrent-tok", `{"op":"get"}`)
				if resp != `{"ok":true,"text":"initial"}` {
					t.Errorf("worker %d get = %s", id, resp)
				}
				return
			}
			resp, err := client.Get("http://" + addr + "/health")
			if err != nil {
				t.Errorf("worker %d HTTP GET: %v", id, err)
				return
			}
			_, _ = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("worker %d HTTP status = %d", id, resp.StatusCode)
			}
		}(i)
	}
	wg.Wait()
}
