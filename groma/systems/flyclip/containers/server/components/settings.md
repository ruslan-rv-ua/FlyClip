---
type: C4 Component
title: Settings
status: stable
groma:
  id: settings
  parent: server
  code:
    - scanner: go
      file: server/settings.go
  technology: Go
description: Rules for the settings and the order in which a change is applied
---

Checks a change of the port, token and language, opens a new LAN port before config.json is saved, and then updates the Windows autostart entry, the tray labels and a running plugin transfer. A change names only the settings to change; the rest stay as they are at that moment, so a settings page opened earlier brings no old values back. Changes run one at a time. Knows nothing about the web form.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/settings.go](../../../../../../server/settings.go) | [server/config.go](../../../../../../server/config.go) | Saves configuration | Go (ConfigStore) |
| [server/settings.go](../../../../../../server/settings.go) | [server/i18n.go](../../../../../../server/i18n.go) | Checks language | Go (Localizer) |
| [server/settings.go](../../../../../../server/settings.go) | [server/pairing.go](../../../../../../server/pairing.go) | Closes plugin transfer | Go (PairingService) |
| [server/settings.go](../../../../../../server/settings.go) | [server/lan.go](../../../../../../server/lan.go) | Rebinds LAN port | Go (LANPortSwitcher) |
| [server/settings.go](../../../../../../server/settings.go) | [server/tray_icon.go](../../../../../../server/tray_icon.go) | Refreshes tray labels | Go callback (OnLanguageChanged) |
