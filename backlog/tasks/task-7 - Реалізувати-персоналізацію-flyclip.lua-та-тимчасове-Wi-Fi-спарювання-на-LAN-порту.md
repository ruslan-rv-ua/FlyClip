---
id: TASK-7
title: >-
  Реалізувати персоналізацію flyclip.lua та тимчасове Wi-Fi спарювання на
  LAN-порту
status: To Do
assignee: []
created_date: '2026-12-21T09:34:30Z'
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
priority: high
type: feature
ordinal: 4500
workflow_history:
  - at: '2026-12-21T09:34:31Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Реалізувати спільну функцію персоналізації вбудованого еталонного sandfly-plugin/flyclip.lua (коментар-попередження про особистий токен у шапці + безпечне Lua-екранування й підстановка поточних LAN IP, порту й токена) та обидва способи отримання готового плагіна у Web UI: локальне скачування на ПК (127.0.0.1:<uiPort>/download/flyclip.lua) і тимчасове одноразове 5-хвилинне Wi-Fi скачування на телефон за 4-значним PIN-кодом на основному LAN-порту :<lanPort> (підключення HTTPHandler до LANServer із TASK-2), повністю доступне для скрінрідерів.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Спільна функція персоналізації flyclip.lua додає у перші рядки коментар-попередження про особистий токен і безпечно екрановано підставляє поточні LAN IP, порт і токен у дефолтні налаштування плагіна (використовується і для локального GET /download/flyclip.lua на ПК, і для Wi-Fi скачування на телефон)
- [ ] #2 Тимчасове Wi-Fi скачування плагіна на телефон через :<lanPort> вимкнене за замовчуванням (403 Forbidden); при активації з Web UI відкривається на 5 хвилин із випадковим 4-значним PIN-кодом (crypto/rand) і кнопкою дострокового скасування
- [ ] #3 На GET / на :<lanPort> під час активної сесії віддається локалізована (UK/EN) доступна HTML-форма з цифровим полем (inputmode="numeric", pattern="[0-9]{4}", autocomplete="one-time-code"), а POST /download/flyclip.lua після перевірки PIN віддає налаштований flyclip.lua (Content-Disposition: attachment, Cache-Control: no-store) і миттєво закриває сесію (також автозакриття після 3 помилок або 5 хвилин)
- [ ] #4 Біля кнопок скачування/передачі плагіна у Web UI додано примітку через aria-describedby про наявність токена у файлі, а персоналізація та стан-машина Wi-Fi спарювання покриті unit-тестами
<!-- AC:END -->
