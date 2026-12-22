---
updated_date: '2026-12-22T09:13:10Z'
title: >-
  Транспорт у LAN: простий TCP + JSON-рядок (NDJSON) у v0.1 із плавним переходом
  на AES-256-GCM
id: decision-5
date: '2026-12-21T07:08:17Z'
status: accepted
---
## Context

<!-- SECTION:CONTEXT:BEGIN -->
Перевірка документації та коду SandFly (ScriptFetch.kt, AndroidManifest.xml, build.gradle з targetSdk = 36) показала: 1) sf.fetch приймає лише https:// із системними CA; 2) HttpURLConnection для http:// усередині SandFly блокується політикою cleartext Android 9+; 3) транспортний TCP-сокет (java.net.Socket через LuaJava) працює напряму без блокування cleartext. Водночас звичайний мобільний браузер на Android вільно відкриває http://<LAN_IP>:<lanPort>, що дозволяє на тому самому LAN-порту (без другого правила у Windows Firewall) реалізувати тимчасове одноразове Wi-Fi скачування вже налаштованого flyclip.lua.
<!-- SECTION:CONTEXT:END -->

## Decision

<!-- SECTION:DECISION:BEGIN -->
Для MVP v0.1 використати один LAN TCP-слухач (net.Listen("tcp", ":<lanPort>")) із розпізнаванням перших байтів з'єднання (bufio.Reader.Peek):
1. Робочий обмін буфером (SandFly ↔ Go): прямий одноразовий NDJSON-рядок до \n без HTTP-обгортки — запит {"op":"ping"|"get"|"set","token":"<token>","text":"<utf8>"}\n → відповідь {"ok":true,"text":"<utf8>"}\n або {"ok":false,"error":"unauthorized"|"bad_request"}\n із закриттям сокета (ізольовані readFrame/writeFrame під AES-256-GCM у v0.2, TASK-19).
2. Тимчасове Wi-Fi завантаження плагіна (мобільний браузер → Go): якщо перші байти з'єднання є HTTP-запитом (GET / POST), з'єднання передається мінімальному HTTP-обробнику спарювання. За замовчуванням він вимкнений (403 Forbidden); при ручній активації з локального Web UI відкривається на 5 хвилин із випадковим 4-значним одноразовим PIN-кодом (GET / — форма вводу коду, POST /download/flyclip.lua — видача налаштованого файлу з негайним закриттям сесії після 1 скачування, 5 хвилин або 3 помилок).
<!-- SECTION:DECISION:END -->

## Consequences

<!-- SECTION:CONSEQUENCES:BEGIN -->
Плюси: мінімум коду для обміну буфером (~20 рядків NDJSON у Go та Lua без сертифікатів і парсингу HTTP у Lua); onDemand = true (0% батареї у фоні); пряме Wi-Fi скачування готового flyclip.lua на телефон без кабелю, месенджерів і без відкриття додаткового порту в брандмауері Windows. Обмеження v0.1: трафік у локальному Wi-Fi не шифрується (розраховано на довірену домашню мережу; шифрування AES-256-GCM на спільному токені заплановано в TASK-19 для v0.2).
<!-- SECTION:CONSEQUENCES:END -->

## Alternatives

<!-- SECTION:ALTERNATIVES:BEGIN -->
HTTPS із самопідписаним сертифікатом і TOFU (зайве ускладнення); емуляція HTTP/1.1 усередині flyclip.lua (зайвий парсинг заголовків у Lua); постійний WebSocket (витрачає батарею всупереч onDemand); окремий другий LAN-порт для Wi-Fi скачування плагіна (потребував би другого правила у Windows Firewall).
<!-- SECTION:ALTERNATIVES:END -->

