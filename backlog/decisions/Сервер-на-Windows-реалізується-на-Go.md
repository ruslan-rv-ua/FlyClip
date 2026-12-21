---
updated_date: '2026-12-21T08:01:10Z'
id: decision-2
title: Сервер на Windows реалізується на Go
date: '2026-12-21T07:08:16Z'
status: accepted
---
## Context

<!-- SECTION:CONTEXT:BEGIN -->
На Windows потрібен легкий і надійний фоновий сервер для обміну буфером обміну в локальній мережі.
<!-- SECTION:CONTEXT:END -->

## Decision

<!-- SECTION:DECISION:BEGIN -->
Реалізувати Windows-сервер на Go (модуль go.mod у корені репозиторію для прямого //go:embed плагіна sandfly-plugin/flyclip.lua, код сервера у папці server/) із прямими викликами Win32 API для буфера обміну (без CGO) та компіляцією в один самодостатній FlyClip.exe.
<!-- SECTION:DECISION:END -->

## Consequences

<!-- SECTION:CONSEQUENCES:BEGIN -->
Один легкий .exe без зовнішніх рантаймів, миттєвий запуск, низьке споживання пам'яті; стандартна бібліотека Go покриває HTTP, TLS та вбудовування ресурсів через //go:embed.
<!-- SECTION:CONSEQUENCES:END -->

## Alternatives

<!-- SECTION:ALTERNATIVES:BEGIN -->
Python (вимагає встановленого інтерпретатора або важкого пакування в .exe); Rust (вища складність і повільніша збірка для простого HTTP-сервера).
<!-- SECTION:ALTERNATIVES:END -->

