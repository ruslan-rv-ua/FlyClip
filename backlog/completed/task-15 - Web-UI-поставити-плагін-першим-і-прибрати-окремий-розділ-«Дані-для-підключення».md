---
id: TASK-15
title: >-
  Web UI: поставити плагін першим і прибрати окремий розділ «Дані для
  підключення»
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T08:58:10Z'
updated_date: '2026-12-22T11:29:19Z'
field_updated_at:
  status: '2026-12-22T11:29:19.902Z'
  assignee: '2026-12-22T10:35:59.457Z'
  labels: '2026-12-22T08:58:34.877Z'
  content: '2026-12-22T11:29:19.903Z'
labels:
  - web-ui
  - a11y
milestone: m-2
dependencies:
  - TASK-8
references:
  - server/web/index.html
  - server/web/style.css
  - server/webui.go
  - server/locales/uk.json
  - server/locales/en.json
modified_files:
  - server/web/index.html
  - server/web/style.css
  - server/webui.go
  - server/webui_test.go
  - server/locales/uk.json
  - server/locales/en.json
  - CHANGELOG.md
priority: medium
type: enhancement
ordinal: 8000
workflow_history:
  - at: '2026-12-22T08:58:11Z'
    status: To Do
  - at: '2026-12-22T10:35:59Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T10:37:35Z'
    checked: {ac: [1, 2, 3, 4, 5], dod: [1]}
  - at: '2026-12-22T11:29:19Z'
    from: In Progress
    status: Done
    checked: {dod: [2]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Без плагіна на телефоні FlyClip нічого не робить, але на сторінці налаштувань розділ плагіна стоїть лише третім: до кнопки передачі по Wi-Fi треба пройти клавішею Tab щонайменше 11 елементів. Порт і токен мають робочі початкові значення, тож до передачі плагіна новачкові нічого налаштовувати не треба.

Розділ «Дані для підключення» з'явився в TASK-3, коли адресу, порт і токен треба було вводити в SandFly вручну. Після TASK-7 плагін отримує їх автоматично, і адреса потрібна рідко: для чистого плагіна з GitHub, після зміни адреси роутером або щоб перевірити, чи ПК у мережі. Порт і токен, без яких вручну не підключитися, лежать в іншому розділі.

Про відсутність мережевої адреси сторінка попереджає лише в розділі адреси. Розділ плагіна про це мовчить, а файл, завантажений на ПК, виходить без адреси.

Порядок розділів зараз задано двічі: у розмітці index.html і в сітці style.css. Міняти треба обидва, щоб порядок читання з NVDA збігався з видимим.

Завдання замінює TASK-14 (підказка при першому запуску): коли плагін стоїть першим, окрема підказка над ним майже нічого не додає, а запам'ятовувати перший обмін не потрібно.

Краще зробити раніше за TASK-10: довідка описує, де на сторінці шукати адресу, порт і плагін.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 У розмітці й на екрані, широкому та вузькому, розділи Web UI йдуть в однаковому порядку: «Плагін для SandFly», «Налаштування сервера», «Пам'ятка з безпеки»
- [x] #2 Вступ розділу плагіна починається словами «Почніть звідси» і пояснює, що плагін треба передати на телефон
- [x] #3 Окремого розділу «Дані для підключення» немає: адреса ПК із кнопкою «Копіювати» та згорнутий список інших адрес стоять у «Налаштуваннях сервера» поруч із портом і токеном
- [x] #4 Якщо ПК не має мережевої адреси, розділ плагіна попереджає про це біля кнопок передачі й завантаження та пояснює, що файл вийде без адреси
- [x] #5 Тексти є українською та англійською в server/locales; порядок розділів, місце адреси й попередження перевірено тестами
<!-- AC:END -->

## Definition of Done
<!-- DOD:BEGIN -->
- [x] #1 CHANGELOG.md оновлено: лише зміни, помітні користувачам (без інструментів, тестів, CI чи збірки)
- [x] #2 З NVDA перевірено порядок розділів, читання адреси ПК і попередження про відсутню мережу
<!-- DOD:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. index.html: put the plugin section first, then server settings, then security notes; move the PC address, its Copy button and the list of other addresses to the top of the server settings; drop the separate section.
2. style.css: one full-width column, no explicit grid placement, so the order comes only from the markup at every width.
3. Warning above the transfer and download buttons when the PC has no network address, linked to both through aria-describedby.
4. Texts in uk.json and en.json; remove the unused section title.
5. Tests for the section order, address placement and warning in both languages; CHANGELOG; visual check wide and narrow; NVDA steps for the user.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
The page is now one full-width column. The old two-column grid paired the address with the settings, and with the address inside the settings there is nothing left to pair. Section order comes from the markup only; a test fails if style.css starts placing or reversing items.

The warning stands above both plugin buttons and is part of their aria-describedby, so a screen reader reads it when tabbing to a button too. It is rendered when the page loads and does not update by itself, so its text asks to reload the page.

Checked: go vet ./... (also with the e2e tag), go test ./server/..., and the rendered page in a browser with test data at 1200 px (with an address) and 420 px (without one).
Not done yet: e2e tests were not run (they need FlyClip closed and the real clipboard free) and the NVDA check.

Update 2026-12-22: the e2e tests (go test -tags e2e ./e2e/) were run on commit 817bb17 and all passed. Only the NVDA check is left.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The settings page now starts with the SandFly plugin, then the server settings, then the security notes. The PC address and the other addresses are in the server settings; the separate connection section is gone. Without a network address, a warning before the plugin buttons says that flyclip.lua will come without one.

Checked with unit tests, e2e tests and by the user with NVDA (section order, PC address, warning without a network).
<!-- SECTION:FINAL_SUMMARY:END -->
