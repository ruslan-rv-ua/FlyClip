---
id: TASK-11
title: >-
  Додати журнал роботи: файл у data\, прапорець детального журналу, перегляд у
  Web UI і з трею
status: Done
assignee:
  - '@antigravity'
created_date: '2026-12-21T16:55:23Z'
updated_date: '2026-12-21T18:25:26Z'
field_updated_at:
  status: '2026-12-21T18:25:26.750Z'
  assignee: '2026-12-21T18:02:33.302Z'
  labels: '2026-12-21T17:52:31.638Z'
  content: '2026-12-21T18:25:26.750Z'
labels:
  - logging
  - server
  - web-ui
  - a11y
  - i18n
  - sandfly
milestone: m-0
dependencies:
  - TASK-3
  - TASK-4
  - TASK-7
  - TASK-9
references:
  - app-lifecycle
  - config-store
  - lan-server
  - pairing
  - plugin-personalize
  - system-tray
  - webui-server
  - webui-client
  - localizer
  - server/web/index.html
  - server/locales/uk.json
  - server/locales/en.json
  - sandfly-plugin/flyclip.lua
  - logger
documentation:
  - doc-1
  - doc-2
decisions:
  - decision-3
  - decision-4
  - decision-6
modified_files:
  - server/logger.go
  - server/config.go
  - server/lan.go
  - server/lan_manager.go
  - server/pairing.go
  - server/main.go
  - server/logger_test.go
  - server/config_test.go
  - server/single_instance_windows.go
  - server/plugin_personalize.go
  - server/locales/uk.json
  - server/locales/en.json
  - server/web/log.html
  - server/web/index.html
  - server/web/style.css
  - server/web/app.js
  - server/webui.go
  - server/webui_test.go
  - server/tray_windows.go
  - server/tray_test.go
  - server/plugin_personalize_test.go
  - sandfly-plugin/flyclip.lua
  - sandfly-plugin/flyclip_test.go
  - sandfly-plugin/testdata/plugin_test.lua
  - e2e/testdata/sandfly_bridge.lua
  - README.uk.md
  - README.md
  - backlog/docs/Огляд-проєкту-та-вимоги.md
  - backlog/docs/Архітектура-та-протокол-обміну.md
  - groma/systems/flyclip/containers/server/components/logger.md
priority: medium
type: feature
ordinal: 5400
workflow_history:
  - at: '2026-12-21T17:51:37Z'
    status: To Do
  - at: '2026-12-21T18:02:33Z'
    from: To Do
    status: In Progress
  - at: '2026-12-21T18:17:28Z'
    checked: {ac: [1, 2, 3, 4, 5, 6, 7, 8]}
  - at: '2026-12-21T18:25:26Z'
    from: In Progress
    status: Done
    checked: {dod: [1]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Зараз FlyClip на Windows взагалі не веде журналу роботи: помилки запуску видно лише в модальних діалогових вікнах, збої мережі чи буфера обміну під час роботи в треї не лишають на ПК жодних слідів, а плагін `flyclip.lua` пише тільки попередження (`sf.log.warn`) у журнал SandFly. Коли синхронізація або старт ламається (зайнятий порт, блокування брандмауером, невірний токен, зіпсований `config.json`, аварійне завершення), з'ясувати причину без журналу складно.

Основним джерелом правди має бути портабельний файл `data\flyclip.log` поруч із `config.json` (`decision-6`, зберігається через Scoop `persist: "data"`), бо журнал найпотрібніший саме тоді, коли Web UI недоступний або сервер не зміг запуститися. Щоб файл не розростався безмежно, його розмір обмежується кількома сотнями КБ із ротацією попереднього файлу в `data\flyclip.log.old`.

Замість вибору рівнів логування додається один прапорець у налаштуваннях «Детальний журнал (для діагностики)» (вимкнений за замовчуванням): помилки й попередження пишуться завжди, а прапорець вмикається лише на час пошуку проблеми. Під час персоналізації `flyclip.lua` сервер також вписує стан цього прапорця в плагін, щоб після повторного завантаження плагіна він писав докладні діагностичні кроки і в журнал SandFly.

Сторінка перегляду журналу у Web UI (`127.0.0.1`, `decision-3`) доповнює файл для швидкої перевірки з браузера, має бути повністю доступною для скрінрідерів (NVDA, JAWS, Narrator) і працювати без JavaScript, а пункт меню трею «Відкрити журнал» дозволяє відкрити файл напряму, коли Web UI не відкривається.

Обмеження приватності: ні на ПК, ні в плагіні до журналу ніколи не записуються вміст буфера обміну, токен доступу або PIN-код Wi-Fi передачі — лише тип операції чи даних, результат і розмір у байтах.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Сервер веде портабельний журнал у data\flyclip.log поруч із config.json: помилки й попередження (зокрема збої старту після визначення папки data\, читання config.json, зайнятий порт, помилки буфера обміну та мережі) записуються завжди, а при перевищенні ліміту розміру файл ротується у data\flyclip.log.old
- [x] #2 У data\config.json і формі налаштувань Web UI є прапорець «Детальний журнал (для діагностики)» (вимкнений за замовчуванням), який без перезапуску вмикає запис докладних подій: підключення, адреса клієнта, операція, результат перевірки токена чи PIN-коду та розмір даних у байтах
- [x] #3 Журнал на ПК і в flyclip.lua за жодних умов (ні у звичайному, ні в детальному режимі, ні при помилках розбору запитів) не містить вмісту буфера обміну, токена доступу або PIN-коду Wi-Fi передачі
- [x] #4 У локальному Web UI (лише 127.0.0.1) є посилання та доступна для скрінрідерів сторінка журналу, яка працює і без JavaScript: показує останні 200–500 рядків (новіші зверху), має фільтр «Лише помилки», кнопки «Копіювати» та «Відкрити папку з журналом»
- [x] #5 У контекстному меню системного трею Windows є пункт «Відкрити журнал», який відкриває data\flyclip.log стандартною програмою Windows (створюючи файл, якщо його ще немає)
- [x] #6 Під час персоналізації flyclip.lua (скачування на ПК і передача по Wi-Fi) сервер вписує поточний стан прапорця детального журналу (у чистому релізному шаблоні — вимкнено), і при увімкненому прапорці плагін пише докладні кроки виконання в журнал SandFly
- [x] #7 Усі нові рядки інтерфейсу (налаштування, сторінка журналу, меню трею) додані українською та англійською в server/locales/uk.json і server/locales/en.json, а журнал і діагностичний режим описані в README.uk.md та README.md
- [x] #8 Автоматичні тести покривають запис і ротацію flyclip.log, відсутність вмісту буфера/токена/PIN у записах, сторінку журналу у Web UI, персоналізацію та детальний режим у flyclip.lua; go vet ./... і go test ./... проходять
<!-- AC:END -->

## Definition of Done
<!-- DOD:BEGIN -->
- [x] #1 Прапорець у налаштуваннях, сторінку журналу у Web UI та пункт «Відкрити журнал» у меню трею перевірено вручну з NVDA
<!-- DOD:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. server/logger.go + server/logger_test.go: потокобезпечний ActivityLogger для data\flyclip.log із ротацією за розміром (256 КБ) у data\flyclip.log.old без постійно утримуваного дескриптора файлу (щоб os.Rename і зовнішні редактори на Windows працювали без блокувань), рівнями [ERROR]/[WARN] (пишуться завжди) та [INFO] (пишеться коли увімкнено VerboseLog, плюс фіксація самого перемикання), методом EnsureFile() для трею та ReadEntries(maxLines, errorsOnly) (до 300 останніх записів із flyclip.log та flyclip.log.old за потреби, новіші зверху).
2. server/config.go + server/config_test.go: додати поле VerboseLog bool (`json:"verbose_log"`, дефолт false) у Config.
3. server/main.go, server/lan.go, server/lan_manager.go, server/pairing.go (+ тести): ініціалізувати ActivityLogger одразу після DefaultDataDir() (щоб логувати збої читання config.json, зайнятий порт, помилки старту та panic recovery), підключити логування подій LAN TCP API (ping/get/set, помилки буфера, невірний токен, пошкоджені/завеликі кадри без витоку тексту й токена) та Wi-Fi передачі плагіна (старт/закриття сесії, невірний PIN/блокування без запису самого PIN, успішне скачування й розмір).
4. server/webui.go, server/web/index.html, server/web/log.html, server/web/app.js, server/web/style.css, server/locales/{uk,en}.json (+ server/webui_test.go, server/i18n_test.go): додати прапорець «Детальний журнал (для діагностики)» у налаштування, посилання на журнал у шапці сторінки (виправивши aria-hidden на meta-bar), доступну сторінку GET /log (?errors=1) на 300 рядків (новіші зверху) із прапорцем «Лише помилки», кнопками «Оновити», «Копіювати» і «Відкрити папку з журналом» (POST /log/open-folder із CSRF та ін'єкцією OpenFolder для безвіконних тестів), а також JSON-ендпоінт GET /api/log для оновлення фільтра без втрати фокуса скрінрідера.
5. server/single_instance_windows.go, server/tray_windows.go, server/main.go (+ server/tray_test.go): додати OpenLocalPath (ShellExecuteW із запасним відкриттям .log через notepad.exe при SE_ERR_NOASSOC) і пункт контекстного меню трею «Відкрити журнал», що викликає logger.EnsureFile() і відкриває data\flyclip.log.
6. server/plugin_personalize.go, sandfly-plugin/flyclip.lua (+ server/plugin_personalize_test.go, sandfly-plugin/flyclip_test.go, sandfly-plugin/testdata/plugin_test.lua, e2e/testdata/sandfly_bridge.lua): додати маркер `local VERBOSE_LOG = false -- flyclip:verbose-log` і функцію log_verbose(...) у flyclip.lua (пише кроки читання буфера й TCP-обміну з розмірами в байтах у sf.log без тексту буфера та токена), підставляти VerboseLog під час персоналізації плагіна.
7. README.uk.md, README.md, doc-1, doc-2: описати журнал data\flyclip.log, прапорець детального журналу, перегляд у Web UI і з меню трею; прогнати go vet ./..., go test ./... і тестову збірку FlyClip.exe.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Реалізовано ActivityLogger (data\flyclip.log + ротація flyclip.log.old), поле verbose_log у Config та логування LAN/Pairing/Startup без витоку секретів.

Додано прапорець verbose_log у Web UI, сторінку GET /log (?errors=1), GET /api/log, POST /log/open-folder, локалізацію UK/EN та автотести.

Додано пункт «Відкрити журнал» у системний трей Windows та Win32 unit-тест меню трею.

Додано персоналізацію маркера -- flyclip:verbose-log та log_verbose(...) у sandfly-plugin/flyclip.lua разом із Lua 5.4 автотестами приватності.

Оновлено README.uk.md, README.md, doc-1 і doc-2; зібрано тестовий бінарник build\FlyClip-0.1.0-task11\FlyClip.exe.

Перевірено у вбудованому браузері на окремому тестовому сервері (127.0.0.1:18766): збереження verbose_log без перезапуску, перегляд /log, фільтр «Лише помилки» зі збереженням клавіатурного фокуса на прапорці та озвученням кількості в #log-summary-region, кнопки «Копіювати» і «Відкрити папку з журналом»; виправлено висоту .checkbox-card у стовпчику .form-options та cursor: text на #log-output. Очікується ручна перевірка DoD #1 із NVDA на збірці build\FlyClip-0.1.0-task11\FlyClip.exe.

Користувач перевірив прапорець у налаштуваннях, сторінку журналу у Web UI та пункт «Відкрити журнал» у меню трею з NVDA на збірці 0.1.0-task11 (відповідь: «Все добре»). Відмічено DoD #1.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Додано портабельний журнал роботи FlyClip у `data\flyclip.log` (із ротацією за розміром 256 КБ у `data\flyclip.log.old`), прапорець «Детальний журнал (для діагностики)» у налаштуваннях, сторінку перегляду журналу `/log` у локальному Web UI (`127.0.0.1`), пункт меню трею «Відкрити журнал» та персоналізацію детального режиму логування для плагіна `flyclip.lua`. Причина: раніше на Windows не залишалося жодних слідів збоїв запуску, зайнятих портів, помилок буфера обміну чи відхилених LAN-запитів, коли синхронізація не працювала.

Помилки (`[ERROR]`) і попередження (`[WARN]`) пишуться у `data\flyclip.log` завжди (включно зі збоями старту після визначення папки `data\`), без постійно утримуваного дескриптора файлу. Прапорець `verbose_log` без перезапуску вмикає діагностичні записи `[INFO]` (підключення, клієнт, операція, результат перевірки токена чи PIN-коду, розмір даних у байтах), а під час персоналізації `flyclip.lua` виставляє `local VERBOSE_LOG = true` (у чистому релізному шаблоні — `false`), щоб плагін писав кроки виконання в журнал SandFly. Ні на ПК, ні в плагіні до журналу ніколи не потрапляють вміст буфера обміну, токен доступу або PIN-код Wi-Fi передачі. Сторінка `GET /log` працює і без JavaScript, показує до 300 останніх рядків новішими зверху, має фільтр «Лише помилки» (зі збереженням фокуса на прапорці та озвученням кількості в `#log-summary-region`), кнопки «Оновити», «Копіювати» та «Відкрити папку з журналом».

Перевірка: `go vet ./...`, `go test -count=1 ./...` (Go unit-тести ротації й приватності, Web UI тести, Win32-тест меню трею та поведінкові тести Lua 5.4), тестова збірка `0.1.0-task11`; перевірка всіх сценаріїв `/` і `/log` у вбудованому браузері на окремому тестовому сервері; користувач перевірив прапорець у налаштуваннях, сторінку журналу та пункт меню трею з NVDA («Все добре»).

Ризики та подальші кроки: JAWS і Narrator окремо вручну не перевірялися; створений детальний журнал на ПК та в `flyclip.lua` можна одразу використати під час перевірки читання буфера на реальних Android-пристроях у `TASK-8`.
<!-- SECTION:FINAL_SUMMARY:END -->
