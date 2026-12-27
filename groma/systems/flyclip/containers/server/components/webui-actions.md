---
type: C4 Component
title: Web UI Actions
status: stable
groma:
  id: webui-actions
  parent: server
  code:
    - scanner: go
      file: server/webui_actions.go
  technology: Go (net/http)
description: Shared steps of all actions of the settings and activity log pages
---

Handles the POST requests of all page actions in one way: checks the per-process form key, refuses and logs a wrong one, runs the action, and answers. app.js gets JSON; without it the browser is redirected back to the page. The result of the action waits in memory under a random one-time number, which is the only thing the address contains, so the message is shown once in the tab where the button was pressed. After an error the sent settings form waits there too. Each action itself is a function in server/webui.go, listed in the actions table there.
