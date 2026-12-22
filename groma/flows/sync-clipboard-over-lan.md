---
type: Groma Flow
title: Sync clipboard over LAN
description: Runs one encrypted exchange that reads or writes the Windows clipboard
groma:
  id: sync-clipboard-over-lan
---

The phone command opens one TCP connection and sends an encrypted ping, then an encrypted get or set. The key comes from the shared access token, so a frame that decrypts proves that the phone knows the token. The second request is bound to the fresh random nonce in the ping answer, so a recorded request cannot be used again.

## Steps

| From | To | Action |
| --- | --- | --- |
| [User](../actors/user.md "user") | [LAN Clipboard Client](../externals/lan-clipboard-client.md "lan-clipboard-client") | Trigger clipboard get or set action on the phone |
| [LAN Clipboard Client](../externals/lan-clipboard-client.md "lan-clipboard-client") | [LAN TCP Server](../systems/flyclip/containers/server/components/lan-server.md "lan-server") | Send an encrypted ping, then an encrypted get or set, over one TCP connection |
| [LAN TCP Server](../systems/flyclip/containers/server/components/lan-server.md "lan-server") | [Configuration Store](../systems/flyclip/containers/server/components/config-store.md "config-store") | Read the current access token for the key |
| [LAN TCP Server](../systems/flyclip/containers/server/components/lan-server.md "lan-server") | [LAN Frame Encryption](../systems/flyclip/containers/server/components/lan-crypto.md "lan-crypto") | Decrypt each request and encrypt each answer |
| [LAN TCP Server](../systems/flyclip/containers/server/components/lan-server.md "lan-server") | [Windows OS](../externals/windows-os.md "windows-os") | Read or write UTF-8 text via Win32 clipboard (CF_UNICODETEXT) |
