---
type: C4 Component
title: Windows System Tray
status: stable
groma:
  id: system-tray
  parent: server
  code:
    - scanner: go
      file: server/tray_icon.go
      symbol: generateTrayIconPNG
  technology: Go, Win32 API (Shell_NotifyIconW)
description: Notification area icon and localized context menu
---

Provides the persistent Windows tray presence with localized tooltip and Open Settings / Exit menu items, recovering automatically if Explorer restarts the taskbar. Generates the 32x32 PNG clipboard icon resource in Go; the Win32 hidden window, message loop, and popup menu live in Windows-only server/tray_windows.go (outside the Go scanner's linux/amd64 context).

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [Windows System Tray](system-tray.md "system-tray") | [Windows OS](../../../../../externals/windows-os.md "windows-os") | Registers tray icon | Win32 API (Shell_NotifyIconW, User32) |
