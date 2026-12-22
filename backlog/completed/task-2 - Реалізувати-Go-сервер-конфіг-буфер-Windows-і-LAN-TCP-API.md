---
id: TASK-2
title: 'Реалізувати Go-сервер: конфіг, буфер Windows і LAN TCP API'
status: Done
assignee: []
created_date: '2026-12-21T07:08:46Z'
updated_date: '2026-12-21T09:31:53Z'
field_updated_at:
  status: '2026-12-21T09:31:53.815Z'
  labels: '2026-12-21T08:01:06.759Z'
  content: '2026-12-21T09:31:53.815Z'
labels:
  - server
  - go
  - api
milestone: m-0
dependencies:
  - TASK-1
documentation:
  - doc-2
decisions:
  - decision-2
  - decision-5
  - decision-6
priority: high
type: feature
ordinal: 2000
workflow_history:
  - at: '2026-12-21T07:08:47Z'
    status: To Do
  - at: '2026-12-21T09:26:46Z'
    from: To Do
    status: In Progress
  - at: '2026-12-21T09:30:20Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-21T09:31:53Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Реалізувати ядро Windows-сервера на Go: повністю портабельне завантаження й збереження data\config.json поруч із FlyClip.exe (шлях визначається через os.Executable(), без записів у %APPDATA% та реєстр), читання/запис UTF-8 тексту з буфера обміну Windows через Win32 API (без CGO) та LAN TCP-сервер на :<lanPort> із розпізнаванням перших байтів з'єднання (bufio.Reader.Peek): одноразові NDJSON-рядки (ping, get, set до \n із перевіркою непорожнього поля token та ізольованими readFrame/writeFrame під DRAFT-6) обробляються напряму, а вхідні HTTP-запити (GET / POST) делегуються опційному HTTP-обробнику тимчасового Wi-Fi спарювання (за замовчуванням 403 Forbidden).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 data\config.json генерується автоматично поруч із виконуваним файлом (через os.Executable()) з випадковим криптографічно стійким токеном, портами за замовчуванням та open_ui_on_start: false, повертає ознаку першого запуску і зберігається атомарно (сумісно зі Scoop persist junction)
- [x] #2 Програма не створює жодних файлів у %APPDATA%/%LOCALAPPDATA% та не пише в реєстр Windows
- [x] #3 Читання і запис UTF-8 тексту в буфер Windows працює через Win32 API без CGO і не падає на порожньому буфері або картинці
- [x] #4 LAN TCP-сервер на :<lanPort> обробляє одноразові NDJSON-запити (ping, get, set до \n) із таймаутом і лімітом розміру, перевіряє непорожній token (інакше unauthorized), а HTTP-запити (GET / POST) на тому ж порту передає підключеному HTTP-обробнику спарювання (або віддає 403 Forbidden, коли спарювання вимкнене)
- [x] #5 Написано unit-тести для конфігурації (портабельний шлях data\, валідація непорожнього токена) та мультиплексування LAN TCP-порту (NDJSON + HTTP fallback)
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. **Git-гілка (`git-flow-next`):**
   - Створити топік-гілку від `develop`: `git flow feature start task-2-go-server-core`.

2. **Структура файлів (`server/`, плоский `package main`, чистий stdlib без зовнішніх залежностей):**
   - `server/config.go` і `server/config_test.go` — портабельна конфігурація `data\config.json` і потокобезпечний `ConfigStore`.
   - `server/clipboard_windows.go` і `server/clipboard_test.go` — інтерфейс `Clipboard`, Win32 API (`user32.dll` / `kernel32.dll` через `syscall.NewLazyDLL`, без CGO) та UTF-16LE утиліти.
   - `server/lan.go` і `server/lan_test.go` — `LANServer` із мультиплексуванням `bufio.Reader.Peek` (NDJSON + опційний `http.Handler` / `403 Forbidden`) та ізольованими `readFrame` / `writeFrame` під `DRAFT-6`.
   - `server/main.go` — мінімальна headless-точка входу із graceful shutdown по `SIGINT`/`SIGTERM`.

3. **Конфігурація та `ConfigStore` (`server/config.go`):**
   - Поля `Config`:
     - `lan_port` (`8765`), `ui_port` (`8766`), `token` (32 hex-символи з 16 криптографічно стійких байтів через `crypto/rand`), `language` (`""`, автовизначення мови Windows у `TASK-3`), `open_ui_on_start` (`false`).
   - Портабельний шлях: `DefaultDataDir()` визначає директорію виконуваного файлу через `os.Executable()` і повертає `filepath.Join(filepath.Dir(exePath), "data")` — без жодних звернень до `%APPDATA%`, `%LOCALAPPDATA%` чи реєстру Windows.
   - `LoadOrCreateConfig(dataDir)` повертає `(Config, isFirstRun, error)`:
     - якщо `data\config.json` не існує — створює `data\`, генерує дефолтний конфіг із токеном, атомарно зберігає його й повертає `isFirstRun = true`;
     - якщо файл існує — парсить JSON і валідує (`strings.TrimSpace(token) != ""`, порти `1..65535`, `lan_port != ui_port`); при пошкодженому JSON або невалідних даних повертає помилку **без перезапису** існуючого файлу.
   - Атомарне збереження: тимчасовий файл `config-*.tmp` створюється **усередині** `data\` → запис відформатованого JSON (`MarshalIndent` + `\n`) → `Sync()` → `Close()` → `os.Rename` (сумісно зі Scoop `persist` junction).
   - Потокобезпечний `ConfigStore` (`sync.RWMutex`): `Get()`, `Token()`, `Update(fn)` — дає `LANServer` миттєво бачити оновлений токен без перезапуску процесу (seam для Web UI у `TASK-3`).

4. **Буфер обміну Windows (`server/clipboard_windows.go`):**
   - Інтерфейс `Clipboard` (`GetText() (string, error)`, `SetText(string) error`) для чистого мокування в unit-тестах `LANServer`.
   - `WindowsClipboard` через `syscall.NewLazyDLL("user32.dll")` і `kernel32.dll`: `sync.Mutex` + `runtime.LockOSThread()` на цикл `OpenClipboard(0)`…`CloseClipboard()` із короткими повторними спробами (до 10 × 15 мс) на випадок тимчасового блокування буфера іншим процесом або скрінрідером.
   - `GetText()`: якщо `CF_UNICODETEXT` недоступний (порожній буфер, картинка, файли) — повертає `"", nil` без помилок; інакше безпечно читає `[]uint16` у межах `GlobalSize` до першого NUL і декодує в UTF-8.
   - `SetText(text)`: викликає `EmptyClipboard()`; для `""` на цьому завершує (очищає буфер); для непорожнього тексту кодує UTF-8 → UTF-16LE + NUL (коректно обробляючи кирилицю й емодзі/сурогатні пари), виділяє `GMEM_MOVEABLE`, копіює дані й передає в `SetClipboardData` (із `GlobalFree` при збої).

5. **LAN TCP-сервер і мультиплексування (`server/lan.go`):**
   - `LANServer` із полями `Addr`, `TokenProvider`, `Clipboard`, опційним `HTTPHandler` (`nil` за замовчуванням), `ConnTimeout` (`5s`), `MaxFrameBytes` (`1 MiB`), плюс `Serve` / `ListenAndServe` / `Shutdown` (`sync.WaitGroup` для активних з'єднань).
   - На кожному з'єднанні встановлюється дедлайн 5 с, створюється `bufio.NewReader(conn)` і через `Peek` визначається гілка:
     - **HTTP-гілка** (`GET `, `POST ` та інші стандартні HTTP-методи `HEAD`/`PUT`/`DELETE`/`OPTIONS`/`PATCH`):
       - якщо `HTTPHandler == nil` → записує `HTTP/1.1 403 Forbidden` + `Connection: close` і закриває сокет;
       - якщо `HTTPHandler != nil` → загортає `(conn, br)` у `peekedConn` + одноразовий `net.Listener` і передає в мінімальний `http.Server` (вимкнений keep-alive, таймаути), що дає повну сумісність зі стандартним `net/http.Handler` у `TASK-3`.
     - **NDJSON-гілка** (`readFrame` через `io.LimitReader(br, maxBytes+1)` до `\n` і `writeFrame` із `\n`, ізольовані під `DRAFT-6`):
       - перевищення `1 MiB` → `{"ok":false,"error":"payload_too_large"}\n`;
       - битий JSON або порожній рядок → `{"ok":false,"error":"bad_request"}\n`;
       - порожній або невірний токен (`crypto/subtle.ConstantTimeCompare` проти `ConfigStore.Token()`) → `{"ok":false,"error":"unauthorized"}\n`;
       - `ping` → `{"ok":true}\n`;
       - `get` → `{"ok":true,"text":"<utf8>"}\n` (поле `"text":""` завжди присутнє для `get`);
       - `set` → якщо поле `"text"` відсутнє (`nil`) → `bad_request`; якщо `""` — очищає буфер; інакше записує UTF-8 → `{"ok":true}\n`;
       - збій Win32 буфера → `{"ok":false,"error":"clipboard_error"}\n`; невідома операція → `bad_request`; після відповіді з'єднання закривається.

6. **Headless-точка входу (`server/main.go`):**
   - Завантажує/створює `data\config.json` через `DefaultDataDir()`, логує версію, шлях до `data\`, ознаку першого запуску та LAN-порт (без токена й вмісту буфера), піднімає `LANServer` із `WindowsClipboard` і `HTTPHandler: nil`, коректно завершується по `SIGINT`/`SIGTERM`.

7. **Тестування та верифікація:**
   - `server/config_test.go`: автогенерація `data\config.json`, `isFirstRun`, 32-hex токен, атомарне збереження без залишкових `.tmp`, незмінність пошкодженого файлу при помилці, валідація токена й портів, потокобезпечний `ConfigStore`.
   - `server/clipboard_test.go`: завжди активні unit-тести UTF-16LE (ASCII, кирилиця, емодзі/сурогатні пари, порожній рядок, буфер без NUL, внутрішній NUL) + opt-in живий Win32-тест за `FLYCLIP_TEST_WIN32_CLIPBOARD=1`.
   - `server/lan_test.go`: `ping`, `get` (текст + порожній буфер), `set` (текст, `""`, відсутнє поле `text`), `unauthorized` + миттєве оновлення токена, `bad_request`, `payload_too_large`, `clipboard_error`, таймаут, HTTP `GET`/`POST` із `nil` (`403`) і кастомним `http.Handler`, паралельні клієнти та graceful shutdown.
   - Перевірка: `go test -race -v ./...`, `go vet ./...`, тестова збірка `go build -o FlyClip.exe ./server` (з видаленням тимчасового `.exe`), перевірка `git status` і позначення AC #1–#5 у `TASK-2`.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Реалізовано ядро Go-сервера на гілці feature/task-2-go-server-core без зовнішніх залежностей (CGO_ENABLED=0): server/config.go (портабельний data\config.json через os.Executable(), 32-hex токен із crypto/rand, атомарне збереження всередині data\, потокобезпечний ConfigStore), server/clipboard_windows.go (Win32 CF_UNICODETEXT через syscall.NewLazyDLL, LockOSThread + retry, безпечна обробка порожнього/нетекстового буфера), server/lan.go (LANServer із bufio.Reader.Peek для NDJSON + опційного http.Handler / 403 Forbidden, ізольовані readFrame/writeFrame під DRAFT-6, ліміт 1 МБ, таймаут 5 с, subtle.ConstantTimeCompare), server/main.go (headless-запуск із graceful shutdown) та unit-тести (config_test.go, clipboard_test.go, lan_test.go). Пройдено go vet ./..., go test -v ./..., go test -race ./... та CGO_ENABLED=0 go build ./server.

Також пройдено живий Win32-тест буфера обміну (FLYCLIP_TEST_WIN32_CLIPBOARD=1 TestWindowsClipboardLive).
<!-- SECTION:NOTES:END -->
