---
id: decision-1
title: Назва проєкту FlyClip і клієнт як Lua-плагін для SandFly
date: '2026-12-21T07:08:16Z'
status: accepted
---
## Context

<!-- SECTION:CONTEXT:BEGIN -->
Потрібна максимально проста синхронізація буфера обміну між Windows і Android без створення окремого Android-застосунку. На Android 10+ фонове читання буфера обмежене для звичайних застосунків, але скрінрідер SandFly (aaron-gh/SandFly) має права Accessibility Service і вбудований рушій Lua 5.4 скриптів.
<!-- SECTION:CONTEXT:END -->

## Decision

<!-- SECTION:DECISION:BEGIN -->
Назвати проєкт і плагін однаково — FlyClip (папка C:\dev\FlyClip\). Реалізувати Android-клієнт як Lua-плагін flyclip.lua для SandFly у режимі onDemand = true з налаштуваннями та двома ручними командами («Надіслати на ПК» / «Отримати з ПК») у MVP v0.1.
<!-- SECTION:DECISION:END -->

## Consequences

<!-- SECTION:CONSEQUENCES:BEGIN -->
Не потрібно збирати й підтримувати APK; доступ до буфера Android працює стабільно через sf.clipboard; режим onDemand = true забезпечує нульове споживання пам'яті в простої. Обмеження: плагін залежить від API SandFly (зокрема, sf.fetch приймає лише HTTPS).
<!-- SECTION:CONSEQUENCES:END -->

## Alternatives

<!-- SECTION:ALTERNATIVES:BEGIN -->
Окремий нативний Android-застосунок (Kotlin/Java або Flutter) — відхилено як надмірне ускладнення для MVP та через обмеження Android 10+ на фоновий буфер обміну.
<!-- SECTION:ALTERNATIVES:END -->

