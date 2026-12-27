package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func pickFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pickFreePort: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// within stops the test if f, which runs in a goroutine of its own, takes longer than limit.
func within(t *testing.T, limit time.Duration, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(limit):
		t.Fatalf("%s has not finished in %s", what, limit)
	}
}

// connect opens a connection to the LAN port and sends only what the test sends.
func connect(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("connect to %s: %v", addr, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	return conn
}

func send(t *testing.T, conn net.Conn, data string) {
	t.Helper()
	if _, err := io.WriteString(conn, data); err != nil {
		t.Fatalf("send %q: %v", data, err)
	}
}

func assertNotListening(t *testing.T, addr string) {
	t.Helper()
	if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		_ = conn.Close()
		t.Errorf("%s still accepts connections", addr)
	}
}

// busyPhones opens every kind of connection that can keep the server waiting, and returns the
// exchange that has got as far as the answer to its ping. The server has accepted all of them.
func busyPhones(t *testing.T, addr, token string) *testPhone {
	t.Helper()
	connect(t, addr) // says nothing
	send(t, connect(t, addr), framePrefix)
	send(t, connect(t, addr), "GET / HTTP/1.1\r\n")
	phone := dialPhone(t, addr, token)
	if answer := phone.call(`{"op":"ping"}`); answer != `{"ok":true}` {
		t.Fatalf("ping = %s", answer)
	}
	return phone
}

// portTest is a LAN server together with the settings page that changes its port.
type portTest struct {
	t       *testing.T
	lan     *LANServer
	ui      *WebUIServer
	store   *ConfigStore
	pairing *PairingService
	clip    *mockClipboard
}

func newPortTest(t *testing.T) *portTest {
	t.Helper()
	pairing, store := newTestPairing(t, "en", "6104", nil)
	clip := &mockClipboard{text: "text from the PC"}
	_, lan := startTestLANServer(t, LANServerConfig{TokenProvider: store.Token, Clipboard: clip, HTTPHandler: pairing.Handler()})
	if _, err := store.Update(func(c *Config) error { c.LANPort = lan.port(); return nil }); err != nil {
		t.Fatalf("Update: %v", err)
	}
	ui, err := NewWebUIServer(WebUIConfig{
		Store:         store,
		Localizer:     newTestLocalizer(t, "en"),
		LANSwitcher:   lan,
		Pairing:       pairing,
		DetectNetwork: newTestNetwork,
	})
	if err != nil {
		t.Fatalf("NewWebUIServer: %v", err)
	}
	return &portTest{t: t, lan: lan, ui: ui, store: store, pairing: pairing, clip: clip}
}

// save saves the settings with this port, as the settings page does, and returns the message: a
// status or an error.
func (p *portTest) save(port int) (status, failure string) {
	rec := postWebUIForm(p.ui, "/settings", url.Values{
		"csrf_token": {p.ui.CSRFToken()},
		"lan_port":   {strconv.Itoa(port)},
		"token":      {p.store.Token()},
		"language":   {"en"},
	})
	page := httptest.NewRecorder()
	p.ui.Handler().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8766"+rec.Header().Get("Location"), nil))
	return shownMessage(page.Body.String())
}

// mustChange changes the port, which must not take longer than a second.
func (p *portTest) mustChange(port int) {
	p.t.Helper()
	within(p.t, time.Second, "saving the port", func() {
		if status, failure := p.save(port); !strings.Contains(status, strconv.Itoa(port)) || failure != "" {
			p.t.Errorf("saving port %d: status %q, error %q", port, status, failure)
		}
	})
}

func (p *portTest) assertExchangeWorks(port int) {
	p.t.Helper()
	if answer := lanCall(p.t, localAddr(port), p.store.Token(), `{"op":"get"}`); answer != `{"ok":true,"text":"text from the PC"}` {
		p.t.Errorf("get on port %d = %s", port, answer)
	}
}

func TestPortChangeDoesNotDisturbPhones(t *testing.T) {
	p := newPortTest(t)
	oldPort, newPort := p.lan.port(), pickFreePort(t)
	oldAddr, newAddr := localAddr(oldPort), localAddr(newPort)

	page := connect(t, oldAddr)
	send(t, page, "GET / HTTP/1.1\r\n")
	slow := dialPhone(t, oldAddr, p.store.Token())
	ping := string(slow.fc.seal([]byte(`{"op":"ping"}`)))
	send(t, slow.conn, ping[:10])
	phone := busyPhones(t, oldAddr, p.store.Token())

	p.mustChange(newPort)
	assertNotListening(t, oldAddr)
	p.assertExchangeWorks(newPort)

	// What began on the old port ends as usual, in both directions.
	if answer := slow.open(slow.sendLine(ping[10:])); answer != `{"ok":true}` {
		t.Errorf("ping on the old port = %s", answer)
	}
	if answer := slow.call(`{"op":"get"}`); answer != `{"ok":true,"text":"text from the PC"}` {
		t.Errorf("get on the old port = %s", answer)
	}
	if answer := phone.call(`{"op":"set","text":"text from the phone"}`); answer != `{"ok":true}` {
		t.Errorf("set on the old port = %s", answer)
	}
	if text, _ := p.clip.GetText(); text != "text from the phone" {
		t.Errorf("clipboard = %q", text)
	}
	send(t, page, "Host: pc\r\n\r\n")
	if resp, err := http.ReadResponse(bufio.NewReader(page), nil); err != nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("page on the old port: %+v, %v, want 403 because no transfer is active", resp, err)
	}

	// The transfer of the plugin works on the new port, and the plugin gets that port.
	if _, err := p.pairing.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.PostForm("http://"+newAddr+"/download/flyclip.lua", url.Values{"pin": {"6104"}})
	if err != nil {
		t.Fatalf("transfer on the new port: %v", err)
	}
	defer resp.Body.Close()
	plugin, _ := io.ReadAll(resp.Body)
	if want := fmt.Sprintf("default = %d,", newPort); resp.StatusCode != http.StatusOK || !strings.Contains(string(plugin), want) {
		t.Errorf("transfer on the new port: status %d, the plugin has no %q", resp.StatusCode, want)
	}

	// The old port can be taken back at once, although a phone is still connected to it.
	_ = p.clip.SetText("text from the PC")
	p.mustChange(oldPort)
	assertNotListening(t, newAddr)
	p.assertExchangeWorks(oldPort)
}

// A phone asks for the transfer page on its connection to the old port while the port is being
// changed. This used to stop the change for good, and after it the exit too.
func TestPageRequestDuringPortChangeStopsNothing(t *testing.T) {
	addr, lan := startTestLANServer(t, LANServerConfig{
		TokenProvider: func() string { return "token" },
		Clipboard:     &mockClipboard{},
		HTTPHandler:   http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "the page") }),
	})
	phone, newPort := connect(t, addr), pickFreePort(t)
	within(t, time.Second, "the port change", func() {
		changed, err := lan.SwitchPort(newPort, func() error {
			if _, err := io.WriteString(phone, "GET / HTTP/1.1\r\nHost: pc\r\n\r\n"); err != nil {
				return err
			}
			resp, err := http.ReadResponse(bufio.NewReader(phone), nil)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if body, err := io.ReadAll(resp.Body); err != nil || string(body) != "the page" {
				return fmt.Errorf("page = %q, %v", body, err)
			}
			return nil
		})
		if !changed || err != nil {
			t.Errorf("SwitchPort = %t, %v", changed, err)
		}
	})
	within(t, time.Second, "the exit", func() {
		if err := lan.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	})
}

func TestExitKeepsToItsTime(t *testing.T) {
	if shutdownTimeout >= 5*time.Second {
		t.Errorf("the exit waits %s for the phones, but the whole exit may take only 5s", shutdownTimeout)
	}
	addr, lan := startTestLANServer(t, LANServerConfig{TokenProvider: func() string { return "token" }, Clipboard: &mockClipboard{}})
	busyPhones(t, addr, "token")
	newPort, thirdPort := pickFreePort(t), pickFreePort(t)
	if _, err := lan.SwitchPort(newPort, func() error { return nil }); err != nil {
		t.Fatalf("SwitchPort: %v", err)
	}
	phone := busyPhones(t, localAddr(newPort), "token")

	// One more port change is stuck: the settings are being written to a slow disk.
	writing, written := make(chan struct{}), make(chan struct{})
	changed := make(chan bool, 1)
	go func() {
		ok, err := lan.SwitchPort(thirdPort, func() error {
			close(writing)
			<-written
			return nil
		})
		if err != nil {
			t.Errorf("SwitchPort during the exit: %v", err)
		}
		changed <- ok
	}()
	<-writing

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	within(t, time.Second, "the exit", func() {
		if err := lan.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Shutdown = %v, want the end of its time", err)
		}
	})
	assertNotListening(t, localAddr(newPort))

	// The exit cuts nothing off itself: an exchange in progress still gets its answer.
	if answer := phone.call(`{"op":"get"}`); answer != `{"ok":true,"text":""}` {
		t.Errorf("get during the exit = %s", answer)
	}
	// The settings are saved, but no port opens any more.
	close(written)
	if <-changed {
		t.Error("the port has changed after the exit")
	}
	assertNotListening(t, localAddr(thirdPort))
}

func TestOldPortStaysOpenWhenTheChangeFails(t *testing.T) {
	p := newPortTest(t)
	oldPort := p.lan.port()
	assertUnchanged := func(failure, want string) {
		t.Helper()
		if failure != want {
			t.Errorf("error = %q, want %q", failure, want)
		}
		if got := p.store.Get().LANPort; got != oldPort || p.lan.port() != oldPort {
			t.Errorf("port in the settings = %d, open port = %d, want %d", got, p.lan.port(), oldPort)
		}
		p.assertExchangeWorks(oldPort)
	}

	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer busy.Close()
	busyPort := busy.Addr().(*net.TCPAddr).Port
	_, failure := p.save(busyPort)
	assertUnchanged(failure, p.ui.localizer.Tf("en", "ui.err_port_busy", busyPort))

	// config.json can't be written: a file has the name of its folder.
	if err := os.RemoveAll(p.store.DataDir()); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	if err := os.WriteFile(p.store.DataDir(), nil, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	freePort := pickFreePort(t)
	_, failure = p.save(freePort)
	assertUnchanged(failure, p.ui.localizer.T("en", "ui.err_save_failed"))
	assertNotListening(t, localAddr(freePort))

	if _, err := StartLANServer(LANServerConfig{
		Host:          "127.0.0.1",
		Port:          busyPort,
		TokenProvider: p.store.Token,
		Clipboard:     p.clip,
		HTTPHandler:   p.pairing.Handler(),
	}); !errors.Is(err, ErrLANPortBind) {
		t.Errorf("start on a busy port = %v, want ErrLANPortBind", err)
	}
}

func TestSavingWithTheSamePortOnlySaves(t *testing.T) {
	p := newPortTest(t)
	port, saved := p.lan.port(), false
	changed, err := p.lan.SwitchPort(port, func() error {
		saved = true
		return nil
	})
	if changed || err != nil || !saved {
		t.Errorf("SwitchPort = %t, %v, saved = %t", changed, err, saved)
	}
	p.assertExchangeWorks(port)
}

// Two tabs can save at the same moment. The open port must be the one that was saved last.
func TestSimultaneousPortChangesDoNotMix(t *testing.T) {
	p := newPortTest(t)
	var changes sync.WaitGroup
	var mu sync.Mutex
	saved, pause := 0, 50*time.Millisecond
	for range 5 {
		port := pickFreePort(t)
		changes.Go(func() {
			_, err := p.lan.SwitchPort(port, func() error {
				mu.Lock()
				saved = port
				wait := pause
				pause -= 10 * time.Millisecond // if the changes ran at once, the last to save would be the first to end
				mu.Unlock()
				time.Sleep(wait)
				return nil
			})
			if err != nil {
				t.Errorf("SwitchPort to %d: %v", port, err)
			}
		})
	}
	changes.Wait()
	if open := p.lan.port(); open != saved {
		t.Fatalf("open port = %d, saved port = %d", open, saved)
	}
	p.assertExchangeWorks(saved)
}

// failingListener fails as many times as failures says, then works again. Once it is closed, it
// reports only that, like a real one.
type failingListener struct {
	net.Listener
	failures atomic.Int32
}

func (l *failingListener) Accept() (net.Conn, error) {
	if l.failures.Add(-1) >= 0 {
		return nil, errors.New("the system has no free sockets")
	}
	return l.Listener.Accept()
}

func (l *failingListener) Close() error {
	l.failures.Store(0)
	return l.Listener.Close()
}

func TestFailedAcceptDoesNotCloseThePort(t *testing.T) {
	logger := NewActivityLogger(ActivityLoggerConfig{DataDir: t.TempDir()})
	_, lan := startTestLANServer(t, LANServerConfig{TokenProvider: func() string { return "token" }, Clipboard: &mockClipboard{}, Logger: logger})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	failing := &failingListener{Listener: ln}

	assertRecovers := func(series int) {
		t.Helper()
		if answer := lanPing(t, ln.Addr().String(), "token"); answer != `{"ok":true}` {
			t.Errorf("ping after the failures = %s", answer)
		}
		entries, err := logger.ReadEntries(0, true)
		if err != nil {
			t.Fatalf("ReadEntries: %v", err)
		}
		if len(entries) != series {
			t.Errorf("the log has %d errors, want one for each of %d series:\n%s", len(entries), series, strings.Join(entries, "\n"))
		}
		for _, entry := range entries {
			if !strings.Contains(entry, "trying again: the system has no free sockets") {
				t.Errorf("unexpected log entry: %s", entry)
			}
		}
	}
	failing.failures.Store(5)
	lan.setListener(failing)
	assertRecovers(1)

	failing.failures.Store(3)
	lanPing(t, ln.Addr().String(), "token") // the server was already waiting for this one
	assertRecovers(2)

	// While it keeps failing, the port can still be changed and closed.
	failing.failures.Store(1 << 20)
	lanPing(t, ln.Addr().String(), "token")
	newPort := pickFreePort(t)
	within(t, time.Second, "the port change", func() {
		if changed, err := lan.SwitchPort(newPort, func() error { return nil }); !changed || err != nil {
			t.Errorf("SwitchPort = %t, %v", changed, err)
		}
	})
	if answer := lanPing(t, localAddr(newPort), "token"); answer != `{"ok":true}` {
		t.Errorf("ping on the new port = %s", answer)
	}
}
