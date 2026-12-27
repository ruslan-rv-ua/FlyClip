//go:build e2e && windows

package e2e

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	exeName        = "FlyClip.exe"
	startupTimeout = 15 * time.Second
	ioTimeout      = 10 * time.Second
)

// flyclipConfig mirrors the data\config.json schema of the server.
type flyclipConfig struct {
	LANPort       int    `json:"lan_port"`
	UIPort        int    `json:"ui_port"`
	Token         string `json:"token"`
	Language      string `json:"language"`
	OpenUIOnStart bool   `json:"open_ui_on_start"`
}

// instance is a running FlyClip.exe process started by the test.
type instance struct {
	dir    string
	exe    string
	cfg    flyclipConfig
	cmd    *exec.Cmd
	exited chan struct{}
	err    error
}

func (in *instance) lanAddr() string { return fmt.Sprintf("127.0.0.1:%d", in.cfg.LANPort) }
func (in *instance) uiBase() string  { return fmt.Sprintf("http://127.0.0.1:%d", in.cfg.UIPort) }

// TestE2E runs every TASK-5 scenario against one real FlyClip.exe, in order.
func TestE2E(t *testing.T) {
	ensureNoRunningFlyClip(t)

	before := takeTraceSnapshot(t)

	savedClipboard, err := readClipboardText()
	if err != nil {
		t.Fatalf("read user clipboard: %v", err)
	}
	t.Cleanup(func() {
		if err := writeClipboardText(savedClipboard); err != nil {
			t.Logf("WARNING: could not restore clipboard text: %v", err)
		}
	})

	baseDir := filepath.Join(repoRoot(t), "build", "e2e")
	t.Cleanup(func() { _ = removeAllRetry(baseDir) })
	primaryDir := filepath.Join(baseDir, "primary")
	resetDir(t, primaryDir)
	buildFlyClip(t, filepath.Join(primaryDir, exeName))

	cfg := flyclipConfig{
		LANPort:       freeTCPPort(t),
		UIPort:        freeTCPPort(t),
		Token:         "e2e-" + randomHex(t, 16),
		Language:      "uk",
		OpenUIOnStart: false,
	}
	writeConfig(t, primaryDir, cfg)
	primary := startInstance(t, primaryDir)

	t.Run("sync", func(t *testing.T) { runSyncTests(t, primary) })

	// From here on primary has another LAN port, so the steps below check that one.
	t.Run("port_change", func(t *testing.T) { runPortChangeTests(t, primary) })

	var plugin []byte
	var lanIP string
	t.Run("pairing", func(t *testing.T) { plugin, lanIP = runPairingTests(t, primary) })

	t.Run("plugin_bridge", func(t *testing.T) {
		if plugin == nil {
			t.Skip("no personalized flyclip.lua downloaded in the pairing step")
		}
		runPluginBridgeTests(t, primary, plugin, lanIP)
	})

	t.Run("portability", func(t *testing.T) { runPortabilityTests(t, primary, baseDir) })

	t.Run("web_ui_exit", func(t *testing.T) { runWebUIExitTests(t, baseDir) })

	t.Run("autostart", func(t *testing.T) { runAutostartTests(t, baseDir) })

	t.Run("no_traces", func(t *testing.T) {
		after := takeTraceSnapshot(t)
		checkNoNewTraces(t, before, after)
	})
}

// ---------------------------------------------------------------------------------------------
// Process lifecycle

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	root := filepath.Dir(wd)
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("repository root not found from %s: %v", wd, err)
	}
	return root
}

func resetDir(t *testing.T, dir string) {
	t.Helper()
	if err := removeAllRetry(dir); err != nil {
		t.Fatalf("clean %s: %v", dir, err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create %s: %v", dir, err)
	}
}

func removeAllRetry(dir string) error {
	var lastErr error
	for range 25 {
		if err := os.RemoveAll(dir); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(50 * time.Millisecond)
	}
	return lastErr
}

func buildFlyClip(t *testing.T, out string, extraLDFlags ...string) {
	t.Helper()
	cmd := exec.Command("go", "build",
		"-ldflags", strings.Join(append([]string{"-s -w -H windowsgui -X main.version=e2e"}, extraLDFlags...), " "),
		"-o", out, "./server")
	cmd.Dir = repoRoot(t)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if outBytes, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build FlyClip.exe: %v\n%s", err, outBytes)
	}
}

func ensureNoRunningFlyClip(t *testing.T) {
	t.Helper()
	out, err := exec.Command("tasklist", "/FI", "IMAGENAME eq "+exeName, "/NH", "/FO", "CSV").Output()
	if err != nil {
		t.Fatalf("tasklist: %v", err)
	}
	if strings.Contains(strings.ToLower(string(out)), strings.ToLower(exeName)) {
		t.Fatalf("%s is already running. Exit it from the tray before running e2e tests "+
			"(single-instance guard would make the test instance exit immediately).", exeName)
	}
}

func writeConfig(t *testing.T, dir string, cfg flyclipConfig) {
	t.Helper()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatalf("create data dir: %v", err)
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatalf("encode config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "config.json"), append(raw, '\n'), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
}

func readConfig(t *testing.T, dir string) flyclipConfig {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "data", "config.json"))
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	var cfg flyclipConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse config: %v", err)
	}
	return cfg
}

// startInstance launches dir\FlyClip.exe and waits until its LAN port answers an authorized ping.
func startInstance(t *testing.T, dir string) *instance {
	t.Helper()
	in := &instance{
		dir:    dir,
		exe:    filepath.Join(dir, exeName),
		cfg:    readConfig(t, dir),
		exited: make(chan struct{}),
	}
	in.cmd = exec.Command(in.exe)
	// Use TempDir rather than dir to verify FlyClip resolves data\ next to os.Executable()
	// regardless of working directory, and so child processes do not hold a CWD lock on dir.
	in.cmd.Dir = os.TempDir()
	if err := in.cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", in.exe, err)
	}
	go func() {
		in.err = in.cmd.Wait()
		close(in.exited)
	}()
	t.Cleanup(func() { in.stop(t) })

	deadline := time.Now().Add(startupTimeout)
	for time.Now().Before(deadline) {
		select {
		case <-in.exited:
			t.Fatalf("%s exited during startup: %v", in.exe, in.err)
		default:
		}
		if resp, err := lanCall(in.lanAddr(), lanRequest{Op: "ping", Token: in.cfg.Token}); err == nil && resp.OK {
			return in
		}
		time.Sleep(100 * time.Millisecond)
	}
	in.stop(t)
	t.Fatalf("%s did not answer ping on %s within %s (a startup error dialog may be open)",
		in.exe, in.lanAddr(), startupTimeout)
	return nil
}

func (in *instance) alive() bool {
	select {
	case <-in.exited:
		return false
	default:
		return true
	}
}

// stop terminates the process (FlyClip has no console to receive Ctrl+C) and waits for it.
func (in *instance) stop(t *testing.T) {
	if !in.alive() {
		return
	}
	_ = in.cmd.Process.Kill()
	select {
	case <-in.exited:
	case <-time.After(5 * time.Second):
		t.Logf("WARNING: %s did not exit after kill", in.exe)
	}
}

// ---------------------------------------------------------------------------------------------
// LAN client. It encrypts on its own, without the code of the server, and behaves like the SandFly
// plugin: a ping first, then the request on the same connection.

type lanRequest struct {
	Op    string  `json:"op"`
	Token string  `json:"-"` // the key, never sent
	Text  *string `json:"text,omitempty"`
}

type lanResponse struct {
	OK    bool    `json:"ok"`
	Text  *string `json:"text,omitempty"`
	Error string  `json:"error,omitempty"`
}

// lanCall runs a whole exchange on a connection of its own.
func lanCall(addr string, req lanRequest) (lanResponse, error) {
	phone, err := dialPhone(addr, req.Token)
	if err != nil {
		return lanResponse{}, err
	}
	defer phone.Close()
	resp, err := phone.call(lanRequest{Op: "ping"})
	if err != nil || !resp.OK || req.Op == "ping" {
		return resp, err
	}
	return phone.call(req)
}

// lanPhone is the phone's side of one exchange.
type lanPhone struct {
	*lanConn
	gcm  cipher.AEAD
	prev []byte // nonce of the frame before, in either direction
}

func dialPhone(addr, token string) (*lanPhone, error) {
	key := sha256.Sum256([]byte(token))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	conn, err := dialLAN(addr)
	if err != nil {
		return nil, err
	}
	return &lanPhone{lanConn: conn, gcm: gcm}, nil
}

// call sends one encrypted request and returns the decrypted answer.
func (p *lanPhone) call(req lanRequest) (lanResponse, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return lanResponse{}, err
	}
	nonce := make([]byte, p.gcm.NonceSize())
	_, _ = rand.Read(nonce)
	frame := "FC2:" + base64.StdEncoding.EncodeToString(p.gcm.Seal(bytes.Clone(nonce), nonce, payload, p.prev)) + "\n"
	line, err := p.exchange([]byte(frame))
	if err != nil {
		return lanResponse{}, err
	}
	answer := strings.TrimRight(string(line), "\r\n")
	if encoded, ok := strings.CutPrefix(answer, "FC2:"); ok {
		sealed, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(sealed) < len(nonce) {
			return lanResponse{}, fmt.Errorf("bad frame %q", truncate(answer, 200))
		}
		plain, err := p.gcm.Open(nil, sealed[:len(nonce)], sealed[len(nonce):], nonce)
		if err != nil {
			return lanResponse{}, fmt.Errorf("decrypt the answer: %w", err)
		}
		p.prev = sealed[:len(nonce)]
		answer = string(plain)
	} else if strings.Contains(answer, `"ok":true`) {
		return lanResponse{}, fmt.Errorf("unencrypted answer %q", truncate(answer, 200))
	}
	var resp lanResponse
	if err := json.Unmarshal([]byte(answer), &resp); err != nil {
		return lanResponse{}, fmt.Errorf("decode response %q: %w", truncate(answer, 200), err)
	}
	return resp, nil
}

// lanConn is one connection to the LAN port.
type lanConn struct {
	net.Conn
	br *bufio.Reader
}

func dialLAN(addr string) (*lanConn, error) {
	conn, err := net.DialTimeout("tcp", addr, ioTimeout)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(ioTimeout))
	return &lanConn{Conn: conn, br: bufio.NewReaderSize(conn, 64*1024)}, nil
}

// exchange writes frame bytes and returns the raw response up to and including '\n' (or EOF).
func (c *lanConn) exchange(frame []byte) ([]byte, error) {
	if _, err := c.Write(frame); err != nil {
		return nil, err
	}
	line, err := c.br.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(line) == 0 {
		return nil, errors.New("empty response")
	}
	return line, nil
}

// ---------------------------------------------------------------------------------------------
// Small helpers

func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("random: %v", err)
	}
	return fmt.Sprintf("%x", b)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func strPtr(s string) *string { return &s }
