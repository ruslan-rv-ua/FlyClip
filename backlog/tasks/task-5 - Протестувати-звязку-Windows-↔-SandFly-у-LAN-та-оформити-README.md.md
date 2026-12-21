---
id: TASK-5
title: Протестувати зв'язку Windows ↔ SandFly у LAN та оформити README.md
status: To Do
assignee: []
created_date: '2026-12-21T07:08:48Z'
updated_date: '2026-12-21T09:34:32Z'
field_updated_at:
  labels: '2026-12-21T08:01:09.294Z'
  content: '2026-12-21T09:34:32.926Z'
labels:
  - testing
  - docs
milestone: m-0
dependencies:
  - TASK-3
  - TASK-4
  - TASK-7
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
Перевірити реальну синхронізацію буфера обміну між Windows і Android (SandFly) у локальній мережі (включно з кирилицею, емодзі та багаторядковим текстом), перевірити бездротове одноразове скачування вже налаштованого flyclip.lua на телефон за 4-значним кодом і портабельність (FlyClip.exe + data\), а також підготувати зрозумілий README.md з інструкціями зі встановлення через Scoop, портативного запуску, збірки, першого підключення телефона та окремим розділом «Безпека».
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Перевірено синхронізацію Android → Windows і Windows → Android (латиниця, кирилиця, емодзі, спецсимволи, багаторядковий текст)
- [ ] #2 Перевірено тимчасове Wi-Fi скачування готового flyclip.lua з браузера Android за 4-значним PIN-кодом: файл із попереджувальним коментарем і підставленими налаштуваннями потрапляє в Downloads, одразу працює після імпорту в SandFly, а повторне скачування або доступ без активації блокується
- [ ] #3 Перевірено портабельність (перенесення FlyClip.exe + data\, нуль слідів у %APPDATA% й реєстрі), повторний запуск FlyClip.exe та доступність Web UI і сторінки Wi-Fi скачування зі скрінрідерами
- [ ] #4 Оформлено README.md: встановлення через Scoop (ruslan-rv-ua/scoop-bucket), портативний запуск, збірка, налаштування брандмауера Windows, підключення SandFly (по Wi-Fi за 4-значним кодом, через файл із ПК або вручну з GitHub) та окремий розділ «Безпека» (довірений домашній Wi-Fi у v0.1 до шифрування у v0.2, правило Firewall суворо для Private мереж, непередача персоналізованого flyclip.lua та папки data\ стороннім)
<!-- AC:END -->
