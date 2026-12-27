//go:build e2e && windows

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// traceSnapshot captures FlyClip-related filesystem and HKCU\Software entries so we can assert
// that running, configuring, relaunching, and relocating FlyClip.exe leaves zero traces outside
// its own directory.
type traceSnapshot struct {
	fsPaths []string
	regHits []string
}

func runPortabilityTests(t *testing.T, primary *instance, baseDir string) {
	// 1. Single-instance relaunch: starting FlyClip.exe a second time must exit cleanly while
	//    the primary instance continues serving LAN and Web UI uninterrupted.
	t.Run("second_launch_exits_and_primary_stays_alive", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		second := exec.CommandContext(ctx, primary.exe)
		second.Dir = os.TempDir()
		if err := second.Run(); err != nil {
			t.Fatalf("second FlyClip.exe launch did not exit cleanly: %v", err)
		}
		if !primary.alive() {
			t.Fatal("primary FlyClip.exe exited when second instance was launched")
		}
		resp, err := lanCall(primary.lanAddr(), lanRequest{Op: "ping", Token: primary.cfg.Token})
		if err != nil || !resp.OK {
			t.Fatalf("primary LAN ping failed after second launch: resp=%+v err=%v", resp, err)
		}
		_ = fetchWebUICSRF(t, primary.uiBase())
	})

	// 2. Mutate settings through Web UI on primary, verify portable folder layout, then move
	//    FlyClip.exe + data\ to a completely different directory (deleting the old directory)
	//    and verify the moved binary boots with the preserved settings.
	t.Run("move_exe_and_data_preserves_settings", func(t *testing.T) {
		oldToken := primary.cfg.Token
		newToken := "portable-" + randomHex(t, 16)
		csrf := fetchWebUICSRF(t, primary.uiBase())

		updateSettingsViaWebUI(t, primary.uiBase(), csrf, primary.cfg.LANPort, newToken, "en")
		primary.cfg.Token = newToken
		primary.cfg.Language = "en"

		assertOnlyPortableFiles(t, primary.dir)

		persisted := readConfig(t, primary.dir)
		if persisted.Token != newToken || persisted.Language != "en" {
			t.Fatalf("expected updated settings in data\\config.json, got %+v", persisted)
		}

		movedDir := filepath.Join(baseDir, "moved")
		resetDir(t, movedDir)

		// Stop primary, copy ONLY FlyClip.exe and data\ to movedDir, and delete primaryDir
		// so nothing can still reference the original path.
		primary.stop(t)
		copyFile(t, filepath.Join(primary.dir, exeName), filepath.Join(movedDir, exeName), 0o755)
		copyDir(t, filepath.Join(primary.dir, "data"), filepath.Join(movedDir, "data"))
		if err := removeAllRetry(primary.dir); err != nil {
			t.Fatalf("remove old primary dir %s: %v", primary.dir, err)
		}

		moved := startInstance(t, movedDir)
		defer moved.stop(t)

		// Old token must be rejected; preserved new token must work immediately.
		badResp, err := lanCall(moved.lanAddr(), lanRequest{Op: "ping", Token: oldToken})
		if err != nil {
			t.Fatalf("ping moved instance with old token: %v", err)
		}
		if badResp.OK || badResp.Error != "unauthorized" {
			t.Fatalf("expected unauthorized for old token on moved instance, got %+v", badResp)
		}

		const portableSample = "Портабельний переїзд працює! 📦🚀"
		setResp, err := lanCall(moved.lanAddr(), lanRequest{
			Op:    "set",
			Token: newToken,
			Text:  strPtr(portableSample),
		})
		if err != nil || !setResp.OK {
			t.Fatalf("set on moved instance failed: resp=%+v err=%v", setResp, err)
		}
		assertSameText(t, "Windows clipboard from moved instance", mustReadClipboard(t), portableSample)

		getResp, err := lanCall(moved.lanAddr(), lanRequest{Op: "get", Token: newToken})
		if err != nil || !getResp.OK || getResp.Text == nil {
			t.Fatalf("get on moved instance failed: resp=%+v err=%v", getResp, err)
		}
		assertSameText(t, "LAN get from moved instance", *getResp.Text, portableSample)

		// Verify moved Web UI loaded the preserved "en" language and token.
		indexResp, err := noKeepAliveClient().Get(moved.uiBase() + "/")
		if err != nil {
			t.Fatalf("GET moved Web UI: %v", err)
		}
		indexBody, _ := io.ReadAll(indexResp.Body)
		_ = indexResp.Body.Close()
		if indexResp.StatusCode != http.StatusOK {
			t.Fatalf("moved Web UI status: %d", indexResp.StatusCode)
		}
		html := string(indexBody)
		if !strings.Contains(html, `<html lang="en">`) {
			t.Fatalf("moved Web UI did not preserve language=en:\n%s", truncate(html, 200))
		}
		if !strings.Contains(html, newToken) {
			t.Fatal("moved Web UI did not render preserved token")
		}

		assertOnlyPortableFiles(t, movedDir)
	})
}

func updateSettingsViaWebUI(t *testing.T, uiBase, csrf string, lanPort int, token, lang string) {
	t.Helper()
	status, body := postSettings(t, uiBase, csrf, lanPort, token, lang)
	if status != http.StatusOK {
		t.Fatalf("POST /settings: got %d\n%s", status, truncate(string(body), 200))
	}
	var parsed struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || !parsed.OK {
		t.Fatalf("POST /settings response not ok: err=%v body=%s", err, truncate(string(body), 200))
	}
}

func postSettings(t *testing.T, uiBase, csrf string, lanPort int, token, lang string) (int, []byte) {
	t.Helper()
	form := url.Values{
		"csrf_token": {csrf},
		"lan_port":   {strconv.Itoa(lanPort)},
		"token":      {token},
		"language":   {lang},
	}
	req, err := http.NewRequest(http.MethodPost, uiBase+"/settings", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatalf("build POST /settings: %v", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-CSRF-Token", csrf)
	req.Header.Set("Accept", "application/json")

	resp, err := noKeepAliveClient().Do(req)
	if err != nil {
		t.Fatalf("POST /settings: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

func assertOnlyPortableFiles(t *testing.T, dir string) {
	t.Helper()
	var rels []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		// The activity log appears only once there is something to record.
		if rel == "data/flyclip.log" || rel == "data/flyclip.log.old" {
			return nil
		}
		rels = append(rels, rel)
		return nil
	})
	if err != nil {
		t.Fatalf("walk portable dir %s: %v", dir, err)
	}
	sort.Strings(rels)
	want := []string{exeName, "data", "data/config.json"}
	sort.Strings(want)
	if strings.Join(rels, "|") != strings.Join(want, "|") {
		t.Fatalf("unexpected files in portable folder %s: got %v, want %v", dir, rels, want)
	}
}

func copyFile(t *testing.T, src, dst string, perm os.FileMode) {
	t.Helper()
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	if err := os.WriteFile(dst, raw, perm); err != nil {
		t.Fatalf("write %s: %v", dst, err)
	}
}

func copyDir(t *testing.T, srcDir, dstDir string) {
	t.Helper()
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		t.Fatalf("readdir %s: %v", srcDir, err)
	}
	if err := os.MkdirAll(dstDir, 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", dstDir, err)
	}
	for _, e := range entries {
		s := filepath.Join(srcDir, e.Name())
		d := filepath.Join(dstDir, e.Name())
		if e.IsDir() {
			copyDir(t, s, d)
		} else {
			copyFile(t, s, d, 0o600)
		}
	}
}

// ---------------------------------------------------------------------------------------------
// Zero-trace verification (%APPDATA%, %LOCALAPPDATA%, HKCU\Software)

func takeTraceSnapshot(t *testing.T) traceSnapshot {
	t.Helper()
	var fsPaths []string
	for _, envName := range []string{"APPDATA", "LOCALAPPDATA"} {
		root := os.Getenv(envName)
		if root == "" {
			t.Fatalf("environment variable %s is empty", envName)
		}
		fsPaths = append(fsPaths, scanAppDataForFlyClip(root, 3)...)
	}
	sort.Strings(fsPaths)

	regHits := queryRegistryFlyClip(t)
	sort.Strings(regHits)
	return traceSnapshot{
		fsPaths: fsPaths,
		regHits: regHits,
	}
}

func checkNoNewTraces(t *testing.T, before, after traceSnapshot) {
	t.Helper()

	// Explicit canonical paths must never exist at all.
	for _, forbiddenPath := range []string{
		filepath.Join(os.Getenv("APPDATA"), "FlyClip"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "FlyClip"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "FlyClip"),
	} {
		if _, err := os.Stat(forbiddenPath); err == nil {
			t.Fatalf("portable violation: directory/file exists at %s", forbiddenPath)
		}
	}

	if err := exec.Command("reg", "query", `HKCU\Software\FlyClip`).Run(); err == nil {
		t.Fatal(`portable violation: registry key HKCU\Software\FlyClip exists`)
	}

	if newFS := diffStrings(before.fsPaths, after.fsPaths); len(newFS) > 0 {
		t.Fatalf("new FlyClip traces found in %%APPDATA%% / %%LOCALAPPDATA%%:\n  %s", strings.Join(newFS, "\n  "))
	}
	if newReg := diffStrings(before.regHits, after.regHits); len(newReg) > 0 {
		t.Fatalf("new FlyClip traces found in HKCU\\Software:\n  %s", strings.Join(newReg, "\n  "))
	}
}

// scanAppDataForFlyClip searches up to maxDepth levels below root for any file or folder whose
// name contains "flyclip" (case-insensitive), skipping massive OS/toolchain caches and Explorer
// Recent shortcut MRU.
func scanAppDataForFlyClip(root string, maxDepth int) []string {
	var hits []string
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			name := e.Name()
			lower := strings.ToLower(name)
			full := filepath.Join(dir, name)

			if isIgnoredAppDataSubtree(root, full, lower) {
				continue
			}
			if strings.Contains(lower, "flyclip") {
				hits = append(hits, full)
			}
			if e.IsDir() && depth < maxDepth {
				walk(full, depth+1)
			}
		}
	}
	walk(root, 1)
	return hits
}

func isIgnoredAppDataSubtree(root, full, lowerName string) bool {
	rel, err := filepath.Rel(root, full)
	if err != nil {
		return false
	}
	relLower := strings.ToLower(filepath.ToSlash(rel))
	// Skip huge unrelated caches and Windows Explorer's Recent folder MRU.
	switch relLower {
	case "temp", "go-build", "packages", "microsoft/windows/recent", "microsoft/windows/caches":
		return true
	}
	_ = lowerName
	return false
}

// queryRegistryFlyClip searches HKCU\Software for "FlyClip" and returns normalized "key :: line"
// entries, filtering out automatic Windows Shell / PCA execution-history caches maintained by the
// OS itself whenever any executable runs.
func queryRegistryFlyClip(t *testing.T) []string {
	t.Helper()
	// Exit code 1 simply means 0 matches found.
	out, _ := exec.Command("reg", "query", `HKCU\Software`, "/s", "/f", "FlyClip").CombinedOutput()
	lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")

	var hits []string
	currentKey := ""
	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "End of search:") {
			continue
		}
		if strings.HasPrefix(rawLine, "HKEY_") {
			currentKey = trimmed
			if !isWindowsOSExecutionCacheKey(currentKey) && strings.Contains(strings.ToLower(currentKey), "flyclip") {
				hits = append(hits, currentKey)
			}
			continue
		}
		if currentKey != "" && !isWindowsOSExecutionCacheKey(currentKey) {
			if strings.Contains(strings.ToLower(trimmed), "flyclip") {
				hits = append(hits, fmt.Sprintf("%s :: %s", currentKey, trimmed))
			}
		}
	}
	return hits
}

func isWindowsOSExecutionCacheKey(key string) bool {
	lower := strings.ToLower(key)
	for _, osCache := range []string{
		`\shell\muicache`,
		`\appcompatflags\compatibility assistant\`,
		`\explorer\featureusage\`,
		`\explorer\userassist\`,
		`\direct3d\mostrecentapplication`,
	} {
		if strings.Contains(lower, osCache) {
			return true
		}
	}
	return false
}

func diffStrings(before, after []string) []string {
	seen := make(map[string]struct{}, len(before))
	for _, s := range before {
		seen[s] = struct{}{}
	}
	var added []string
	for _, s := range after {
		if _, ok := seen[s]; !ok {
			added = append(added, s)
		}
	}
	return added
}
