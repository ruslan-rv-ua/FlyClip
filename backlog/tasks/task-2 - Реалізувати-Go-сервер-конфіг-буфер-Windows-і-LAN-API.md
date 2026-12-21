---
id: TASK-2
title: 'Реалізувати Go-сервер: конфіг, буфер Windows і LAN API'
status: To Do
assignee: []
created_date: '2026-12-21T07:08:46Z'
labels:
  - server go api
milestone: m-0
dependencies:
  - TASK-1
documentation:
  - doc-2
decisions:
  - decision-2
  - decision-5
priority: high
type: feature
ordinal: 2000
workflow_history:
  - at: '2026-12-21T07:08:47Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Реалізувати ядро Windows-сервера на Go: завантаження й збереження config.json, читання/запис UTF-8 тексту з буфера обміну Windows через Win32 API (без CGO), ендпоінти GET /api/ping, GET /api/clip і POST /api/clip із перевіркою X-Token. Транспорт (HTTPS чи HTTP) реалізується після прийняття рішення decision-5.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 config.json генерується автоматично при першому запуску з випадковим токеном та портами за замовчуванням
- [ ] #2 Читання і запис UTF-8 тексту в буфер Windows працює через Win32 API без CGO і не падає на порожньому буфері або картинці
- [ ] #3 GET /api/ping, GET /api/clip і POST /api/clip вимагають коректний заголовок X-Token (інакше 401)
- [ ] #4 Написано базові unit-тести для конфігурації та API-обробників
<!-- AC:END -->
