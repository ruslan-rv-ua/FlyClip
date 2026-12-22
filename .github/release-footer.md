## Install

There are two ways, and Scoop is optional.

### Download and run

Download **`FlyClip-v{version}-x64.exe`** below, put it in any folder you can write to, and run it. There is no installer. FlyClip is not code-signed, so Windows may show a warning on the first run: [check the download](https://github.com/ruslan-rv-ua/FlyClip#portable--direct-download), then choose **More info** → **Run anyway**.

### With Scoop

```powershell
scoop bucket add ruslan-rv-ua https://github.com/ruslan-rv-ua/scoop-bucket
```

```powershell
scoop install flyclip
```

[Scoop](https://scoop.sh) is a command-line package manager for Windows. It installs the latest stable version, not pre-releases.

### Let your phone connect

Either way, Windows needs a firewall rule before your phone can connect: see [Windows Defender Firewall](https://github.com/ruslan-rv-ua/FlyClip#windows-defender-firewall).

## Which file do I need?

- **`FlyClip-v{version}-x64.exe`** is the Windows app.
- **`FlyClip-v{version}-x64.exe.sha256`** is its SHA-256 checksum, for [checking the download](https://github.com/ruslan-rv-ua/FlyClip#portable--direct-download).
- **`flyclip.lua`** is the clean SandFly plugin, with no PC address and no access token in it. **Most people do not need this file:** it will not connect until you enter both by hand. FlyClip on your PC gives you a plugin that is already set up: open its settings page and choose **Download `flyclip.lua` to PC** or **Transfer plugin to phone over Wi-Fi**.
