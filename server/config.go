package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	DefaultLANPort = 8765
	DefaultUIPort  = 8766

	dataDirName    = "data"
	configFileName = "config.json"
	tokenNumBytes  = 16
)

// Config stores portable FlyClip server settings persisted in data\config.json.
type Config struct {
	LANPort       int    `json:"lan_port"`
	UIPort        int    `json:"ui_port"`
	Token         string `json:"token"`
	Language      string `json:"language"`
	OpenUIOnStart bool   `json:"open_ui_on_start"`
	VerboseLog    bool   `json:"verbose_log"`
	ConfirmExit   bool   `json:"confirm_exit"` // on when missing from the file, see LoadOrCreateConfig
	// StartWithWindows records that autostart was turned on in this copy of FlyClip, see
	// Autostart.RepairPath. Whether it is on now, only the registry knows.
	StartWithWindows bool `json:"start_with_windows"`
}

// Validate checks that configuration fields have safe, usable values.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Token) == "" {
		return errors.New("config token must not be empty")
	}
	if c.LANPort < 1 || c.LANPort > 65535 {
		return fmt.Errorf("invalid lan_port: %d", c.LANPort)
	}
	if c.UIPort < 1 || c.UIPort > 65535 {
		return fmt.Errorf("invalid ui_port: %d", c.UIPort)
	}
	if c.LANPort == c.UIPort {
		return fmt.Errorf("lan_port and ui_port must differ: %d", c.LANPort)
	}
	return nil
}

// GenerateToken produces a cryptographically random 32-character hex token.
func GenerateToken() (string, error) {
	var buf [tokenNumBytes]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return hex.EncodeToString(buf[:]), nil
}

// DefaultDataDir returns the portable data\ directory next to the executable.
func DefaultDataDir() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return filepath.Join(filepath.Dir(exePath), dataDirName), nil
}

// ConfigPath returns the full path to config.json inside dataDir.
func ConfigPath(dataDir string) string {
	return filepath.Join(dataDir, configFileName)
}

// LoadOrCreateConfig loads dataDir\config.json or generates a default config on first run.
// If an existing config file is malformed or invalid, it returns an error without modifying the file.
func LoadOrCreateConfig(dataDir string) (Config, bool, error) {
	path := ConfigPath(dataDir)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		token, genErr := GenerateToken()
		if genErr != nil {
			return Config{}, false, genErr
		}
		cfg := Config{
			LANPort:       DefaultLANPort,
			UIPort:        DefaultUIPort,
			Token:         token,
			Language:      "",
			OpenUIOnStart: false,
			VerboseLog:    false,
			ConfirmExit:   true,
		}
		if saveErr := SaveConfigAtomic(dataDir, cfg); saveErr != nil {
			return Config{}, false, saveErr
		}
		return cfg, true, nil
	}
	if err != nil {
		return Config{}, false, fmt.Errorf("read config %s: %w", path, err)
	}

	// FlyClip 0.1 wrote no confirm_exit: a missing field must leave the confirmation on.
	cfg := Config{ConfirmExit: true}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, false, fmt.Errorf("parse config %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, false, fmt.Errorf("validate config %s: %w", path, err)
	}
	return cfg, false, nil
}

// SaveConfigAtomic validates and writes config.json atomically inside dataDir,
// preserving directory junctions such as Scoop's persist\flyclip\data.
func SaveConfigAtomic(dataDir string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validate config: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("create data dir %s: %w", dataDir, err)
	}

	payload, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	payload = append(payload, '\n')

	tmp, err := os.CreateTemp(dataDir, "config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config file: %w", err)
	}
	tmpPath := tmp.Name()
	renamed := false
	defer func() {
		if !renamed {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp config file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config file: %w", err)
	}

	if err := os.Rename(tmpPath, ConfigPath(dataDir)); err != nil {
		return fmt.Errorf("replace config file: %w", err)
	}
	renamed = true
	return nil
}

// ConfigStore provides thread-safe runtime access and atomic persistence for Config.
type ConfigStore struct {
	mu      sync.RWMutex
	dataDir string
	cfg     Config
}

// NewConfigStore loads or creates configuration in dataDir and wraps it in a ConfigStore.
func NewConfigStore(dataDir string) (*ConfigStore, bool, error) {
	cfg, isFirstRun, err := LoadOrCreateConfig(dataDir)
	if err != nil {
		return nil, false, err
	}
	return &ConfigStore{
		dataDir: dataDir,
		cfg:     cfg,
	}, isFirstRun, nil
}

// DataDir returns the portable data directory path managed by this store.
func (s *ConfigStore) DataDir() string {
	return s.dataDir
}

// Get returns a copy of the current configuration.
func (s *ConfigStore) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// Token returns the current active access token.
func (s *ConfigStore) Token() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Token
}

// Update mutates a copy of the configuration, validates and persists it atomically,
// and publishes the updated snapshot on success.
func (s *ConfigStore) Update(fn func(*Config) error) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.cfg
	if err := fn(&next); err != nil {
		return Config{}, err
	}
	if err := SaveConfigAtomic(s.dataDir, next); err != nil {
		return Config{}, err
	}
	s.cfg = next
	return next, nil
}
