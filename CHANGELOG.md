# Changelog

All notable changes to FlyClip are listed in this file.

The format is based on [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/), and this project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- An **Exit FlyClip** button at the top of the settings page. It closes FlyClip just like **Exit** in the tray menu, so you no longer have to look for the tray icon. Afterwards the page says that FlyClip is closed and that you can close the tab.
- A **Confirm exit** setting, on by default: the button first asks whether to close FlyClip, because the clipboard exchange with your phone stops until you start it again. Turn the setting off to exit at once. **Exit** in the tray menu never asks.
- A **Start FlyClip with Windows** setting, off by default: FlyClip starts when you sign in, without opening the browser. It keeps working after updates, also with Scoop. If you move the FlyClip folder, start the program once from its new place. Turning the setting off removes the entry from Windows completely; do that before you delete FlyClip.

### Removed

- The `127.0.0.1` label at the top of the settings and activity log pages. It explained nothing and was easy to mistake for the PC address that the phone needs.

## [0.1.1] - 2026-12-22

### Added

- A **Help** button at the top of the settings page. It opens step-by-step instructions, from getting the plugin onto the phone to checking the clipboard, and answers for when something does not work.
- The settings page now warns, next to the plugin buttons, when the PC has no network address and `flyclip.lua` would come without one.

### Changed

- The SandFly plugin section is now first on the settings page, because FlyClip does nothing until the plugin is on the phone.
- The PC address and the list of other addresses moved to **Server settings**, next to the port and the token. The separate **Connection details** section is gone.

### Fixed

- The text on blue buttons is easier to read in the dark theme, on the settings page and on the page that opens on the phone. It no longer fades when you point at a button.
- Grey buttons now have a clearly visible border in both themes.
- **Send to PC** sends only what is on the phone clipboard at that moment. If FlyClip can't read it, you hear "Could not read clipboard". Before, FlyClip could silently send an older text from SandFly's clipboard history instead.
- **Send to PC** says "Clipboard is empty" only when there is no text on the clipboard, not when FlyClip failed to read it. If FlyClip's `java` permission is off in SandFly, it now says so.
- **Send to PC** no longer hides an open on-screen keyboard, which could happen when the clipboard was empty.

The **Send to PC** fixes are in the phone plugin: after updating FlyClip on Windows, download `flyclip.lua` again and import it into SandFly.

## [0.1.0] - 2026-12-22

### Added

- Initial release.

[Unreleased]: https://github.com/ruslan-rv-ua/FlyClip/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/ruslan-rv-ua/FlyClip/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/ruslan-rv-ua/FlyClip/releases/tag/v0.1.0
