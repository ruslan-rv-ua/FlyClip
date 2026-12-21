---
type: C4 Component
title: Localization Engine
status: stable
groma:
  id: localizer
  parent: server
  code:
    - scanner: go
      file: server/i18n.go
  technology: Go (//go:embed JSON), Win32 API
description: Embedded UK/EN dictionary loader and OS locale resolver
---

Loads embedded server/locales/*.json bundles (en, uk) with dynamic language discovery, normalizes BCP-47 tags, resolves Auto mode against the Windows user UI language detected via Win32 calls in server/i18n_windows.go (outside the Go scanner's linux/amd64 context), and falls back deterministically to English.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [Localization Engine](localizer.md "localizer") | [Windows OS](../../../../../externals/windows-os.md "windows-os") | Queries OS UI language | Win32 API (GetUserPreferredUILanguages) |
