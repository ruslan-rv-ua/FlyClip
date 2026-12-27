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
    - scanner: javascript
      file: server/web/action.js
    - scanner: javascript
      file: server/web/dialog.js
    - scanner: javascript
      file: server/web/messages.js
  technology: Vanilla JavaScript (Browser DOM, Fetch API)
description: Progressive-enhancement browser behavior for the localhost settings panel
---

Runs in the user's browser on http://127.0.0.1:<uiPort> to enhance the server-rendered pages without breaking no-JS operation. The files are standard JavaScript modules, loaded without a build step. dialog.js describes a window once for the help, the Wi-Fi transfer, and the exit question: opening, closing, focus, Tab, and where messages go. action.js describes the steps of a button that asks the server: busy, request, answer or lost connection, message. messages.js announces feedback to screen readers via aria-live regions. app.js is what the settings and activity log pages do with them, including clipboard copying and the live warning for tokens under 16 characters. TestWebUIInBrowser checks them in a headless browser.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/web/app.js](../../../../../../server/web/app.js) | [server/webui.go](../../../../../../server/webui.go) | Follows the Wi-Fi transfer and refreshes the activity log | HTTP GET / Fetch JSON |
| [server/web/action.js](../../../../../../server/web/action.js) | [server/webui_actions.go](../../../../../../server/webui_actions.go) | Sends actions of the pages | HTTP POST / Fetch JSON |
