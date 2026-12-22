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
  technology: Go, TCP, Win32 Clipboard
description: LAN TCP listener for encrypted clipboard exchanges, with hot port rebinding
---

Supervises the single LAN TCP listener and handles concurrent connections. Peeks at the first bytes to tell a clipboard exchange from an HTTP request. An exchange has two encrypted steps on one connection, each with 5 seconds and up to 1 MiB of JSON: a ping, then a get or set of the Windows clipboard (Win32 CF_UNICODETEXT in server/clipboard_windows.go, outside the Go scanner's linux/amd64 context). A frame that decrypts proves that the client knows the access token. Requests without encryption are refused, and the answers to them carry only an error. HTTP traffic gets 403 Forbidden unless the optional pairing handler is registered. Supports atomic hot-rebind when lan_port changes without dropping the existing listener on bind failure.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/lan.go](../../../../../../server/lan.go) | [server/config.go](../../../../../../server/config.go) | Reads access token | Go callback (TokenProvider) |
| [LAN TCP Server](lan-server.md "lan-server") | [Windows OS](../../../../../externals/windows-os.md "windows-os") | Accesses system clipboard | Win32 API (CF_UNICODETEXT) |
| [server/lan.go](../../../../../../server/lan.go) | [server/lan_crypto.go](../../../../../../server/lan_crypto.go) | Encrypts exchange messages | Go function calls |
