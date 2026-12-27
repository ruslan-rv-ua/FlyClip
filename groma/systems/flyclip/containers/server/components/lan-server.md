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
  technology: Go, TCP, Win32 Clipboard
description: LAN TCP listener for encrypted clipboard exchanges, with hot port rebinding
---

Supervises the single LAN TCP listener and handles concurrent connections. Peeks at the first bytes to tell a clipboard exchange from an HTTP request. An exchange has two encrypted steps on one connection, each with 5 seconds and up to 1 MiB of JSON: a ping, then a get or set of the Windows clipboard (Win32 CF_UNICODETEXT in server/clipboard_windows.go, outside the Go scanner's linux/amd64 context). A frame that decrypts proves that the client knows the access token. Requests without encryption are refused, and the answers to them carry only an error. HTTP requests go to the Wi-Fi pairing handler, which answers 403 Forbidden unless a transfer is active. When lan_port changes, it opens the new port, saves the settings and only then closes the old one, so a busy port or a failed save leaves the old port open. Connections to the old port are served to their end by the same code, and nothing waits for them. After an unexpected accept error it keeps trying on the same port.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/lan.go](../../../../../../server/lan.go) | [server/config.go](../../../../../../server/config.go) | Reads access token | Go callback (TokenProvider) |
| [LAN TCP Server](lan-server.md "lan-server") | [Windows OS](../../../../../externals/windows-os.md "windows-os") | Accesses system clipboard | Win32 API (CF_UNICODETEXT) |
| [server/lan.go](../../../../../../server/lan.go) | [server/lan_crypto.go](../../../../../../server/lan_crypto.go) | Encrypts exchange messages | Go function calls |
