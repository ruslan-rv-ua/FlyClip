---
updated_date: '2026-12-21T08:30:31Z'
title: >-
  Транспорт у LAN: простий TCP + JSON-рядок (NDJSON) у v0.1 із плавним переходом
  на AES-256-GCM
id: decision-5
date: '2026-12-21T07:08:17Z'
status: accepted
---
## Context

<!-- SECTION:CONTEXT:BEGIN -->
Перевірка документації та початкового коду SandFly (ScriptFetch.kt, AndroidManifest.xml, build.gradle з targetSdk = 36, включно з API v10) показала:
1. Вбудований sf.fetch приймає лише https:// із системними CA-сертифікатами Android.
2. Стандартний Java HttpURLConnection для http:// блокується політикою cleartext traffic в Android 9+.
3. Водночас звичайний транспортний TCP-сокет (java.net.Socket через дозвіл java / LuaJava) не підпадає під блокування cleartext.
Оскільки локальний Web UI на Windows працює на окремому порту 127.0.0.1, до LAN-порту підключається виключно плагін flyclip.lua у режимі onDemand = true, а користувач уже вводить спільний секретний токен — у LAN не потрібні ні X.509/TLS-сертифікати з TOFU-відбитками, ні постійне з'єднання WebSocket, ні емуляція HTTP/1.1 поверх сирого сокета.
<!-- SECTION:CONTEXT:END -->

## Decision

<!-- SECTION:DECISION:BEGIN -->
Для MVP v0.1 використати прямий одноразовий TCP-сокет (net.Listen("tcp") у Go ↔ java.net.Socket у LuaJava) з обміном одним UTF-8 JSON-рядком до символу \n (NDJSON):
- Запит клієнта: {"op":"ping"|"get"|"set","token":"<token>","text":"<utf8>"}\n
- Відповідь сервера: {"ok":true,"text":"<utf8>"}\n або {"ok":false,"error":"unauthorized"|"bad_request"}\n, після чого з'єднання одразу закривається.
Читання й запис рядка виділяються в ізольовані функції обміну фреймом, щоб у v0.2 (DRAFT-6) додати симетричне шифрування AES-256-GCM із ключем SHA-256(token) (префікс FC2:<base64>\n) без змін у конфігурації чи інтерфейсі користувача.
<!-- SECTION:DECISION:END -->

## Consequences

<!-- SECTION:CONSEQUENCES:BEGIN -->
Плюси: мінімум коду для v0.1 (~20 рядків транспорту в Go та в Lua), просте налагодження під час перших живих тестів Windows ↔ SandFly, повна відсутність сертифікатів (cert.pem/key.pem), TrustManager/java.proxy, TOFU-відбитків та ручного парсингу HTTP-заголовків у Lua. Плагін працює суворо onDemand = true (0% споживання пам'яті й батареї у фоні).
Обмеження v0.1: текст буфера і токен передаються у локальному Wi-Fi відкритим текстом (розраховано на довірену домашню мережу). Повне шифрування трафіку на спільному токені винесено в DRAFT-6 для v0.2 і потребуватиме заміни лише функції пакування фрейму.
<!-- SECTION:CONSEQUENCES:END -->

## Alternatives

<!-- SECTION:ALTERNATIVES:BEGIN -->
- HTTPS із самопідписаним X.509 TLS-сертифікатом + TrustManager/HostnameVerifier (java.proxy) + перевірка TOFU-відбитка — відхилено як зайве ускладнення за наявності спільного секретного токена.
- Емуляція HTTP/1.1 поверх java.net.Socket — відхилено через непотрібний ручний парсинг HTTP-заголовків у Lua.
- WebSocket — відхилено, оскільки постійне фонове з'єднання суперечить моделі onDemand = true і витрачало б батарею телефона.
- Чистий UDP (DatagramSocket) — відхилено як основний транспорт для тексту через обмеження розміру одного пакета без фрагментації (~1.4 КБ) та відсутність гарантії доставки великих текстів.
- Встановлення власного CA-сертифіката вручну в Android для sf.fetch — відхилено через складність для користувача.
<!-- SECTION:ALTERNATIVES:END -->

