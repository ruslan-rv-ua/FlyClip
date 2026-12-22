---
id: TASK-5
title: Протестувати зв'язку Windows ↔ SandFly у LAN та оформити README.md
status: Done
assignee: []
created_date: '2026-12-21T07:08:48Z'
updated_date: '2026-12-21T14:04:26Z'
field_updated_at:
  status: '2026-12-21T14:04:26.281Z'
  labels: '2026-12-21T08:01:09.294Z'
  content: '2026-12-21T14:04:26.281Z'
labels:
  - testing
  - docs
milestone: m-0
dependencies:
  - TASK-3
  - TASK-4
  - TASK-7
documentation:
  - doc-1
  - doc-2
decisions:
  - decision-6
  - decision-7
modified_files:
  - e2e/e2e_test.go
  - e2e/clipboard_test.go
  - e2e/sync_test.go
  - e2e/pairing_test.go
  - e2e/portability_test.go
  - e2e/testdata/sandfly_bridge.lua
  - server/tray_windows.go
  - server/tray_test.go
  - e2e/doc_test.go
  - sandfly-plugin/flyclip.lua
  - sandfly-plugin/testdata/plugin_test.lua
  - README.md
  - README.uk.md
priority: medium
type: docs
ordinal: 5000
workflow_history:
  - at: '2026-12-21T07:08:49Z'
    status: To Do
  - at: '2026-12-21T12:41:24Z'
    from: To Do
    status: In Progress
  - at: '2026-12-21T12:52:59Z'
    checked: {ac: [1, 3, 5]}
  - at: '2026-12-21T14:01:33Z'
    checked: {ac: [2, 4]}
  - at: '2026-12-21T14:04:26Z'
    from: In Progress
    status: Done
    checked: {ac: [6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Перевірити реальну синхронізацію буфера обміну між Windows і Android (SandFly) у локальній мережі (включно з кирилицею, емодзі та багаторядковим текстом), перевірити бездротове одноразове скачування вже налаштованого flyclip.lua на телефон за 4-значним кодом і портабельність (FlyClip.exe + data\), а також підготувати зрозумілий README.md з інструкціями зі встановлення через Scoop, портативного запуску, збірки, першого підключення телефона та окремим розділом «Безпека».
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 [авто] Наскрізний тест зі справжнім FlyClip.exe і справжнім буфером Windows перевіряє синхронізацію Android → Windows і Windows → Android (латиниця, кирилиця, емодзі, спецсимволи, багаторядковий текст), зокрема через реальний код flyclip.lua з емуляцією SandFly
- [x] #2 [вручну] На справжньому Android із SandFly перевірено синхронізацію в обидва боки з тими самими видами тексту
- [x] #3 [авто] Тимчасове Wi-Fi скачування через справжній FlyClip.exe: без активації — 403; після активації з Web UI за правильним 4-значним PIN віддається flyclip.lua з попереджувальним коментарем і підставленими IP, портом і токеном; файл одразу обмінюється з сервером; повторне скачування і 3 невірні PIN блокуються
- [x] #4 [вручну] Файл flyclip.lua скачано з браузера Android у Downloads, імпортовано в SandFly і він одразу працює
- [x] #5 [авто] Портабельність: перенесення FlyClip.exe + data\ в іншу папку зберігає налаштування; нових слідів FlyClip у %APPDATA%, %LOCALAPPDATA% і HKCU\Software немає; повторний запуск FlyClip.exe завершується, а перший екземпляр продовжує працювати
- [x] #6 Оформлено README.md: встановлення через Scoop (ruslan-rv-ua/scoop-bucket), портативний запуск, збірка, налаштування брандмауера Windows, підключення SandFly (по Wi-Fi за 4-значним кодом, через файл із ПК або вручну з GitHub) та окремий розділ «Безпека» (довірений домашній Wi-Fi у v0.1 до шифрування у v0.2, правило Firewall суворо для Private мереж, непередача персоналізованого flyclip.lua та папки data\ стороннім)
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Наскрізні тести в e2e/ (build tag e2e, лише Windows): збірка FlyClip.exe у build/e2e/, запуск із заздалегідь записаним data\config.json (вільні порти, відомий токен, без відкриття браузера).
2. Синхронізація: Go-клієнт NDJSON проти справжнього буфера Windows (збереження й відновлення буфера користувача).
3. Wi-Fi скачування: активація через Web UI (CSRF), перевірки 403/401/одноразовості/блокування, перевірка вмісту файлу і синтаксису (luac -p).
4. Міст Lua ↔ Go: скачаний flyclip.lua виконується в lua з емуляцією SandFly, а його кадри Go пересилає на справжній FlyClip.exe.
5. Портабельність: копія exe + data\ в іншу папку, той самий токен, другий запуск завершується, знімки %APPDATA%/%LOCALAPPDATA%/HKCU\Software до і після.
6. Ручний чекліст для Android/SandFly.
7. README.md після ручної перевірки (без автоперевірок).
8. Рішення в задачі: доступність не тестуємо; другий запуск перевіряємо лише за завершенням процесу (браузер може відкритися).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Реалізовано та пройдено автоматичні E2E-тести (go test -tags e2e -v -count=1 ./e2e/): двосторонній обмін зі справжнім буфером Windows (латиниця, кирилиця, емодзі, спецсимволи, керівні символи, багаторядковий LF/CRLF, 256 КБ, межа 1 МБ, порожній буфер, невірний токен), тимчасове Wi-Fi скачування за 4-значним PIN через реальний LAN IP (403 без активації, блокування після 3 невірних PIN, одноразова видача персоналізованого flyclip.lua), виконання скачаного flyclip.lua в Lua 5.4 з емуляцією SandFly напряму проти живого FlyClip.exe, повторний запуск (single-instance), перенесення FlyClip.exe + data\ з видаленням старої папки та перевірка відсутності нових слідів у %APPDATA%, %LOCALAPPDATA% і HKCU\Software. Під час E2E виявлено й виправлено баг у server/tray_windows.go: якщо на момент старту Shell_TrayWnd ще відсутній (ранній автозапуск Windows до старту Explorer або headless-сесія), WindowsTray більше не аварійно завершує сервер, а чекає на вже зареєстроване повідомлення TaskbarCreated.

Виправлено реальний баг на Android 10+ при «Надіслати на ПК»: sf.clipboard.get() у SandFly повертає nil поза власними вікнами скрінрідера через системне обмеження ClipboardService.isUidFocused. У sandfly-plugin/flyclip.lua додано тихе коротке отримання віконного фокуса через прозорий 1x1 TYPE_ACCESSIBILITY_OVERLAY (IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS, із fallback без FLAG_ALT_FOCUSABLE_IM та резервним читанням ClipboardHistory, якщо фокус недоступний) + регресійні тести в plugin_test.lua і sandfly_bridge.lua.

Підтверджено живу роботу на Android + SandFly в обидва боки, оформлено decision-7 та двомовні README.md (EN) і README.uk.md (UK).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Проведено повне E2E- та живе LAN-тестування Windows ↔ SandFly (TASK-5): створено пакет наскрізних Windows-тестів e2e/ (go test -tags e2e ./e2e/, 52 підтести: двосторонній обмін UTF-8/кирилиці/емодзі/спецсимволів/LF+CRLF/256 КБ, Wi-Fi спарювання за 4-значним PIN через реальний LAN IP, міст виконання скачаного flyclip.lua в Lua 5.4 проти живого FlyClip.exe, single-instance перезапуск, портабельне перенесення FlyClip.exe + data\ та відсутність слідів у %APPDATA%/%LOCALAPPDATA%/HKCU\Software). Виявлено та виправлено 2 реальні баги: 1) WindowsTray аварійно завершував сервер, якщо на момент старту Shell_TrayWnd ще відсутній (тепер чекає на TaskbarCreated); 2) на Android 10+ sf.clipboard.get() повертав nil поза вікнами SandFly через isUidFocused — реалізовано тихе отримання віконного фокуса через 1x1 TYPE_ACCESSIBILITY_OVERLAY + резерв ClipboardHistory (зафіксовано в decision-7) та підтверджено роботу на реальному смартфоні Android із SandFly. Оформлено двомовну документацію README.md (EN) та README.uk.md (UK).
<!-- SECTION:FINAL_SUMMARY:END -->
