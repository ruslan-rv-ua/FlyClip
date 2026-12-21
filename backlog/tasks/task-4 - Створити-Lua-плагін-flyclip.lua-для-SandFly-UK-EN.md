---
id: TASK-4
title: Створити Lua-плагін flyclip.lua для SandFly (UK/EN)
status: Done
assignee: []
created_date: '2026-12-21T07:08:47Z'
updated_date: '2026-12-21T13:59:59Z'
field_updated_at:
  status: '2026-12-21T12:12:05.078Z'
  labels: '2026-12-21T08:01:08.438Z'
  content: '2026-12-21T13:59:59.184Z'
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
  - decision-7
modified_files:
  - sandfly-plugin/flyclip.lua
  - sandfly-plugin/flyclip_test.go
  - sandfly-plugin/testdata/plugin_test.lua
priority: high
type: feature
ordinal: 4000
workflow_history:
  - at: '2026-12-21T07:08:48Z'
    status: To Do
  - at: '2026-12-21T12:05:24Z'
    from: To Do
    status: In Progress
  - at: '2026-12-21T12:11:21Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-21T12:12:05Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Написати Lua 5.4 скрипт для скрінрідера SandFly у режимі onDemand = true з налаштуваннями підключення (IP ПК, порт, токен; дефолтні значення оформлені через чіткі константи-плейсхолдери — порожні IP і токен у чистому файлі репозиторію/GitHub Release, але готові до автопідстановки при завантаженні з локального Web UI), двома командами («Надіслати на ПК» та «Отримати з ПК»), локалізацією повідомлень UK/EN і коротким голосовим підтвердженням через sf.message. Мережевий обмін реалізувати через дозвіл java (java.net.Socket, один NDJSON-рядок запиту/відповіді за decision-5) з підтримкою NetworkForeground для Xiaomi/HyperOS, очікуванням через sf.sleep (щоб не блокувати мовлення й не впиратися в ліміт 2 с) та безпечною передачею UTF-8/емодзі через LuaJava (ASCII Base64).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Маніфест flyclip.lua має onDemand = true, дозволи clipboard, speech, java та локалізацію повідомлень uk і en
- [x] #2 На екрані налаштувань скрипта в SandFly задаються адреса ПК, порт і токен; у чистому файлі репозиторію дефолтні IP і токен порожні, а структура констант дозволяє серверу безпечно підставити поточні значення при завантаженні з Web UI
- [x] #3 Команда «Надіслати на ПК» читає sf.clipboard.get(), відправляє NDJSON-запит set по TCP і озвучує результат через sf.message
- [x] #4 Команда «Отримати з ПК» виконує NDJSON-запит get по TCP, записує отриманий текст через sf.clipboard.set() і озвучує результат
- [x] #5 Помилки мережі, невірного токена чи порожнього буфера коректно обробляються й озвучуються без зависання скрінрідера
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Реалізувати sandfly-plugin/flyclip.lua (Lua 5.4, onDemand = true, minApiVersion = 7, testedApiVersion = 10, permissions = { 'clipboard', 'speech', 'java' }).
2. Оформити статичний local manifest = { ... } із 2 командами (send_to_pc, get_from_pc, overKeyboard = true), 3 налаштуваннями (host='', port=8765, token='') та хвостовими маркерами-коментарями для персоналізації й локалізації маніфесту в TASK-7.
3. Реалізувати неблокуючий TCP-клієнт через java.nio.channels.SocketChannel + sf.sleep(25) із загальним таймаутом 5 с, опціональним NetworkForeground через pcall (гарантований release), ізольованими encode_frame/decode_frame (під DRAFT-6) та ASCII Base64 містком для повної безпеки UTF-8/емодзі в LuaJava.
4. Додати розширювану таблицю TRANSLATIONS (en, uk, fallback en) через sf.language()/sf.locale(), лаконічні sf.message підтвердження без тексту буфера, захист від затирання порожнім буфером, захист від повторного запуску під час запиту та детальні короткі повідомлення про помилки з логуванням діагностики без секретів.
5. Додати автоматичні Go + Lua тести в sandfly-plugin/ (статична перевірка маніфесту й маркерів TASK-7, unit/smoke-тести Base64/UTF-8/емодзі, локалізації, усіх гілок помилок і сумісності NDJSON).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Реалізовано Lua 5.4 плагін sandfly-plugin/flyclip.lua для SandFly:
- Статичний local manifest (id='flyclip', version='0.1.0', onDemand=true, minApiVersion=7, testedApiVersion=10, permissions={'clipboard','speech','java'}).
- 2 команди (send_to_pc, get_from_pc) з overKeyboard=true та 3 налаштування (host='', port=8765, token='') із хвостовими маркерами -- flyclip:... для персоналізації й локалізації маніфесту в TASK-7.
- Неблокуючий TCP-транспорт через java.nio.channels.SocketChannel + sf.sleep(25) із таймаутом 5 с, опціональним NetworkForeground (через pcall із гарантованим release), ізольованими encode_frame/decode_frame (під DRAFT-6) та чисто-Lua Base64 <-> android.util.Base64 для повної сумісності UTF-8/емодзі в LuaJava.
- Розширювана локалізація UK/EN (TRANSLATIONS + sf.language()/sf.locale(), fallback en), лаконічні sf.message підтвердження без озвучування буфера, захист від затирання порожнім буфером, захист від повторного запуску (in_flight) та логування діагностики без секретів.
- Додано Go-тести (sandfly-plugin/flyclip_test.go) та Lua-харнес (sandfly-plugin/testdata/plugin_test.lua); перевірено luac -p, go vet ./..., go test -v ./... та go build ./server.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Реалізовано on-demand Lua 5.4 плагін sandfly-plugin/flyclip.lua для SandFly (UK/EN) із неблокуючим TCP SocketChannel, підтримкою NetworkForeground, ASCII Base64 для UTF-8/емодзі, маркерами персоналізації для TASK-7 та повним набором Go/Lua тестів.
<!-- SECTION:FINAL_SUMMARY:END -->
