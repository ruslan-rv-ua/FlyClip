---
type: C4 Component
title: Activity Logger
status: stable
groma:
  id: logger
  parent: server
  code:
    - scanner: go
      file: server/logger.go
  technology: Go, flat-file text log
description: Portable size-rotated diagnostic log in data\flyclip.log
---

Writes single-line [ERROR] and [WARN] events unconditionally and [INFO] operational diagnostics when verbose logging is enabled, rotating data\flyclip.log to data\flyclip.log.old at 256 KiB without keeping file handles open between writes. Supplies newest-first and errors-only slices for the localhost Web UI log viewer without ever recording clipboard text, tokens, or pairing PINs.
