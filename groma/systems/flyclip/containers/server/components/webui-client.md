---
type: C4 Component
title: Web UI Browser Script
status: stable
groma:
  id: webui-client
  parent: server
  code:
    - scanner: javascript
      file: server/web/app.js
  technology: Vanilla JavaScript (Browser DOM, Fetch API)
description: Progressive-enhancement browser behavior for the localhost settings panel
---

Runs in the user's browser on http://127.0.0.1:<uiPort> to enhance the server-rendered settings form without breaking no-JS operation. Submits settings and token regeneration requests over Fetch with X-CSRF-Token headers, handles clipboard copying for IP, port, and token fields, displays live warnings for tokens under 16 characters, and announces feedback to screen readers via aria-live regions.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/web/app.js](../../../../../../server/web/app.js) | [server/webui.go](../../../../../../server/webui.go) | Submits settings and token requests | HTTP POST / Fetch JSON |

## Derived relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/web/app.js](../../../../../../server/web/app.js) | [server/webui.go](../../../../../../server/webui.go) | Calls HTTP endpoints: POST /api/pairing/cancel, POST /api/pairing/start, POST /api/token/generate | go, javascript |
