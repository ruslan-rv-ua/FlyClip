---
id: DRAFT-2
title: Автозапуск FlyClip разом із Windows
status: Draft
assignee: []
created_date: '2026-12-21T07:08:49Z'
updated_date: '2026-12-21T08:01:09Z'
labels:
  - server
  - windows
  - v0.2
dependencies: []
decisions:
  - decision-6
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Додати опціональний перемикач у веб-інтерфейсі для додавання/видалення FlyClip.exe з автозапуску Windows (HKCU\Software\Microsoft\Windows\CurrentVersion\Run або папка Startup). Має бути вимкнено за замовчуванням (щоб не порушувати нульовий слід портабельності без згоди користувача). Команда автозапуску має передавати прапорець (наприклад, --silent), щоб не відкривати браузер при вході в Windows навіть при увімкненому open_ui_on_start. Важливо для Scoop: якщо застосунок встановлено через Scoop, шлях автозапуску має вказувати на стабільний ...\scoop\apps\flyclip\current\FlyClip.exe (або shim), а не на версійну папку, щоб не ламатися після scoop update.
<!-- SECTION:DESCRIPTION:END -->
