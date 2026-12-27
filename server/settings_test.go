package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
)

// settingsTest is Settings with stand-ins that write down the order of the steps.
type settingsTest struct {
	*Settings
	steps   []string
	portErr error
	autoErr error
}

func (s *settingsTest) SwitchPort(port int, commit func() error) (bool, error) {
	s.steps = append(s.steps, fmt.Sprintf("open port %d", port))
	if s.portErr != nil {
		return false, s.portErr
	}
	if err := commit(); err != nil {
		return false, err
	}
	s.steps = append(s.steps, fmt.Sprintf("saved port %d", s.store.Get().LANPort))
	return true, nil
}

func (s *settingsTest) Enabled() (bool, error) { return false, nil }

func (s *settingsTest) SetEnabled(on bool) error {
	s.steps = append(s.steps, fmt.Sprintf("autostart %t", on))
	return s.autoErr
}

func newSettingsTest(t *testing.T) *settingsTest {
	t.Helper()
	pairing, store := newTestPairing(t, "en", "6104", nil)
	s := &settingsTest{}
	s.Settings = &Settings{
		store:     store,
		languages: newTestLocalizer(t, "en"),
		lan:       s,
		autostart: s,
		pairing:   pairing,
		onLanguageChanged: func() {
			s.steps = append(s.steps, "language "+store.Get().Language)
		},
		logger: NewActivityLogger(ActivityLoggerConfig{DataDir: store.DataDir()}),
	}
	if _, err := pairing.Start(); err != nil {
		t.Fatalf("start a transfer: %v", err)
	}
	return s
}

func TestSettingsChangeRules(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change SettingsChange
		want   error
	}{
		{"port 0", SettingsChange{LANPort: new(0)}, ErrPortOutOfRange},
		{"negative port", SettingsChange{LANPort: new(-1)}, ErrPortOutOfRange},
		{"port 65536", SettingsChange{LANPort: new(65536)}, ErrPortOutOfRange},
		{"port of the settings page", SettingsChange{LANPort: new(DefaultUIPort)}, ErrPortsEqual},
		{"empty token", SettingsChange{Token: new("")}, ErrEmptyToken},
		{"blank token", SettingsChange{Token: new(" \t\n")}, ErrEmptyToken},
		{"unknown language", SettingsChange{Language: new("de")}, ErrUnknownLanguage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSettingsTest(t)
			before := s.store.Get()
			tc.change.VerboseLog, tc.change.StartWithWindows = new(true), new(true)
			if _, err := s.Change(tc.change); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
			if s.store.Get() != before || len(s.steps) != 0 || !s.pairing.Status().Active {
				t.Errorf("settings = %+v, steps = %q: nothing may change", s.store.Get(), s.steps)
			}
		})
	}
	for _, port := range []int{1, 65535} {
		s := newSettingsTest(t)
		if _, err := s.Change(SettingsChange{LANPort: &port}); err != nil || s.store.Get().LANPort != port {
			t.Errorf("port %d: %v", port, err)
		}
	}
}

func TestSettingsChangeOrder(t *testing.T) {
	s := newSettingsTest(t)
	result, err := s.Change(SettingsChange{
		LANPort: new(9001), Token: new("  new token "), Language: new("uk-UA"), StartWithWindows: new(true),
	})
	if err != nil {
		t.Fatalf("Change: %v", err)
	}
	if want := []string{"open port 9001", "saved port 9001", "autostart true", "language uk"}; !slices.Equal(s.steps, want) {
		t.Errorf("steps = %q, want %q", s.steps, want)
	}
	if !result.PortChanged || !result.PairingClosed || s.pairing.Status().Active {
		t.Errorf("result = %+v: the port has changed, so the transfer must be closed", result)
	}
	if got := s.store.Get(); got != result.Config || got.Token != "new token" || got.Language != "uk" || !got.StartWithWindows {
		t.Errorf("saved settings = %+v", got)
	}
}

func TestSettingsChangeLeavesTheRestAlone(t *testing.T) {
	s := newSettingsTest(t)
	want := s.store.Get()
	want.OpenUIOnStart, want.ConfirmExit = true, false
	result, err := s.Change(SettingsChange{OpenUIOnStart: new(true), ConfirmExit: new(false)})
	if err != nil || s.store.Get() != want || result.Config != want {
		t.Fatalf("settings = %+v, want %+v (err=%v)", s.store.Get(), want, err)
	}
	if len(s.steps) != 0 || result.PairingClosed || !s.pairing.Status().Active {
		t.Errorf("steps = %q, result = %+v: port, autostart, language and transfer must stay", s.steps, result)
	}
}

func TestSettingsChangeFailures(t *testing.T) {
	change := SettingsChange{LANPort: new(9001), Token: new("new token"), Language: new("uk"), StartWithWindows: new(true)}

	t.Run("busy port", func(t *testing.T) {
		s := newSettingsTest(t)
		before := s.store.Get()
		s.portErr = fmt.Errorf("%w 9001", ErrLANPortBind)
		if _, err := s.Change(change); !errors.Is(err, ErrLANPortBind) {
			t.Errorf("error = %v", err)
		}
		if s.store.Get() != before || len(s.steps) != 1 || !s.pairing.Status().Active {
			t.Errorf("settings = %+v, steps = %q", s.store.Get(), s.steps)
		}
	})

	t.Run("not saved", func(t *testing.T) {
		s := newSettingsTest(t)
		before, config := s.store.Get(), ConfigPath(s.store.DataDir())
		if err := os.Chmod(config, 0o400); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(config, 0o600) })
		if _, err := s.Change(change); err == nil {
			t.Error("no error although config.json is read-only")
		}
		if s.store.Get() != before || len(s.steps) != 1 || !s.pairing.Status().Active {
			t.Errorf("settings = %+v, steps = %q", s.store.Get(), s.steps)
		}
	})

	t.Run("autostart", func(t *testing.T) {
		s := newSettingsTest(t)
		s.autoErr = errors.New("access denied")
		result, err := s.Change(change)
		if err != nil || result.AutostartErr != s.autoErr {
			t.Errorf("err = %v, autostart error = %v", err, result.AutostartErr)
		}
		if got := s.store.Get(); got.LANPort != 9001 || got.Language != "uk" || !slices.Contains(s.steps, "language uk") {
			t.Errorf("the rest must be saved and passed on: %+v, steps = %q", got, s.steps)
		}
	})
}

// Two tabs can save at the same moment. Each change must stay whole and keep the other one.
func TestSettingsChangesAtTheSameTime(t *testing.T) {
	s := newSettingsTest(t)
	var saving sync.WaitGroup
	for i := range 20 {
		saving.Go(func() {
			change := SettingsChange{LANPort: new(9001 + i), Token: new(fmt.Sprint("token ", 9001+i))}
			if i%2 == 1 {
				change = SettingsChange{OpenUIOnStart: new(true)}
			}
			if _, err := s.Change(change); err != nil {
				t.Errorf("Change: %v", err)
			}
		})
	}
	saving.Wait()
	got := s.store.Get()
	if got.Token != fmt.Sprint("token ", got.LANPort) || !got.OpenUIOnStart {
		t.Errorf("settings = %+v: the port and token must be from one change", got)
	}
	if last := s.steps[len(s.steps)-1]; !strings.HasSuffix(last, fmt.Sprint(got.LANPort)) {
		t.Errorf("last step = %q, but the saved port is %d", last, got.LANPort)
	}
}
