//go:build e2e && windows

package e2e

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// runAutostartTests turns autostart on and off in a real FlyClip.exe. That program is built with a
// throwaway registry key instead of the real one, so this PC never gets an autostart entry.
func runAutostartTests(t *testing.T, baseDir string) {
	root := `Software\FlyClip-e2e-` + randomHex(t, 8)
	t.Cleanup(func() { _ = exec.Command("reg", "delete", `HKCU\`+root, "/f").Run() })
	entry := func() string {
		out, err := exec.Command("reg", "query", `HKCU\`+root+`\Run`, "/v", "FlyClip").Output()
		if err != nil {
			return ""
		}
		_, command, _ := strings.Cut(string(out), "REG_SZ")
		return strings.TrimSpace(command)
	}

	dir := filepath.Join(baseDir, "autostart")
	resetDir(t, dir)
	buildFlyClip(t, filepath.Join(dir, exeName), "-X main.autostartKeyRoot="+root)
	writeConfig(t, dir, flyclipConfig{
		LANPort:  freeTCPPort(t),
		UIPort:   freeTCPPort(t),
		Token:    "e2e-" + randomHex(t, 16),
		Language: "en",
	})
	save := func(in *instance, on bool) {
		t.Helper()
		// The form of a page on which the user has just ticked or unticked the checkbox.
		form := url.Values{
			"csrf_token": {fetchWebUICSRF(t, in.uiBase())},
			"lan_port":   {strconv.Itoa(in.cfg.LANPort)},
			"token":      {in.cfg.Token},
			"language":   {"en"},
		}
		if on {
			form.Set("start_with_windows", "1")
		} else {
			form.Set("was_start_with_windows", "1")
		}
		resp, err := noKeepAliveClient().PostForm(in.uiBase()+"/settings", form)
		if err != nil {
			t.Fatalf("POST /settings: %v", err)
		}
		defer resp.Body.Close()
		if body, _ := io.ReadAll(resp.Body); resp.StatusCode >= http.StatusBadRequest {
			t.Fatalf("POST /settings: status %d\n%s", resp.StatusCode, truncate(string(body), 200))
		}
	}
	command := func(dir string) string { return `"` + filepath.Join(dir, exeName) + `" --silent` }

	in := startInstance(t, dir)
	if got := entry(); got != "" {
		t.Fatalf("autostart is on without the user's choice: %s", got)
	}
	save(in, true)
	if got := entry(); got != command(dir) {
		t.Fatalf("autostart command = %q, want %q", got, command(dir))
	}

	// Windows may start FlyClip while it already runs: the second one must just exit.
	ctx, cancel := context.WithTimeout(context.Background(), ioTimeout)
	defer cancel()
	second := exec.CommandContext(ctx, in.exe, "--silent")
	second.Dir = os.TempDir()
	if err := second.Run(); err != nil || !in.alive() {
		t.Fatalf("second silent start: err=%v, first one alive=%t", err, in.alive())
	}
	in.stop(t)

	// The folder is moved: the first start from the new place corrects the entry.
	movedDir := filepath.Join(baseDir, "autostart-moved")
	if err := removeAllRetry(movedDir); err != nil {
		t.Fatalf("clean %s: %v", movedDir, err)
	}
	var err error
	for range 25 {
		if err = os.Rename(dir, movedDir); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("move the FlyClip folder: %v", err)
	}
	moved := startInstance(t, movedDir)
	if got := entry(); got != command(movedDir) {
		t.Fatalf("autostart command after the move = %q, want %q", got, command(movedDir))
	}

	save(moved, false)
	if got := entry(); got != "" {
		t.Fatalf("autostart entry is still there after turning it off: %s", got)
	}
	moved.stop(t)
}
