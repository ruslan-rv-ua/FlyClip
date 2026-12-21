---
id: TASK-5
title: Протестувати зв'язку Windows ↔ SandFly у LAN та оформити README.md
status: To Do
assignee: []
created_date: '2026-12-21T07:08:48Z'
updated_date: '2026-12-21T08:01:09Z'
field_updated_at:
  content: '2026-12-21T07:53:48.224Z'
  labels: '2026-12-21T08:01:09.294Z'
labels:
  - testing
  - docs
milestone: m-0
dependencies:
  - TASK-3
  - TASK-4
documentation:
  - doc-1
  - doc-2
decisions:
  - decision-6
priority: medium
type: docs
ordinal: 5000
workflow_history:
  - at: '2026-12-21T07:08:49Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Перевірити реальну синхронізацію буфера обміну між Windows і Android (SandFly) у локальній мережі, включно з кирилицею та багаторядковим текстом, перевірити портабельність (перенесення FlyClip.exe + data\) і підготувати зрозумілий README.md з інструкціями зі встановлення через Scoop (ruslan-rv-ua/scoop-bucket), портативного запуску, збірки, брандмауера Windows та імпорту flyclip.lua в SandFly.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Перевірено синхронізацію Android → Windows і Windows → Android (латиниця, кирилиця, спецсимволи)
- [ ] #2 Перевірено портабельність (перенесення теки з FlyClip.exe та data\, відсутність слідів у %APPDATA% й реєстрі) та повторний запуск FlyClip.exe (відкриває Web UI)
- [ ] #3 Перевірено доступність веб-інтерфейсу з клавіатури та скрінрідером на Windows (включно із завантаженням flyclip.lua)
- [ ] #4 README.md містить інструкцію зі встановлення через Scoop, портативного використання, збірки FlyClip.exe, налаштування брандмауера Windows та імпорту flyclip.lua в SandFly
<!-- AC:END -->
