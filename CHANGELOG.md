# Changelog

All notable changes to FlyClip are listed in this file.

The format is based on [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/), and this project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.1] - 2026-12-27

The plugin itself has not changed since FlyClip 0.2.0. If you already use the plugin from that version, you do not need to transfer it to your phone again.

### Security

- The settings and activity log pages no longer show text from their address as a message from FlyClip. Before, a link on any website could make FlyClip show a made-up message.
- Without JavaScript in the browser, the one-time code of the Wi-Fi transfer no longer gets into the page address and the browser history.

### Changed

- The settings page, the activity log, the help, and the exit pages have a new, calmer look with larger text and fewer frames, in the light and the dark theme. The texts, their order, and the keyboard use are the same.

### Fixed

- Pressing Enter in the port or access token field of the settings page now saves the settings. Before, it put a new access token into the form and did not save the port.
- Buttons on the settings and activity log pages keep the keyboard focus after you press them, so screen reader users no longer lose their place.
- Tab and Shift+Tab now stay inside an open window (help, Wi-Fi transfer, exit) instead of moving to the browser toolbar.
- The Wi-Fi transfer window can be closed when FlyClip has stopped running.
- Messages such as "Settings saved." disappear after about 10 seconds and no longer come back when you reload the page. Error messages stay until the next message.
- The result of saving is now visible without scrolling up. If the port or the access token cannot be used, the error appears next to that field and the focus moves there.
- The PC address chosen for the plugin is kept when you change the interface language.
- Changing the port no longer hangs FlyClip. Before, a phone that was connected at that moment could delay the saving, or stop it for good, and then FlyClip did not close either. Now the port changes at once, and an exchange that has already started still finishes.
- FlyClip closes within 5 seconds, whatever the connected phones are doing.
- After an unexpected network error FlyClip keeps accepting connections. Before, phones could not connect until you restarted it or changed the port. The error is in the activity log.
- The activity log no longer reports a successful exchange when the answer could not be sent to the phone. It now has a warning about that instead. If you were sending text to the PC, the warning also says that the text is already in the PC clipboard.
- Saving in a settings page that was opened earlier no longer brings back the old access token, port, and other settings that you have changed since then in another tab. Only what you change in that tab is saved, and afterwards it shows the settings that are really in use.
- Saving other settings no longer turns **Start FlyClip with Windows** on again after you have turned it off in Task Manager or Windows Settings.
- An access token written into `config.json` by hand with spaces around it now works. Before, the phone could not connect until you saved the settings on the settings page.
- If FlyClip was restarted while a settings or activity log page stayed open, all actions there (saving, a new token, the Wi-Fi transfer, exit, opening the log folder) now say in the same way that the page is out of date and has to be reloaded.
- Without JavaScript in the browser: after an error in the port or access token, everything you typed stays in the form and the field with the error is marked. Before, the form was cleared.
- Without JavaScript in the browser: the PC address chosen for the plugin is now used for the download and the Wi-Fi transfer, and it is kept after other actions on the page.

## [0.2.0] - 2026-12-22

**Update the plugin on your phone together with FlyClip.** The exchange is now encrypted, so this version does not work with the plugin from FlyClip 0.1: the phone says "Invalid response from PC". After you update FlyClip on Windows:

1. In FlyClip settings, press **Regenerate token**, then **Save settings**. This is needed once: version 0.1 sent the token over the network without encryption.
2. Transfer `flyclip.lua` to your phone again and import it into SandFly. Your gestures are kept. If you ever entered the token in SandFly by hand, enter the new one there too.

### Security

- The clipboard text is now encrypted on its way between the PC and the phone, in both directions (AES-256-GCM, with a key made from your access token). The token is no longer sent with it, and nobody can record an exchange and repeat it later to read or change your PC clipboard.
- The Wi-Fi transfer of `flyclip.lua` itself is still not encrypted, and the file contains the token. The settings page, the help, and the README now say so: use it only on your home network, or copy the file over a USB cable.
- The settings page now warns about access tokens shorter than 16 characters, up from 8. You can still save a shorter one, but it can be guessed from a recorded exchange.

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

[Unreleased]: https://github.com/ruslan-rv-ua/FlyClip/compare/v0.2.1...HEAD
[0.2.1]: https://github.com/ruslan-rv-ua/FlyClip/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/ruslan-rv-ua/FlyClip/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/ruslan-rv-ua/FlyClip/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/ruslan-rv-ua/FlyClip/releases/tag/v0.1.0
