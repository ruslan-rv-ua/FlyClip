---
type: C4 Component
title: SandFly Plugin Template
status: stable
groma:
  id: plugin-template
  parent: server
  code:
    - scanner: go
      file: sandfly-plugin/embed.go
      symbol: Template
  technology: Go (//go:embed), Lua
description: Embedded Go package carrying the placeholder SandFly Lua plugin file
---

Exposes sandfly-plugin/flyclip.lua via //go:embed as sandflyplugin.Template so FlyClip.exe can bundle the client script without external files. Today flyclip.lua is a two-line placeholder stub and no server component imports this package yet.
