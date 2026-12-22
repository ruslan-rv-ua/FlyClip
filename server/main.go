package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"
	"time"
)

// shutdownTimeout is how long the exit waits for requests in progress. FlyClip must be gone within
// 5 seconds, and the rest of the exit needs a moment too.
const shutdownTimeout = 4 * time.Second

var version = "dev"

// The icon and file details of FlyClip.exe. This writes rsrc_windows_amd64.syso (not
// committed), which `go build` links in when it is present. Without it FlyClip still builds
// and runs. Set FLYCLIP_VERSION to the version being built first.
//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --file-version $FLYCLIP_VERSION --product-version $FLYCLIP_VERSION

func main() {
	silent := slices.Contains(os.Args[1:], silentFlag)

	loc, locErr := NewDefaultLocalizer()
	if locErr != nil {
		ShowErrorDialog("FlyClip — Startup Error", fmt.Sprintf("Failed to load embedded locales:\n%v", locErr))
		os.Exit(1)
	}

	var logger *ActivityLogger
	fatalError := func(langPref, logSummary, key string, args ...any) {
		if logSummary != "" {
			logger.Errorf("startup: %s", logSummary)
		}
		title := loc.T(langPref, "error.dialog_title")
		msg := loc.Tf(langPref, key, args...)
		ShowErrorDialog(title, msg)
		os.Exit(1)
	}

	dataDir, err := DefaultDataDir()
	if err != nil {
		fatalError("", "", "error.data_dir", err)
	}
	logger = NewActivityLogger(ActivityLoggerConfig{DataDir: dataDir})
	defer func() {
		if r := recover(); r != nil {
			logger.Errorf("fatal: unhandled panic (%T)", r)
			panic(r)
		}
	}()

	// Ensure a single FlyClip instance per Windows user session.
	// A second launch opens the active instance's Web UI and exits cleanly.
	lock, alreadyRunning, err := AcquireSingleInstance(singleInstanceMutexName)
	if err != nil {
		fatalError("", fmt.Sprintf("single-instance lock failed: %v", err), "error.single_instance", err)
	}
	if alreadyRunning {
		if silent {
			return
		}
		uiPort := ReadExistingUIPort(dataDir)
		if openErr := OpenBrowserURL(fmt.Sprintf("http://127.0.0.1:%d", uiPort)); openErr != nil {
			logger.Warnf("startup: second instance failed to open Web UI on port %d: %v", uiPort, openErr)
		}
		return
	}
	defer lock.Release()

	store, isFirstRun, err := NewConfigStore(dataDir)
	if err != nil {
		fatalError("", fmt.Sprintf("load config failed: %v", err), "error.config_load", err)
	}
	logger.SetVerboseFunc(func() bool {
		return store.Get().VerboseLog
	})

	cfg := store.Get()

	exePath, err := os.Executable()
	if err != nil {
		fatalError(cfg.Language, fmt.Sprintf("resolve executable path failed: %v", err), "error.data_dir", err)
	}
	autostart := NewAutostart(autostartKeyRoot, exePath)
	if repaired, repairErr := autostart.RepairPath(cfg.StartWithWindows); repairErr != nil {
		logger.Errorf("startup: failed to correct the autostart path: %v", repairErr)
	} else if repaired {
		logger.Infof("startup: autostart path corrected after FlyClip was moved")
	}

	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	pairingSvc, err := NewPairingService(PairingConfig{
		Store:     store,
		Localizer: loc,
		Logger:    logger,
	})
	if err != nil {
		fatalError(cfg.Language, fmt.Sprintf("init pairing service failed: %v", err), "error.lan_start", cfg.LANPort, err)
	}

	lan, err := StartLANServer(LANServerConfig{
		Port:          cfg.LANPort,
		TokenProvider: store.Token,
		Clipboard:     NewWindowsClipboard(),
		HTTPHandler:   pairingSvc.Handler(),
		Logger:        logger,
	})
	if err != nil {
		fatalError(cfg.Language, fmt.Sprintf("start LAN server failed: %v", err), "error.lan_start", cfg.LANPort, err)
	}

	var tray *WindowsTray
	webUI, err := NewWebUIServer(WebUIConfig{
		Store:       store,
		Localizer:   loc,
		LANSwitcher: lan,
		Pairing:     pairingSvc,
		Logger:      logger,
		Version:     version,
		OnLanguageChanged: func() {
			if tray != nil {
				tray.RefreshLabels()
			}
		},
		OnExit:    stopSignals,
		Autostart: autostart,
	})
	if err != nil {
		shutServers(lan, nil)
		fatalError(cfg.Language, fmt.Sprintf("init Web UI failed: %v", err), "error.ui_start", cfg.UIPort, err)
	}

	uiURL, err := webUI.Start(cfg.UIPort)
	if err != nil {
		shutServers(lan, nil)
		fatalError(cfg.Language, fmt.Sprintf("bind Web UI 127.0.0.1:%d failed: %v", cfg.UIPort, err), "error.ui_start", cfg.UIPort, err)
	}

	logger.Infof("startup: FlyClip %s started (lan_port=%d, ui_port=%d)", version, cfg.LANPort, cfg.UIPort)

	tray, err = NewWindowsTray(TrayConfig{
		LabelsProvider: func() TrayLabels {
			lang := store.Get().Language
			return TrayLabels{
				Tooltip:      loc.T(lang, "tray.tooltip"),
				OpenSettings: loc.T(lang, "tray.open_settings"),
				OpenLog:      loc.T(lang, "tray.open_log"),
				Exit:         loc.T(lang, "tray.exit"),
			}
		},
		OnOpenSettings: func() {
			if openErr := OpenBrowserURL(uiURL); openErr != nil {
				logger.Warnf("tray: failed to open settings Web UI: %v", openErr)
			}
		},
		OnOpenLog: func() {
			if openErr := openActivityLogFile(logger, OpenLocalPath); openErr != nil {
				lang := store.Get().Language
				ShowErrorDialog(loc.T(lang, "error.dialog_title"), loc.Tf(lang, "error.open_log", openErr))
			}
		},
		OnExit: func() {
			stopSignals()
		},
	})
	if err != nil {
		shutServers(lan, webUI)
		fatalError(cfg.Language, fmt.Sprintf("init Windows tray failed: %v", err), "error.tray_start", err)
	}

	go func() {
		<-ctx.Done()
		tray.Quit()
	}()

	trayErr := tray.Run(func() {
		if shouldOpenUI(silent, isFirstRun, cfg.OpenUIOnStart) {
			go func() {
				if openErr := OpenBrowserURL(uiURL); openErr != nil {
					logger.Warnf("startup: failed to open Web UI browser: %v", openErr)
				}
			}()
		}
	})

	logger.Infof("shutdown: stopping servers")
	shutServers(lan, webUI)
	if trayErr != nil {
		fatalError(store.Get().Language, fmt.Sprintf("Windows tray runtime error: %v", trayErr), "error.tray_start", trayErr)
	}
}

// shouldOpenUI reports whether this start opens the settings page in the browser.
func shouldOpenUI(silent, isFirstRun, openUIOnStart bool) bool {
	return !silent && (isFirstRun || openUIOnStart)
}

func openActivityLogFile(logger *ActivityLogger, openPath func(string) error) error {
	logPath, err := logger.EnsureFile()
	if err != nil {
		logger.Errorf("tray: failed to prepare log file: %v", err)
		return err
	}
	if openPath == nil {
		openPath = OpenLocalPath
	}
	if err := openPath(logPath); err != nil {
		logger.Errorf("tray: failed to open log file %s: %v", logPath, err)
		return err
	}
	logger.Infof("tray: opened log file %s", logPath)
	return nil
}

// shutServers stops both servers at the same time, so that neither uses up the time of the other.
// Without a settings page, webUI is nil.
func shutServers(lan *LANServer, webUI *WebUIServer) {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	var stopping sync.WaitGroup
	stopping.Go(func() { _ = lan.Shutdown(ctx) })
	if webUI != nil {
		stopping.Go(func() { _ = webUI.Shutdown(ctx) })
	}
	stopping.Wait()
}
