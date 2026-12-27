# FlyClip

*English · [Українська](README.uk.md)*

Portable plain-text clipboard synchronization between Windows and Android over your local network — without installing a dedicated Android app.

[![Latest release](https://img.shields.io/github/v/release/ruslan-rv-ua/FlyClip)](https://github.com/ruslan-rv-ua/FlyClip/releases/latest)
[![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue)](LICENSE)
![Windows 10 and 11, 64-bit](https://img.shields.io/badge/Windows-10%20%7C%2011%20x64-blue)
![SandFly Lua 5.4](https://img.shields.io/badge/Android-SandFly%20Lua%205.4-blue)

On Windows, FlyClip runs as a single portable executable in the system tray with an accessible localhost-only settings page. On Android, it runs as an on-demand Lua 5.4 plugin (`flyclip.lua`) inside the [SandFly](https://github.com/aaron-gh/SandFly) screen reader: zero background service, zero battery drain while idle, and three commands you can bind to any gesture or keyboard shortcut.

## Contents

- [Features](#features)
- [Install](#install)
- [Windows Defender Firewall](#windows-defender-firewall)
- [Connecting SandFly on Android](#connecting-sandfly-on-android)
- [Security](#security)
- [What gets written where](#what-gets-written-where)
- [Building and testing from source](#building-and-testing-from-source)
- [Licence](#licence)

## Features

- **No separate Android APK and 0% idle battery.** `flyclip.lua` uses `onDemand = true` in SandFly: it loads only when you invoke **Send to PC**, **Get from PC**, or **Paste from PC**, finishes the exchange over a non-blocking TCP socket, and unloads ~2 seconds later. On Android 10–16 it reads the live clipboard from any app without requiring Shizuku. **Paste from PC** does in one call what would otherwise take two steps: it gets the PC clipboard, puts the text on the phone clipboard, and pastes it into the text field that has the cursor. If no editable field is focused or the paste fails, the text still stays on the phone clipboard and FlyClip says so.
- **Full UTF-8 plain-text fidelity.** Syncs Latin, Cyrillic, multi-codepoint emoji, special characters, and multiline text (`LF` and `CRLF`) up to 1 MiB. Empty clipboards never overwrite existing text on the other device.
- **Encrypted exchange.** The clipboard text is encrypted on its way between the PC and the phone, in both directions. There is nothing to set up: the key is made from the access token that both sides already have. See [Security](#security).
- **Cable-free first pairing by 4-digit code.** Open a temporary 5-minute single-use Wi-Fi download window from the PC settings page, enter the 4-digit PIN in your phone's browser, and receive a ready-to-import `flyclip.lua` with your PC's LAN IP, port, and access token pre-filled — no USB cable and no pasting tokens through cloud messengers.
- **Accessibility and keyboard first.** The Windows settings panel (`http://127.0.0.1:<uiPort>`) uses clean semantic HTML, explicit form labels, live status regions, and keyboard-friendly controls for NVDA, JAWS, and Windows Narrator. Launching `FlyClip.exe` a second time (for example from the Start Menu) opens the running instance's settings page in your browser instead of starting a duplicate process.
- **English and Ukrainian.** Both the Windows app (tray menu, error dialogs, Web UI, personalized plugin manifest labels) and spoken SandFly feedback follow your system language automatically or can be switched in Settings.
- **Truly portable.** One static Go binary (`FlyClip.exe`) with zero external runtime dependencies. Everything it saves lives in the `data\` folder right beside the executable.

## Install

There are two ways to install FlyClip. **Scoop is optional:** you can simply download one `.exe` file and run it.

- **[Download and run](#download-and-run)** needs no other tools. You download new versions yourself.
- **[With Scoop](#with-scoop)**, a command-line package manager for Windows, you get a Start Menu shortcut and update with one command.

Either way, Windows must let your phone connect: see [Windows Defender Firewall](#windows-defender-firewall).

<a id="portable--direct-download"></a>

### Download and run

Download `FlyClip-v<version>-x64.exe` and `FlyClip-v<version>-x64.exe.sha256` from the [releases page](https://github.com/ruslan-rv-ua/FlyClip/releases). There is no installer and no archive to unpack — place the `.exe` (optionally renamed to `FlyClip.exe`) in any writable folder.

On first launch, FlyClip creates `data\config.json` next to itself with a random 32-character hex token and opens its settings page in your default browser. On subsequent launches it starts quietly in the system tray (unless **Open settings Web UI when FlyClip starts** is enabled). To move FlyClip to another folder or PC, copy `FlyClip.exe` together with `data\`.

FlyClip is **not code-signed**, so Windows SmartScreen may show *"Windows protected your PC"* on first run (**More info** → **Run anyway**). Verify the binary against the published `.sha256` fingerprint before running it:

```powershell
$exe = Get-Item .\FlyClip-v*-x64.exe
$want = ((Get-Content "$exe.sha256") -split ' ')[0]
$got = (Get-FileHash $exe -Algorithm SHA256).Hash
if ($want -and $got -and $want -eq $got) { 'MATCHES the published fingerprint' } else { 'DOES NOT MATCH - do not run it' }
```

**To update:** exit FlyClip with the **Exit FlyClip** button at the top of its settings page or from its tray menu (**Exit**), replace the old `.exe` with the new one under the same file name, and start it again. Keep the `data\` folder: your settings and access token are in it. Then [update the plugin on your phone too](#updating-an-installed-plugin-in-sandfly).

### With Scoop

```powershell
scoop bucket add ruslan-rv-ua https://github.com/ruslan-rv-ua/scoop-bucket
```

```powershell
scoop install flyclip
```

Scoop adds a **FlyClip** shortcut to your Start Menu and persists the `data` folder in `~\scoop\persist\flyclip\data`, so your port, access token, and language settings survive `scoop update` and `scoop uninstall` (unless `--purge` is passed).

**The firewall and Scoop:** Scoop installs every version into a new folder, and Windows ties its firewall permission for a program to that folder. If you only choose **Allow access** when Windows asks, the permission covers that one version, and after an update your phone can no longer connect. Create the rule for the port instead (step 3 in [Windows Defender Firewall](#windows-defender-firewall)): it keeps working after updates. If the rule is there before you first start FlyClip, Windows does not need to ask at all.

**To update:** first exit FlyClip with the **Exit FlyClip** button at the top of its settings page or from its tray menu (**Exit**), because Scoop does not update a running program. Then run:

```powershell
scoop update flyclip
```

Start FlyClip again from the Start Menu, and [update the plugin on your phone too](#updating-an-installed-plugin-in-sandfly).

### Start with Windows

To have FlyClip start whenever you sign in to Windows, tick **Start FlyClip with Windows** on the settings page and press **Save settings**. It is off by default. FlyClip then starts quietly in the system tray and does not open the browser, even if **Open settings Web UI automatically when FlyClip starts** is on.

- **After an update** it keeps working, also with Scoop.
- **If you move the FlyClip folder,** start the program once from its new place, and it corrects the path itself. Until then Windows cannot start it.
- **Before you delete FlyClip** or run `scoop uninstall flyclip`, clear the setting and save. That removes the entry from Windows completely.
- If you turn FlyClip off in the **Startup apps** list of Task Manager, the setting shows as off here too.

## Windows Defender Firewall

FlyClip uses **one LAN TCP port** (default `8765`) for both clipboard sync and the optional 5-minute Wi-Fi plugin download. The settings Web UI (`127.0.0.1:8766`) is loopback-only and never needs a firewall rule.

1. **Make sure your home Wi-Fi is marked as Private in Windows:** open **Settings → Network & internet → Wi-Fi → `<your network>`** and set **Network profile type** to **Private network** (Windows often marks newly joined Wi-Fi networks as *Public* by default).
2. **On the first launch prompt from Windows Defender Firewall:** tick **Private networks** only, **clear Public networks**, and choose **Allow access**. If you installed FlyClip with Scoop, this permission covers only the current version, so create the rule in step 3 as well.
3. **Or create the rule explicitly in an elevated PowerShell** (adjust `-LocalPort` if you changed the LAN port from `8765`):

```powershell
New-NetFirewallRule -DisplayName "FlyClip LAN (TCP 8765)" -Direction Inbound -Action Allow -Protocol TCP -LocalPort 8765 -Profile Private
```

> [!TIP]
> Assign a static DHCP lease (IP reservation) to your Windows PC on your home router so its LAN IP address stays constant across reboots.

## Connecting SandFly on Android

Make sure your Windows PC and Android phone are connected to the same home Wi-Fi network and that [SandFly](https://github.com/aaron-gh/SandFly) (scripting API v7+) is installed on the phone.

### Option 1: Pre-configured file downloaded to the PC (recommended)

1. Open **FlyClip Settings** on Windows (right-click the tray icon → **Open settings**, or run `FlyClip.exe` again).
2. In the **SandFly plugin (`flyclip.lua`)** section, choose your PC's Wi-Fi/LAN IPv4 address (if multiple adapters are active) and press **Download `flyclip.lua` to PC**.
3. Copy the file to your phone over USB or personal local storage, for example into `Downloads`. Do not send it by messenger or email: it contains your personal PC access token.
4. On Android, open **SandFly Settings → Scripts → Import script**, select `flyclip.lua` from `Downloads`, and confirm **Install** (keep the `clipboard`, `speech`, `java`, `screen`, and `actions` permissions enabled; **Paste from PC** needs `screen` to find the focused text field and `actions` to paste into it). Your PC's IP, port, and token are already configured — no manual typing required.
5. Go to **SandFly Settings → Commands → Scripts** and bind **FlyClip: Send to PC**, **FlyClip: Get from PC**, and **FlyClip: Paste from PC** to your preferred gestures or keyboard shortcuts (all three commands support `overKeyboard = true`).

### Option 2: Over Wi-Fi with a 4-digit PIN (no cable)

Use this option only on your own home Wi-Fi: the file is sent without encryption, and it contains your access token.

1. In the **SandFly plugin (`flyclip.lua`)** section of **FlyClip Settings** on Windows, choose your PC's Wi-Fi/LAN IPv4 address (if multiple adapters are active) and press **Transfer plugin to phone over Wi-Fi**. A window opens over the page with the phone address, the 4-digit code, a QR code, and the time left. To stop the transfer early, press **Cancel Wi-Fi transfer** in it or the Escape key.
2. Within 5 minutes, open the displayed `http://<PC_IP>:<port>` address in your Android browser, enter the 4-digit one-time PIN shown on the PC, and tap **Download `flyclip.lua`**. Faster: scan the QR code with your phone's camera — it opens the same page with the code already filled in, so you only tap **Download `flyclip.lua`**. The personalized file is saved to `Downloads`, and the Wi-Fi transfer session and the window on the PC close immediately.
3. Import the file into SandFly and bind the commands as in steps 4 and 5 of Option 1.

### Option 3: Clean template from GitHub (manual configuration)

Download the clean `flyclip.lua` asset from the [GitHub release](https://github.com/ruslan-rv-ua/FlyClip/releases) with the same version as your FlyClip on Windows (or `sandfly-plugin/flyclip.lua` from this repository — its default IP and token are empty) and import it into SandFly. Then open **SandFly Settings → Scripts → FlyClip → Settings** and enter the **PC IP address**, **LAN TCP port**, and **Access token** shown in FlyClip Settings on Windows.

### Updating an installed plugin in SandFly

**Update the program and the plugin together.** After you update FlyClip on Windows, transfer `flyclip.lua` to your phone again by Option 1 or 2 and import it. An older plugin may not understand the new program: the phone then says **Invalid response from PC**.

You do **not** need to delete FlyClip in SandFly before updating: importing a new `flyclip.lua` (same `id = 'flyclip'`) updates the script code in place while preserving your assigned gestures, permissions, and saved settings.

- If an earlier `flyclip.lua` is still in your phone's `Downloads` folder, Android browsers save the new file as `flyclip (1).lua` — pick that newest file when importing (or delete the old file from `Downloads` first).
- If you previously edited IP, port, or token manually inside SandFly's script settings, those saved values take precedence over the ones in the file. After the address, port, or token changes, enter the new values in **Scripts → FlyClip → Settings**. Or remove FlyClip in SandFly, import the file again, and assign your gestures again.

## Security

- **The clipboard exchange is encrypted.** Every message between the PC and the phone, in both directions, is encrypted with AES-256-GCM. The key is made from your access token (SHA-256), so the token itself is not sent during an exchange. Nobody can record an exchange and repeat it later to read or change your PC clipboard, not even after FlyClip is restarted. Others on the network can still see when an exchange takes place and roughly how long the text is.
- **The Wi-Fi transfer of the plugin is not encrypted.** The file goes to your phone's browser as it is, with your access token in it. So transfer it only on your own home Wi-Fi, never on a public, guest, hotel, or office network, or copy it over a USB cable. The transfer is off by default (`403 Forbidden`), opens only on your request for 5 minutes with a random 4-digit single-use PIN, and closes after 1 download or 3 wrong attempts.
- **Use a long access token.** Whoever records an encrypted exchange can try to guess the token at their leisure, and once they have it, they can read what they recorded. The 32-character random token that FlyClip creates is far too long for that. If you choose your own, make it at least 16 characters long and hard to guess.
- **Firewall rule strictly for `Private` networks.** Allow inbound TCP traffic on the FlyClip LAN port **only for the `Private` Windows Firewall profile**, never `Public`. That way Windows automatically blocks external connections whenever your PC joins an untrusted hotspot.
- **Localhost-only control panel.** The settings Web UI binds exclusively to `127.0.0.1:<uiPort>`, rejects non-loopback `Host` headers (DNS-rebinding protection), and requires a per-process CSRF token for every state-changing action. No device on the LAN can view or modify your settings.
- **Never share personalized `flyclip.lua` or `data\`.** Both `data\config.json` and any `flyclip.lua` downloaded from your local Web UI or via 4-digit Wi-Fi pairing **contain your personal PC access token** (personalized `.lua` files carry a bilingual warning comment at the top). Keep them strictly on your own devices; never commit, upload, or send them to third parties. To share the plugin with someone else, always point them to the clean `flyclip.lua` in GitHub Releases. If your token is ever exposed, press **Regenerate token** and **Save settings** in FlyClip Settings immediately.

## What gets written where

- **`data\config.json` beside `FlyClip.exe`** — JSON file storing `lan_port`, `ui_port`, `token`, `language`, `start_with_windows`, `open_ui_on_start`, `verbose_log`, and `confirm_exit` (written atomically via a temporary file inside `data\`). If `config.json` is corrupted, FlyClip logs the failure, reports the error in a dialog, and refuses to overwrite your file.
- **`data\flyclip.log` (and `data\flyclip.log.old`)** — portable activity log capped at 256 KiB with rotation to `flyclip.log.old`. Errors and warnings are always recorded; enabling **Verbose log (for diagnostics)** in settings temporarily adds connection events, token/PIN check outcomes, and payload byte sizes (and bakes the verbose flag into personalized `flyclip.lua` downloads so re-importing the plugin writes detailed steps to SandFly's log as well). You can open the log directly from the tray menu (**Open log**) or view it on the localhost Web UI **Activity log** page (`127.0.0.1`: last 300 entries newest-first, **Errors only** filter, **Copy**, and **Open log folder**). Clipboard contents, access tokens, and Wi-Fi pairing PINs are never written to logs.
- **Nothing in `%APPDATA%`, `%LOCALAPPDATA%`, or, by default, the Windows registry.** FlyClip writes zero files or registry keys outside its own `data\` directory, with one exception that you turn on yourself: **Start FlyClip with Windows** adds a `FlyClip` value to `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`. Turning the setting off removes it.
- **Operating-system and package-manager state (not written by FlyClip):** Windows Defender Firewall stores any inbound rule you allow; Scoop stores its app installation under `~\scoop\apps\flyclip`, a Start Menu shortcut, and the persisted `~\scoop\persist\flyclip\data` junction.

## Building and testing from source

Requires **Go 1.27+** on Windows (`CGO_ENABLED=0`; uses the pure-Go standard library and Win32 syscalls; the only external Go module is the small pure-Go QR encoder `rsc.io/qr`).

Build the GUI binary (`-H windowsgui`, no console window):

```powershell
$ver = (Get-Content VERSION -Raw).Trim()
$env:CGO_ENABLED = "0"
$env:FLYCLIP_VERSION = $ver
go generate ./server
go build -ldflags "-s -w -H windowsgui -X main.version=$ver" -o FlyClip.exe ./server
```

`go generate` adds the icon and the version details that Windows shows for the file. It downloads the `go-winres` tool on first use; you can skip this step if you do not need them.

Run unit tests (plus Lua 5.4 plugin behavioral tests when `lua` is in `PATH`, and tests of the settings page in a headless browser when Microsoft Edge or Google Chrome is installed):

```powershell
go vet ./...
go test ./...
```

Run the Windows end-to-end test suite against a real `FlyClip.exe` process and live Win32 clipboard (exit any running `FlyClip.exe` instance from the tray first):

```powershell
go test -tags e2e -v -count=1 ./e2e/
```

## Licence

[MIT](LICENSE). Copyright (c) 2026 Ruslan Iskov.
