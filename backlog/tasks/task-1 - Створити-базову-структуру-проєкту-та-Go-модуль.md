---
id: TASK-1
title: Створити базову структуру проєкту та Go-модуль
status: To Do
assignee: []
created_date: '2026-12-21T07:08:46Z'
labels:
  - setup server sandfly
milestone: m-0
dependencies: []
documentation:
  - doc-1
  - doc-2
decisions:
  - decision-1
  - decision-2
priority: high
type: chore
ordinal: 1000
workflow_history:
  - at: '2026-12-21T07:08:46Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Підготувати структуру папок server/ і sandfly-plugin/ у C:\dev\FlyClip\, ініціалізувати Go-модуль (go.mod) та додати .gitignore для Go і локальних конфігів.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Створено директорії server/ та sandfly-plugin/ у C:\dev\FlyClip
- [ ] #2 Ініціалізовано go.mod у server/
- [ ] #3 Додано .gitignore для .exe, локального config.json і сертифікатів
- [ ] #4 go test ./... у server/ завершується без помилок
<!-- AC:END -->
