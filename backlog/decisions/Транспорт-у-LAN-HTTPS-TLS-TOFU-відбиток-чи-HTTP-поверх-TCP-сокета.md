---
id: decision-5
title: 'Транспорт у LAN: HTTPS (TLS + TOFU/відбиток) чи HTTP поверх TCP-сокета'
date: '2026-12-21T07:08:17Z'
status: proposed
---
## Context

<!-- SECTION:CONTEXT:BEGIN -->
Перевірка ScriptFetch.kt у SandFly показала, що вбудований sf.fetch приймає лише https:// і перевіряє системні сертифікати Android, тому звичайний http://192.168.x.x або самопідписаний https:// через sf.fetch не запрацюють. Плагін використовуватиме дозвіл java (LuaJava). Необхідно обрати транспорт для обміну в локальній мережі.
<!-- SECTION:CONTEXT:END -->

## Decision

<!-- SECTION:DECISION:BEGIN -->
Відкрите рішення (потрібно обрати перед реалізацією TASK-2 і TASK-4): Варіант А (рекомендований) — HTTPS із самопідписаним TLS-сертифікатом у Go + перевірка відбитка / TOFU через Java HttpsURLConnection і власний TrustManager. Варіант Б — нешифрований HTTP поверх java.net.Socket із захистом лише токеном X-Token.
<!-- SECTION:DECISION:END -->

## Consequences

<!-- SECTION:CONSEQUENCES:BEGIN -->
Варіант А шифрує вміст буфера (зокрема паролі й коди з SMS) у Wi-Fi без ручного встановлення сертифікатів в Android і не вимагає переробки в v0.2 (~40 рядків TLS у Go, ~30 у LuaJava). Варіант Б дає мінімум коду для v0.1, але передає текст у Wi-Fi без шифрування.
<!-- SECTION:CONSEQUENCES:END -->

## Alternatives

<!-- SECTION:ALTERNATIVES:BEGIN -->
Встановлення власного CA-сертифіката вручну в налаштування Android для використання sf.fetch — відхилено через складність для користувача.
<!-- SECTION:ALTERNATIVES:END -->

