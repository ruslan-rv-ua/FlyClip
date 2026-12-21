package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const shutdownTimeout = 5 * time.Second

var version = "dev"

func main() {
	loc, locErr := NewDefaultLocalizer()
	if locErr != nil {
		ShowErrorDialog("FlyClip — Startup Error", fmt.Sprintf("Failed to load embedded locales:\n%v", locErr))
		os.Exit(1)
	}

	fatalError := func(langPref, key string, args ...any) {
		title := loc.T(langPref, "error.dialog_title")
		msg := loc.Tf(langPref, key, args...)
		ShowErrorDialog(title, msg)
		os.Exit(1)
	}

	dataDir, err := DefaultDataDir()
	if err != nil {
		fatalError("", "error.data_dir", err)
	}

	// Ensure a single FlyClip instance per Windows user session.
	// A second launch opens the active instance's Web UI and exits cleanly.
	lock, alreadyRunning, err := AcquireSingleInstance(singleInstanceMutexName)
	if err != nil {
		fatalError("", "error.single_instance", err)
	}
	if alreadyRunning {
		uiPort := ReadExistingUIPort(dataDir)
		_ = OpenBrowserURL(fmt.Sprintf("http://127.0.0.1:%d", uiPort))
		return
	}
	defer lock.Release()

	store, isFirstRun, err := NewConfigStore(dataDir)
	if err != nil {
		fatalError("", "error.config_load", err)
	}

	cfg := store.Get()

	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	pairingSvc, err := NewPairingService(PairingConfig{
		Store:     store,
		Localizer: loc,
	})
	if err != nil {
		fatalError(cfg.Language, "error.lan_start", cfg.LANPort, err)
	}

	lanMgr, err := NewLANManager(store.Token, NewWindowsClipboard())
	if err != nil {
		fatalError(cfg.Language, "error.lan_start", cfg.LANPort, err)
	}
	lanMgr.SetHTTPHandler(pairingSvc.Handler())
	if err := lanMgr.Start(ctx, cfg.LANPort); err != nil {
		fatalError(cfg.Language, "error.lan_start", cfg.LANPort, err)
	}

	var tray *WindowsTray
	webUI, err := NewWebUIServer(WebUIConfig{
		Store:       store,
		Localizer:   loc,
		LANSwitcher: lanMgr,
		Pairing:     pairingSvc,
		Version:     version,
		OnLanguageChanged: func() {
			if tray != nil {
				tray.RefreshLabels()
			}
		},
	})
	if err != nil {
		shutServers(lanMgr, nil)
		fatalError(cfg.Language, "error.ui_start", cfg.UIPort, err)
	}

	uiURL, err := webUI.Start(cfg.UIPort)
	if err != nil {
		shutServers(lanMgr, nil)
		fatalError(cfg.Language, "error.ui_start", cfg.UIPort, err)
	}

	tray, err = NewWindowsTray(TrayConfig{
		LabelsProvider: func() TrayLabels {
			lang := store.Get().Language
			return TrayLabels{
				Tooltip:      loc.T(lang, "tray.tooltip"),
				OpenSettings: loc.T(lang, "tray.open_settings"),
				Exit:         loc.T(lang, "tray.exit"),
			}
		},
		OnOpenSettings: func() {
			_ = OpenBrowserURL(uiURL)
		},
		OnExit: func() {
			stopSignals()
		},
	})
	if err != nil {
		shutServers(lanMgr, webUI)
		fatalError(cfg.Language, "error.tray_start", err)
	}

	go func() {
		<-ctx.Done()
		tray.Quit()
	}()

	trayErr := tray.Run(func() {
		if isFirstRun || cfg.OpenUIOnStart {
			go func() {
				_ = OpenBrowserURL(uiURL)
			}()
		}
	})

	shutServers(lanMgr, webUI)
	if trayErr != nil {
		fatalError(store.Get().Language, "error.tray_start", trayErr)
	}
}

func shutServers(lanMgr *LANManager, webUI *WebUIServer) {
	shutCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if webUI != nil {
		_ = webUI.Shutdown(shutCtx)
	}
	if lanMgr != nil {
		_ = lanMgr.Shutdown(shutCtx)
	}
}
