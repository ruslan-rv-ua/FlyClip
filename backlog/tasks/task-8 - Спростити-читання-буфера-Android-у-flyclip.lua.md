---
id: TASK-8
title: Спростити читання буфера Android у flyclip.lua
status: To Do
assignee: []
created_date: '2026-12-21T16:45:29Z'
updated_date: '2026-12-21T16:45:37Z'
field_updated_at:
  content: '2026-12-21T16:45:37.258Z'
labels:
  - sandfly
  - lua
milestone: m-0
dependencies: []
references:
  - https://github.com/aaron-gh/SandFly/issues/381
  - https://github.com/aaron-gh/SandFly/pull/494
  - >-
    https://github.com/aaron-gh/SandFly/blob/master/screenreader/src/main/java/io/github/aaron_gh/sandfly/screenreader/clipboard/ClipboardHistoryOverlay.kt
  - >-
    https://github.com/aaron-gh/LinDeck/blob/master/app/src/main/java/io/github/aaron_gh/lindeck/ClipboardActivity.java
  - sandfly-plugin/flyclip.lua
  - sandfly-plugin/testdata/plugin_test.lua
  - e2e/testdata/sandfly_bridge.lua
decisions:
  - decision-7
priority: medium
type: enhancement
ordinal: 5500
workflow_history:
  - at: '2026-12-21T16:45:30Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Перегляд decision-7 (2026-12-21) показав: сама ідея — коротке невидиме вікно TYPE_ACCESSIBILITY_OVERLAY, яке на мить бере віконний фокус, — правильна, і кращого способу без Shizuku немає. Цей самий прийом використовує й автор SandFly: ClipboardHistoryOverlay у SandFly і ClipboardActivity у LinDeck. Але дві частини поточної реалізації (read_clipboard_via_overlay_focus у sandfly-plugin/flyclip.lua) додають ризику.

1. Запасне читання з історії буфера SandFly (read_clipboard_history_fallback). Якщо вікно не вдалося показати або воно не отримало фокус, плагін мовчки надсилає на ПК найновіший запис ClipboardHistory. Без Shizuku туди не потрапляє те, що скопійовано кнопкою «Копіювати» в інших застосунках, а тексти, позначені як чутливі (паролі), пропускаються. Тож на ПК може піти старий текст, якого користувач не чекає. Перевірки заблокованого екрана теж немає, тож у гіршому разі запис з історії може піти на ПК і із заблокованого телефона (сам ClipboardHistoryOverlay на заблокованому екрані не відкривається). Схожий запасний шлях (ClipboardHistory.current) автор SandFly відхилив в issue #381. До того ж ClipboardHistory — внутрішній клас SandFly, який можуть перейменувати: пакети SandFly уже перейменовували 2026-12-02.

2. Перемикання на «повний» фокус. Якщо вікно отримало фокус, але буфер прочитався порожнім, або за 150 мс текст так і не прочитався, плагін через updateViewLayout прибирає FLAG_ALT_FOCUSABLE_IM і ставить SOFT_INPUT_STATE_ALWAYS_HIDDEN. За кодом AOSP (WindowState.canReceiveKeys) FLAG_ALT_FOCUSABLE_IM на віконний фокус не впливає, лише на взаємодію вікна з екранною клавіатурою. А ALWAYS_HIDDEN може сховати відкриту клавіатуру, поки користувач набирає текст (команди мають overKeyboard = true), — зокрема щоразу, коли буфер справді порожній. Доказів із пристрою, що перемикання колись було потрібне, немає: його додали в тому самому коміті, що й оверлей (1c63c32).

Невідомо, як часто фокус не вдається на реальних телефонах і прошивках виробників, тому перевірка на телефоні з тимчасовим журналом — частина задачі. Бажано перевірити й на телефоні іншого виробника.

Якщо зміняться лише деталі, decision-7 достатньо відредагувати. Нове рішення на заміну decision-7 (backlog decision supersede) потрібне, лише коли зміниться сама ідея, наприклад перехід на Shizuku або на офіційний sf.clipboard.get() після SandFly PR #494 (див. чернетку «Підлаштувати плагін під SandFly API 11 (PR #494)»).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 [вручну] На справжньому Android із SandFly і тимчасовим журналом (на якому кроці прийшов текст) перевірено «Надіслати на ПК»: текст із браузера, нотаток і месенджера — без клавіатури та з відкритою клавіатурою (клавіатура не ховається й не блимає, фокус SandFly лишається на місці), порожній буфер, заблокований екран (на ПК нічого не надсилається); результати записано в нотатки задачі
- [ ] #2 [авто] Запасне читання з ClipboardHistory прибрано: якщо невидиме вікно не вдалося показати або воно не отримало фокус, на ПК нічого не надсилається, а плагін озвучує окреме повідомлення UK/EN про те, що буфер не вдалося прочитати (а не що він порожній)
- [ ] #3 [авто] Перемикання з FLAG_ALT_FOCUSABLE_IM на повний фокус прибрано або лишено лише як запас після 150 мс без фокуса і без SOFT_INPUT_STATE_ALWAYS_HIDDEN; вибір записано відповіддю на питання задачі
- [ ] #4 [авто] Тести sandfly-plugin/testdata/plugin_test.lua і e2e/testdata/sandfly_bridge.lua оновлено під нову поведінку (немає фокуса — нічого не надсилається; справді порожній буфер; обраний варіант перемикання) і проходять
- [ ] #5 decision-7 оновлено: описано нове читання буфера, а в Alternatives — чому відмовилися від запасного читання з ClipboardHistory
<!-- AC:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-21T16:45:37Z by @claude

> Що зробити з перемиканням з FLAG_ALT_FOCUSABLE_IM на повний фокус: прибрати зовсім чи лишити лише як запас після 150 мс без фокуса (без SOFT_INPUT_STATE_ALWAYS_HIDDEN)? За кодом AOSP цей прапорець на фокус не впливає, тож перемикання, найімовірніше, зайве, але на прошивках виробників це не перевірено. Відповісти за результатами перевірки на телефоні з журналом.
<!-- SECTION:QUESTIONS:END -->
