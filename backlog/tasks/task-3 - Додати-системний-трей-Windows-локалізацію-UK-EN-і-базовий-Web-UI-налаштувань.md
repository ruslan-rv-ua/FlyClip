---
id: TASK-3
title: >-
  Додати системний трей Windows, локалізацію (UK/EN) і базовий Web UI
  налаштувань
status: To Do
assignee: []
created_date: '2026-12-21T07:08:47Z'
updated_date: '2026-12-21T09:34:30Z'
field_updated_at:
  labels: '2026-12-21T08:01:07.601Z'
  content: '2026-12-21T09:34:30.225Z'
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
Додати іконку в системному треї Windows (меню: Відкрити налаштування, Вихід; збірка без консольного вікна -H windowsgui), захист від подвійного запуску через Win32 named mutex (повторний запуск відкриває Web UI активного екземпляра), розширювану локалізацію server/locales/*.json (en.json, uk.json) з автовизначенням мови Windows та вбудовану через //go:embed семантичну HTML-панель налаштувань виключно на http://127.0.0.1:<uiPort> (показ LAN IP, зміна порту, ручне задання або перегенерація токена, open_ui_on_start, вибір мови, ненав'язливі підказки безпеки для NVDA/JAWS/Narrator).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 FlyClip.exe запускається в системному треї без консольного вікна (-H windowsgui); при першому запуску автоматично відкриває Web UI, а надалі стартує тихо в треї, якщо не увімкнено open_ui_on_start
- [ ] #2 Повторний запуск FlyClip.exe не створює дублікат (Win32 named mutex), а відкриває Web UI вже запущеного екземпляра у браузері
- [ ] #3 Панель налаштувань Web UI прив'язана виключно до 127.0.0.1 і недоступна з мережі
- [ ] #4 Можна змінити порт, задати власний непорожній токен (пароль/код) вручну або випадково перегенерувати його кнопкою, перемкнути open_ui_on_start і мову інтерфейсу (server/locales/*.json з автовизначенням мови Windows, fallback на en і unit-тестом повноти ключів)
- [ ] #5 HTML є повністю доступним для NVDA/JAWS/Narrator (семантичні заголовки, label, aria-live) і містить ненав'язливі підказки безпеки: м'яке попередження (aria-live="polite") лише для коротких токенів (< 8 символів) та згорнуту пам'ятку <details> про роботу в довіреній домашній мережі у v0.1
<!-- AC:END -->
