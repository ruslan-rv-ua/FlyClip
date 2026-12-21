---
id: TASK-5
title: Протестувати зв'язку Windows ↔ SandFly у LAN та оформити README.md
status: To Do
assignee: []
created_date: '2026-12-21T07:08:48Z'
labels:
  - testing docs
milestone: m-0
dependencies:
  - TASK-3
  - TASK-4
documentation:
  - doc-1
  - doc-2
priority: medium
type: docs
ordinal: 5000
workflow_history:
  - at: '2026-12-21T07:08:49Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Перевірити реальну синхронізацію буфера обміну між Windows і Android (SandFly) у локальній мережі, включно з кирилицею та багаторядковим текстом, і підготувати зрозумілий README.md з інструкціями зі збірки, брандмауера Windows та імпорту плагіна.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Перевірено синхронізацію Android → Windows і Windows → Android (латиниця, кирилиця, спецсимволи)
- [ ] #2 Перевірено доступність веб-інтерфейсу з клавіатури та скрінрідером на Windows
- [ ] #3 README.md містить інструкцію зі збірки FlyClip.exe, налаштування брандмауера Windows та імпорту flyclip.lua в SandFly
<!-- AC:END -->
