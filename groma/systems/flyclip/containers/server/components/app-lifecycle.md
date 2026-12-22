---
type: C4 Component
title: Application Lifecycle
status: stable
groma:
  id: app-lifecycle
  parent: server
  code:
    - scanner: go
      file: server/main.go
  technology: Go, Win32 API
description: Process bootstrap, single-instance guard, and graceful shutdown
---

Serves as the FlyClip.exe entry point. Initializes embedded locales, resolves the portable data\ directory next to the executable, acquires a Win32 named mutex (implemented in Windows-only server/single_instance_windows.go, outside the Go scanner's linux/amd64 context) so duplicate launches open the running Web UI and exit, loads configuration, wires and starts the LAN TCP server, localhost Web UI, and Windows system tray, and coordinates graceful shutdown on OS signals, tray exit, or the exit button of the settings page. With --silent, which the optional autostart entry passes, it never opens the browser. Autostart lives in Windows-only server/autostart_windows.go: a value in the HKCU Run key that exists only after the user turns the setting on; at startup its path is corrected if the FlyClip folder was moved.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/main.go](../../../../../../server/main.go) | [server/config.go](../../../../../../server/config.go) | Loads portable configuration | Go (ConfigStore) |
| [server/main.go](../../../../../../server/main.go) | [server/i18n.go](../../../../../../server/i18n.go) | Resolves localized messages | Go (Localizer) |
| [server/main.go](../../../../../../server/main.go) | [server/lan_manager.go](../../../../../../server/lan_manager.go) | Supervises LAN listener | Go (LANManager) |
| [server/main.go](../../../../../../server/main.go) | [server/webui.go](../../../../../../server/webui.go) | Supervises settings server | Go (WebUIServer) |
| [server/main.go](../../../../../../server/main.go) | [server/tray_icon.go](../../../../../../server/tray_icon.go) | Runs system tray | Go (WindowsTray) |
| [Application Lifecycle](app-lifecycle.md "app-lifecycle") | [Windows OS](../../../../../externals/windows-os.md "windows-os") | Enforces single instance | Win32 API (CreateMutexW, ShellExecuteW, MessageBoxW) |
