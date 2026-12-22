---
type: C4 Component
title: LAN TCP Server
status: stable
groma:
  id: lan-server
  parent: server
  code:
    - scanner: go
      file: server/lan.go
    - scanner: go
      file: server/lan_manager.go
  technology: Go, TCP / NDJSON, Win32 Clipboard
description: Token-authenticated LAN TCP NDJSON clipboard listener with hot port rebinding
---

Supervises the single LAN TCP listener and handles concurrent connections with 5-second deadlines and a 1 MiB frame cap. Peeks initial bytes to route NDJSON frames (ping, get, set with constant-time token checks) to the Windows clipboard (implemented via Win32 CF_UNICODETEXT in server/clipboard_windows.go, outside the Go scanner's linux/amd64 context) while rejecting HTTP traffic with 403 Forbidden unless an optional HTTP pairing handler is registered. Supports atomic hot-rebind when lan_port changes without dropping the existing listener on bind failure.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/lan.go](../../../../../../server/lan.go) | [server/config.go](../../../../../../server/config.go) | Reads access token | Go callback (TokenProvider) |
| [LAN TCP Server](lan-server.md "lan-server") | [Windows OS](../../../../../externals/windows-os.md "windows-os") | Accesses system clipboard | Win32 API (CF_UNICODETEXT) |
