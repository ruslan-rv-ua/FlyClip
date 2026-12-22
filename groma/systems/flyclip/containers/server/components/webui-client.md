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

Runs in the user's browser on http://127.0.0.1:<uiPort> to enhance the server-rendered settings form without breaking no-JS operation. Sends all actions of the pages over Fetch in one way (sendAction), handles clipboard copying for IP, port, and token fields, displays live warnings for tokens under 16 characters, and announces feedback to screen readers via aria-live regions.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/web/app.js](../../../../../../server/web/app.js) | [server/webui_actions.go](../../../../../../server/webui_actions.go) | Sends actions of the pages | HTTP POST / Fetch JSON |
| [server/web/app.js](../../../../../../server/web/app.js) | [server/webui.go](../../../../../../server/webui.go) | Follows the Wi-Fi transfer and refreshes the activity log | HTTP GET / Fetch JSON |
