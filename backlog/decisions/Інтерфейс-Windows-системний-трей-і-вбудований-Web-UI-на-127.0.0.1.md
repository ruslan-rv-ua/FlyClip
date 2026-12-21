---
id: decision-3
title: 'Інтерфейс Windows: системний трей і вбудований Web UI на 127.0.0.1'
date: '2026-12-21T07:08:16Z'
status: accepted
---
## Context

<!-- SECTION:CONTEXT:BEGIN -->
Потрібен простий інтерфейс налаштувань для Windows-сервера (IP, порт, токен), повністю доступний для скрінрідерів (NVDA, JAWS, Narrator) і клавіатури, без ускладнення збірки Go-проєкту.
<!-- SECTION:CONTEXT:END -->

## Decision

<!-- SECTION:DECISION:BEGIN -->
Використати іконку в системному треї Windows і вбудований у .exe через //go:embed веб-інтерфейс на семантичному HTML, доступний виключно на локальному порту http://127.0.0.1:<uiPort>.
<!-- SECTION:DECISION:END -->

## Consequences

<!-- SECTION:CONSEQUENCES:BEGIN -->
Чистий Go без CGO; повна доступність для скрінрідерів завдяки семантичному HTML та aria-live; окремий порт на http://127.0.0.1 дозволяє відкривати налаштування в браузері без попереджень про сертифікат. Мінус: налаштування відкриваються в браузері, а не в окремому Win32-вікні.
<!-- SECTION:CONSEQUENCES:END -->

## Alternatives

<!-- SECTION:ALTERNATIVES:BEGIN -->
wxDragon (це бібліотека wxWidgets для Rust, а не для Go); нативні Win32-обгортки для Go (windigo, lxn/walk) — більше коду верстки вікон; ImGui/Fyne/Gio — гірша підтримка скрінрідерів.
<!-- SECTION:ALTERNATIVES:END -->

