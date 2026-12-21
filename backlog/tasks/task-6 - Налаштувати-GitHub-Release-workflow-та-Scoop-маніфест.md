---
id: TASK-6
title: Налаштувати GitHub Release workflow та Scoop-маніфест
status: To Do
assignee: []
created_date: '2026-12-21T07:53:48Z'
updated_date: '2026-12-21T19:42:33Z'
field_updated_at:
  content: '2026-12-21T19:42:33.882Z'
labels:
  - release
  - scoop
  - packaging
milestone: m-0
dependencies:
  - TASK-3
  - TASK-4
  - TASK-5
  - TASK-7
  - TASK-9
  - TASK-11
  - TASK-12
documentation:
  - doc-1
  - doc-2
decisions:
  - decision-6
priority: medium
type: chore
ordinal: 6000
workflow_history:
  - at: '2026-12-21T07:53:49Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Створити релізний workflow .github/workflows/release.yml за шаблоном ruslan-rv-ua/scoop-bucket (examples/release-template.yml) та еталонний Scoop-маніфест packaging/scoop/flyclip.json за зразком bucket/pathmaster.json для репозиторію https://github.com/ruslan-rv-ua/FlyClip (ліцензія MIT). Workflow має звіряти тег v* із файлом VERSION, вшивати версію у FlyClip.exe (-ldflags "-s -w -H windowsgui"), публікувати FlyClip-v<version>-x64.exe, сайдкар FlyClip-v<version>-x64.exe.sha256 (<hex64> *<ім'я>) та окремий файл flyclip.lua у GitHub Release.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Створено .github/workflows/release.yml, який звіряє тег v* із файлом VERSION, вшиває версію в бінарник і публікує FlyClip-v<version>-x64.exe, FlyClip-v<version>-x64.exe.sha256 та чистий еталонний flyclip.lua (із порожніми дефолтами IP і токена) у GitHub Release
- [ ] #2 Створено packaging/scoop/flyclip.json із фрагментом #/FlyClip.exe, bin, shortcuts, persist: "data", checkver: "github" та autoupdate через $url.sha256
- [ ] #3 Перевірено тестовий pre-release (v0.1.0-rc.1): у Release є всі 3 артефакти, сайдкар .sha256 має коректний формат і хеш, а релізний flyclip.lua не містить жодних персональних IP чи токенів
- [ ] #4 Локальна перевірка scoop info та scoop install .\packaging\scoop\flyclip.json проходить без помилок, а data\ коректно монтується через Scoop persist
- [ ] #5 Створено CHANGELOG.md у форматі Keep a Changelog 1.1.0 (з посиланням на Semantic Versioning): розділ [Unreleased] і розділ [0.1.0] з датою релізу та одним пунктом «Initial release», внизу — посилання порівняння версій на GitHub; лише зміни, помітні користувачам (без інструментів, тестів, CI чи збірки)
<!-- AC:END -->
