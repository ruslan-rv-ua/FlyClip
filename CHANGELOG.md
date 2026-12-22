# Changelog

All notable changes to FlyClip are listed in this file.

The format is based on [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/), and this project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed

- **Send to PC** sends only what is on the phone clipboard at that moment. If FlyClip can't read it, you hear "Could not read clipboard". Before, FlyClip could silently send an older text from SandFly's clipboard history instead.
- **Send to PC** says "Clipboard is empty" only when there is no text on the clipboard, not when FlyClip failed to read it. If FlyClip's `java` permission is off in SandFly, it now says so.
- **Send to PC** no longer hides an open on-screen keyboard, which could happen when the clipboard was empty.

The **Send to PC** fixes are in the phone plugin: after updating FlyClip on Windows, download `flyclip.lua` again and import it into SandFly.

## [0.1.0] - 2026-12-22

### Added

- Initial release.

[Unreleased]: https://github.com/ruslan-rv-ua/FlyClip/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/ruslan-rv-ua/FlyClip/releases/tag/v0.1.0
