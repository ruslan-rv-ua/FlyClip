---
id: TASK-35
title: 'Тести: одна імітація SandFly замість двох'
status: To Do
assignee: []
created_date: '2026-12-22T18:23:56Z'
updated_date: '2026-12-22T20:21:26Z'
field_updated_at:
  content: '2026-12-22T20:21:26.927Z'
labels:
  - testing
  - sandfly
  - lua
  - v0.2.1
milestone: m-4
dependencies:
  - TASK-33
  - TASK-34
references:
  - sandfly-plugin/testdata/plugin_test.lua
  - e2e/testdata/sandfly_bridge.lua
  - server/logger_test.go
priority: low
type: chore
workflow_history:
  - at: '2026-12-22T18:37:59Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
SandFly у тестах імітовано двічі: у sandfly-plugin/testdata/plugin_test.lua (тести плагіна) і в e2e/testdata/sandfly_bridge.lua (наскрізні тести зі справжнім FlyClip.exe). 203 із 325 змістовних рядків другої імітації повторюють першу, зокрема однакові 113 рядків JSON. Коли плагін бере від SandFly щось нове або SandFly змінює поведінку, правити доводиться обидві.

Тому варто мати одну спільну імітацію (JSON, маніфест, дозволені функції Lua, буфер обміну, вікно поверх екрана, класи Android), а кожен набір тестів додаватиме лише своє: уявний ПК і збої або зв'язок зі справжнім FlyClip.exe. Файл java_crypto.lua обидва набори вже беруть спільний.

На що зважити:
- помилка у спільній імітації сховається одразу в обох наборах, тож вона має бути не менш суворою, ніж обидві теперішні разом;
- частини різняться: sandfly_bridge.lua сам перевіряє вид і прапорці вікна поверх екрана, а plugin_test.lua вміє імітувати збої буфера й зв'язку.

Рішення користувача (2026-12-22): зробити у v0.2.1 останньою, щоб випуск на неї не чекав. Користувачі різниці не помітять.
Робити після TASK-33 і TASK-34.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Те, що імітує SandFly (JSON, маніфест, дозволені функції Lua, буфер обміну, вікно поверх екрана, класи Android), описано в одному файлі, і його беруть обидва набори тестів
- [ ] #2 У plugin_test.lua лишилися тільки тести, уявний ПК і збої, а в sandfly_bridge.lua тільки зв'язок зі справжнім FlyClip.exe
- [ ] #3 Жодної перевірки не втрачено: спільна імітація перевіряє все, що раніше перевіряла хоча б одна з двох
- [ ] #4 Тести плагіна й наскрізні тести проходять
- [ ] #5 TestLANAndPairingLogsNeverLeakClipboardTokenOrPIN не падає, коли випадковий номер порту містить цифри тестового PIN, і так само знаходить PIN у журналі, якщо він туди потрапить
<!-- AC:END -->

## Definition of Done
<!-- DOD:BEGIN -->
- [ ] #1 CHANGELOG.md оновлено: лише зміни, помітні користувачам (без інструментів, тестів, CI чи збірки)
<!-- DOD:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Додано 2026-12-22 за згодою користувача (знайдено під час TASK-33): TestLANAndPairingLogsNeverLeakClipboardTokenOrPIN у server/logger_test.go зрідка падає, приблизно 2–4 рази на 1500 запусків. Тест шукає цифри PIN у всьому журналі, а випадковий номер порту може їх містити, наприклад порт 54826 і PIN 4826. На роботу FlyClip це не впливає. Перевірку на витік PIN не послаблювати.
<!-- SECTION:NOTES:END -->
