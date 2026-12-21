---
id: TASK-3
title: Додати системний трей Windows і вбудований Web UI (UK/EN)
status: To Do
assignee: []
created_date: '2026-12-21T07:08:47Z'
labels:
  - server web-ui a11y i18n
milestone: m-0
dependencies:
  - TASK-2
documentation:
  - doc-1
  - doc-2
decisions:
  - decision-3
  - decision-4
priority: high
type: feature
ordinal: 3000
workflow_history:
  - at: '2026-12-21T07:08:47Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Додати іконку в системному треї Windows (меню: Відкрити налаштування, Вихід) та вбудовану через //go:embed семантичну HTML-сторінку на http://127.0.0.1:<uiPort> із підтримкою української та англійської мов і повною доступністю для скрінрідерів (NVDA/JAWS/Narrator).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 FlyClip.exe запускається в системному треї без консольного вікна
- [ ] #2 Веб-інтерфейс прив'язаний виключно до 127.0.0.1 і недоступний із мережі
- [ ] #3 Сторінка показує локальну IP-адресу ПК, порт, токен і дані підключення з кнопками копіювання
- [ ] #4 Можна змінити порт, перегенерувати токен і перемкнути мову інтерфейсу (UK / EN)
- [ ] #5 HTML використовує семантичні заголовки, label для полів і aria-live для повідомлень про статус
<!-- AC:END -->
