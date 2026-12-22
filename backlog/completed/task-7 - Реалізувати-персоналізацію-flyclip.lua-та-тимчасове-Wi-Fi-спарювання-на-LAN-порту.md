---
id: TASK-7
title: >-
  Реалізувати персоналізацію flyclip.lua та тимчасове Wi-Fi спарювання на
  LAN-порту
status: Done
assignee: []
created_date: '2026-12-21T09:34:30Z'
updated_date: '2026-12-21T12:28:08Z'
field_updated_at:
  status: '2026-12-21T12:28:08.889Z'
  content: '2026-12-21T12:25:40.755Z'
labels:
  - server
  - web-ui
  - a11y
  - i18n
  - pairing
milestone: m-0
dependencies:
  - TASK-3
  - TASK-4
documentation:
  - doc-1
  - doc-2
decisions:
  - decision-3
  - decision-4
  - decision-5
  - decision-6
modified_files:
  - server/plugin_personalize.go
  - server/plugin_personalize_test.go
  - server/pairing.go
  - server/pairing_test.go
  - server/i18n.go
  - server/i18n_test.go
  - server/webui.go
  - server/webui_test.go
  - server/main.go
  - server/web/index.html
  - server/web/style.css
  - server/web/app.js
  - server/locales/en.json
  - server/locales/uk.json
priority: high
type: feature
ordinal: 4500
workflow_history:
  - at: '2026-12-21T09:34:31Z'
    status: To Do
  - at: '2026-12-21T12:19:05Z'
    from: To Do
    status: In Progress
  - at: '2026-12-21T12:25:40Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-21T12:28:08Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Реалізувати спільну функцію персоналізації вбудованого еталонного sandfly-plugin/flyclip.lua (коментар-попередження про особистий токен у шапці + безпечне Lua-екранування й підстановка поточних LAN IP, порту й токена) та обидва способи отримання готового плагіна у Web UI: локальне скачування на ПК (127.0.0.1:<uiPort>/download/flyclip.lua) і тимчасове одноразове 5-хвилинне Wi-Fi скачування на телефон за 4-значним PIN-кодом на основному LAN-порту :<lanPort> (підключення HTTPHandler до LANServer із TASK-2), повністю доступне для скрінрідерів.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Спільна функція персоналізації flyclip.lua додає у перші рядки коментар-попередження про особистий токен і безпечно екрановано підставляє поточні LAN IP, порт і токен у дефолтні налаштування плагіна (використовується і для локального GET /download/flyclip.lua на ПК, і для Wi-Fi скачування на телефон)
- [x] #2 Тимчасове Wi-Fi скачування плагіна на телефон через :<lanPort> вимкнене за замовчуванням (403 Forbidden); при активації з Web UI відкривається на 5 хвилин із випадковим 4-значним PIN-кодом (crypto/rand) і кнопкою дострокового скасування
- [x] #3 На GET / на :<lanPort> під час активної сесії віддається локалізована (UK/EN) доступна HTML-форма з цифровим полем (inputmode="numeric", pattern="[0-9]{4}", autocomplete="one-time-code"), а POST /download/flyclip.lua після перевірки PIN віддає налаштований flyclip.lua (Content-Disposition: attachment, Cache-Control: no-store) і миттєво закриває сесію (також автозакриття після 3 помилок або 5 хвилин)
- [x] #4 Біля кнопок скачування/передачі плагіна у Web UI додано примітку через aria-describedby про наявність токена у файлі, а персоналізація та стан-машина Wi-Fi спарювання покриті unit-тестами
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Реалізувати спільну функцію персоналізації sandfly-plugin/flyclip.lua (server/plugin_personalize.go): двомовний UK+EN коментар-попередження на початку, безпечне Lua-екранування й підстановка default-host/port/token та локалізація всіх 9 маркерів маніфесту -- flyclip:i18n-* із server/locales/*.json.
2. Реалізувати стан-машину тимчасового Wi-Fi спарювання та HTTP-обробник на :<lanPort> (server/pairing.go): 4-значний crypto/rand PIN на 5 хв, атомарне закриття після 1 успішного POST /download/flyclip.lua / 3 помилок / 5 хв / скасування / зміни lan_port або token; автопідстановка IP підключення телефона; вибір мови (явна мова ПК або Accept-Language при «Авто»); локалізовані доступні HTML-сторінки (GET / форма, 401 повтор із role=alert, 403 при закритій/вимкненій сесії).
3. Інтегрувати локальне скачування (GET /download/flyclip.lua з опціональним вибором IP за наявності інших адаптерів), керування Wi-Fi спарюванням (/pairing/start, /pairing/cancel, /api/pairing/*) та доступну картку «Плагін для SandFly» у Web UI (server/webui.go, server/web/*, server/locales/*) із aria-describedby, поцифровим озвученням PIN, тихим таймером, фоновим опитуванням статусу, no-JS fallback та підключенням LANManager.SetHTTPHandler у server/main.go.
4. Додати unit- та інтеграційні тести персоналізації, стан-машини Wi-Fi спарювання, HTTP-обробника :<lanPort> і маршрутів Web UI; перевірити go vet, go test і go build.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Реалізовано персоналізацію sandfly-plugin/flyclip.lua та тимчасове Wi-Fi спарювання на LAN-порту:
- server/plugin_personalize.go: спільна функція PersonalizePlugin із двомовним UK+EN коментарем-попередженням у перших рядках, безпечним Lua-екрануванням (', \, \n, \r, \t, керуючі байти, UTF-8), підстановкою default-host/port/token та локалізацією всіх 9 маркерів маніфесту -- flyclip:i18n-* із server/locales/*.json.
- server/i18n.go: додано Localizer.ResolveHTTP(pref, acceptLanguage) — явна мова ПК має пріоритет, а в режимі «Авто» враховується Accept-Language браузера телефона з фолбеком на мову ПК.
- server/pairing.go: thread-safe стан-машина PairingService (5 хв TTL, crypto/rand 4-значний PIN, константне порівняння, одноразове атомарне закриття, автозакриття після 3 помилок / 5 хв / скасування / зміни lan_port або token) і LAN HTTP-обробник (403 локалізована HTML-сторінка коли неактивно, GET / доступна форма з inputmode=numeric/pattern=[0-9]{4}/autocomplete=one-time-code, 401 повтор із role=alert на 1–2 помилку, POST /download/flyclip.lua з автовизначенням IP підключення телефона й заголовками attachment + no-store + application/octet-stream).
- server/webui.go, server/web/{index.html,style.css,app.js}, server/locales/{en,uk}.json, server/main.go: додано картку «Плагін для SandFly» з опціональним селектором IP (коли є кілька адаптерів), локальним GET /download/flyclip.lua, керуванням Wi-Fi спарюванням (JS fetch + опитування статусу раз на ~2 с + тихий таймер + поцифровий aria-label для PIN + no-JS POST-форми з PRG), приміткою про токен через aria-describedby та підключенням LANManager.SetHTTPHandler.
- Додано тести: server/plugin_personalize_test.go (включно з перевіркою синтаксису й байтового збігу через lua), server/pairing_test.go (включно з e2e TCP LANManager), розширено server/webui_test.go та server/i18n_test.go. Перевірено go vet ./..., go test -v ./... та go build ./server.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Реалізовано спільну персоналізацію flyclip.lua (попередження безпеки, Lua-екранування дефолтів, локалізація 9 маркерів маніфесту), локальне скачування з Web UI та тимчасове одноразове 5-хвилинне Wi-Fi спарювання за 4-значним PIN-кодом на основному LAN-порту з повною підтримкою скрінрідерів і unit/e2e-тестами.
<!-- SECTION:FINAL_SUMMARY:END -->
