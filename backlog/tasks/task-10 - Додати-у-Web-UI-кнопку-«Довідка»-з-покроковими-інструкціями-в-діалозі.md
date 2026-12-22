---
id: TASK-10
title: Додати у Web UI кнопку «Довідка» з покроковими інструкціями в діалозі
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-21T17:44:13Z'
updated_date: '2026-12-22T11:44:38Z'
field_updated_at:
  status: '2026-12-22T11:42:36.596Z'
  assignee: '2026-12-22T11:42:36.596Z'
  labels: '2026-12-21T17:56:47.707Z'
  content: '2026-12-22T11:44:38.116Z'
labels:
  - web-ui
  - docs
  - a11y
milestone: m-2
dependencies:
  - TASK-15
  - TASK-16
references:
  - server/web/index.html
  - server/web/app.js
  - server/locales/uk.json
  - server/locales/en.json
priority: medium
type: feature
ordinal: 9500
workflow_history:
  - at: '2026-12-21T17:44:15Z'
    status: To Do
  - at: '2026-12-22T11:42:36Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Web UI має кілька розділів (стан, налаштування, підключення плагіна по Wi-Fi, безпека), і новачкові не одразу зрозуміло, з чого почати й що робити, коли зв'язок не встановлюється. Інструкції зараз є лише в README.md, який користувач на сторінці не бачить.

Потрібна кнопка «Довідка» в заголовку сторінки, яка відкриває модальний діалог із покроковими інструкціями та розділом «Якщо щось не працює». Діалог має поводитися так само, як уже перевірений з NVDA діалог Wi-Fi передачі плагіна (TASK-9): фокус переходить у діалог, Escape закриває, після закриття фокус повертається на кнопку; без JavaScript або без підтримки <dialog> вміст показується на місці, як звичайний розділ.

Пункт «Довідка» в меню трею свідомо не додаємо: трей уже відкриває Web UI, а там довідка за один клік. Підказки біля полів і підказка при першому запуску — окремо, не в цьому завданні.

Якщо пізніше зміниться спосіб підключення (наприклад, чернетка «QR-код у Web UI»), тексти довідки треба оновити разом із нею.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 У заголовку Web UI є кнопка «Довідка», яка відкриває модальний діалог довідки
- [ ] #2 Діалог містить пронумеровані кроки з підзаголовками: що потрібно для роботи, отримання плагіна (спершу основний спосіб через файл на ПК, потім передача по Wi-Fi), перевірка передачі буфера, коли генерувати новий токен. Кроки починаються з плагіна, а не з налаштування адреси чи порту: до його передачі нічого налаштовувати не треба
- [ ] #3 Діалог містить розділ «Якщо щось не працює» з відповідями на типові проблеми: ПК не знаходиться, як перевірити адресу й порт, брандмауер Windows блокує порт, PIN не приймається, телефон і ПК у різних мережах
- [ ] #4 Фокус переходить у діалог, Escape і кнопка «Закрити» закривають його, після закриття фокус повертається на кнопку «Довідка»
- [ ] #5 Без JavaScript або без підтримки <dialog> довідка показується на сторінці як звичайний розділ
- [ ] #6 Усі тексти довідки є українською та англійською в server/locales і перевірені тестами локалізації
- [ ] #7 Розділ «Якщо щось не працює» пояснює, чому плагін не підключається після нового токена, IP чи порту: його треба ще раз передати на телефон, а поля, колись змінені вручну в налаштуваннях плагіна в SandFly, переважають значення з нового файлу, тож їх треба скинути або виправити там
<!-- AC:END -->

## Definition of Done
<!-- DOD:BEGIN -->
- [ ] #1 Довідку перевірено з NVDA: діалог оголошується, кроки доступні навігацією за заголовками
- [ ] #2 CHANGELOG.md оновлено: лише зміни, помітні користувачам (без інструментів, тестів, CI чи збірки)
<!-- DOD:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. index.html: a Help button in the page header and a <dialog> with the help at the end of <main>. The dialog is rendered open, so without JavaScript or <dialog> support it is a plain section on the page, reached by a link in the header.
2. app.js: when showModal is available, close the in-place help, swap the link for the button and open the help as a modal. The Close button comes first in the dialog and gets the focus. Opening the Wi-Fi transfer dialog closes the help first.
3. webui.go: the help is a list of blocks built from locale keys; texts in uk.json and en.json. Button names are checked by a test against the names on the page, in the plugin and (by hand) in SandFly's own translation.
4. style.css: a card in place, a scrollable window with a sticky header as a modal.
5. Tests, CHANGELOG, browser check with test data (keyboard, both themes, narrow screen, transfer already active, log page), NVDA steps for the user.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Довідка має згадати QR-код у діалозі передачі плагіна по Wi-Fi (TASK-13): його можна відсканувати камерою телефона, і сторінка відкриється з уже підставленим 4-значним кодом. Для програм читання екрана головним способом лишаються адреса IP:порт і код.
<!-- SECTION:NOTES:END -->
