---
type: C4 System
title: LAN Clipboard Client
description: Phone plugin that exchanges clipboard text with the PC
status: stable
groma:
  id: lan-clipboard-client
  technology: Lua 5.4 in SandFly, TCP, AES-256-GCM
---

The FlyClip plugin for the Android SandFly screen reader (sandfly-plugin/flyclip.lua). It runs only while a command runs: it connects to the FlyClip LAN TCP port, sends an encrypted ping and then an encrypted get or set, and speaks the result. The access token is the key and is not sent.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [LAN Clipboard Client](lan-clipboard-client.md "lan-clipboard-client") | [LAN TCP Server](../systems/flyclip/containers/server/components/lan-server.md "lan-server") | Exchanges clipboard text | TCP, AES-256-GCM frames |
