---
type: C4 Container
title: Windows Server
status: stable
groma:
  id: server
  parent: flyclip
  technology: Go 1.27 (pure Go, no CGO, Win32 API)
description: Single-binary Windows desktop server for LAN clipboard sync and local settings
---

Compiles to the portable FlyClip.exe desktop process. Runs a single instance per Windows user session, stores configuration in a sibling data\config.json directory, serves the token-authenticated LAN TCP NDJSON clipboard listener with hot port rebinding, serves an embedded semantic HTML settings panel strictly on 127.0.0.1, and stays accessible from the Windows notification area.
