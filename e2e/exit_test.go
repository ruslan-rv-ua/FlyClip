//go:build e2e && windows

package e2e

import (
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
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

	if status, body := postExit(url.Values{"csrf_token": {csrf}, "confirmed": {"1"}}); status != http.StatusOK || !strings.Contains(body, "FlyClip is closed.") {
		t.Fatalf("confirmed POST /exit: status %d\n%s", status, truncate(body, 200))
	}
	select {
	case <-in.exited:
		if in.err != nil {
			t.Fatalf("FlyClip did not exit cleanly: %v", in.err)
		}
	case <-time.After(ioTimeout):
		t.Fatal("FlyClip is still running after the exit")
	}
	for _, addr := range []string{in.lanAddr(), strings.TrimPrefix(in.uiBase(), "http://")} {
		if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			_ = conn.Close()
			t.Errorf("%s still accepts connections after the exit", addr)
		}
	}
}
