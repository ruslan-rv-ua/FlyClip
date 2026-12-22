---
id: TASK-6
title: Налаштувати GitHub Release workflow та Scoop-маніфест
status: Done
assignee:
  - '@claude'
created_date: '2026-12-21T07:53:48Z'
updated_date: '2026-12-22T10:12:29Z'
field_updated_at:
  status: '2026-12-22T10:12:29.463Z'
  assignee: '2026-12-22T09:33:36.630Z'
  content: '2026-12-22T10:12:28.154Z'
labels:
  - release
  - scoop
  - packaging
milestone: m-0
dependencies:
  - TASK-3
  - TASK-4
  - TASK-5
  - TASK-7
  - TASK-9
  - TASK-11
  - TASK-12
documentation:
  - doc-1
  - doc-2
  - doc-3
decisions:
  - decision-6
modified_files:
  - .github/workflows/release.yml
  - .github/release-footer.md
  - .gitflow
  - .gitignore
  - CHANGELOG.md
  - README.md
  - README.uk.md
  - packaging/scoop/flyclip.json
  - server/main.go
  - server/winres/winres.json
  - server/winres/icon.png
  - server/winres_test.go
  - sandfly-plugin/flyclip_test.go
  - e2e/portability_test.go
priority: medium
type: chore
ordinal: 6000
workflow_history:
  - at: '2026-12-21T07:53:49Z'
    status: To Do
  - at: '2026-12-22T09:33:36Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T10:12:28Z'
    checked: {ac: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14]}
  - at: '2026-12-22T10:12:29Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
README вже радить встановлювати FlyClip командою `scoop install flyclip`, але жодного випуску ще немає, і в scoop-bucket програми теж немає. Ця задача доводить v0.1 до людей: налаштовує випуск на GitHub, випускає 0.1.0 і додає FlyClip у ruslan-rv-ua/scoop-bucket.

Зразки:
- шаблон examples/release-template.yml і маніфест bucket/pathmaster.json у ruslan-rv-ua/scoop-bucket;
- .github/workflows/release.yml, packaging/scoop/revisor.json і документ «Випуск релізу» (doc-18) у ruslan-rv-ua/revisor: перевірки готового exe, текст сторінки випуску з CHANGELOG, порядок пробного випуску й перший запис у bucket;
- .github/workflows/release.yml у ruslan-rv-ua/AudioCaptor: ручний запуск без публікації.

Репозиторій https://github.com/ruslan-rv-ua/FlyClip, ліцензія MIT. Збірка: -ldflags "-s -w -H windowsgui -X main.version=<version>".

Кожен публічний крок (push тегу, `git flow release finish`, зміна scoop-bucket) потребує окремого дозволу користувача. Задачі з v0.1.1 цей випуск не затримують.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Workflow .github/workflows/release.yml на тег v* звіряє тег із файлом VERSION, виконує go vet і go test, серед них тести плагіна на Lua 5.4 (без Lua запуск падає, а не пропускає їх), і лише після цього публікує FlyClip-v<version>-x64.exe, FlyClip-v<version>-x64.exe.sha256 (<hex64> *<ім'я>) та чистий flyclip.lua з порожніми IP і токеном
- [x] #2 Той самий workflow можна запустити вручну без публікації: він виконує ті самі перевірки та збірку й дає завантажити exe, але не створює ні тегу, ні випуску
- [x] #3 FlyClip.exe має значок із тим самим малюнком, що в треї, і відомості про програму (назва, опис, автор, версія); workflow не публікує exe, версія якого не збігається з тегом
- [x] #4 Текст сторінки випуску складається з розділу цієї версії в CHANGELOG.md і постійного блоку англійською: який файл для чого, як встановити через Scoop і що налаштований плагін видає сама програма; якщо розділу немає або він порожній, випуск не публікується
- [x] #5 Створено CHANGELOG.md у форматі Keep a Changelog 1.1.0 (з посиланням на Semantic Versioning): розділ [Unreleased] і розділ [0.1.0] з датою релізу та одним пунктом «Initial release», внизу — посилання порівняння версій на GitHub; лише зміни, помітні користувачам (без інструментів, тестів, CI чи збірки)
- [x] #6 У .gitflow для гілок release і hotfix записано tagprefix = v, і git flow release finish створює тег v0.1.0, а не 0.1.0
- [x] #7 Тест перевіряє, що версія в маніфесті sandfly-plugin/flyclip.lua збігається з файлом VERSION
- [x] #8 Створено packaging/scoop/flyclip.json із фрагментом #/FlyClip.exe, bin, shortcuts, persist: "data", checkver: "github", autoupdate через $url.sha256 і полем notes: воно нагадує закрити FlyClip перед scoop update і дає посилання на розділ README про брандмауер, без самої команди
- [x] #9 Обидва README пояснюють для встановлення через Scoop: дозвіл брандмауера для програми діє лише для однієї версії, тому потрібне правило для порту, а перед scoop update FlyClip треба закрити з трею
- [x] #10 Пробний випуск v0.1.0-rc.1 позначено pre-release; на його сторінці рівно 3 файли, .sha256 має правильний формат і хеш, flyclip.lua не містить IP чи токена, а програма показує версію 0.1.0-rc.1
- [x] #11 Копія маніфесту з версією та хешем rc.1 проходить scoop info і scoop install без помилок, FlyClip запускається з меню «Пуск», а data\ коректно монтується через Scoop persist
- [x] #12 У Backlog є короткий документ «Випуск релізу»: кроки по порядку, оновлення Scoop і місця, де легко помилитися
- [x] #13 Випущено 0.1.0: тег v0.1.0 стоїть у main, випуск на GitHub має ті самі 3 файли й позначку Latest
- [x] #14 FlyClip є в ruslan-rv-ua/scoop-bucket (bucket/flyclip.json і розділ у README), перевірка CI там пройшла, і scoop install flyclip встановлює 0.1.0
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Значок і відомості про програму: server/winres/icon.png (256 px, той самий малюнок, що в треї; тест порівнює їх) і winres.json; go generate ./server через go-winres (закріплена версія) створює .syso з версією зі змінної FLYCLIP_VERSION. Файл .syso не комітимо.
2. Тести плагіна: версія маніфесту = файл VERSION; зі змінною FLYCLIP_REQUIRE_LUA=1 відсутність Lua валить тест, а не пропускає його.
3. .github/workflows/release.yml: завдання build (лише читання): тег = VERSION, розділ CHANGELOG, Lua 5.4 із вихідного коду зі звіреним хешем, vet, test, збірка, перевірка відомостей exe і версії, яку показує запущена програма, .sha256, артефакт. Завдання publish (право запису) лише для push тегу. Ручний запуск виконує тільки build.
4. .github/release-footer.md: постійний блок сторінки випуску англійською.
5. .gitflow: tagprefix = v для release і hotfix, git flow config sync.
6. packaging/scoop/flyclip.json, CHANGELOG.md, обидва README, doc-2, документ «Випуск релізу».
7. Локально: vet, test, збірка, перевірка маніфесту; e2e перед тегом (з дозволу закрити запущений FlyClip).
8. З дозволу на кожен крок: злиття гілки, release/0.1.0, тег v0.1.0-rc.1, встановлення через Scoop, 0.1.0, запис у scoop-bucket.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Рішення, узгоджені з користувачем 2026-12-22:

- Задача завершується, коли випущено 0.1.0 і працює scoop install flyclip, а не після пробного випуску.
- Тести на GitHub запускаються лише перед випуском; окремого ci.yml немає.
- Щоб перевірити наступні версії до справжнього тегу, у workflow є ручний запуск без публікації.
- На rc.1 вручну перевіряємо лише встановлення через Scoop, запуск і папку data\. Обмін із телефоном і роботу з NVDA не перевіряємо: функції перевірено в попередніх задачах.
- Значок і відомості про програму додаємо в цій задачі, а не окремою.
- На сторінці випуску під розділом CHANGELOG є пояснення файлів: новачок може взяти чистий flyclip.lua і не зрозуміти, чому він не під'єднується.
- Підказку про брандмауер показує Scoop після встановлення, і те саме є в обох README.
- Порядок випуску записуємо коротким документом у Backlog, значно коротшим за doc-18 у Revisor.
- Ліцензії вбудованого чужого коду відкладено: DRAFT-9.

Що з'ясовано під час підготовки:

- Префікс тегу. У .gitflow немає tagprefix, тому git flow release finish 0.1.0 створив би тег 0.1.0. Workflow чекає на v*, тож випуск не запустився б, і жодної помилки не було б видно. Ключ tagprefix належить до спільних: його комітимо в .gitflow і застосовуємо через git flow config sync.
- Брандмауер і Scoop. Windows прив'язує дозвіл до шляху exe, а Scoop ставить кожну версію в нову папку, тож кожна версія потребує нового дозволу. Так само окреме правило отримала кожна папка в build\, з якої запускали FlyClip.
- Не перевірено: чи питатиме Windows про дозвіл, коли правило для порту 8765 уже є, і яке правило лишиться, якщо запит скасувати. З'ясувати під час встановлення rc.1 і за потреби уточнити підказку та README.
- Команди в полі notes немає навмисно. Scoop розбиває довгі рядки справжніми розривами (wraptext у lib/core.ps1), а New-NetFirewallRule, розірвана після -Action Allow, дозволила б усі вхідні з'єднання.
- Scoop не оновлює програму, доки вона працює (test_running_process у lib/install.ps1), а FlyClip постійно працює в треї.
- Хеш exe відомий лише після публікації. Тому packaging/scoop/flyclip.json лишається зразком із нулями замість хешу, як у Revisor, а для перевірки беремо його копію з даними rc.1. Excavator лише оновлює наявні маніфести, тож перший запис у scoop-bucket робимо вручну після 0.1.0.
- Ручний запуск GitHub дозволяє, лише коли файл workflow вже є в гілці за замовчуванням (main), тобто після 0.1.0. До того цю роль виконує rc.1.
- Тег rc.1 ставимо на гілці release/0.1.0. Workflow звіряє його з VERSION без суфікса, а в exe вписує повну версію 0.1.0-rc.1. Дату розділу [0.1.0] ставимо в день випуску.
- На образі windows-2025 немає Lua, і TestLuaBehaviorSuite там мовчки пропускається; стандартний Go на ньому 1.26, а go.mod вимагає 1.27. Локально тести плагіна йдуть на Lua 5.5, а SandFly використовує 5.4.
- Версію плагіна зараз вписано вручну і у flyclip.lua, і у flyclip_test.go.
- Наскрізні тести (go test -tags e2e) на GitHub не запускаємо, їх виконуємо на ПК перед тегом. На час цих тестів і перевірки rc.1 треба закрити запущену копію FlyClip: другий запуск лише відкриває її налаштування.

Пробний випуск v0.1.0-rc.1 (2026-12-22):
- Запуск Release 51027306213 успішний; на сторінці 3 файли, pre-release, хеш збігається, flyclip.lua чистий, exe і сторінка налаштувань показують 0.1.0-rc.1.
- Перші два відправлення тегу не запустили workflow (без помилок, runs = 0). Запуск з'явився після push гілки develop і повторного відправлення тегу. Точна причина невідома.
- Scoop: info та install без помилок, ярлик працює, data є junction на persist\flyclip\data, uninstall без --purge лишає дані.
- Брандмауер: коли правило для порту 8765 уже було, Windows під час першого запуску не питала про дозвіл, і правила для програми не з'явилося. Що лишається після скасування запиту, не перевірено: запиту не було.
- Наскрізний тест portability падав через застарілий перелік файлів (не знав про flyclip.log); тест виправлено.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
FlyClip 0.1.0 випущено: тег v0.1.0 у main, на сторінці GitHub 3 файли й позначка Latest. FlyClip додано в ruslan-rv-ua/scoop-bucket (коміт 6ef4166, CI пройшла), scoop install flyclip встановлює 0.1.0.

Перевірено:
- запуски Release для v0.1.0-rc.1 (51027306213) і v0.1.0 (51030203132) успішні, тести плагіна йшли на Lua 5.4.8;
- ручний запуск 51030283615: build успішний, publish пропущено, нового тегу й випуску немає, exe можна завантажити;
- хибний тег, відсутній чи порожній розділ CHANGELOG, відсутність Lua і різні версії плагіна та VERSION зупиняють перевірку (перевірено локально);
- go vet, go test і наскрізні тести пройшли перед тегом rc.1; потім змінилися лише README і Backlog;
- rc.1 встановлено через Scoop, запущено з меню «Пуск», data є junction; checkver з -ForceUpdate не змінює маніфест у bucket.

Не з'ясовано: чому перші два відправлення тегу rc.1 не запустили workflow; що лишається в брандмауері після скасування запиту (з правилом для порту запиту не було).
<!-- SECTION:FINAL_SUMMARY:END -->
