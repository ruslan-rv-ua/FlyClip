//go:build e2e && windows

package e2e

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// runWebUIExitTests closes a real FlyClip.exe with the exit button of the settings page.
func runWebUIExitTests(t *testing.T, baseDir string) {
	dir := filepath.Join(baseDir, "exit")
	resetDir(t, dir)
	buildFlyClip(t, filepath.Join(dir, exeName))
	// flyclipConfig has no confirm_exit, like a config.json from FlyClip 0.1: FlyClip must ask first.
	writeConfig(t, dir, flyclipConfig{
		LANPort:  freeTCPPort(t),
		UIPort:   freeTCPPort(t),
		Token:    "e2e-" + randomHex(t, 16),
		Language: "en",
	})
	in := startInstance(t, dir)
	csrf := fetchWebUICSRF(t, in.uiBase())

	postExit := func(form url.Values) (int, string) {
		t.Helper()
		resp, err := noKeepAliveClient().PostForm(in.uiBase()+"/exit", form)
		if err != nil {
			t.Fatalf("POST /exit: %v", err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read the answer to POST /exit: %v", err)
		}
		return resp.StatusCode, string(body)
	}
	assertStillWorks := func(after string) {
		t.Helper()
		time.Sleep(500 * time.Millisecond)
		resp, err := lanCall(in.lanAddr(), lanRequest{Op: "ping", Token: in.cfg.Token})
		if err != nil || !resp.OK || !in.alive() {
			t.Fatalf("FlyClip does not work after %s: resp=%+v err=%v", after, resp, err)
		}
	}

	if status, _ := postExit(url.Values{"csrf_token": {"wrong"}, "confirmed": {"1"}}); status != http.StatusSeeOther {
		t.Fatalf("POST /exit with a wrong token: status %d, want 303", status)
	}
	assertStillWorks("a rejected exit request")

	if status, body := postExit(url.Values{"csrf_token": {csrf}}); status != http.StatusOK || !strings.Contains(body, "Exit FlyClip?") {
		t.Fatalf("POST /exit did not ask first: status %d\n%s", status, truncate(body, 200))
	}
	assertStillWorks("the question")

	// Phones keep the port before the change and the one after it busy, the browser holds a
	// connection without asking for anything, and one more port change comes together with the exit.
	addrs := []string{in.lanAddr(), strings.TrimPrefix(in.uiBase(), "http://")}
	connectBusyPhones(t, in)
	in.cfg.LANPort = freeTCPPort(t)
	updateSettingsViaWebUI(t, in.uiBase(), csrf, in.cfg.LANPort, in.cfg.Token, in.cfg.Language)
	connectBusyPhones(t, in)
	browser, err := net.DialTimeout("tcp", addrs[1], time.Second)
	if err != nil {
		t.Fatalf("connect to the settings page: %v", err)
	}
	defer browser.Close()
	lastPort := freeTCPPort(t)
	addrs = append(addrs, in.lanAddr(), fmt.Sprintf("127.0.0.1:%d", lastPort))
	go func() {
		// The answer does not matter: FlyClip may be gone before it is ready.
		resp, err := noKeepAliveClient().PostForm(in.uiBase()+"/settings", url.Values{
			"csrf_token": {csrf},
			"lan_port":   {strconv.Itoa(lastPort)},
			"token":      {in.cfg.Token},
			"language":   {in.cfg.Language},
		})
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	started := time.Now()
	if status, body := postExit(url.Values{"csrf_token": {csrf}, "confirmed": {"1"}}); status != http.StatusOK || !strings.Contains(body, "FlyClip is closed.") {
		t.Fatalf("confirmed POST /exit: status %d\n%s", status, truncate(body, 200))
	}
	select {
	case <-in.exited:
		if in.err != nil {
			t.Fatalf("FlyClip did not exit cleanly: %v", in.err)
		}
		t.Logf("the exit took %s", time.Since(started).Round(time.Millisecond))
	case <-time.After(time.Until(started.Add(5 * time.Second))):
		t.Fatal("FlyClip is still running 5 seconds after the exit")
	}
	if port := readConfig(t, dir).LANPort; port != in.cfg.LANPort && port != lastPort {
		t.Errorf("LAN port in config.json after the exit = %d, want %d or %d", port, in.cfg.LANPort, lastPort)
	}
	for _, addr := range addrs {
		if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			_ = conn.Close()
			t.Errorf("%s still accepts connections after the exit", addr)
		}
	}
}
