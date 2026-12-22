---
id: TASK-17
title: Автозапуск FlyClip разом із Windows
status: To Do
assignee: []
created_date: '2026-12-21T07:08:49Z'
updated_date: '2026-12-22T12:21:05Z'
field_updated_at:
  content: '2026-12-22T12:21:05.403Z'
labels:
  - server
  - windows
  - v0.2
milestone: m-1
dependencies:
  - TASK-20
decisions:
  - decision-6
ordinal: 11500
workflow_history:
  - at: '2026-12-22T09:12:44Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Додати опціональний перемикач у веб-інтерфейсі для додавання/видалення FlyClip.exe з автозапуску Windows (HKCU\Software\Microsoft\Windows\CurrentVersion\Run або папка Startup). Має бути вимкнено за замовчуванням (щоб не порушувати нульовий слід портабельності без згоди користувача). Команда автозапуску має передавати прапорець (наприклад, --silent), щоб не відкривати браузер при вході в Windows навіть при увімкненому open_ui_on_start. Важливо для Scoop: якщо застосунок встановлено через Scoop, шлях автозапуску має вказувати на стабільний ...\scoop\apps\flyclip\current\FlyClip.exe (або shim), а не на версійну папку, щоб не ламатися після scoop update.
<!-- SECTION:DESCRIPTION:END -->
