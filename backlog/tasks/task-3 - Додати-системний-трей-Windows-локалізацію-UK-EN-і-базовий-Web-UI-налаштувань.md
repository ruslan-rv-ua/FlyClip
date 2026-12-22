---
id: TASK-3
title: >-
  Додати системний трей Windows, локалізацію (UK/EN) і базовий Web UI
  налаштувань
status: Done
assignee: []
created_date: '2026-12-21T07:08:47Z'
updated_date: '2026-12-21T11:50:31Z'
field_updated_at:
  status: '2026-12-21T11:50:31.970Z'
  labels: '2026-12-21T08:01:07.601Z'
  content: '2026-12-21T09:48:52.992Z'
labels:
  - server
  - web-ui
  - a11y
  - i18n
milestone: m-0
dependencies:
  - TASK-2
documentation:
  - doc-1
  - doc-2
decisions:
  - decision-3
  - decision-4
  - decision-6
priority: high
type: feature
ordinal: 3000
workflow_history:
  - at: '2026-12-21T07:08:47Z'
    status: To Do
  - at: '2026-12-21T09:42:22Z'
    from: To Do
    status: In Progress
  - at: '2026-12-21T09:48:52Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-21T11:50:31Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Додати іконку в системному треї Windows (меню: Відкрити налаштування, Вихід; збірка без консольного вікна -H windowsgui), захист від подвійного запуску через Win32 named mutex (повторний запуск відкриває Web UI активного екземпляра), розширювану локалізацію server/locales/*.json (en.json, uk.json) з автовизначенням мови Windows та вбудовану через //go:embed семантичну HTML-панель налаштувань виключно на http://127.0.0.1:<uiPort> (показ LAN IP, зміна порту, ручне задання або перегенерація токена, open_ui_on_start, вибір мови, ненав'язливі підказки безпеки для NVDA/JAWS/Narrator).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 FlyClip.exe запускається в системному треї без консольного вікна (-H windowsgui); при першому запуску автоматично відкриває Web UI, а надалі стартує тихо в треї, якщо не увімкнено open_ui_on_start
- [x] #2 Повторний запуск FlyClip.exe не створює дублікат (Win32 named mutex), а відкриває Web UI вже запущеного екземпляра у браузері
- [x] #3 Панель налаштувань Web UI прив'язана виключно до 127.0.0.1 і недоступна з мережі
- [x] #4 Можна змінити порт, задати власний непорожній токен (пароль/код) вручну або випадково перегенерувати його кнопкою, перемкнути open_ui_on_start і мову інтерфейсу (server/locales/*.json з автовизначенням мови Windows, fallback на en і unit-тестом повноти ключів)
- [x] #5 HTML є повністю доступним для NVDA/JAWS/Narrator (семантичні заголовки, label, aria-live) і містить ненав'язливі підказки безпеки: м'яке попередження (aria-live="polite") лише для коротких токенів (< 8 символів) та згорнуту пам'ятку <details> про роботу в довіреній домашній мережі у v0.1
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. **Git-гілка (`git-flow-next`):**
   - Створити топік-гілку від `develop`: `git flow feature start task-3-tray-i18n-webui`.

2. **Структура файлів (`server/`, плоский `package main`, чистий Go stdlib без зовнішніх залежностей, `CGO_ENABLED=0`):**
   - `server/locales/en.json` і `server/locales/uk.json` — словники локалізації з метаданими (`lang.name`) для динамічного виявлення мов.
   - `server/i18n.go`, `server/i18n_windows.go`, `server/i18n_test.go` — завантаження `//go:embed locales/*.json`, автовизначення мови Windows (`GetUserDefaultUILanguage` / `GetUserDefaultLocaleName`) із fallback на `en`, розв'язання `language: ""` як «Авто (мова Windows)», unit-тест повноти й симетричності ключів.
   - `server/netinfo.go`, `server/netinfo_test.go` — визначення основного вихідного LAN IPv4 (за таблицею маршрутизації ОС) і списку додаткових активних не-loopback IPv4-інтерфейсів.
   - `server/lan_manager.go`, `server/lan_manager_test.go` — обгортка над `LANServer` із гарячим перепідключенням `lan_port` (спочатку `net.Listen` на новому порту; при помилці старий сервер продовжує працювати, `config.json` не змінюється).
   - `server/webui.go`, `server/webui_test.go` та `server/web/index.html`, `server/web/style.css`, `server/web/app.js` (через `//go:embed web/*`) — семантичний локальний Web UI виключно на `127.0.0.1:<uiPort>`.
   - `server/single_instance_windows.go`, `server/single_instance_test.go` — захист від подвійного запуску через `CreateMutexW` (`Local\FlyClip_SingleInstance`), відкриття браузера через `ShellExecuteW`, Win32 `MessageBoxW` для критичних помилок запуску.
   - `server/tray_windows.go`, `server/tray_icon.go` — чистий Win32 системний трей (`Shell_NotifyIconW`, `NOTIFYICON_VERSION_4`, приховане вікно-обробник, вбудована/згенерована іконка, `TaskbarCreated`, динамічна перелокалізація меню й підказки).
   - `server/main.go` — інтеграція single-instance, i18n, `LANManager`, `WebUIServer`, `Tray`, першого запуску (`isFirstRun || open_ui_on_start`) та graceful shutdown.

3. **Один екземпляр і критичні помилки запуску (`-H windowsgui`):**
   - На старті захоплюється `CreateMutexW(Local\FlyClip_SingleInstance)`. Якщо `ERROR_ALREADY_EXISTS` — зчитується `ui_port` із `data\config.json` (fallback `8766`), відкривається `http://127.0.0.1:<uiPort>` через `ShellExecuteW` і процес завершується з кодом `0`.
   - Критичні помилки запуску (пошкоджений `data\config.json`, зайнятий `lan_port` або `ui_port`) показуються через нативний Win32 `MessageBoxW` (доступний для NVDA/JAWS/Narrator, локалізований, якщо словники завантажені) без створення лог-файлу, після чого процес завершується з ненульовим кодом.

4. **Системний трей Windows (`server/tray_windows.go`):**
   - `Shell_NotifyIconW` + `NOTIFYICON_VERSION_4` на окремому OS-потоці (`runtime.LockOSThread()`):
     - лівий клік або `Enter`/`Space` (`NIN_SELECT`, `NIN_KEYSELECT`, `WM_LBUTTONUP`) одразу відкриває Web UI;
     - правий клік або `AppsKey`/`Shift+F10` (`WM_CONTEXTMENU`, `WM_RBUTTONUP`) відкриває контекстне меню («Відкрити налаштування», «Вихід»);
     - обробка `TaskbarCreated` автоматично відновлює іконку після перезапуску `explorer.exe`;
     - зміна мови у Web UI миттєво оновлює підказку та тексти меню трею без перезапуску.
   - Кнопка «Вихід» є виключно в меню трею (не в Web UI).

5. **Розширювана локалізація (`server/locales/*.json`, `server/i18n.go`):**
   - `//go:embed locales/*.json` автоматично знаходить усі словники (`en.json`, `uk.json`) без хардкоду списку мов у Go/HTML.
   - `language: ""` у `data\config.json` означає «Авто (мова Windows)» і відображається окремим пунктом у `<select>` поруч із виявленими мовами; ручний вибір зберігає явний код (`"uk"`, `"en"`, …).
   - Fallback невідомої/відсутньої мови чи ключа — на `en`.
   - Unit-тест перевіряє ідентичність набору ключів у всіх `locales/*.json` відносно `en.json` та непорожність перекладів.

6. **Локальний Web UI (`http://127.0.0.1:<uiPort>`, `server/webui.go` + `server/web/*`):**
   - Сувора прив'язка `net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", cfg.UIPort))` + перевірка заголовка `Host` (`127.0.0.1:<port>` / `localhost:<port>`) та per-process CSRF-токен на всі `POST`-запити.
   - Офлайн семантичний HTML (`html/template`), чистий CSS (`color-scheme: light dark`, чіткий `:focus-visible`) і прогресивний vanilla JS:
     - відображення основного LAN IPv4 із кнопкою «Копіювати»; якщо є інші активні адаптери (Ethernet, VPN, WSL) — згорнутий `<details>` зі списком імен адаптерів і кнопками копіювання;
     - форма налаштувань: `lan_port` (із кнопкою копіювання; `ui_port` лишається в `config.json`), відкрите поле токена (`type="text"`, кнопка «Копіювати», кнопка «Перегенерувати токен», яка підставляє новий 32-hex токен у поле без миттєвого збереження та озвучує через `aria-live="polite"`, що для застосування треба натиснути «Зберегти»), чекбокс `open_ui_on_start`, `<select>` мови інтерфейсу, кнопка «Зберегти»;
     - збереження через `fetch` із fallback на звичайний `POST` (PRG): фокус не стрибає на початок сторінки, статус/помилки озвучуються через `aria-live="polite"`; перезавантаження сторінки лише при зміні мови;
     - ненав'язливі підказки безпеки для NVDA/JAWS/Narrator: м'яке неблокуюче попередження (`aria-live="polite"`) лише для коротких токенів (< 8 символів/рун) та згорнутий `<details>` із пам'яткою про довірену домашню мережу (профіль «Приватна мережа») і відсутність шифрування у `v0.1`.
   - Модульна структура шаблону й роутів готова до підключення секції `TASK-7` (скачування й Wi-Fi спарювання `flyclip.lua`) без кнопок-заглушок у `TASK-3`.

7. **Тестування та верифікація:**
   - Unit-тести: `i18n_test.go` (повнота ключів, динамічне виявлення, автовизначення + fallback), `netinfo_test.go`, `lan_manager_test.go` (гаряче перепідключення порту, відкат при зайнятому порту), `webui_test.go` (прив'язка `127.0.0.1`, Host/CSRF, рендер UK/EN, зміна порту/токена/`open_ui_on_start`/мови, збереження короткого токена, перегенерація токена, перевірка семантичної розмітки й `aria-live`/`<details>`), `single_instance_test.go` (Win32 mutex).
   - Перевірка: `go vet ./...`, `go test -race -v ./...`, `CGO_ENABLED=0 go build -ldflags "-s -w -H windowsgui" -o FlyClip.exe ./server` (із видаленням тимчасового `.exe`), оновлення AC #1–#5 у `TASK-3`.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Реалізовано на гілці feature/task-3-tray-i18n-webui на чистому Go stdlib (CGO_ENABLED=0, 0 зовнішніх залежностей): server/locales/{en,uk}.json + server/i18n.go + server/i18n_windows.go (//go:embed locales/*.json, динамічне виявлення мов, автовизначення мови Windows через GetUserPreferredUILanguages/GetUserDefaultLocaleName із fallback на en, language: "" як Авто, unit-тест повноти ключів), server/netinfo.go (основний LAN IPv4 + список додаткових адаптерів у <details>), server/lan_manager.go (атомарний hot-rebind lan_port із відкатом при зайнятому порту), server/webui.go + server/web/{index.html,style.css,app.js} (суворо 127.0.0.1, Host + CSRF захист, семантичний HTML для NVDA/JAWS/Narrator, fetch + PRG fallback, відкритий токен type="text", перегенерація без автозбереження, м'яке попередження aria-live="polite" для < 8 символів і згорнутий <details> безпеки), server/single_instance_windows.go (CreateMutexW Local\FlyClip_SingleInstance, ShellExecuteW, MessageBoxW для критичних помилок у -H windowsgui) та server/tray_windows.go + server/tray_icon.go (Shell_NotifyIconW NOTIFYICON_VERSION_4, лівий клік/Enter відкриває Web UI, правий клік/AppsKey відкриває динамічно локалізоване меню, TaskbarCreated). Пройдено go vet ./..., go test -race -v ./... та CGO_ENABLED=0 go build -ldflags "-s -w -H windowsgui" ./server.
<!-- SECTION:NOTES:END -->
