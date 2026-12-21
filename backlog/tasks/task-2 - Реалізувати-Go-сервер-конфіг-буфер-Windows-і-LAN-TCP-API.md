---
id: TASK-2
title: 'Реалізувати Go-сервер: конфіг, буфер Windows і LAN TCP API'
status: To Do
assignee: []
created_date: '2026-12-21T07:08:46Z'
updated_date: '2026-12-21T09:05:26Z'
field_updated_at:
  labels: '2026-12-21T08:01:06.759Z'
  content: '2026-12-21T09:05:26.023Z'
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
Реалізувати ядро Windows-сервера на Go: повністю портабельне завантаження й збереження data\config.json поруч із FlyClip.exe (шлях визначається через os.Executable(), без записів у %APPDATA% та реєстр), читання/запис UTF-8 тексту з буфера обміну Windows через Win32 API (без CGO) та LAN TCP-сервер на :<lanPort> із розпізнаванням перших байтів з'єднання (bufio.Reader.Peek): одноразові NDJSON-рядки (ping, get, set до \n із перевіркою непорожнього поля token та ізольованими readFrame/writeFrame під DRAFT-6) обробляються напряму, а вхідні HTTP-запити (GET / POST) делегуються опційному HTTP-обробнику тимчасового Wi-Fi спарювання (за замовчуванням 403 Forbidden).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 data\config.json генерується автоматично поруч із виконуваним файлом (через os.Executable()) з випадковим криптографічно стійким токеном, портами за замовчуванням та open_ui_on_start: false, повертає ознаку першого запуску і зберігається атомарно (сумісно зі Scoop persist junction)
- [ ] #2 Програма не створює жодних файлів у %APPDATA%/%LOCALAPPDATA% та не пише в реєстр Windows
- [ ] #3 Читання і запис UTF-8 тексту в буфер Windows працює через Win32 API без CGO і не падає на порожньому буфері або картинці
- [ ] #4 LAN TCP-сервер на :<lanPort> обробляє одноразові NDJSON-запити (ping, get, set до \n) із таймаутом і лімітом розміру, перевіряє непорожній token (інакше unauthorized), а HTTP-запити (GET / POST) на тому ж порту передає підключеному HTTP-обробнику спарювання (або віддає 403 Forbidden, коли спарювання вимкнене)
- [ ] #5 Написано unit-тести для конфігурації (портабельний шлях data\, валідація непорожнього токена) та мультиплексування LAN TCP-порту (NDJSON + HTTP fallback)
<!-- AC:END -->
