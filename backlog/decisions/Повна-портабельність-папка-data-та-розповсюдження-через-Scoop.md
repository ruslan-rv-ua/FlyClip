---
updated_date: '2026-12-21T09:05:23Z'
id: decision-6
title: Повна портабельність (папка data\) та розповсюдження через Scoop
date: '2026-12-21T07:52:59Z'
status: accepted
---
## Context

<!-- SECTION:CONTEXT:BEGIN -->
Потрібно, щоб Windows-частина FlyClip була повністю портабельною (перенесення без слідів у реєстрі та %APPDATA%), зручно встановлювалась та оновлювалась через особистий Scoop-бакет https://github.com/ruslan-rv-ua/scoop-bucket, а користувачі могли легко отримати актуальну версію плагіна flyclip.lua.
<!-- SECTION:CONTEXT:END -->

## Decision

<!-- SECTION:DECISION:BEGIN -->
1. Повна портабельність: FlyClip.exe зберігає всі робочі дані (config.json) виключно у підпапці data\ поруч із виконуваним файлом (шлях визначається через os.Executable()), без записів у %APPDATA%, %LOCALAPPDATA% чи реєстр Windows за замовчуванням.
2. Один екземпляр: Win32 named mutex запобігає повторному запуску; другий запуск FlyClip.exe відкриває Web UI вже запущеного екземпляра у браузері (зручно відкривати налаштування з меню «Пуск» без пошуку іконки в треї).
3. Розповсюдження через Scoop (ruslan-rv-ua/scoop-bucket): один голий бінарник FlyClip-v<version>-x64.exe із сайдкаром .sha256 (<hex64> *<ім'я>), маніфест flyclip.json за зразком pathmaster.json (фрагмент #/FlyClip.exe, bin, shortcuts, persist: "data", checkver: "github", autoupdate через $url.sha256 для Excavator). Джерело версії — файл VERSION у корені. Репозиторій: https://github.com/ruslan-rv-ua/FlyClip, ліцензія MIT.
4. Плагін SandFly (flyclip.lua): чистий еталонний файл (із порожніми дефолтами IP і токена) публікується окремим асетом у GitHub Release і вбудовується у FlyClip.exe через //go:embed. Під час скачування з локального Web UI на ПК або через тимчасове 5-хвилинне Wi-Fi вікно на телефон сервер віддає персоналізовану копію файлу з попереджувальним коментарем у шапці та вже підставленими LAN IP, портом і токеном (Scoop-пакет лишається одним .exe).
<!-- SECTION:DECISION:END -->

## Consequences

<!-- SECTION:CONSEQUENCES:BEGIN -->
Повне перенесення програми копіюванням FlyClip.exe + data\; збереження конфігу й сертифікатів при scoop update та scoop uninstall (без --purge) через junction ~\scoop\persist\flyclip\data; автоматичне оновлення маніфесту в бакеті через Excavator без PAT; гарантований збіг версій сервера та вбудованого flyclip.lua; зручний доступ до налаштувань із клавіатури. Щоб //go:embed міг напряму вбудувати sandfly-plugin/flyclip.lua, go.mod розміщується у корені репозиторію. Єдине системне налаштування — правило Windows Defender Firewall для LAN-порту.
<!-- SECTION:CONSEQUENCES:END -->

## Alternatives

<!-- SECTION:ALTERNATIVES:BEGIN -->
Зберігання конфігу в %APPDATA% — відхилено через втрату портабельності; збереження config.json безпосередньо поруч із .exe без підпапки data\ — гірше поєднується зі Scoop persist для кількох файлів; пакування flyclip.lua другим файлом у Scoop-маніфесті (як у revisor.json) — зайве ускладнення порівняно з //go:embed + окремим асетом у GitHub Release.
<!-- SECTION:ALTERNATIVES:END -->

