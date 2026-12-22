---
id: TASK-16
title: 'Web UI: виправити слабкий контраст кнопок'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T09:08:54Z'
updated_date: '2026-12-22T11:36:46Z'
field_updated_at:
  status: '2026-12-22T11:36:46.095Z'
  assignee: '2026-12-22T11:34:53.766Z'
  content: '2026-12-22T11:36:46.095Z'
labels:
  - web-ui
  - a11y
milestone: m-2
dependencies:
  - TASK-15
references:
  - server/web/style.css
  - server/pairing.go
modified_files:
  - server/web/style.css
  - server/pairing.go
  - server/contrast_test.go
  - CHANGELOG.md
priority: medium
type: bug
ordinal: 9000
workflow_history:
  - at: '2026-12-22T09:08:55Z'
    status: To Do
  - at: '2026-12-22T11:34:53Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T11:36:46Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4], dod: [1, 2]}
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
- [x] #1 Напис на синіх кнопках має контраст щонайменше 4,5:1 в обох темах: у звичайному стані по всій висоті кнопки, під курсором і під час натискання
- [x] #2 Напис на кнопці «Завантажити flyclip.lua» на сторінці для телефона має контраст щонайменше 4,5:1 в обох темах
- [x] #3 Рамка сірих кнопок має контраст щонайменше 3:1 до тла картки в обох темах
- [x] #4 Значки розділів, рамки полів і прапорці, які користуються тим самим синім, не стали менш помітними
<!-- AC:END -->

## Definition of Done
<!-- DOD:BEGIN -->
- [x] #1 CHANGELOG.md оновлено: лише зміни, помітні користувачам (без інструментів, тестів, CI чи збірки)
- [x] #2 Контраст виміряно на запущеній сторінці в обох темах, разом зі станом під курсором
<!-- DOD:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. style.css: give the blue buttons their own colours (--btn-primary-*), so --accent keeps painting icons, field borders and checkboxes unchanged. Dark theme: gradient #2563eb to #1d4ed8, hover slightly lighter but still at least 4.5:1.
2. style.css: a separate, stronger border colour for the grey buttons, at rest and on hover.
3. pairing.go: a separate button colour on the phone page; --accent stays for the focus outline.
4. A Go test that computes the contrast from the served styles in both themes.
5. CHANGELOG; measure in a browser on the running page with test data (both themes, rest, hover, pressed).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Measured in a browser on the running page with test data (computed colours, real mouse hover and press), 2026-12-22:

- Blue buttons, dark theme: 5.17:1 at the top to 6.70:1 at the bottom; hover and pressed 4.72:1.
- Blue buttons, light theme: 5.17:1 to 6.70:1; hover and pressed 8.72:1.
- Phone page button, both themes, at rest, hover and pressed: white on #2563eb, 5.17:1.
- Grey button border to the card: light 4.02:1, dark 4.05:1; on hover 7.58:1 and 6.78:1. On the inner address panel 3.84:1 and 3.70:1, in the page header 3.57:1 and 4.43:1.
- Section icons, field borders and checkboxes: --accent is unchanged (#2563eb light, #3b82f6 dark), icons 5.17:1 and 4.73:1 to the card.

The hover colour now also lies under the gradient. Before, the hover transition started from transparent, so the text could lose contrast for a moment.
Not changed: a disabled button is still dimmed (opacity 0.6) while a request runs; WCAG exempts disabled controls.

go vet ./... and go test ./... pass. The e2e tests were not run: they need the user's FlyClip closed and the real clipboard free. Run them once before the 0.1.1 release.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Blue buttons on the settings page and the button on the phone page have their own darker blue, so white text has at least 4.5:1 in both themes at rest, on hover and when pressed. Grey buttons have a stronger border of at least 3:1. The shared accent colour is unchanged, so icons, field borders and checkboxes look as before.

Checked by measuring the running pages in a browser in both themes; a new test computes the same contrast from the styles. e2e tests were not run.
<!-- SECTION:FINAL_SUMMARY:END -->
