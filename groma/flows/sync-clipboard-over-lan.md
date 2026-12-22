---
type: Groma Flow
title: Sync clipboard over LAN
description: Authenticates a LAN NDJSON request and reads or writes the Windows clipboard
groma:
  id: sync-clipboard-over-lan
---

Handles a single token-authenticated NDJSON ping, get, or set request over the LAN TCP listener, verifying the shared token in constant time before accessing the Windows clipboard.

## Steps

| From | To | Action |
| --- | --- | --- |
| [User](../actors/user.md "user") | [LAN Clipboard Client](../externals/lan-clipboard-client.md "lan-clipboard-client") | Trigger clipboard get or set action on LAN device |
| [LAN Clipboard Client](../externals/lan-clipboard-client.md "lan-clipboard-client") | [LAN TCP Server](../systems/flyclip/containers/server/components/lan-server.md "lan-server") | Send NDJSON ping, get, or set frame over TCP |
| [LAN TCP Server](../systems/flyclip/containers/server/components/lan-server.md "lan-server") | [Configuration Store](../systems/flyclip/containers/server/components/config-store.md "config-store") | Read current access token for constant-time check |
| [LAN TCP Server](../systems/flyclip/containers/server/components/lan-server.md "lan-server") | [Windows OS](../externals/windows-os.md "windows-os") | Read or write UTF-8 text via Win32 clipboard (CF_UNICODETEXT) |
