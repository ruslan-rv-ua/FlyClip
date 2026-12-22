---
id: TASK-12
title: 'Команда «Вставити з ПК»: отримати буфер ПК і одразу вставити в поле'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-21T07:08:49Z'
updated_date: '2026-12-22T08:33:26Z'
field_updated_at:
  status: '2026-12-22T08:33:26.105Z'
  assignee: '2026-12-21T20:05:44.150Z'
  labels: '2026-12-21T18:43:32.649Z'
  content: '2026-12-21T20:09:21.831Z'
labels:
  - sandfly
  - feature
  - lua
milestone: m-0
dependencies: []
references:
  - sandfly-plugin/flyclip.lua
  - server/plugin_personalize.go
  - sync-clipboard-over-lan
  - https://github.com/aaron-gh/SandFly/blob/master/docs/scripting.md
decisions:
  - decision-1
modified_files:
  - sandfly-plugin/flyclip.lua
  - sandfly-plugin/flyclip_test.go
  - sandfly-plugin/testdata/plugin_test.lua
  - server/locales/en.json
  - server/locales/uk.json
  - server/plugin_personalize.go
  - server/plugin_personalize_test.go
  - README.md
  - README.uk.md
priority: medium
type: feature
ordinal: 5750
workflow_history:
  - at: '2026-12-21T18:42:39Z'
    status: To Do
  - at: '2026-12-21T20:05:44Z'
    from: To Do
    status: In Progress
  - at: '2026-12-21T20:09:21Z'
    checked: {ac: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10]}
  - at: '2026-12-22T08:33:26Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Щоб вставити текст із ПК у поле на телефоні, зараз треба зробити два кроки: викликати «Отримати з ПК», а потім окремо вставити текст командою SandFly чи з меню. Для користувача читача екрана це зайві жести й зайва навігація. Потрібна окрема третя команда плагіна SandFly — «Вставити з ПК» (англійською «Paste from PC», id `paste_from_pc`), яка робить усе за один виклик: отримує поточний буфер ПК, кладе текст у буфер телефону і вставляє його в поле введення, де стоїть курсор.

Ніяких фонових дій: без автосинхронізації, без опитування сервера за таймером і без роботи у фоні. Обмін відбувається лише тоді, коли користувач сам викликає команду; режим onDemand лишається єдиним (decision-1). Наявні команди «Надіслати на ПК» і «Отримати з ПК» не змінюються.

Ухвалені рішення (опитування 2026-12-21):
- Спосіб вставки: `sf.clipboard.set(text)`, потім `sf.screen.inputFocused():perform('paste')`. Без обмеження довжини (на відміну від `sf.keys.type`, де ліміт 2000 символів), працює й у полях паролів, а текст лишається в буфері телефону, як після «Отримати з ПК». Потрібні нові дозволи плагіна `screen` (знайти поле з курсором) і `actions` (виконати над ним дію «Вставити»); після оновлення плагіна користувач має їх дозволити.
- Вставка виконується один раз, одразу після запису в буфер: без паузи й без повторних спроб.
- Немає елемента з фокусом введення, цей елемент не можна редагувати (`editable` = false, наприклад кнопка чи список після навігації клавіатурою) або відкритий екран SandFly (там скрипти не можуть діяти): текст однаково кладеться в буфер, озвучується «Отримано з ПК, поля введення немає». Над нередагованим елементом вставку не пробуємо.
- Вимкнено дозвіл `screen` або `actions` (SandFly кидає помилку «This script needs the … permission»): текст лишається в буфері, озвучується «Плагіну FlyClip потрібен дозвіл screen» або «Плагіну FlyClip потрібен дозвіл actions», у тому самому стилі, що й наявні повідомлення про дозволи clipboard і java.
- Поле є, але вставка не вдалася (поле лише для читання, застосунок відмовив): текст лишається в буфері, озвучується «Отримано з ПК, але вставити не вдалося».
- Успіх: озвучується «Вставлено з ПК»; сам текст плагін не читає. SandFly може сам прочитати вставлений текст, як після будь-якої зміни поля, — це прийнятно: не придушуємо й у README не згадуємо. Повідомлення плагіна йде звичайним `sf.message`, не перериваючи мовлення SandFly.
- Помилки мережі, токена, сервера й порожній буфер ПК: ті самі повідомлення, що й у «Отримати з ПК».
- Випуск: v0.1, перед TASK-6; версія плагіна лишається 0.1.0.
- Перевірка: лише автоматичні тести (Lua-тести плагіна й тест персоналізації), без перевірки на телефоні й без нових випадків у наскрізних тестах e2e.
- CHANGELOG: окремий запис не потрібен — команда входить у перший випуск 0.1.0, який TASK-6 опише пунктом «Initial release».
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 У flyclip.lua є третя команда paste_from_pc із заголовком «Paste from PC» / «Вставити з ПК» і маркером flyclip:i18n-cmd-paste-title; команди send_to_pc і get_from_pc поводяться як раніше
- [x] #2 Маніфест має дозволи screen і actions; onDemand = true, жодних таймерів чи фонової роботи
- [x] #3 Успіх: текст із ПК записано в буфер телефону, над полем з input focus і editable = true один раз, без паузи й повторних спроб, виконано perform('paste'), озвучено «Вставлено з ПК»
- [x] #4 Немає елемента з input focus, він має editable = false (perform не викликається) або inputFocused кидає помилку, не пов'язану з дозволом: текст у буфері телефону, озвучено «Отримано з ПК, поля введення немає»
- [x] #5 Вимкнено дозвіл screen або actions (помилка SandFly про дозвіл): текст у буфері телефону, озвучено «Плагіну FlyClip потрібен дозвіл screen» / «…дозвіл actions» (EN: «FlyClip requires the screen permission» / «…actions permission»)
- [x] #6 Вставка кидає помилку, не пов'язану з дозволом, або повертає false: текст у буфері телефону, озвучено «Отримано з ПК, але вставити не вдалося»
- [x] #7 Помилки мережі, токена, сервера й порожній буфер ПК озвучуються тими самими повідомленнями, що й у get_from_pc
- [x] #8 Персоналізація плагіна з Web UI і Wi-Fi спарювання перекладає назву нової команди (UK/EN)
- [x] #9 README.md і README.uk.md описують нову команду та дозволи screen і actions
- [x] #10 go test ./... проходить, Lua-тести покривають усі випадки вище; нових випадків у наскрізних тестах e2e немає
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Гілка: `git flow feature start task-12-paste-from-pc`.
2. `sandfly-plugin/flyclip.lua`:
   - у `manifest.commands` додати третю команду `paste_from_pc` з `overKeyboard = true` і заголовком `'Paste from PC', -- flyclip:i18n-cmd-paste-title`;
   - у `permissions` додати `screen` і `actions`, оновити коментар над ним;
   - у `TRANSLATIONS` (en і uk) додати фрази: `pasted` («Pasted from PC» / «Вставлено з ПК»), `received_no_field` («Received from PC, no text field» / «Отримано з ПК, поля введення немає»), `received_paste_failed` («Received from PC, but could not paste» / «Отримано з ПК, але вставити не вдалося»), `screen_permission` («FlyClip requires the screen permission» / «Плагіну FlyClip потрібен дозвіл screen»), `actions_permission` («FlyClip requires the actions permission» / «Плагіну FlyClip потрібен дозвіл actions»);
   - винести спільну частину `handle_get_from_pc` (конфіг, запит `get`, розбір відповіді, `sf.clipboard.set` з наявною обробкою помилок) в окрему функцію, яка повертає текст або ключ помилки; `handle_get_from_pc` поводиться як раніше;
   - новий `handle_paste_from_pc`: та сама функція, потім `pcall(sf.screen.inputFocused)`:
     - помилка, у тексті якої є `permission` → `screen_permission`; інша помилка (екран SandFly) → `received_no_field`;
     - `nil` або `field.editable ~= true` → `received_no_field`, `perform` не викликаємо;
     - інакше один раз `pcall(field.perform, field, 'paste')`, без `sf.sleep` і без повторів: помилка з `permission` → `actions_permission`; інша помилка або `false` → `received_paste_failed`; успіх → `pasted`;
     - журнал `log_verbose` у тому самому стилі, без вмісту тексту;
   - `sf.onCommand('paste_from_pc', ...)` через `run_exclusive`.
3. Сервер: ключ `plugin.manifest_cmd_paste_title` у `server/locales/en.json` («Paste from PC») і `server/locales/uk.json` («Вставити з ПК»); новий рядок маркера `-- flyclip:i18n-cmd-paste-title` у `server/plugin_personalize.go`.
4. Тести:
   - `sandfly-plugin/flyclip_test.go`: новий маркер у `TestManifestStaticContractAndMarkers`, перевірка команд і дозволів у маніфесті; паритет ключів перекладу підхопить нові фрази;
   - `sandfly-plugin/testdata/plugin_test.lua`: заглушки `sf.screen.inputFocused` і `item:perform`; випадки: успіх (текст у буфері, `perform('paste')` викликано рівно один раз, озвучено «Вставлено з ПК»), немає поля, `editable = false` (perform не викликано), `inputFocused` кидає помилку про дозвіл і будь-яку іншу, `perform` кидає помилку про дозвіл, іншу помилку або повертає `false`, порожній буфер ПК, `unauthorized`, мережева помилка, повторний виклик під час обміну (`busy`), обидві мови;
   - `server/plugin_personalize_test.go`: назва нової команди в UK і EN;
   - наскрізні тести e2e (`e2e/`) не розширюємо.
5. README.md і README.uk.md: нова команда в описі (рядок про onDemand), дозволи `screen` і `actions` у кроці встановлення, нова команда в кроці «призначте жести».
6. `go test ./...`, а потім `git flow feature finish` лише після підтвердження користувача.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Відомий ризик: одразу після `sf.clipboard.set` дія `perform('paste')` може вставити ще старий вміст буфера, бо система оновлює буфер не миттєво (SandFly для вставки з історії буфера робить повторні спроби, див. `PasteAttempts.kt`). Автоматичні тести цього не покажуть. Якщо на телефоні вставиться старий текст, допоможе коротке очікування (`sf.sleep`) між записом у буфер і вставкою.

Мінімальна версія API плагіна (7) достатня: `perform('paste')` є з першої версії, `sf.screen.inputFocused` — з версії 2.

Стандартний пункт Definition of Done про CHANGELOG свідомо не додано: команда входить у 0.1.0, який TASK-6 опише пунктом «Initial release».

Факти з коду SandFly (C:\dev\SandFly, перевірено 2026-12-21):
- `sf.screen.inputFocused` повертає `service.findFocus(FOCUS_INPUT)` (ScriptManager.kt, `inputFocusedNode`) — це будь-який елемент із фокусом введення, не обов'язково поле. Знімок елемента має поля `editable` і `focused` (NodeBridge.kt); SandFly сам для набору тексту перевіряє `isEditable` (`isTyping`).
- Вимкнений дозвіл: `requirePermission` кидає «This script needs the <key> permission…». На власних екранах SandFly дозволи screen і actions відмовляють іншим текстом: «Scripts can't use <key> on SandFly's own screens» (`REFUSED_IN_SANDFLY`), без слова permission.
- `sf.clipboard.set` синхронно викликає `copyToClipboard` (системний `setPrimaryClip`), тож буфер уже оновлено, коли скрипт іде далі. Повтори в `PasteAttempts.kt` потрібні SandFly лише тому, що меню історії буфера щойно закрилося і застосунок ще повертає собі фокус; у нашій команді цього немає, тому вставляємо один раз без паузи.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Додано третю команду плагіна SandFly paste_from_pc («Paste from PC» / «Вставити з ПК»): отримує буфер ПК, кладе текст у буфер телефону і один раз, без паузи й повторів, виконує perform('paste') над елементом з input focus, якщо в нього editable = true.

- flyclip.lua: команда з маркером flyclip:i18n-cmd-paste-title, дозволи screen і actions, п'ять нових фраз EN/UK; спільна функція fetch_pc_clipboard_to_phone винесена з handle_get_from_pc (ті самі повідомлення й журнали, тож get_from_pc не змінився); handle_paste_from_pc із порядком перевірок за планом.
- Сервер: ключ plugin.manifest_cmd_paste_title у en.json/uk.json і рядок маркера в plugin_personalize.go.
- Тести: plugin_test.lua (успіх, немає поля, editable = false, екран SandFly, дозволи screen/actions, помилка й false від perform, порожній буфер ПК, токен, сервер, мережа, тайм-аут, налаштування, java, clipboard, busy, журнали без тексту; обидві мови), flyclip_test.go, plugin_personalize_test.go. go test ./... проходить, Lua-набір справді виконується (lua 5.5 у PATH). e2e не змінено.
- README.md і README.uk.md: нова команда, дозволи screen і actions, крок призначення жестів.
- Карта Groma не змінена: плагін на ній не розкладено на частини, а протокол обміну з ПК той самий.

Ризик (без змін): на телефоні не перевірено; якщо вставиться старий вміст буфера, допоможе коротке sf.sleep між записом у буфер і вставкою.
<!-- SECTION:FINAL_SUMMARY:END -->
