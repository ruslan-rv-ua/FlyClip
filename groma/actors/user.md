---
type: C4 Actor
title: User
description: Windows PC and LAN device user
status: stable
groma:
  id: user
---

Configures FlyClip on Windows through the system tray and localhost Web UI, and triggers plain-text clipboard synchronization from a LAN device.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [User](user.md "user") | [Application Lifecycle](../systems/flyclip/containers/server/components/app-lifecycle.md "app-lifecycle") | Launches FlyClip executable | Windows desktop |
| [User](user.md "user") | [Windows System Tray](../systems/flyclip/containers/server/components/system-tray.md "system-tray") | Uses tray menu | Windows notification area |
| [User](user.md "user") | [Localhost Web UI Server](../systems/flyclip/containers/server/components/webui-server.md "webui-server") | Loads settings page | Web browser / HTTP 127.0.0.1 |
| [User](user.md "user") | [Web UI Browser Script](../systems/flyclip/containers/server/components/webui-client.md "webui-client") | Interacts with settings form | Web browser DOM |
| [User](user.md "user") | [LAN Clipboard Client](../externals/lan-clipboard-client.md "lan-clipboard-client") | Triggers clipboard sync | LAN device |
