---
id: TASK-2
title: 'Реалізувати Go-сервер: конфіг, буфер Windows і LAN TCP API'
status: To Do
assignee: []
created_date: '2026-12-21T07:08:46Z'
updated_date: '2026-12-21T08:32:30Z'
field_updated_at:
  labels: '2026-12-21T08:01:06.759Z'
  content: '2026-12-21T08:32:30.126Z'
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
Реалізувати ядро Windows-сервера на Go: повністю портабельне завантаження й збереження data\config.json поруч із FlyClip.exe (шлях визначається через os.Executable(), без записів у %APPDATA% та реєстр), читання/запис UTF-8 тексту з буфера обміну Windows через Win32 API (без CGO) та LAN TCP-сервер із одноразовим обміном NDJSON-рядками (операції ping, get, set до \n із перевіркою поля token згідно з decision-5 та ізольованими функціями читання/запису фрейму під майбутній DRAFT-6).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 data\config.json генерується автоматично поруч із виконуваним файлом (через os.Executable()) з випадковим токеном, портами за замовчуванням та open_ui_on_start: false, повертає ознаку першого запуску і зберігається атомарно (сумісно зі Scoop persist junction)
- [ ] #2 Програма не створює жодних файлів у %APPDATA%/%LOCALAPPDATA% та не пише в реєстр Windows
- [ ] #3 Читання і запис UTF-8 тексту в буфер Windows працює через Win32 API без CGO і не падає на порожньому буфері або картинці
- [ ] #4 LAN TCP-сервер обробляє одноразові NDJSON-запити (ping, get, set до \n) із таймаутом і лімітом розміру, перевіряє поле token (інакше повертає unauthorized) і закриває з'єднання після відповіді
- [ ] #5 Написано базові unit-тести для конфігурації (зокрема портабельного шляху data\) та обробника LAN TCP протоколу
<!-- AC:END -->
