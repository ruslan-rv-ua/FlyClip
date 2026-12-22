package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestDefaultDataDirNextToExecutable(t *testing.T) {
	exePath, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	got, err := DefaultDataDir()
	if err != nil {
		t.Fatalf("DefaultDataDir: %v", err)
	}

	want := filepath.Join(filepath.Dir(exePath), "data")
	if got != want {
		t.Fatalf("DefaultDataDir() = %q, want %q", got, want)
	}

	for _, envName := range []string{"APPDATA", "LOCALAPPDATA"} {
		if appDir := os.Getenv(envName); appDir != "" {
			cleanApp := strings.ToLower(filepath.Clean(appDir))
			cleanGot := strings.ToLower(filepath.Clean(got))
			// go test binaries live in TEMP (often under LOCALAPPDATA\Temp),
			// so only verify we did not explicitly target a FlyClip folder inside AppData.
			if strings.HasPrefix(cleanGot, filepath.Join(cleanApp, "flyclip")) {
				t.Fatalf("DefaultDataDir() must not use %s: %q", envName, got)
			}
		}
	}
}

func TestLoadOrCreateConfigFirstRunAndReload(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")

	cfg, isFirstRun, err := LoadOrCreateConfig(dataDir)
	if err != nil {
		t.Fatalf("LoadOrCreateConfig first run: %v", err)
	}
	if !isFirstRun {
		t.Fatal("expected isFirstRun = true on initial creation")
	}
	if cfg.LANPort != DefaultLANPort {
		t.Fatalf("LANPort = %d, want %d", cfg.LANPort, DefaultLANPort)
	}
	if cfg.UIPort != DefaultUIPort {
		t.Fatalf("UIPort = %d, want %d", cfg.UIPort, DefaultUIPort)
	}
	if cfg.OpenUIOnStart {
		t.Fatal("expected OpenUIOnStart = false by default")
	}
	if cfg.VerboseLog {
		t.Fatal("expected VerboseLog = false by default")
	}
	if !cfg.ConfirmExit {
		t.Fatal("expected ConfirmExit = true by default")
	}
	if cfg.Language != "" {
		t.Fatalf("Language = %q, want empty string for auto-detect", cfg.Language)
	}
	if len(cfg.Token) != tokenNumBytes*2 {
		t.Fatalf("len(Token) = %d, want %d", len(cfg.Token), tokenNumBytes*2)
	}
	if _, err := hex.DecodeString(cfg.Token); err != nil {
		t.Fatalf("Token %q is not valid hex: %v", cfg.Token, err)
	}

	// Ensure no temporary files remain in dataDir after atomic save.
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("os.ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != configFileName {
		t.Fatalf("unexpected files in dataDir: %v", entries)
	}

	reloaded, isFirstRun2, err := LoadOrCreateConfig(dataDir)
	if err != nil {
		t.Fatalf("LoadOrCreateConfig reload: %v", err)
	}
	if isFirstRun2 {
		t.Fatal("expected isFirstRun = false on subsequent load")
	}
	if reloaded != cfg {
		t.Fatalf("reloaded config %+v != original %+v", reloaded, cfg)
	}
}

func TestGenerateTokenUnique(t *testing.T) {
	t1, err := GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken #1: %v", err)
	}
	t2, err := GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken #2: %v", err)
	}
	if t1 == t2 {
		t.Fatalf("expected distinct random tokens, got identical %q", t1)
	}
}

func TestLoadOrCreateConfigInvalidPreservesFile(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{name: "malformed json", content: `{"lan_port": 8765,`},
		{name: "empty token", content: `{"lan_port":8765,"ui_port":8766,"token":""}`},
		{name: "whitespace token", content: `{"lan_port":8765,"ui_port":8766,"token":"   \t\n"}`},
		{name: "zero lan port", content: `{"lan_port":0,"ui_port":8766,"token":"secret"}`},
		{name: "out of range ui port", content: `{"lan_port":8765,"ui_port":70000,"token":"secret"}`},
		{name: "equal ports", content: `{"lan_port":8765,"ui_port":8765,"token":"secret"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dataDir := filepath.Join(t.TempDir(), "data")
			if err := os.MkdirAll(dataDir, 0o700); err != nil {
				t.Fatalf("MkdirAll: %v", err)
			}
			cfgPath := ConfigPath(dataDir)
			if err := os.WriteFile(cfgPath, []byte(tc.content), 0o600); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}

			_, isFirstRun, err := LoadOrCreateConfig(dataDir)
			if err == nil {
				t.Fatalf("expected validation/parse error for %s, got nil", tc.name)
			}
			if isFirstRun {
				t.Fatalf("expected isFirstRun = false on error")
			}

			after, readErr := os.ReadFile(cfgPath)
			if readErr != nil {
				t.Fatalf("ReadFile after error: %v", readErr)
			}
			if string(after) != tc.content {
				t.Fatalf("corrupted/invalid config was modified: got %q, want %q", string(after), tc.content)
			}
		})
	}
}

func TestSaveConfigAtomicReplacesCleanly(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	initial := Config{
		LANPort:       8765,
		UIPort:        8766,
		Token:         "initial-token",
		Language:      "uk",
		OpenUIOnStart: false,
	}
	if err := SaveConfigAtomic(dataDir, initial); err != nil {
		t.Fatalf("SaveConfigAtomic initial: %v", err)
	}

	updated := initial
	updated.Token = "custom-pass-123"
	updated.OpenUIOnStart = true
	if err := SaveConfigAtomic(dataDir, updated); err != nil {
		t.Fatalf("SaveConfigAtomic updated: %v", err)
	}

	loaded, isFirstRun, err := LoadOrCreateConfig(dataDir)
	if err != nil {
		t.Fatalf("LoadOrCreateConfig: %v", err)
	}
	if isFirstRun {
		t.Fatal("expected isFirstRun = false")
	}
	if loaded != updated {
		t.Fatalf("loaded %+v != updated %+v", loaded, updated)
	}

	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != configFileName {
		t.Fatalf("leftover temp files found: %v", entries)
	}
}

func TestConfigStoreUpdateAndConcurrency(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	store, isFirstRun, err := NewConfigStore(dataDir)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	if !isFirstRun {
		t.Fatal("expected isFirstRun = true")
	}

	origToken := store.Token()

	// Invalid update must not alter stored config.
	if _, err := store.Update(func(c *Config) error {
		c.Token = "   "
		return nil
	}); err == nil {
		t.Fatal("expected error for whitespace token update")
	}
	if got := store.Token(); got != origToken {
		t.Fatalf("token mutated after failed update: got %q, want %q", got, origToken)
	}

	// Valid update persists and updates in-memory state.
	updated, err := store.Update(func(c *Config) error {
		c.Token = "new-secret-token"
		c.OpenUIOnStart = true
		c.Language = "en"
		return nil
	})
	if err != nil {
		t.Fatalf("valid Update failed: %v", err)
	}
	if updated.Token != "new-secret-token" || store.Token() != "new-secret-token" {
		t.Fatalf("expected updated token in store, got %q", store.Token())
	}

	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for range 10 {
				_ = store.Token()
				_ = store.Get()
			}
			if n%4 == 0 {
				_, _ = store.Update(func(c *Config) error {
					c.OpenUIOnStart = n%8 == 0
					return nil
				})
			}
		}(i)
	}
	wg.Wait()
}

// A config.json from FlyClip 0.1 has no confirm_exit; that must mean "ask before the exit".
func TestConfirmExitIsOnWhenMissingAndKeepsTheChoice(t *testing.T) {
	const old = `{"lan_port": 8765, "ui_port": 8766, "token": "old-token", "language": "uk", "open_ui_on_start": true, "verbose_log": false%s}`
	for _, tc := range []struct {
		name, field string
		want        bool
	}{
		{"missing", "", true},
		{"on", `, "confirm_exit": true`, true},
		{"off", `, "confirm_exit": false`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dataDir := t.TempDir()
			if err := os.WriteFile(ConfigPath(dataDir), fmt.Appendf(nil, old, tc.field), 0o600); err != nil {
				t.Fatalf("write config: %v", err)
			}
			store, _, err := NewConfigStore(dataDir)
			if err != nil {
				t.Fatalf("NewConfigStore: %v", err)
			}
			if got := store.Get(); got.ConfirmExit != tc.want || got.Token != "old-token" || !got.OpenUIOnStart {
				t.Fatalf("loaded config = %+v, want ConfirmExit = %t and the other settings unchanged", got, tc.want)
			}

			// The choice survives a save and a restart.
			for _, choice := range []bool{false, true} {
				if _, err := store.Update(func(c *Config) error { c.ConfirmExit = choice; return nil }); err != nil {
					t.Fatalf("Update: %v", err)
				}
				reloaded, _, err := LoadOrCreateConfig(dataDir)
				if err != nil {
					t.Fatalf("LoadOrCreateConfig: %v", err)
				}
				if reloaded.ConfirmExit != choice {
					t.Fatalf("ConfirmExit after a restart = %t, want %t", reloaded.ConfirmExit, choice)
				}
			}
		})
	}
}
