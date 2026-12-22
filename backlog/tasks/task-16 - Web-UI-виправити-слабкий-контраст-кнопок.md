---
id: TASK-16
title: 'Web UI: виправити слабкий контраст кнопок'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T09:08:54Z'
updated_date: '2026-12-22T11:34:53Z'
field_updated_at:
  content: '2026-12-22T11:34:53.766Z'
  status: '2026-12-22T11:34:53.766Z'
  assignee: '2026-12-22T11:34:53.766Z'
labels:
  - web-ui
  - a11y
milestone: m-2
dependencies:
  - TASK-15
references:
  - server/web/style.css
  - server/pairing.go
priority: medium
type: bug
ordinal: 9000
workflow_history:
  - at: '2026-12-22T09:08:55Z'
    status: To Do
  - at: '2026-12-22T11:34:53Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Людям зі слабким зором важко прочитати напис на синій кнопці в темній темі: під курсором вона світлішає, і білий текст майже губиться. Норма доступності (WCAG AA) для такого тексту: контраст щонайменше 4,5:1.

Виміряно 2026-12-22 на запущеній сторінці та за кольорами зі стилів:

- синя кнопка під курсором, темна тема: 2,5:1 (білий на #60a5fa);
- синя кнопка без курсора, темна тема: від 3,7:1 угорі до 5,2:1 внизу, близько 4,4:1 посередині (градієнт від #3b82f6 до #2563eb);
- кнопка на сторінці, яку відкриває телефон (server/pairing.go), темна тема: 3,7:1 (білий на #3b82f6);
- рамка сірої кнопки в обох темах: 1,3:1 до тла картки, хоча сам напис читається добре;
- синя кнопка у світлій темі в нормі: від 5,2:1.

Сині кнопки на сторінці налаштувань: «Завантажити flyclip.lua на ПК» і «Зберегти налаштування».

Змінна --accent у style.css фарбує також значки розділів, рамки полів під курсором і у фокусі та прапорці. На темному тлі їм потрібен світлий синій, тому кнопкам, імовірно, знадобиться окремий колір.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Напис на синіх кнопках має контраст щонайменше 4,5:1 в обох темах: у звичайному стані по всій висоті кнопки, під курсором і під час натискання
- [ ] #2 Напис на кнопці «Завантажити flyclip.lua» на сторінці для телефона має контраст щонайменше 4,5:1 в обох темах
- [ ] #3 Рамка сірих кнопок має контраст щонайменше 3:1 до тла картки в обох темах
- [ ] #4 Значки розділів, рамки полів і прапорці, які користуються тим самим синім, не стали менш помітними
<!-- AC:END -->

## Definition of Done
<!-- DOD:BEGIN -->
- [ ] #1 CHANGELOG.md оновлено: лише зміни, помітні користувачам (без інструментів, тестів, CI чи збірки)
- [ ] #2 Контраст виміряно на запущеній сторінці в обох темах, разом зі станом під курсором
<!-- DOD:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. style.css: give the blue buttons their own colours (--btn-primary-*), so --accent keeps painting icons, field borders and checkboxes unchanged. Dark theme: gradient #2563eb to #1d4ed8, hover slightly lighter but still at least 4.5:1.
2. style.css: a separate, stronger border colour for the grey buttons, at rest and on hover.
3. pairing.go: a separate button colour on the phone page; --accent stays for the focus outline.
4. A Go test that computes the contrast from the served styles in both themes.
5. CHANGELOG; measure in a browser on the running page with test data (both themes, rest, hover, pressed).
<!-- SECTION:PLAN:END -->
