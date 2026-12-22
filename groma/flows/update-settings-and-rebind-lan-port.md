---
type: Groma Flow
title: Update settings and rebind LAN port
description: Saves settings from the localhost Web UI and hot-rebinds the LAN TCP port
groma:
  id: update-settings-and-rebind-lan-port
---

Opens the 127.0.0.1 settings panel, detects active LAN IPv4 addresses, submits a CSRF-protected change of the settings that the user has edited, opens a new LAN port before persisting config.json, and refreshes tray labels when the language changes.

## Steps

| From | To | Action |
| --- | --- | --- |
| [User](../actors/user.md "user") | [Windows System Tray](../systems/flyclip/containers/server/components/system-tray.md "system-tray") | Open settings from tray icon or context menu |
| [User](../actors/user.md "user") | [Localhost Web UI Server](../systems/flyclip/containers/server/components/webui-server.md "webui-server") | Request settings panel on 127.0.0.1 |
| [Localhost Web UI Server](../systems/flyclip/containers/server/components/webui-server.md "webui-server") | [LAN Network Info](../systems/flyclip/containers/server/components/network-info.md "network-info") | Detect primary and secondary LAN IPv4 addresses |
| [User](../actors/user.md "user") | [Web UI Browser Script](../systems/flyclip/containers/server/components/webui-client.md "webui-client") | Edit LAN port, token, or language and submit form |
| [Web UI Browser Script](../systems/flyclip/containers/server/components/webui-client.md "webui-client") | [Localhost Web UI Server](../systems/flyclip/containers/server/components/webui-server.md "webui-server") | Post CSRF-protected settings update over Fetch |
| [Localhost Web UI Server](../systems/flyclip/containers/server/components/webui-server.md "webui-server") | [Settings](../systems/flyclip/containers/server/components/settings.md "settings") | Pass on only the settings changed on this page |
| [Settings](../systems/flyclip/containers/server/components/settings.md "settings") | [LAN TCP Server](../systems/flyclip/containers/server/components/lan-server.md "lan-server") | Open the new LAN port, if it has changed |
| [Settings](../systems/flyclip/containers/server/components/settings.md "settings") | [Configuration Store](../systems/flyclip/containers/server/components/config-store.md "config-store") | Atomically persist updated data\config.json |
| [Settings](../systems/flyclip/containers/server/components/settings.md "settings") | [Windows System Tray](../systems/flyclip/containers/server/components/system-tray.md "system-tray") | Refresh tray tooltip if interface language changed |
