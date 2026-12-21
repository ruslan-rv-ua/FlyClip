---
id: TASK-4
title: Створити Lua-плагін flyclip.lua для SandFly (UK/EN)
status: To Do
assignee: []
created_date: '2026-12-21T07:08:47Z'
updated_date: '2026-12-21T08:05:31Z'
field_updated_at:
  labels: '2026-12-21T08:01:08.438Z'
  content: '2026-12-21T08:05:31.708Z'
labels:
  - sandfly
  - lua
  - i18n
milestone: m-0
dependencies:
  - TASK-2
references:
  - https://github.com/aaron-gh/SandFly/blob/master/docs/scripting.md
  - https://github.com/aaron-gh/SandFly/tree/master/docs/scripting/examples
  - >-
    https://github.com/aaron-gh/SandFly/blob/master/screenreader/src/phone/java/io/github/aaron_gh/sandfly/screenreader/scripting/ScriptFetch.kt
documentation:
  - doc-1
  - doc-2
decisions:
  - decision-1
  - decision-4
  - decision-5
priority: high
type: feature
ordinal: 4000
workflow_history:
  - at: '2026-12-21T07:08:48Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Написати Lua 5.4 скрипт для скрінрідера SandFly у режимі onDemand = true з налаштуваннями підключення, двома командами («Надіслати на ПК» та «Отримати з ПК»), перекладами UK/EN і коротким голосовим підтвердженням через sf.message. Реалізація мережевого запиту через дозвіл java залежить від рішення decision-5.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Маніфест flyclip.lua має onDemand = true, дозволи clipboard, speech, java та переклади uk і en
- [ ] #2 На екрані налаштувань скрипта в SandFly задаються адреса ПК, порт, токен і параметри TLS за потреби
- [ ] #3 Команда «Надіслати на ПК» читає sf.clipboard.get(), відправляє текст на сервер і озвучує результат через sf.message
- [ ] #4 Команда «Отримати з ПК» отримує текст із сервера, записує через sf.clipboard.set() і озвучує результат
- [ ] #5 Помилки мережі, авторизації чи порожнього буфера коректно обробляються й озвучуються
<!-- AC:END -->
