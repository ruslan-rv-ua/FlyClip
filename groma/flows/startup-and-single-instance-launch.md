---
type: Groma Flow
title: Startup and single-instance launch
description: Bootstraps FlyClip.exe with single-instance protection and starts its servers
groma:
  id: startup-and-single-instance-launch
---

Starts the portable Windows server, ensures only one instance runs per user session, loads or initializes data\config.json, starts the LAN TCP and localhost Web UI listeners, and registers the system tray icon.

## Steps

| From | To | Action |
| --- | --- | --- |
| [User](../actors/user.md "user") | [Application Lifecycle](../systems/flyclip/containers/server/components/app-lifecycle.md "app-lifecycle") | Launch FlyClip.exe |
| [Application Lifecycle](../systems/flyclip/containers/server/components/app-lifecycle.md "app-lifecycle") | [Windows OS](../externals/windows-os.md "windows-os") | Acquire Local\FlyClip_SingleInstance mutex (or open active Web UI and exit on duplicate launch) |
| [Application Lifecycle](../systems/flyclip/containers/server/components/app-lifecycle.md "app-lifecycle") | [Localization Engine](../systems/flyclip/containers/server/components/localizer.md "localizer") | Load embedded JSON locales and detect OS UI language |
| [Application Lifecycle](../systems/flyclip/containers/server/components/app-lifecycle.md "app-lifecycle") | [Configuration Store](../systems/flyclip/containers/server/components/config-store.md "config-store") | Load or generate first-run data\config.json |
| [Application Lifecycle](../systems/flyclip/containers/server/components/app-lifecycle.md "app-lifecycle") | [LAN TCP Server](../systems/flyclip/containers/server/components/lan-server.md "lan-server") | Bind configured LAN TCP port |
| [Application Lifecycle](../systems/flyclip/containers/server/components/app-lifecycle.md "app-lifecycle") | [Localhost Web UI Server](../systems/flyclip/containers/server/components/webui-server.md "webui-server") | Start localhost HTTP settings server on 127.0.0.1 |
| [Application Lifecycle](../systems/flyclip/containers/server/components/app-lifecycle.md "app-lifecycle") | [Windows System Tray](../systems/flyclip/containers/server/components/system-tray.md "system-tray") | Register tray icon and open Web UI on first run or when configured |
