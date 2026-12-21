---
type: C4 System
title: LAN Clipboard Client
description: External LAN peer invoking NDJSON clipboard commands
status: stable
groma:
  id: lan-clipboard-client
  technology: TCP / NDJSON
---

A token-authenticated client on the local network that sends single-line NDJSON ping, get, and set requests to the FlyClip LAN TCP port. Designed primarily for the Android SandFly screen reader Lua plugin (currently a placeholder stub in sandfly-plugin/flyclip.lua).

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [LAN Clipboard Client](lan-clipboard-client.md "lan-clipboard-client") | [LAN TCP Server](../systems/flyclip/containers/server/components/lan-server.md "lan-server") | Sends clipboard commands | TCP / NDJSON |
