package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// The rules for the settings. Everything that reads or changes them uses these.

var (
	ErrPortOutOfRange  = errors.New("the port must be a number from 1 to 65535")
	ErrPortsEqual      = errors.New("the LAN port and the settings page port must differ")
	ErrEmptyToken      = errors.New("the token must not be empty")
	ErrUnknownLanguage = errors.New("there is no such interface language")
)

func validPort(port int) bool { return port >= 1 && port <= 65535 }

func checkLANPort(port, uiPort int) error {
	if !validPort(port) {
		return fmt.Errorf("%w: %d", ErrPortOutOfRange, port)
	}
	if port == uiPort {
		return fmt.Errorf("%w: %d", ErrPortsEqual, port)
	}
	return nil
}

// cleanToken removes the spaces around a token. The PC and the plugin make the key from the token,
// so both need exactly the same one.
func cleanToken(token string) string { return strings.TrimSpace(token) }

func checkToken(token string) error {
	if cleanToken(token) == "" {
		return ErrEmptyToken
	}
	return nil
}

// SettingsChange says what to change. A nil field leaves its setting as it is at that moment.
type SettingsChange struct {
	LANPort          *int
	Token            *string
	Language         *string // "" follows Windows
	StartWithWindows *bool
	OpenUIOnStart    *bool
	VerboseLog       *bool
	ConfirmExit      *bool
}

// checked returns the change as it will be saved, or the rule that it breaks.
func (c SettingsChange) checked(cur Config, languages *Localizer) (SettingsChange, error) {
	if c.LANPort != nil {
		if err := checkLANPort(*c.LANPort, cur.UIPort); err != nil {
			return c, err
		}
	}
	if c.Token != nil {
		if err := checkToken(*c.Token); err != nil {
			return c, err
		}
		c.Token = new(cleanToken(*c.Token))
	}
	if c.Language != nil {
		if !languages.IsValidPreference(*c.Language) {
			return c, fmt.Errorf("%w: %q", ErrUnknownLanguage, *c.Language)
		}
		c.Language = new(NormalizeLocale(*c.Language))
	}
	return c, nil
}

func (c SettingsChange) applyTo(cfg *Config) {
	setIfGiven(&cfg.LANPort, c.LANPort)
	setIfGiven(&cfg.Token, c.Token)
	setIfGiven(&cfg.Language, c.Language)
	setIfGiven(&cfg.StartWithWindows, c.StartWithWindows)
	setIfGiven(&cfg.OpenUIOnStart, c.OpenUIOnStart)
	setIfGiven(&cfg.VerboseLog, c.VerboseLog)
	setIfGiven(&cfg.ConfirmExit, c.ConfirmExit)
}

func setIfGiven[T any](setting *T, value *T) {
	if value != nil {
		*setting = *value
	}
}

// LANPortSwitcher changes the LAN port of the running server, see LANServer.SwitchPort.
type LANPortSwitcher interface {
	SwitchPort(newPort int, commitFn func() error) (rebound bool, err error)
}

// AutostartSwitch is the "start with Windows" entry, see Autostart.
type AutostartSwitch interface {
	Enabled() (bool, error)
	SetEnabled(on bool) error
}

// noAutostart stands in for a missing AutostartSwitch, so nothing reaches the registry.
type noAutostart struct{}

func (noAutostart) Enabled() (bool, error) { return false, nil }

func (noAutostart) SetEnabled(on bool) error {
	if on {
		return errors.New("autostart is not available")
	}
	return nil
}

// Settings changes the settings of the running FlyClip: it saves them and passes them on to the parts
// that use them. All fields except mu and onLanguageChanged are required.
type Settings struct {
	store     *ConfigStore
	languages *Localizer
	lan       LANPortSwitcher
	autostart AutostartSwitch
	// pairing hands out a plugin with the port and token, so a change of these ends it.
	pairing           *PairingService
	onLanguageChanged func()
	logger            *ActivityLogger

	mu sync.Mutex // one change at a time, so that the last one wins as a whole
}

// SettingsResult is what a change has led to.
type SettingsResult struct {
	Config        Config // the settings in use now
	PortChanged   bool
	PairingClosed bool
	AutostartErr  error // the other settings are saved nevertheless
}

// Change makes the change. After an error, which is one of the rules above, ErrLANPortBind, or a
// failure to save, all settings are as before.
func (s *Settings) Change(change SettingsChange) (SettingsResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	before := s.store.Get()
	change, err := change.checked(before, s.languages)
	if err != nil {
		return SettingsResult{}, err
	}

	var result SettingsResult
	save := func() (err error) {
		result.Config, err = s.store.Update(func(c *Config) error {
			change.applyTo(c)
			return nil
		})
		return err
	}
	if change.LANPort != nil {
		result.PortChanged, err = s.lan.SwitchPort(*change.LANPort, save)
	} else {
		err = save()
	}
	if err != nil {
		s.logger.Errorf("settings: save or port switch failed: %v", err)
		return SettingsResult{}, err
	}
	after := result.Config
	s.logSaved(before, after, result.PortChanged)

	// The entry in Windows is only touched on request: the user can also turn it off there.
	if on := change.StartWithWindows; on != nil {
		if result.AutostartErr = s.autostart.SetEnabled(*on); result.AutostartErr != nil {
			s.logger.Errorf("settings: failed to change autostart (on=%t): %v", *on, result.AutostartErr)
		}
	}
	if before.Language != after.Language && s.onLanguageChanged != nil {
		s.onLanguageChanged()
	}
	if before.LANPort != after.LANPort || before.Token != after.Token {
		result.PairingClosed = s.pairing.CancelForConfigChange()
	}
	return result, nil
}

func (s *Settings) logSaved(before, after Config, portChanged bool) {
	if !before.VerboseLog && after.VerboseLog {
		s.logger.Infof("settings: verbose diagnostic logging enabled")
	} else if before.VerboseLog && !after.VerboseLog {
		s.logger.InfoAlwaysf("settings: verbose diagnostic logging disabled")
	}
	s.logger.Infof(
		"settings: saved (lan_port=%d, rebound=%t, token_changed=%t, start_with_windows=%t, open_ui_on_start=%t, verbose_log=%t, confirm_exit=%t, language=%q)",
		after.LANPort,
		portChanged,
		before.Token != after.Token,
		after.StartWithWindows,
		after.OpenUIOnStart,
		after.VerboseLog,
		after.ConfirmExit,
		after.Language,
	)
}

// AutostartOn reads the state from Windows each time: the user can also change it there.
func (s *Settings) AutostartOn() bool {
	on, err := s.autostart.Enabled()
	if err != nil {
		s.logger.Errorf("settings: failed to read the autostart state: %v", err)
	}
	return on
}
