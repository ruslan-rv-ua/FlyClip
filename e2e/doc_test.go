// Package e2e holds end-to-end tests that build and run the real FlyClip.exe on Windows.
//
// The tests are excluded from the regular `go test ./...` run and must be started explicitly:
//
//	go test -tags e2e -v -count=1 ./e2e/
//
// They cover TASK-5 automated acceptance criteria:
//   - clipboard sync in both directions against the real Windows clipboard;
//   - temporary Wi-Fi download of the personalized flyclip.lua by 4-digit PIN;
//   - the downloaded flyclip.lua running in an emulated SandFly runtime against the real server;
//   - portability (moving FlyClip.exe + data\), single-instance relaunch, and no traces in
//     %APPDATA%, %LOCALAPPDATA% or HKCU\Software.
//
// They also check that phones connected to FlyClip delay neither a change of the LAN port nor the
// exit (TASK-28).
//
// Side effects to expect while the suite runs:
//   - the Windows clipboard is overwritten (text content is restored afterwards);
//   - Windows Defender Firewall may ask about build\e2e\primary\FlyClip.exe and
//     build\e2e\moved\FlyClip.exe on the first run (Cancel is fine: tests use local connections);
//   - the relaunch check opens the running instance's Web UI in the default browser.
package e2e
