---
id: TASK-2
title: 'Реалізувати Go-сервер: конфіг, буфер Windows і LAN API'
status: To Do
assignee: []
created_date: '2026-12-21T07:08:46Z'
updated_date: '2026-12-21T08:01:06Z'
field_updated_at:
  content: '2026-12-21T07:58:28.059Z'
  labels: '2026-12-21T08:01:06.759Z'
labels:
  - server
  - go
  - api
milestone: m-0
dependencies:
  - TASK-1
documentation:
  - doc-2
decisions:
  - decision-2
  - decision-5
  - decision-6
priority: high
type: feature
ordinal: 2000
workflow_history:
  - at: '2026-12-21T07:08:47Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Реалізувати ядро Windows-сервера на Go: повністю портабельне завантаження й збереження data\config.json поруч із FlyClip.exe (шлях визначається через os.Executable(), без записів у %APPDATA% та реєстр), читання/запис UTF-8 тексту з буфера обміну Windows через Win32 API (без CGO), ендпоінти GET /api/ping, GET /api/clip і POST /api/clip із перевіркою X-Token. Транспорт (HTTPS чи HTTP) реалізується після прийняття рішення decision-5.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 data\config.json генерується автоматично поруч із виконуваним файлом (через os.Executable()) з випадковим токеном, портами за замовчуванням та open_ui_on_start: false, повертає ознаку першого запуску і зберігається атомарно (сумісно зі Scoop persist junction)
- [ ] #2 Програма не створює жодних файлів у %APPDATA%/%LOCALAPPDATA% та не пише в реєстр Windows
- [ ] #3 Читання і запис UTF-8 тексту в буфер Windows працює через Win32 API без CGO і не падає на порожньому буфері або картинці
- [ ] #4 GET /api/ping, GET /api/clip і POST /api/clip вимагають коректний заголовок X-Token (інакше 401)
- [ ] #5 Написано базові unit-тести для конфігурації (зокрема портабельного шляху data\) та API-обробників
<!-- AC:END -->
