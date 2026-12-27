package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestActivityLoggerLevelsDynamicVerboseAndFormatting(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	var verbose atomic.Bool
	fixedTime := time.Date(2026, 12, 21, 20, 5, 0, 123000000, time.UTC)

	logger := NewActivityLogger(ActivityLoggerConfig{
		DataDir:   dataDir,
		IsVerbose: verbose.Load,
		Now:       func() time.Time { return fixedTime },
	})

	logger.Infof("verbose-off info must not be written")
	logger.Warnf("first warning")
	logger.Errorf("multiline error:\r\nline two\nline three")

	verbose.Store(true)
	logger.Infof("verbose-on info entry")

	verbose.Store(false)
	logger.Infof("verbose-off again must not be written")
	logger.InfoAlwaysf("verbose explicitly disabled")

	all, err := logger.ReadEntries(300, false)
	if err != nil {
		t.Fatalf("ReadEntries(all): %v", err)
	}
	if len(all) != 4 {
		t.Fatalf("len(all) = %d, want 4; entries=%v", len(all), all)
	}

	// Newest first.
	if !strings.Contains(all[0], "[INFO] verbose explicitly disabled") {
		t.Errorf("all[0] = %q, want newest InfoAlwaysf entry", all[0])
	}
	if !strings.Contains(all[1], "[INFO] verbose-on info entry") {
		t.Errorf("all[1] = %q, want verbose-on info entry", all[1])
	}
	if !strings.Contains(all[2], "[ERROR] multiline error: | line two | line three") {
		t.Errorf("all[2] = %q, want sanitized single-line error entry", all[2])
	}
	if !strings.Contains(all[3], "[WARN] first warning") {
		t.Errorf("all[3] = %q, want oldest warning entry", all[3])
	}

	onlyErrors, err := logger.ReadEntries(300, true)
	if err != nil {
		t.Fatalf("ReadEntries(errorsOnly): %v", err)
	}
	if len(onlyErrors) != 1 || !strings.Contains(onlyErrors[0], "[ERROR] multiline error:") {
		t.Fatalf("onlyErrors = %v, want single [ERROR] line", onlyErrors)
	}
}

func TestActivityLoggerRotationAndReadAcrossOldFile(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	logger := NewActivityLogger(ActivityLoggerConfig{
		DataDir:   dataDir,
		MaxBytes:  320, // Small cap to force rotation cleanly.
		IsVerbose: func() bool { return true },
		Now: func() time.Time {
			return time.Date(2026, 12, 21, 20, 10, 0, 0, time.UTC)
		},
	})

	for i := 1; i <= 10; i++ {
		if i%3 == 0 {
			logger.Errorf("entry-%02d-error-message", i)
		} else {
			logger.Infof("entry-%02d-info-message", i)
		}
	}

	if _, err := os.Stat(LogPath(dataDir)); err != nil {
		t.Fatalf("expected flyclip.log to exist: %v", err)
	}
	if _, err := os.Stat(OldLogPath(dataDir)); err != nil {
		t.Fatalf("expected flyclip.log.old to exist after rotation: %v", err)
	}

	// Reading recent lines must seamlessly span flyclip.log + flyclip.log.old, newest first.
	recent, err := logger.ReadEntries(4, false)
	if err != nil {
		t.Fatalf("ReadEntries(4, false): %v", err)
	}
	if len(recent) != 4 {
		t.Fatalf("len(recent) = %d, want 4: %v", len(recent), recent)
	}
	for idx, wantNum := range []int{10, 9, 8, 7} {
		wantTag := fmt.Sprintf("entry-%02d-", wantNum)
		if !strings.Contains(recent[idx], wantTag) {
			t.Errorf("recent[%d] = %q, want %q", idx, recent[idx], wantTag)
		}
	}

	errLines, err := logger.ReadEntries(10, true)
	if err != nil {
		t.Fatalf("ReadEntries(errorsOnly): %v", err)
	}
	if len(errLines) == 0 || !strings.Contains(errLines[0], "entry-09-error-message") {
		t.Fatalf("expected newest error entry-09 first, got: %v", errLines)
	}
}

func TestActivityLoggerEnsureFile(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	logger := NewActivityLogger(ActivityLoggerConfig{DataDir: dataDir})

	entries, err := logger.ReadEntries(100, false)
	if err != nil {
		t.Fatalf("ReadEntries on missing file: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected empty entries before file creation, got %v", entries)
	}

	path, err := logger.EnsureFile()
	if err != nil {
		t.Fatalf("EnsureFile: %v", err)
	}
	if path != LogPath(dataDir) {
		t.Fatalf("EnsureFile path = %q, want %q", path, LogPath(dataDir))
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("os.Stat(%s): %v", path, err)
	}

	logger.Warnf("existing line")
	if _, err := logger.EnsureFile(); err != nil {
		t.Fatalf("second EnsureFile: %v", err)
	}
	after, err := logger.ReadEntries(10, false)
	if err != nil || len(after) != 1 || !strings.Contains(after[0], "existing line") {
		t.Fatalf("EnsureFile must preserve existing content, got %v (err=%v)", after, err)
	}
}

func TestLANAndPairingLogsNeverLeakClipboardTokenOrPIN(t *testing.T) {
	const (
		validToken     = "VALID-SECRET-TOKEN-998877"
		wrongToken     = "WRONG-SECRET-TOKEN-112233"
		secretSetClip  = "CLIPBOARD-SET-SECRET-OTP-654321"
		secretGetClip  = "CLIPBOARD-GET-SECRET-PASSWORD-ABCDEF"
		secretBadOp    = "ACCIDENTAL-SECRET-IN-OP-FIELD"
		pairingPIN     = "7391"
		wrongPIN       = "4826"
		urlQuerySecret = "8159"
	)

	dataDir := filepath.Join(t.TempDir(), "data")
	logger := NewActivityLogger(ActivityLoggerConfig{
		DataDir:   dataDir,
		IsVerbose: func() bool { return true },
	})

	cb := &mockClipboard{}
	addr, lan := startTestLANServer(t, LANServerConfig{
		TokenProvider: func() string { return validToken },
		Clipboard:     cb,
		Logger:        logger,
	})

	// 1. Authorized set with sensitive clipboard text.
	_ = lanCall(t, addr, validToken, fmt.Sprintf(`{"op":"set","text":%q}`, secretSetClip))

	// 2. Authorized get returning sensitive clipboard text.
	cb.text = secretGetClip
	_ = lanCall(t, addr, validToken, `{"op":"get"}`)

	// 3. Clipboard error during set.
	cb.setErr = errors.New("win32 open clipboard denied")
	_ = lanCall(t, addr, validToken, fmt.Sprintf(`{"op":"set","text":%q}`, secretSetClip))
	cb.setErr = nil

	// 4. Unauthorized request with wrong token & sensitive text.
	_ = dialPhone(t, addr, wrongToken).call(fmt.Sprintf(`{"op":"set","text":%q}`, secretSetClip))

	// 5. Unknown operation containing sensitive text.
	_ = lanCall(t, addr, validToken, fmt.Sprintf(`{"op":%q}`, secretBadOp))

	// 6. Malformed JSON containing both token and clipboard text.
	_ = lanCall(t, addr, validToken, fmt.Sprintf(`{"op":"set","token":%q,"text":%q`, validToken, secretSetClip))

	// 6a. A request that is not encrypted.
	_ = sendRawLine(t, addr, fmt.Sprintf(`{"op":"set","token":%q,"text":%q}`, validToken, secretSetClip))

	// 7. Pairing service: start, wrong PIN, mistyped URL path/query, and valid PIN download.
	store, _, err := NewConfigStore(dataDir)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	_, err = store.Update(func(c *Config) error {
		c.Token = validToken
		c.VerboseLog = true
		return nil
	})
	if err != nil {
		t.Fatalf("store.Update: %v", err)
	}
	pairingSvc, err := NewPairingService(PairingConfig{
		Store:       store,
		Localizer:   newTestLocalizer(t, "uk"),
		Logger:      logger,
		GeneratePIN: func() (string, error) { return pairingPIN, nil },
		DetectNetwork: func() LANNetworkInfo {
			return LANNetworkInfo{PrimaryIP: "192.168.1.50"}
		},
	})
	if err != nil {
		t.Fatalf("NewPairingService: %v", err)
	}
	if _, err := pairingSvc.Start(); err != nil {
		t.Fatalf("pairingSvc.Start: %v", err)
	}

	// Unknown route / query string containing digits must not be echoed into log.
	reqUnknown := httptest.NewRequest(http.MethodGet, "http://192.168.1.50:8765/"+urlQuerySecret+"?pin="+pairingPIN, nil)
	reqUnknown.RemoteAddr = "192.168.1.99:50100"
	pairingSvc.Handler().ServeHTTP(httptest.NewRecorder(), reqUnknown)

	// Wrong PIN submission.
	badForm := url.Values{"pin": {wrongPIN}}
	reqBadPIN := httptest.NewRequest(http.MethodPost, "http://192.168.1.50:8765/download/flyclip.lua", strings.NewReader(badForm.Encode()))
	reqBadPIN.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqBadPIN.RemoteAddr = "192.168.1.99:50101"
	pairingSvc.Handler().ServeHTTP(httptest.NewRecorder(), reqBadPIN)

	// Valid PIN submission.
	okForm := url.Values{"pin": {pairingPIN}}
	reqOKPIN := httptest.NewRequest(http.MethodPost, "http://192.168.1.50:8765/download/flyclip.lua", strings.NewReader(okForm.Encode()))
	reqOKPIN.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqOKPIN.RemoteAddr = "192.168.1.99:50102"
	recOK := httptest.NewRecorder()
	pairingSvc.Handler().ServeHTTP(recOK, reqOKPIN)
	if recOK.Code != http.StatusOK {
		t.Fatalf("valid PIN status = %d, want 200", recOK.Code)
	}

	// An exchange is logged after its answer, so let the server finish all of them first.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := lan.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	rawLogBytes, err := os.ReadFile(LogPath(dataDir))
	if err != nil {
		t.Fatalf("ReadFile(flyclip.log): %v", err)
	}
	fullLog := string(rawLogBytes)

	forbidden := []string{
		validToken,
		wrongToken,
		secretSetClip,
		secretGetClip,
		secretBadOp,
		pairingPIN,
		wrongPIN,
		urlQuerySecret,
	}
	// The random port of a connection may have the digits of a PIN.
	searched := regexp.MustCompile(`127\.0\.0\.1:\d{1,5}\b`).ReplaceAllString(fullLog, "127.0.0.1:port")
	for _, secret := range forbidden {
		if strings.Contains(searched, secret) {
			t.Errorf("PRIVACY VIOLATION: log contains secret %q!\nLog:\n%s", secret, fullLog)
		}
	}

	// Verify diagnostic details ARE logged.
	expectedFragments := []string{
		fmt.Sprintf("op=set auth=ok type=text/plain bytes=%d result=ok", len(secretSetClip)),
		fmt.Sprintf("op=get auth=ok type=text/plain bytes=%d result=ok", len(secretGetClip)),
		"auth=unauthorized wrong access token",
		"sent something that is not a clipboard request",
		"op=unknown auth=ok unsupported operation",
		"malformed JSON request",
		"pin=invalid",
		"pin=ok type=flyclip.lua",
	}
	for _, frag := range expectedFragments {
		if !strings.Contains(fullLog, frag) {
			t.Errorf("expected diagnostic log fragment %q not found in log:\n%s", frag, fullLog)
		}
	}
}
