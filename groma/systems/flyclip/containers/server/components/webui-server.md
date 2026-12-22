---
type: C4 Component
title: Localhost Web UI Server
status: stable
groma:
  id: webui-server
  parent: server
  code:
    - scanner: go
      file: server/webui.go
  technology: Go (net/http, html/template, //go:embed)
description: Loopback-only accessible HTML settings panel and token endpoints
---

Binds strictly to 127.0.0.1:<uiPort> with Host-header validation, strict security headers (CSP, X-Frame-Options: DENY, Cache-Control: no-store), and per-process CSRF tokens. Renders the embedded server/web/index.html template with detected LAN IPv4 addresses and localized strings, serves static CSS/JS assets, turns the settings form into a change of only the edited settings and passes it to Settings, supports token generation via JSON and no-JS form fallback, shuts FlyClip down on POST /exit (asking first when confirm_exit is on), and exposes an ExtraRoutes extension seam.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/webui.go](../../../../../../server/webui.go) | [server/i18n.go](../../../../../../server/i18n.go) | Translates UI strings | Go (Localizer) |
| [server/webui.go](../../../../../../server/webui.go) | [server/netinfo.go](../../../../../../server/netinfo.go) | Detects LAN addresses | Go (DetectLANNetworkInfo) |
| [server/webui.go](../../../../../../server/webui.go) | [server/settings.go](../../../../../../server/settings.go) | Changes settings | Go (Settings.Change) |
| [server/webui.go](../../../../../../server/webui.go) | [server/config.go](../../../../../../server/config.go) | Reads configuration | Go (ConfigStore) |
| [server/webui.go](../../../../../../server/webui.go) | [server/lan.go](../../../../../../server/lan.go) | Hands to Settings | Go (LANPortSwitcher) |
| [server/webui.go](../../../../../../server/webui.go) | [server/tray_icon.go](../../../../../../server/tray_icon.go) | Hands to Settings | Go callback (OnLanguageChanged) |
