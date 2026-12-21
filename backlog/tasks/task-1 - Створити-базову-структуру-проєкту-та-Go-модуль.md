---
id: TASK-1
title: Створити базову структуру проєкту та Go-модуль
status: Done
assignee: []
created_date: '2026-12-21T07:08:46Z'
updated_date: '2026-12-21T09:14:49Z'
field_updated_at:
  status: '2026-12-21T09:14:49.072Z'
  labels: '2026-12-21T08:01:05.906Z'
  content: '2026-12-21T09:14:49.072Z'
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
  - at: '2026-12-21T09:13:58Z'
    from: To Do
    status: In Progress
  - at: '2026-12-21T09:14:49Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Підготувати базову структуру папок (server/, sandfly-plugin/, packaging/scoop/) у C:\dev\FlyClip\, ініціалізувати Go-модуль (go.mod у корені, щоб //go:embed міг вбудовувати sandfly-plugin/flyclip.lua), додати файли VERSION, LICENSE (MIT) та надійний .gitignore для Go, .exe, портабельної теки data/ (щоб локальний config.json із токеном ніколи не потрапив у Git) і локально збережених персоналізованих копій плагіна.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Створено директорії server/, sandfly-plugin/ та packaging/scoop/ у C:\dev\FlyClip
- [x] #2 Ініціалізовано go.mod у корені проєкту, додано VERSION (0.1.0) та LICENSE (MIT)
- [x] #3 Додано .gitignore для бінарників (.exe), портабельної теки data/ (config.json із токеном) та локальних персоналізованих копій *flyclip*.lua поза sandfly-plugin/flyclip.lua
- [x] #4 go test ./... у корені проєкту завершується без помилок
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. **Git-гілка (`git-flow-next`):**
   - Запустити топік-гілку від `develop`: `git flow feature start task-1-project-setup`.

2. **Кореневі файли репозиторію:**
   - `go.mod`: ініціалізувати модуль `github.com/ruslan-rv-ua/FlyClip` із директивою `go 1.27`.
   - `VERSION`: записати `0.1.0` (один рядок без префікса `v`, LF).
   - `LICENSE`: додати стандартний текст ліцензії MIT із рядком `Copyright (c) 2026 Ruslan Iskov`.
   - `.gitignore`: зберегти `.agents/` та додати правила:
     - Go / бінарники та тести: `*.exe`, `*.dll`, `*.so`, `*.dylib`, `*.test`, `*.out`, `coverage.*`, `dist/`, `build/`;
     - портабельні дані та секрети: `data/` (у будь-якій директорії, включно з `data/config.json`);
     - локальні персоналізовані копії Lua-плагіна: `*[Ff]ly[Cc]lip*.lua` із винятком `!sandfly-plugin/flyclip.lua`;
     - базові файли ОС/IDE: `.DS_Store`, `Thumbs.db`, `desktop.ini`, `.vscode/`, `.idea/`.

3. **Структура директорій і стартовий Go-скелет:**
   - `server/main.go`: плоский `package main`, змінна `var version = "dev"` (під `-ldflags -X main.version=...` у `TASK-6`), мінімальна `main()`.
   - `server/main_test.go`: smoke-тест, який перевіряє непорожній `version` і непорожній вбудований шаблон `sandflyplugin.Template`.
   - `sandfly-plugin/embed.go`: `package sandflyplugin`, директива `//go:embed flyclip.lua`, експорт `var Template string`.
   - `sandfly-plugin/flyclip.lua`: мінімальний чистий плейсхолдер без IP/токенів (повна реалізація — у `TASK-4`).
   - `packaging/scoop/.gitkeep`: маркер для відстеження директорії в Git до `TASK-6` (`server/locales/` буде створено в `TASK-3`).

4. **Верифікація:**
   - Запустити `go test -v ./...` у корені проєкту — усі тести проходять без помилок (без warning `matched no packages`).
   - Перевірити збірку `go build -o FlyClip.exe ./server`, після перевірки `.gitignore` видалити тимчасовий `FlyClip.exe`.
   - Перевірити `git check-ignore -v` для `FlyClip.exe`, `data/config.json`, `server/data/config.json`, `flyclip.lua`, `sandfly-plugin/my-flyclip.lua` (мають ігноруватися) та `sandfly-plugin/flyclip.lua` (не має ігноруватися).
   - Перевірити `git status` і позначити AC #1–#4 у `TASK-1`.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Створено базову структуру проєкту на гілці feature/task-1-project-setup: go.mod (go 1.27), VERSION (0.1.0), LICENSE (MIT), .gitignore, server/main.go, server/main_test.go, sandfly-plugin/embed.go, sandfly-plugin/flyclip.lua, packaging/scoop/.gitkeep. Перевірено go test -v ./..., go vet ./..., go build ./server та git check-ignore.
<!-- SECTION:NOTES:END -->
