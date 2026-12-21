---
type: C4 Component
title: Configuration Store
status: stable
groma:
  id: config-store
  parent: server
  code:
    - scanner: go
      file: server/config.go
  technology: Go, JSON filesystem storage
description: Portable thread-safe settings persistence in data\config.json
---

Resolves the portable data\ directory relative to os.Executable() with no registry or AppData writes. Generates a 32-character cryptographic hex token and default ports (8765 LAN, 8766 UI) on first run, validates port and token invariants, provides thread-safe runtime reads, and writes config.json atomically via temp-file rename to preserve Scoop persist junctions.
