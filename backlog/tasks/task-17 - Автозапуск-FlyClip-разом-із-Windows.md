---
id: TASK-17
title: Автозапуск FlyClip разом із Windows
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-21T07:08:49Z'
updated_date: '2026-12-22T12:50:39Z'
field_updated_at:
  status: '2026-12-22T12:45:58.691Z'
  assignee: '2026-12-22T12:45:58.691Z'
  content: '2026-12-22T12:50:39.357Z'
labels:
  - server
  - windows
  - v0.2
milestone: m-1
dependencies:
  - TASK-20
decisions:
  - decision-6
modified_files:
  - server/autostart_windows.go
  - server/config.go
  - server/main.go
  - server/webui.go
  - server/web/index.html
  - server/web/app.js
  - server/locales/uk.json
  - server/locales/en.json
  - server/autostart_test.go
  - server/webui_autostart_test.go
  - e2e/autostart_test.go
  - e2e/e2e_test.go
  - README.md
  - README.uk.md
  - CHANGELOG.md
ordinal: 11500
workflow_history:
  - at: '2026-12-22T09:12:44Z'
    status: To Do
  - at: '2026-12-22T12:45:58Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T12:50:39Z'
    checked: {ac: [1, 2, 4, 5, 6, 7, 8, 9], dod: [1]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Додати опціональний перемикач у веб-інтерфейсі для додавання/видалення FlyClip.exe з автозапуску Windows (HKCU\Software\Microsoft\Windows\CurrentVersion\Run або папка Startup). Має бути вимкнено за замовчуванням (щоб не порушувати нульовий слід портабельності без згоди користувача). Команда автозапуску має передавати прапорець (наприклад, --silent), щоб не відкривати браузер при вході в Windows навіть при увімкненому open_ui_on_start. Важливо для Scoop: якщо застосунок встановлено через Scoop, шлях автозапуску має вказувати на стабільний ...\scoop\apps\flyclip\current\FlyClip.exe (або shim), а не на версійну папку, щоб не ламатися після scoop update.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 У налаштуваннях є прапорець «Запускати FlyClip разом із Windows»; спочатку він вимкнений, і доки його не ввімкнути, FlyClip нічого не записує у Windows
- [x] #2 Якщо прапорець вимкнути і зберегти, запис автозапуску зникає повністю
- [ ] #3 Під час входу у Windows браузер не відкривається, навіть якщо ввімкнено відкриття веб-інтерфейсу під час запуску
- [x] #4 Якщо FlyClip встановлено через Scoop, автозапуск працює й після оновлення: шлях веде до папки current, а не до версійної
- [x] #5 Якщо папку з FlyClip перенести, автозапуск не спрацює до першого запуску програми з нового місця; тоді вона сама виправляє шлях
- [x] #6 Якщо є дві копії FlyClip, одна не чіпає автозапуск іншої, доки користувач сам не ввімкне його в цій копії
- [x] #7 Прапорець показує справжній стан: якщо автозапуск вимкнено в «Диспетчері завдань», прапорець теж вимкнений
- [x] #8 Якщо Windows не дала змінити автозапуск, сторінка про це каже
- [x] #9 Усе працює без JavaScript; тексти є українською та англійською в server/locales; поведінку покрито тестами, які не лишають запису автозапуску на цьому комп'ютері
<!-- AC:END -->

## Definition of Done
<!-- DOD:BEGIN -->
- [x] #1 CHANGELOG.md оновлено: лише зміни, помітні користувачам (без інструментів, тестів, CI чи збірки)
- [ ] #2 Прапорець перевірено з NVDA
<!-- DOD:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. autostart_windows.go: запис у HKCU\Software\Microsoft\Windows\CurrentVersion\Run (значення FlyClip, команда "шлях" --silent). Стан читається з реєстру разом із позначкою Диспетчера завдань (Explorer\StartupApproved\Run). Вимкнення прибирає обидва значення.
2. Шлях: якщо поруч є папка current із тим самим файлом (Scoop), береться вона, а не версійна папка.
3. config.go: поле start_with_windows означає «автозапуск увімкнули в цій копії». Воно переїжджає разом із папкою data. Під час запуску шлях виправляється, лише якщо поле ввімкнене, запис у реєстрі є, а файлу за старим шляхом уже немає. На новому комп'ютері запису немає, тому FlyClip нічого не додає.
4. main.go: --silent не відкриває браузер ні під час запуску, ні коли програма вже працює.
5. webui.go, index.html, app.js, locales: прапорець у формі налаштувань; помилка Windows показується після збереження.
6. Тести: реєстр у тимчасовому ключі; e2e збирає FlyClip.exe з іншим ключем реєстру, тож справжній автозапуск не зачіпається.
7. README, README.uk, CHANGELOG, карта groma, перевірка в браузері.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Готово: прапорець, запис у реєстрі, --silent, виправлення шляху після перенесення, тести, README, CHANGELOG, doc-2, карта groma.
- Стан прапорця береться з реєстру Windows, а не з config.json. Поле start_with_windows потрібне лише для того, щоб після перенесення папки шлях виправляла саме та копія, де автозапуск увімкнули.
- Windows ігнорує команди автозапуску, довші за 260 символів: у такому разі сторінка каже, що шлях задовгий.
- Якщо видалити FlyClip, не вимкнувши прапорець, запис лишиться в реєстрі. README радить спершу вимкнути його.
- Якщо у Scoop вимкнено посилання current (no_junction), шлях буде версійним; цей випадок не підтримується окремо.
Перевірено: go vet, go test ./..., e2e зі справжнім FlyClip.exe (увімкнення, другий тихий запуск, перенесення папки, вимкнення) на окремому тимчасовому ключі реєстру; Scoop перевірено на імітації папок із junction; у браузері: прапорець, збереження з JavaScript і без нього, вимкнення в «Диспетчері завдань» (імітоване записом у реєстрі), показ помилки (імітованої).
Лишилося: справжній вхід у Windows (критерій 3) і NVDA. Копія для перевірки: build\FlyClip-task17\FlyClip.exe.
<!-- SECTION:NOTES:END -->
