---
id: decision-4
title: Двомовна локалізація інтерфейсів (UK + EN)
date: '2026-12-21T07:08:17Z'
status: accepted
---
## Context

<!-- SECTION:CONTEXT:BEGIN -->
Потрібна підтримка української та англійської мов в обох компонентах проєкту.
<!-- SECTION:CONTEXT:END -->

## Decision

<!-- SECTION:DECISION:BEGIN -->
Закласти двомовну локалізацію (uk та en) одразу в MVP v0.1: перемикач мови у веб-інтерфейсі Windows-сервера та вбудована система translations у Lua-плагіні SandFly.
<!-- SECTION:DECISION:END -->

## Consequences

<!-- SECTION:CONSEQUENCES:BEGIN -->
Усі текстові рядки та голосові повідомлення виносяться у словники перекладів із самого початку, без подальшого переписування. Невеликий додатковий обсяг текстів на старті.
<!-- SECTION:CONSEQUENCES:END -->

## Alternatives

<!-- SECTION:ALTERNATIVES:BEGIN -->
Одномовний MVP із відкладенням локалізації на v0.2 — відхилено, щоб одразу сформувати чисту структуру i18n.
<!-- SECTION:ALTERNATIVES:END -->

