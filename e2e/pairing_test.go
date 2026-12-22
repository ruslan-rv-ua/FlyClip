//go:build e2e && windows

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	androidUserAgent      = "Mozilla/5.0 (Linux; Android 15; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"
	androidAcceptLanguage = "uk-UA,uk;q=0.9,en-US;q=0.8,en;q=0.7"
)

var csrfInputRe = regexp.MustCompile(`name="csrf_token"\s+value="([^"]+)"`)

type webUIPairingResponse struct {
	OK     bool `json:"ok"`
	Status struct {
		Active            bool   `json:"active"`
		SessionID         uint64 `json:"session_id"`
		PIN               string `json:"pin"`
		PINSpaced         string `json:"pin_spaced"`
		RemainingSeconds  int    `json:"remaining_seconds"`
		AttemptsRemaining int    `json:"attempts_remaining"`
		LastOutcome       string `json:"last_outcome"`
	} `json:"status"`
	URL     string `json:"url"`
	LANPort int    `json:"lan_port"`
}

func runPairingTests(t *testing.T, in *instance) ([]byte, string) {
	csrf := fetchWebUICSRF(t, in.uiBase())

	// Verify Web UI security checks on the live binary.
	t.Run("webui_host_and_csrf_guards", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, in.uiBase()+"/", nil)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Host = "evil.example"
		resp, err := noKeepAliveClient().Do(req)
		if err != nil {
			t.Fatalf("GET Web UI with foreign Host: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("Web UI with foreign Host: got %d, want 403", resp.StatusCode)
		}

		reqNoCSRF, err := http.NewRequest(http.MethodPost, in.uiBase()+"/pairing/start", nil)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		reqNoCSRF.Header.Set("Accept", "application/json")
		respNoCSRF, err := noKeepAliveClient().Do(reqNoCSRF)
		if err != nil {
			t.Fatalf("POST /pairing/start without CSRF: %v", err)
		}
		_ = respNoCSRF.Body.Close()
		if respNoCSRF.StatusCode != http.StatusForbidden {
			t.Fatalf("POST /pairing/start without CSRF: got %d, want 403", respNoCSRF.StatusCode)
		}
	})

	initialStatus := getWebUIPairingStatus(t, in.uiBase())
	if initialStatus.Status.Active {
		t.Fatalf("pairing must be disabled by default, got %+v", initialStatus.Status)
	}

	pairingBaseURL, lanIP, hostOverride := resolvePairingTarget(t, in, initialStatus.URL)
	t.Logf("Wi-Fi pairing target: url=%s lanIP=%s hostOverride=%q", pairingBaseURL, lanIP, hostOverride)

	// 1. Access before activation is blocked with 403.
	t.Run("blocked_when_inactive", func(t *testing.T) {
		status, body, _ := phoneGet(t, pairingBaseURL+"/", hostOverride)
		if status != http.StatusForbidden {
			t.Fatalf("GET / while inactive: got %d, want 403\n%s", status, truncate(string(body), 200))
		}
		status, body, _ = phonePostPIN(t, pairingBaseURL+"/download/flyclip.lua", hostOverride, "0000")
		if status != http.StatusForbidden {
			t.Fatalf("POST /download/flyclip.lua while inactive: got %d, want 403\n%s", status, truncate(string(body), 200))
		}
	})

	// 2. Three wrong PIN submissions auto-lock the session.
	t.Run("three_wrong_pins_lock_session", func(t *testing.T) {
		started := postWebUIPairing(t, in.uiBase(), "/pairing/start", csrf)
		if !started.Status.Active || len(started.Status.PIN) != 4 {
			t.Fatalf("expected active 4-digit PIN session, got %+v", started.Status)
		}
		wrongPIN := "0000"
		if started.Status.PIN == wrongPIN {
			wrongPIN = "9999"
		}

		for attempt := 1; attempt <= 2; attempt++ {
			code, body, _ := phonePostPIN(t, pairingBaseURL+"/download/flyclip.lua", hostOverride, wrongPIN)
			if code != http.StatusUnauthorized {
				t.Fatalf("wrong PIN attempt #%d: got %d, want 401\n%s", attempt, code, truncate(string(body), 200))
			}
			if !strings.Contains(string(body), `role="alert"`) {
				t.Fatalf("wrong PIN attempt #%d: expected role=\"alert\" in HTML", attempt)
			}
		}

		// Third failure closes and locks the session with 403.
		code, _, _ := phonePostPIN(t, pairingBaseURL+"/download/flyclip.lua", hostOverride, wrongPIN)
		if code != http.StatusForbidden {
			t.Fatalf("wrong PIN attempt #3: got %d, want 403", code)
		}

		// Even the previously valid PIN must now be rejected.
		code, _, _ = phonePostPIN(t, pairingBaseURL+"/download/flyclip.lua", hostOverride, started.Status.PIN)
		if code != http.StatusForbidden {
			t.Fatalf("PIN after lockout: got %d, want 403", code)
		}

		afterLock := getWebUIPairingStatus(t, in.uiBase())
		if afterLock.Status.Active || afterLock.Status.LastOutcome != "locked" {
			t.Fatalf("expected locked inactive session, got %+v", afterLock.Status)
		}
	})

	// 3. Valid 4-digit PIN downloads personalized flyclip.lua once and immediately closes the session.
	var downloaded []byte
	t.Run("valid_pin_single_use_download", func(t *testing.T) {
		started := postWebUIPairing(t, in.uiBase(), "/pairing/start", csrf)
		if !started.Status.Active || len(started.Status.PIN) != 4 {
			t.Fatalf("expected active 4-digit PIN session, got %+v", started.Status)
		}
		for i := 0; i < len(started.Status.PIN); i++ {
			if started.Status.PIN[i] < '0' || started.Status.PIN[i] > '9' {
				t.Fatalf("PIN must contain digits only, got %q", started.Status.PIN)
			}
		}

		// Phone opens GET / and sees the PIN entry form.
		formCode, formBody, formHdr := phoneGet(t, pairingBaseURL+"/", hostOverride)
		if formCode != http.StatusOK {
			t.Fatalf("GET / while active: got %d, want 200", formCode)
		}
		if ct := formHdr.Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Fatalf("GET / Content-Type: got %q, want text/html", ct)
		}
		formHTML := string(formBody)
		if !strings.Contains(formHTML, `action="/download/flyclip.lua"`) || !strings.Contains(formHTML, `name="pin"`) {
			t.Fatalf("GET / missing PIN form markup:\n%s", truncate(formHTML, 300))
		}

		// Phone submits the valid 4-digit PIN.
		dlCode, dlBody, dlHdr := phonePostPIN(t, pairingBaseURL+"/download/flyclip.lua", hostOverride, started.Status.PIN)
		if dlCode != http.StatusOK {
			t.Fatalf("POST /download/flyclip.lua with valid PIN: got %d, want 200\n%s", dlCode, truncate(string(dlBody), 200))
		}
		if disp := dlHdr.Get("Content-Disposition"); disp != `attachment; filename="flyclip.lua"` {
			t.Fatalf("Content-Disposition: got %q, want attachment; filename=\"flyclip.lua\"", disp)
		}
		if ct := dlHdr.Get("Content-Type"); ct != "application/octet-stream" {
			t.Fatalf("Content-Type: got %q, want application/octet-stream", ct)
		}
		if cc := dlHdr.Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("Cache-Control: got %q, want no-store", cc)
		}

		script := string(dlBody)
		for _, mustContain := range []string{
			"-- УВАГА / WARNING: Цей файл містить ваш особистий токен доступу до ПК.",
			"-- WARNING: This file contains your personal PC access token.",
			fmt.Sprintf("default = '%s',", lanIP),
			fmt.Sprintf("default = %d,", in.cfg.LANPort),
			fmt.Sprintf("default = '%s',", in.cfg.Token),
			"'Надіслати на ПК'",
			"'Отримати з ПК'",
		} {
			if !strings.Contains(script, mustContain) {
				t.Fatalf("downloaded flyclip.lua missing %q\npreview:\n%s", mustContain, truncate(script, 600))
			}
		}
		if strings.Contains(script, "-- Clean template with empty default host and token.") {
			t.Fatal("downloaded flyclip.lua must not contain clean-template header comment")
		}

		downloaded = dlBody

		// Immediate single-use closure: repeating the exact same request or opening GET / returns 403.
		repeatCode, _, _ := phonePostPIN(t, pairingBaseURL+"/download/flyclip.lua", hostOverride, started.Status.PIN)
		if repeatCode != http.StatusForbidden {
			t.Fatalf("second download with same PIN: got %d, want 403", repeatCode)
		}
		afterGetCode, _, _ := phoneGet(t, pairingBaseURL+"/", hostOverride)
		if afterGetCode != http.StatusForbidden {
			t.Fatalf("GET / after single-use download: got %d, want 403", afterGetCode)
		}

		afterDL := getWebUIPairingStatus(t, in.uiBase())
		if afterDL.Status.Active || afterDL.Status.LastOutcome != "downloaded" {
			t.Fatalf("expected downloaded outcome, got %+v", afterDL.Status)
		}

		// The clipboard exchange continues working on the exact same LAN port.
		pingResp, err := lanCall(in.lanAddr(), lanRequest{Op: "ping", Token: in.cfg.Token})
		if err != nil || !pingResp.OK {
			t.Fatalf("ping after HTTP pairing download failed: resp=%+v err=%v", pingResp, err)
		}
	})

	return downloaded, lanIP
}

// runPluginBridgeTests executes the exact personalized flyclip.lua downloaded over Wi-Fi inside
// an emulated SandFly Lua 5.4 runtime (using manifest defaults with zero manual edits) and
// relays its raw encrypted lines directly to the live FlyClip.exe process.
func runPluginBridgeTests(t *testing.T, in *instance, plugin []byte, lanIP string) {
	luaBin, err := exec.LookPath("lua")
	if err != nil {
		t.Fatalf("lua interpreter not found in PATH (required for SandFly bridge E2E test): %v", err)
	}

	tmpDir := t.TempDir()
	pluginPath := filepath.Join(tmpDir, "flyclip.lua")
	if err := os.WriteFile(pluginPath, plugin, 0o600); err != nil {
		t.Fatalf("write downloaded flyclip.lua: %v", err)
	}

	if luacBin, lookErr := exec.LookPath("luac"); lookErr == nil {
		if out, compileErr := exec.Command(luacBin, "-p", pluginPath).CombinedOutput(); compileErr != nil {
			t.Fatalf("luac -p rejected downloaded flyclip.lua: %v\n%s", compileErr, out)
		}
	}

	// Prefer dialing the real LAN IP embedded in flyclip.lua when reachable locally;
	// otherwise fall back to loopback when running on an offline host.
	embeddedAddr := net.JoinHostPort(lanIP, strconv.Itoa(in.cfg.LANPort))
	dialAddr := embeddedAddr
	if resp, dialErr := lanCall(embeddedAddr, lanRequest{Op: "ping", Token: in.cfg.Token}); dialErr != nil || !resp.OK {
		dialAddr = in.lanAddr()
		t.Logf("bridge relay using loopback %s (embedded LAN addr %s not locally routable)", dialAddr, embeddedAddr)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	bridgePath := filepath.Join(repoRoot(t), "e2e", "testdata", "sandfly_bridge.lua")
	cmd := exec.CommandContext(ctx, luaBin, bridgePath, pluginPath, "uk-UA")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("bridge stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("bridge stdout pipe: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		t.Fatalf("start sandfly_bridge.lua: %v", err)
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	reader := bufio.NewReader(stdout)
	readyLine := readBridgeLine(t, reader, &stderr)
	if readyLine != "READY" {
		t.Fatalf("expected READY from sandfly_bridge.lua, got %q (stderr: %s)", readyLine, stderr.String())
	}

	runBridgeCmd := func(t *testing.T, op string, initialAndroidClip string, expectNetwork bool) (string, string) {
		t.Helper()
		if _, err := fmt.Fprintf(stdin, "%s %s\n", op, bridgeEncode(initialAndroidClip)); err != nil {
			t.Fatalf("write %s to bridge: %v (stderr: %s)", op, err, stderr.String())
		}

		frames := 0
		var conn *lanConn
		defer func() {
			if conn != nil {
				_ = conn.Close()
			}
		}()
		for {
			line := readBridgeLine(t, reader, &stderr)
			switch {
			case strings.HasPrefix(line, "FRAME "):
				if !expectNetwork {
					t.Fatalf("unexpected network call on %s: %s", op, truncate(line, 120))
				}
				frames++
				parts := strings.SplitN(line, " ", 4)
				if len(parts) != 4 {
					t.Fatalf("malformed FRAME line: %q", truncate(line, 120))
				}
				gotHost, gotPort, encFrame := parts[1], parts[2], parts[3]
				if gotHost != lanIP {
					t.Fatalf("plugin connected to host %q, want personalized LAN IP %q", gotHost, lanIP)
				}
				if gotPort != strconv.Itoa(in.cfg.LANPort) {
					t.Fatalf("plugin connected to port %q, want %d", gotPort, in.cfg.LANPort)
				}
				frameBytes := bridgeDecodeBytes(t, encFrame)
				if !strings.HasPrefix(string(frameBytes), "FC2:") {
					t.Fatalf("the plugin sent an unencrypted line on %s: %q", op, truncate(string(frameBytes), 120))
				}
				if conn == nil {
					if conn, err = dialLAN(dialAddr); err != nil {
						t.Fatalf("connect to FlyClip.exe (%s): %v", dialAddr, err)
					}
				}
				rawResp, exchErr := conn.exchange(frameBytes)
				if exchErr != nil {
					t.Fatalf("forward plugin frame to FlyClip.exe (%s): %v", dialAddr, exchErr)
				}
				if _, err := fmt.Fprintf(stdin, "RESP %s\n", bridgeEncodeBytes(rawResp)); err != nil {
					t.Fatalf("write RESP to bridge: %v", err)
				}

			case line == "CLOSE":
				_ = conn.Close()
				conn = nil

			case strings.HasPrefix(line, "DONE "):
				if conn != nil {
					t.Fatalf("the plugin left the connection open on %s", op)
				}
				wantFrames := 0
				if expectNetwork {
					wantFrames = 2 // the ping and the request
				}
				if frames != wantFrames {
					t.Fatalf("the plugin sent %d frames on %s, want %d", frames, op, wantFrames)
				}
				parts := strings.SplitN(line, " ", 3)
				if len(parts) != 3 {
					t.Fatalf("malformed DONE line: %q", truncate(line, 120))
				}
				return string(bridgeDecodeBytes(t, parts[1])), string(bridgeDecodeBytes(t, parts[2]))

			default:
				t.Fatalf("unexpected bridge output: %q (stderr: %s)", truncate(line, 200), stderr.String())
			}
		}
	}

	t.Run("send_to_pc_via_downloaded_lua", func(t *testing.T) {
		for _, tc := range syncCorpus {
			t.Run(tc.name, func(t *testing.T) {
				mustWriteClipboard(t, "sentinel-before-lua")
				spoken, _ := runBridgeCmd(t, "SEND", tc.text, true)
				if spoken != "Надіслано на ПК" {
					t.Fatalf("spoken message: got %q, want %q", spoken, "Надіслано на ПК")
				}
				assertSameText(t, "Windows clipboard after flyclip.lua send_to_pc", mustReadClipboard(t), tc.text)
			})
		}
	})

	t.Run("get_from_pc_via_downloaded_lua", func(t *testing.T) {
		for _, tc := range syncCorpus {
			t.Run(tc.name, func(t *testing.T) {
				mustWriteClipboard(t, tc.text)
				spoken, androidClip := runBridgeCmd(t, "GET", "old-android-text", true)
				if spoken != "Отримано з ПК" {
					t.Fatalf("spoken message: got %q, want %q", spoken, "Отримано з ПК")
				}
				assertSameText(t, "Android clipboard after flyclip.lua get_from_pc", androidClip, tc.text)
			})
		}
	})

	t.Run("limit_of_1MiB_via_downloaded_lua", func(t *testing.T) {
		mustWriteClipboard(t, "keep-pc-text")
		const tooLarge = "Текст занадто великий"
		if spoken, _ := runBridgeCmd(t, "SEND", longestSentText+"a", false); spoken != tooLarge {
			t.Fatalf("spoken message for a too large text: got %q, want %q", spoken, tooLarge)
		}
		assertSameText(t, "Windows clipboard untouched", mustReadClipboard(t), "keep-pc-text")
		if spoken, _ := runBridgeCmd(t, "SEND", longestSentText, true); spoken != "Надіслано на ПК" {
			t.Fatalf("spoken message for 1 MiB: got %q", spoken)
		}
		assertSameText(t, "Windows clipboard after 1 MiB", mustReadClipboard(t), longestSentText)

		mustWriteClipboard(t, longestReceivedText+"a")
		spoken, androidClip := runBridgeCmd(t, "GET", "keep-android-text", true)
		if spoken != tooLarge {
			t.Fatalf("spoken message for a too large PC text: got %q, want %q", spoken, tooLarge)
		}
		assertSameText(t, "Android clipboard untouched", androidClip, "keep-android-text")
		mustWriteClipboard(t, longestReceivedText)
		spoken, androidClip = runBridgeCmd(t, "GET", "old-android-text", true)
		if spoken != "Отримано з ПК" {
			t.Fatalf("spoken message for 1 MiB from the PC: got %q", spoken)
		}
		assertSameText(t, "Android clipboard after 1 MiB", androidClip, longestReceivedText)
	})

	t.Run("empty_clipboard_guards_via_downloaded_lua", func(t *testing.T) {
		mustWriteClipboard(t, "keep-pc-text")
		spoken, _ := runBridgeCmd(t, "SEND", "", false)
		if spoken != "Буфер обміну порожній" {
			t.Fatalf("empty Android clipboard message: got %q", spoken)
		}
		assertSameText(t, "Windows clipboard untouched", mustReadClipboard(t), "keep-pc-text")

		mustWriteClipboard(t, "")
		spoken2, androidClip2 := runBridgeCmd(t, "GET", "keep-android-text", true)
		if spoken2 != "Буфер ПК порожній" {
			t.Fatalf("empty PC clipboard message: got %q", spoken2)
		}
		assertSameText(t, "Android clipboard untouched", androidClip2, "keep-android-text")
	})

	// Without window focus Android keeps the clipboard from the plugin: nothing may reach the PC.
	t.Run("unread_clipboard_not_sent_via_downloaded_lua", func(t *testing.T) {
		mustWriteClipboard(t, "keep-pc-text")
		spoken, _ := runBridgeCmd(t, "SENDNOFOCUS", "android-text-without-focus", false)
		if spoken != "Не вдалося прочитати буфер обміну" {
			t.Fatalf("unread Android clipboard message: got %q", spoken)
		}
		assertSameText(t, "Windows clipboard untouched", mustReadClipboard(t), "keep-pc-text")
	})

	if _, err := io.WriteString(stdin, "QUIT\n"); err != nil {
		t.Fatalf("send QUIT to bridge: %v", err)
	}
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("sandfly_bridge.lua exited with error: %v\nstderr:\n%s", err, stderr.String())
	}
}

// ---------------------------------------------------------------------------------------------
// HTTP & bridge wire helpers

func noKeepAliveClient() *http.Client {
	return &http.Client{
		Timeout: ioTimeout,
		Transport: &http.Transport{
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func fetchWebUICSRF(t *testing.T, uiBase string) string {
	t.Helper()
	resp, err := noKeepAliveClient().Get(uiBase + "/")
	if err != nil {
		t.Fatalf("GET %s/: %v", uiBase, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read Web UI index: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s/: status %d\n%s", uiBase, resp.StatusCode, truncate(string(body), 200))
	}
	m := csrfInputRe.FindSubmatch(body)
	if len(m) != 2 || len(m[1]) == 0 {
		t.Fatalf("CSRF token not found in Web UI HTML:\n%s", truncate(string(body), 400))
	}
	return string(m[1])
}

func getWebUIPairingStatus(t *testing.T, uiBase string) webUIPairingResponse {
	t.Helper()
	resp, err := noKeepAliveClient().Get(uiBase + "/api/pairing/status")
	if err != nil {
		t.Fatalf("GET /api/pairing/status: %v", err)
	}
	defer resp.Body.Close()
	var parsed webUIPairingResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		t.Fatalf("decode /api/pairing/status: %v", err)
	}
	return parsed
}

func postWebUIPairing(t *testing.T, uiBase, path, csrf string) webUIPairingResponse {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, uiBase+path, nil)
	if err != nil {
		t.Fatalf("build POST %s: %v", path, err)
	}
	req.Header.Set("X-CSRF-Token", csrf)
	req.Header.Set("Accept", "application/json")
	resp, err := noKeepAliveClient().Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read POST %s: %v", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST %s: got %d\n%s", path, resp.StatusCode, truncate(string(body), 200))
	}
	var parsed webUIPairingResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("decode POST %s: %v\n%s", path, err, truncate(string(body), 200))
	}
	return parsed
}

func resolvePairingTarget(t *testing.T, in *instance, advertisedURL string) (baseURL, lanIP, hostOverride string) {
	t.Helper()
	if advertisedURL != "" {
		u, err := url.Parse(advertisedURL)
		if err == nil && u.Hostname() != "" {
			if resp, pingErr := lanCall(u.Host, lanRequest{Op: "ping", Token: in.cfg.Token}); pingErr == nil && resp.OK {
				return strings.TrimRight(advertisedURL, "/"), u.Hostname(), ""
			}
		}
	}
	lanIP = "192.168.250.10"
	baseURL = "http://" + in.lanAddr()
	hostOverride = fmt.Sprintf("%s:%d", lanIP, in.cfg.LANPort)
	return baseURL, lanIP, hostOverride
}

func phoneGet(t *testing.T, targetURL, hostOverride string) (int, []byte, http.Header) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		t.Fatalf("new GET %s: %v", targetURL, err)
	}
	req.Header.Set("User-Agent", androidUserAgent)
	req.Header.Set("Accept-Language", androidAcceptLanguage)
	if hostOverride != "" {
		req.Host = hostOverride
	}
	resp, err := noKeepAliveClient().Do(req)
	if err != nil {
		t.Fatalf("phone GET %s: %v", targetURL, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read phone GET %s: %v", targetURL, err)
	}
	return resp.StatusCode, body, resp.Header
}

func phonePostPIN(t *testing.T, targetURL, hostOverride, pin string) (int, []byte, http.Header) {
	t.Helper()
	form := url.Values{"pin": {pin}}.Encode()
	req, err := http.NewRequest(http.MethodPost, targetURL, strings.NewReader(form))
	if err != nil {
		t.Fatalf("new POST %s: %v", targetURL, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", androidUserAgent)
	req.Header.Set("Accept-Language", androidAcceptLanguage)
	if hostOverride != "" {
		req.Host = hostOverride
	}
	resp, err := noKeepAliveClient().Do(req)
	if err != nil {
		t.Fatalf("phone POST %s: %v", targetURL, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read phone POST %s: %v", targetURL, err)
	}
	return resp.StatusCode, body, resp.Header
}

func readBridgeLine(t *testing.T, r *bufio.Reader, stderr *bytes.Buffer) string {
	t.Helper()
	line, err := r.ReadString('\n')
	if err != nil {
		t.Fatalf("read from sandfly_bridge.lua: %v\nstderr:\n%s", err, stderr.String())
	}
	return strings.TrimRight(line, "\r\n")
}

func bridgeEncode(s string) string {
	if s == "" {
		return "-"
	}
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func bridgeEncodeBytes(b []byte) string {
	if len(b) == 0 {
		return "-"
	}
	return base64.StdEncoding.EncodeToString(b)
}

func bridgeDecodeBytes(t *testing.T, token string) []byte {
	t.Helper()
	if token == "" || token == "-" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		t.Fatalf("decode bridge base64 %q: %v", truncate(token, 40), err)
	}
	return raw
}
