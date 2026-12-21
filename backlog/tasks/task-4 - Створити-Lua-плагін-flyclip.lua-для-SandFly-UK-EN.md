---
id: TASK-4
title: Створити Lua-плагін flyclip.lua для SandFly (UK/EN)
status: To Do
assignee: []
created_date: '2026-12-21T07:08:47Z'
updated_date: '2026-12-21T08:52:04Z'
field_updated_at:
  labels: '2026-12-21T08:01:08.438Z'
  content: '2026-12-21T08:52:04.596Z'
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
Написати Lua 5.4 скрипт для скрінрідера SandFly у режимі onDemand = true з налаштуваннями підключення (IP ПК, порт, токен; дефолтні значення оформлені через чіткі константи-плейсхолдери — порожні IP і токен у чистому файлі репозиторію/GitHub Release, але готові до автопідстановки при завантаженні з локального Web UI), двома командами («Надіслати на ПК» та «Отримати з ПК»), локалізацією повідомлень UK/EN і коротким голосовим підтвердженням через sf.message. Мережевий обмін реалізувати через дозвіл java (java.net.Socket, один NDJSON-рядок запиту/відповіді за decision-5) з підтримкою NetworkForeground для Xiaomi/HyperOS, очікуванням через sf.sleep (щоб не блокувати мовлення й не впиратися в ліміт 2 с) та безпечною передачею UTF-8/емодзі через LuaJava (ASCII Base64).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Маніфест flyclip.lua має onDemand = true, дозволи clipboard, speech, java та локалізацію повідомлень uk і en
- [ ] #2 На екрані налаштувань скрипта в SandFly задаються адреса ПК, порт і токен; у чистому файлі репозиторію дефолтні IP і токен порожні, а структура констант дозволяє серверу безпечно підставити поточні значення при завантаженні з Web UI
- [ ] #3 Команда «Надіслати на ПК» читає sf.clipboard.get(), відправляє NDJSON-запит set по TCP і озвучує результат через sf.message
- [ ] #4 Команда «Отримати з ПК» виконує NDJSON-запит get по TCP, записує отриманий текст через sf.clipboard.set() і озвучує результат
- [ ] #5 Помилки мережі, невірного токена чи порожнього буфера коректно обробляються й озвучуються без зависання скрінрідера
<!-- AC:END -->
