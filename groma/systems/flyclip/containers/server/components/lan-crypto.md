---
type: C4 Component
title: LAN Frame Encryption
status: stable
groma:
  id: lan-crypto
  parent: server
  code:
    - scanner: go
      file: server/lan_crypto.go
  technology: Go (crypto/aes, crypto/cipher, crypto/sha256)
description: Encrypts and decrypts the lines of a clipboard exchange
---

Turns each JSON message of a clipboard exchange into a frame, FC2:<base64(nonce, ciphertext, tag)>, and back. It uses AES-256-GCM with the key SHA-256(token) and a random nonce. Every frame after the first is bound to the nonce of the frame before it on the same connection, so a recorded frame cannot be opened anywhere else. The first one is only ever a ping. The plugin does the same in sandfly-plugin/flyclip.lua through javax.crypto, and both sides are tested against sandfly-plugin/testdata/exchange_vector.txt (decision-5).
