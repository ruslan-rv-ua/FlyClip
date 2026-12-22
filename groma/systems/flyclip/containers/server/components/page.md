---
type: C4 Component
title: Pages and Texts
status: stable
groma:
  id: page
  parent: server
  code:
    - scanner: go
      file: server/page.go
  technology: Go (html/template)
description: Page templates that take localized texts by key
---

Puts together the pages of FlyClip: the settings, the activity log, the exit, and the two pages on the phone. The templates in server/web/*.html and server/pairing.go take their texts by key ({{t "ui.save"}}), so a new text needs only a line in each server/locales/*.json file and its key in the template. There is one set of templates per language. A page is put together in memory first: an error in a template gets into the activity log and the browser gets status 500, not half a page. The texts for the browser scripts are in server/web/script-texts.html.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/page.go](../../../../../../server/page.go) | [server/i18n.go](../../../../../../server/i18n.go) | Takes texts by key | Go (Localizer) |
| [server/page.go](../../../../../../server/page.go) | [server/logger.go](../../../../../../server/logger.go) | Logs template errors | Go (ActivityLogger) |
