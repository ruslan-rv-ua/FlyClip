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

func sendRawNDJSON(t *testing.T, addr, line string) string {
	t.Helper()

	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("Dial %s: %v", addr, err)
	}
	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.WriteString(conn, line); err != nil {
		t.Fatalf("WriteString: %v", err)
	}

	resp, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	return strings.TrimSuffix(resp, "\n")
}

func TestLANServerNDJSONOperations(t *testing.T) {
	cb := &mockClipboard{}
	token := "test-token-123"
	addr, _ := startTestLANServer(t, LANServerConfig{
		TokenProvider: func() string { return token },
		Clipboard:     cb,
	})

	// ping
	rawPing := sendRawNDJSON(t, addr, fmt.Sprintf(`{"op":"ping","token":%q}`+"\n", token))
	var pingResp lanResponse
	if err := json.Unmarshal([]byte(rawPing), &pingResp); err != nil {
		t.Fatalf("unmarshal ping: %v (%s)", err, rawPing)
	}
	if !pingResp.OK || pingResp.Error != "" {
		t.Fatalf("unexpected ping response: %s", rawPing)
	}

	// get on empty clipboard must include "text":"" explicitly
	rawEmpty := sendRawNDJSON(t, addr, fmt.Sprintf(`{"op":"get","token":%q}`+"\n", token))
	if rawEmpty != `{"ok":true,"text":""}` {
		t.Fatalf("empty get response = %s, want %s", rawEmpty, `{"ok":true,"text":""}`)
	}

	// set UTF-8 text (Cyrillic + emoji + newlines)
	wantText := "Привіт, FlyClip! 🚀\nДругий рядок"
	setReq, _ := json.Marshal(map[string]string{
		"op":    "set",
		"token": token,
		"text":  wantText,
	})
	rawSet := sendRawNDJSON(t, addr, string(setReq)+"\n")
	if rawSet != `{"ok":true}` {
		t.Fatalf("set response = %s, want {\"ok\":true}", rawSet)
	}

	// get returns exact UTF-8 text
	rawGet := sendRawNDJSON(t, addr, fmt.Sprintf(`{"op":"get","token":%q}`+"\n", token))
	var getResp lanResponse
	if err := json.Unmarshal([]byte(rawGet), &getResp); err != nil {
		t.Fatalf("unmarshal get: %v", err)
	}
	if !getResp.OK || getResp.Text == nil || *getResp.Text != wantText {
		t.Fatalf("get response = %+v, want text %q", getResp, wantText)
	}

	// set with empty string clears clipboard
	rawClear := sendRawNDJSON(t, addr, fmt.Sprintf(`{"op":"set","token":%q,"text":""}`+"\n", token))
	if rawClear != `{"ok":true}` {
		t.Fatalf("clear set response = %s, want {\"ok\":true}", rawClear)
	}
	rawAfterClear := sendRawNDJSON(t, addr, fmt.Sprintf(`{"op":"get","token":%q}`+"\n", token))
	if rawAfterClear != `{"ok":true,"text":""}` {
		t.Fatalf("get after clear = %s, want empty text", rawAfterClear)
	}

	// set without "text" field returns bad_request
	rawMissingText := sendRawNDJSON(t, addr, fmt.Sprintf(`{"op":"set","token":%q}`+"\n", token))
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

	for _, badTok := range []string{"", "   ", "wrong-token"} {
		req, _ := json.Marshal(map[string]string{
			"op":    "ping",
			"token": badTok,
		})
		resp := sendRawNDJSON(t, addr, string(req)+"\n")
		if resp != `{"ok":false,"error":"unauthorized"}` {
			t.Fatalf("token %q got %s, want unauthorized", badTok, resp)
		}
	}

	// Auth must run before op validation so unauthenticated callers cannot probe ops.
	respProbe := sendRawNDJSON(t, addr, `{"op":"unknown_op","token":"wrong"}`+"\n")
	if respProbe != `{"ok":false,"error":"unauthorized"}` {
		t.Fatalf("unauthenticated unknown op got %s, want unauthorized", respProbe)
	}

	// Live token rotation via ConfigStore takes effect immediately without restarting LANServer.
	if _, err := store.Update(func(c *Config) error {
		c.Token = "rotated-secret-42"
		return nil
	}); err != nil {
		t.Fatalf("Update token: %v", err)
	}

	respOld := sendRawNDJSON(t, addr, fmt.Sprintf(`{"op":"ping","token":%q}`+"\n", oldToken))
	if respOld != `{"ok":false,"error":"unauthorized"}` {
		t.Fatalf("old token after rotation got %s, want unauthorized", respOld)
	}

	respNew := sendRawNDJSON(t, addr, `{"op":"ping","token":"rotated-secret-42"}`+"\n")
	if respNew != `{"ok":true}` {
		t.Fatalf("new token after rotation got %s, want ok", respNew)
	}
}

func TestLANServerErrorsLimitsAndTimeout(t *testing.T) {
	cb := &mockClipboard{}
	token := "secret"
	addr, _ := startTestLANServer(t, LANServerConfig{
		TokenProvider: func() string { return token },
		Clipboard:     cb,
		ConnTimeout:   150 * time.Millisecond,
		MaxFrameBytes: 128,
	})

	// Malformed JSON
	if resp := sendRawNDJSON(t, addr, "{not-json\n"); resp != `{"ok":false,"error":"bad_request"}` {
		t.Fatalf("malformed json = %s, want bad_request", resp)
	}

	// Short non-HTTP payload starting with HTTP method initial letter (must not block Peek)
	if resp := sendRawNDJSON(t, addr, "P\n"); resp != `{"ok":false,"error":"bad_request"}` {
		t.Fatalf("short P payload = %s, want bad_request", resp)
	}

	// Empty line
	if resp := sendRawNDJSON(t, addr, "\n"); resp != `{"ok":false,"error":"bad_request"}` {
		t.Fatalf("empty line = %s, want bad_request", resp)
	}

	// Unknown operation
	if resp := sendRawNDJSON(t, addr, `{"op":"delete","token":"secret"}`+"\n"); resp != `{"ok":false,"error":"bad_request"}` {
		t.Fatalf("unknown op = %s, want bad_request", resp)
	}

	// Oversized payload (> 128 bytes)
	oversized := fmt.Sprintf(`{"op":"set","token":"secret","text":%q}`+"\n", strings.Repeat("a", 200))
	if resp := sendRawNDJSON(t, addr, oversized); resp != `{"ok":false,"error":"payload_too_large"}` {
		t.Fatalf("oversized = %s, want payload_too_large", resp)
	}

	// Clipboard failure surfaces as clipboard_error
	cb.getErr = errors.New("win32 open failed")
	if resp := sendRawNDJSON(t, addr, `{"op":"get","token":"secret"}`+"\n"); resp != `{"ok":false,"error":"clipboard_error"}` {
		t.Fatalf("get clipboard error = %s, want clipboard_error", resp)
	}
	cb.getErr = nil
	cb.setErr = errors.New("win32 set failed")
	if resp := sendRawNDJSON(t, addr, `{"op":"set","token":"secret","text":"hi"}`+"\n"); resp != `{"ok":false,"error":"clipboard_error"}` {
		t.Fatalf("set clipboard error = %s, want clipboard_error", resp)
	}
	cb.setErr = nil

	// Idle connection closes cleanly when ConnTimeout expires
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("Dial idle: %v", err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 16)
	if n, err := conn.Read(buf); err == nil || n != 0 {
		t.Fatalf("expected server to close idle connection, read n=%d err=%v", n, err)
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

func TestLANServerHTTPDelegationAndNDJSONCoexistence(t *testing.T) {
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

	// NDJSON on the exact same port still works seamlessly
	ndResp := sendRawNDJSON(t, addr, `{"op":"get","token":"tok-1"}`+"\n")
	if ndResp != `{"ok":true,"text":"hello from pc"}` {
		t.Fatalf("NDJSON get = %s, want hello from pc", ndResp)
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
				resp := sendRawNDJSON(t, addr, `{"op":"ping","token":"concurrent-tok"}`+"\n")
				if resp != `{"ok":true}` {
					t.Errorf("worker %d ping = %s", id, resp)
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
