---
id: TASK-19
title: Шифрування LAN-трафіку AES-256-GCM на спільному токені (PSK)
status: To Do
assignee: []
created_date: '2026-12-21T08:30:31Z'
updated_date: '2026-12-22T12:21:07Z'
field_updated_at:
  content: '2026-12-22T12:21:07.725Z'
labels:
  - security
  - v0.2
milestone: m-1
dependencies:
  - TASK-17
ordinal: 12500
workflow_history:
  - at: '2026-12-22T09:12:47Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Обгорнути JSON-рядок TCP-протоколу (decision-5) у симетричне автентифіковане шифрування AES-256-GCM із ключем SHA-256(token) та випадковим 12-байтним nonce у форматі FC2:<base64(nonce || ciphertext || tag)>\n (стандартні crypto/aes + cipher.NewGCM у Go та javax.crypto.Cipher AES/GCM/NoPadding у LuaJava).

Це захистить вміст буфера обміну (паролі, 2FA-коди) і повністю приховає токен у відкритих або спільних Wi-Fi мережах без жодних сертифікатів і без змін у налаштуваннях користувача. Якщо сервер v0.2 отримує відкритий JSON від старого плагіна v0.1 (рядок починається з '{'), повертати {"ok":false,"error":"update_plugin"} для зрозумілої голосової підказки оновити flyclip.lua.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Раніше це була чернетка DRAFT-6: під цим номером її згадують завершені TASK-2 і TASK-4.
<!-- SECTION:NOTES:END -->
