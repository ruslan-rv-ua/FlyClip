---
id: TASK-10
title: Додати у Web UI кнопку «Довідка» з покроковими інструкціями в діалозі
status: Done
assignee:
  - '@claude'
created_date: '2026-12-21T17:44:13Z'
updated_date: '2026-12-22T11:51:02Z'
field_updated_at:
  status: '2026-12-22T11:51:02.687Z'
  assignee: '2026-12-22T11:42:36.596Z'
  labels: '2026-12-21T17:56:47.707Z'
  content: '2026-12-22T11:51:02.687Z'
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
modified_files:
  - server/web/index.html
  - server/web/app.js
  - server/web/style.css
  - server/webui.go
  - server/webui_test.go
  - server/i18n_test.go
  - server/locales/uk.json
  - server/locales/en.json
  - CHANGELOG.md
  - README.md
  - README.uk.md
priority: medium
type: feature
ordinal: 9500
workflow_history:
  - at: '2026-12-21T17:44:15Z'
    status: To Do
  - at: '2026-12-22T11:42:36Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T11:48:42Z'
    checked: {ac: [1, 2, 3, 4, 5, 6, 7], dod: [2]}
  - at: '2026-12-22T11:51:02Z'
    from: In Progress
    status: Done
    checked: {dod: [1]}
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
- [x] #1 У заголовку Web UI є кнопка «Довідка», яка відкриває модальний діалог довідки
- [x] #2 Діалог містить пронумеровані кроки з підзаголовками: що потрібно для роботи, отримання плагіна (спершу основний спосіб через файл на ПК, потім передача по Wi-Fi), перевірка передачі буфера, коли генерувати новий токен. Кроки починаються з плагіна, а не з налаштування адреси чи порту: до його передачі нічого налаштовувати не треба
- [x] #3 Діалог містить розділ «Якщо щось не працює» з відповідями на типові проблеми: ПК не знаходиться, як перевірити адресу й порт, брандмауер Windows блокує порт, PIN не приймається, телефон і ПК у різних мережах
- [x] #4 Фокус переходить у діалог, Escape і кнопка «Закрити» закривають його, після закриття фокус повертається на кнопку «Довідка»
- [x] #5 Без JavaScript або без підтримки <dialog> довідка показується на сторінці як звичайний розділ
- [x] #6 Усі тексти довідки є українською та англійською в server/locales і перевірені тестами локалізації
- [x] #7 Розділ «Якщо щось не працює» пояснює, чому плагін не підключається після нового токена, IP чи порту: його треба ще раз передати на телефон, а поля, колись змінені вручну в налаштуваннях плагіна в SandFly, переважають значення з нового файлу, тож їх треба скинути або виправити там
<!-- AC:END -->

## Definition of Done
<!-- DOD:BEGIN -->
- [x] #1 Довідку перевірено з NVDA: діалог оголошується, кроки доступні навігацією за заголовками
- [x] #2 CHANGELOG.md оновлено: лише зміни, помітні користувачам (без інструментів, тестів, CI чи збірки)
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

The help is rendered open at the end of the page. With showModal() available, app.js closes it, swaps the header link for the Help button and shows it as a modal; otherwise it stays a plain section and the link leads to it. The Close button is first in the dialog and gets the focus, so the text starts at the top; the title and the button stay visible while the text scrolls.

The two dialogs never stack: opening the Wi-Fi transfer closes the help first. If a transfer is already active when the page loads, only the transfer dialog opens.

The firewall command in the help uses the saved LAN port and follows it when the port is saved without a reload.

Names of SandFly screens and buttons were checked against SandFly's own English and Ukrainian translations on GitHub (2026-12-22). SandFly has no reset button for script fields: a value typed there stays until it is changed or the script is removed. So the help says to enter the correct values, or remove FlyClip and import it again (gestures must then be assigned again). README.md and README.uk.md still say to "reset" them in Settings; not changed here.

Checked in a browser on the running page with test data, with the keyboard: open with Enter and Space, focus on Close, Escape and Close, focus back on Help, scrolling, light and dark theme, 340 px wide, Ukrainian and English, without JavaScript, without showModal(), help opened while a transfer starts, page loaded during a transfer, the log page.
go vet ./... and go test ./... pass. The e2e tests were not run: they need the user's FlyClip closed. The NVDA check is left to the user.

Later, with the user's consent: README.md and README.uk.md no longer mention a reset. They now say to enter the new values, or to remove FlyClip in SandFly and import the file again.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The settings page has a Help button in the header. It opens a window with five steps, from getting the plugin onto the phone to when a new token is needed, and answers to common problems, in Ukrainian and English. Without JavaScript or <dialog> support the same help is a plain section of the page. README.md and README.uk.md no longer mention a reset that SandFly does not have.

Checked with unit tests, in a browser with the keyboard (both themes, narrow screen, active Wi-Fi transfer, no JavaScript, log page) and by the user with NVDA. The e2e tests were not run; run them before the 0.1.1 release.
<!-- SECTION:FINAL_SUMMARY:END -->
