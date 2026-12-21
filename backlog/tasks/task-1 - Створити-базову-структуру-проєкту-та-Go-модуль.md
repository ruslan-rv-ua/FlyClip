---
id: TASK-1
title: Створити базову структуру проєкту та Go-модуль
status: To Do
assignee: []
created_date: '2026-12-21T07:08:46Z'
updated_date: '2026-12-21T08:01:05Z'
field_updated_at:
  content: '2026-12-21T07:53:45.441Z'
  labels: '2026-12-21T08:01:05.906Z'
labels:
  - setup
  - server
  - sandfly
milestone: m-0
dependencies: []
documentation:
  - doc-1
  - doc-2
decisions:
  - decision-1
  - decision-2
  - decision-6
priority: high
type: chore
ordinal: 1000
workflow_history:
  - at: '2026-12-21T07:08:46Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Підготувати базову структуру папок (server/, sandfly-plugin/, packaging/scoop/) у C:\dev\FlyClip\, ініціалізувати Go-модуль (go.mod у корені, щоб //go:embed міг вбудовувати sandfly-plugin/flyclip.lua), додати файли VERSION, LICENSE (MIT) та .gitignore для Go, .exe і портабельної теки data/.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Створено директорії server/, sandfly-plugin/ та packaging/scoop/ у C:\dev\FlyClip
- [ ] #2 Ініціалізовано go.mod у корені проєкту, додано VERSION (0.1.0) та LICENSE (MIT)
- [ ] #3 Додано .gitignore для .exe та локальної портабельної теки data/ (config.json, сертифікати)
- [ ] #4 go test ./... у корені проєкту завершується без помилок
<!-- AC:END -->
