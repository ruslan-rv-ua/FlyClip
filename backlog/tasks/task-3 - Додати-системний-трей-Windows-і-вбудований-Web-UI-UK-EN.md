---
id: TASK-3
title: Додати системний трей Windows і вбудований Web UI (UK/EN)
status: To Do
assignee: []
created_date: '2026-12-21T07:08:47Z'
updated_date: '2026-12-21T08:01:07Z'
field_updated_at:
  content: '2026-12-21T07:58:29.023Z'
  labels: '2026-12-21T08:01:07.601Z'
labels:
  - server
  - web-ui
  - a11y
  - i18n
milestone: m-0
dependencies:
  - TASK-2
documentation:
  - doc-1
  - doc-2
decisions:
  - decision-3
  - decision-4
  - decision-6
priority: high
type: feature
ordinal: 3000
workflow_history:
  - at: '2026-12-21T07:08:47Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Додати іконку в системному треї Windows (меню: Відкрити налаштування, Вихід), захист від подвійного запуску через Win32 named mutex (повторний запуск відкриває Web UI вже запущеного екземпляра), вбудовану через //go:embed семантичну HTML-сторінку на http://127.0.0.1:<uiPort> із розширюваною локалізацією на базі locales/*.json (en.json, uk.json, автовизначення мови Windows із fallback на en, ручний вибір у data\config.json, unit-тест повноти ключів), показом версії застосунку, кнопкою завантаження вбудованого flyclip.lua та повною доступністю для скрінрідерів (NVDA/JAWS/Narrator).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 FlyClip.exe запускається в системному треї без консольного вікна (-H windowsgui); при першому запуску (коли щойно створено data\config.json) автоматично відкриває Web UI, а далі стартує тихо в треї, якщо не увімкнено open_ui_on_start
- [ ] #2 Повторний запуск FlyClip.exe не створює дублікат (Win32 named mutex), а відкриває Web UI вже запущеного екземпляра у браузері
- [ ] #3 Веб-інтерфейс прив'язаний виключно до 127.0.0.1 і недоступний із мережі
- [ ] #4 Сторінка показує версію застосунку, локальну IP-адресу ПК, порт, токен і дані підключення з кнопками копіювання, а також кнопку завантаження вбудованого flyclip.lua (//go:embed)
- [ ] #5 Локалізація трею й Web UI працює через вбудовані locales/*.json (en.json, uk.json) з автовиявленням мов, автовизначенням мови Windows при першому запуску (fallback на en), перемикачем у Web UI та unit-тестом повноти ключів
- [ ] #6 Можна змінити порт, перегенерувати токен, увімкнути/вимкнути опцію «Відкривати веб-інтерфейс при запуску» (дефолт: вимкнено) і перемкнути мову інтерфейсу зі збереженням у data\config.json
- [ ] #7 HTML використовує семантичні заголовки, label для полів і aria-live для повідомлень про статус
<!-- AC:END -->
