//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// newTestAutostartRoot returns a throwaway registry key, so tests never touch the real autostart.
func newTestAutostartRoot(t *testing.T) string {
	t.Helper()
	token, err := GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	root := `Software\FlyClip-test-` + token
	t.Cleanup(func() {
		ptr, _ := syscall.UTF16PtrFromString(root)
		r, _, _ := advapi32.NewProc("RegDeleteTreeW").Call(hkeyCurrentUser, uintptr(unsafe.Pointer(ptr)))
		if r != 0 && syscall.Errno(r) != errRegNotFound {
			t.Errorf("delete the test key %s: %v", root, syscall.Errno(r))
		}
	})
	return root
}

func newTestExe(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	exe := filepath.Join(dir, "FlyClip.exe")
	if err := os.WriteFile(exe, []byte("exe"), 0o755); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return exe
}

func readTestEntry(t *testing.T, a *Autostart) string {
	t.Helper()
	command, _, err := regReadString(a.runKey, autostartValueName)
	if err != nil {
		t.Fatalf("read the autostart entry: %v", err)
	}
	return command
}

func assertAutostart(t *testing.T, a *Autostart, want bool) {
	t.Helper()
	got, err := a.Enabled()
	if err != nil || got != want {
		t.Fatalf("Enabled() = %t, %v; want %t", got, err, want)
	}
}

func mustSetAutostart(t *testing.T, a *Autostart, on bool) {
	t.Helper()
	if err := a.SetEnabled(on); err != nil {
		t.Fatalf("SetEnabled(%t): %v", on, err)
	}
}

func TestAutostartIsOffUntilTurnedOnAndLeavesNothingBehind(t *testing.T) {
	root := newTestAutostartRoot(t)
	exe := newTestExe(t, filepath.Join(t.TempDir(), "папка з пробілом"))
	a := NewAutostart(root, exe)
	keyExists := func() bool { return exec.Command("reg", "query", `HKCU\`+root).Run() == nil }

	assertAutostart(t, a, false)
	mustSetAutostart(t, a, false)
	if repaired, err := a.RepairPath(true); repaired || err != nil {
		t.Fatalf("RepairPath without an entry = %t, %v; it must not add one", repaired, err)
	}
	if keyExists() {
		t.Fatal("the registry was changed before autostart was turned on")
	}

	mustSetAutostart(t, a, true)
	assertAutostart(t, a, true)
	if got, want := readTestEntry(t, a), `"`+exe+`" --silent`; got != want {
		t.Fatalf("autostart command = %q, want %q", got, want)
	}

	mustSetAutostart(t, a, false)
	assertAutostart(t, a, false)
	if out, _ := exec.Command("reg", "query", `HKCU\`+root, "/s", "/v", autostartValueName).CombinedOutput(); strings.Contains(string(out), "REG_") {
		t.Fatalf("turning autostart off left something behind:\n%s", out)
	}
}

func TestAutostartFollowsTaskManager(t *testing.T) {
	a := NewAutostart(newTestAutostartRoot(t), newTestExe(t, t.TempDir()))
	mark := func(first byte) {
		t.Helper()
		if err := regWrite(a.approvedKey, autostartValueName, 3, []byte{first, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8}); err != nil {
			t.Fatalf("regWrite: %v", err)
		}
	}
	mustSetAutostart(t, a, true)
	mark(2)
	assertAutostart(t, a, true)
	mark(3)
	assertAutostart(t, a, false)

	// Turning it on here again must really work, not only add an entry that Windows skips.
	mustSetAutostart(t, a, true)
	assertAutostart(t, a, true)

	mark(3)
	mustSetAutostart(t, a, false)
	if _, found, err := regRead(a.approvedKey, autostartValueName, rrfRegBinary); found || err != nil {
		t.Fatalf("the Task Manager mark is still there: found=%t err=%v", found, err)
	}
}

func TestAutostartRepairsThePathOnlyAfterAMove(t *testing.T) {
	root := newTestAutostartRoot(t)
	base := t.TempDir()
	oldExe := newTestExe(t, filepath.Join(base, "old"))
	mustSetAutostart(t, NewAutostart(root, oldExe), true)

	moved := NewAutostart(root, newTestExe(t, filepath.Join(base, "new")))
	repair := func(turnedOnHere, want bool) {
		t.Helper()
		if got, err := moved.RepairPath(turnedOnHere); err != nil || got != want {
			t.Fatalf("RepairPath(%t) = %t, %v; want %t", turnedOnHere, got, err, want)
		}
	}

	repair(true, false) // a copied folder: the old one still works
	if err := os.RemoveAll(filepath.Dir(oldExe)); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	repair(false, false) // autostart was not turned on in this copy
	assertAutostart(t, moved, false)

	repair(true, true)
	assertAutostart(t, moved, true)
	if got := readTestEntry(t, moved); got != moved.command() {
		t.Fatalf("autostart command = %q, want %q", got, moved.command())
	}
	repair(true, false)
}

func TestAutostartLeavesAnotherCopyAlone(t *testing.T) {
	root := newTestAutostartRoot(t)
	base := t.TempDir()
	first := NewAutostart(root, newTestExe(t, filepath.Join(base, "first")))
	second := NewAutostart(root, newTestExe(t, filepath.Join(base, "second")))

	mustSetAutostart(t, first, true)
	assertAutostart(t, second, false)
	mustSetAutostart(t, second, false)
	assertAutostart(t, first, true)

	mustSetAutostart(t, second, true)
	assertAutostart(t, second, true)
	assertAutostart(t, first, false)
}

func TestAutostartUsesTheScoopCurrentFolder(t *testing.T) {
	app := filepath.Join(t.TempDir(), "scoop", "apps", "flyclip")
	v1 := newTestExe(t, filepath.Join(app, "0.2.0"))
	current := filepath.Join(app, "current")
	link := func(target string) {
		t.Helper()
		_ = os.Remove(current)
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", current, target).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v\n%s", err, out)
		}
	}
	link(filepath.Dir(v1))
	stable := filepath.Join(current, "FlyClip.exe")

	root := newTestAutostartRoot(t)
	for _, exe := range []string{v1, stable} {
		if got := NewAutostart(root, exe).exe; got != stable {
			t.Errorf("autostart path for %s = %s, want %s", exe, got, stable)
		}
	}
	mustSetAutostart(t, NewAutostart(root, v1), true)

	// scoop update: a new version folder, "current" points to it, and the old folder stays.
	v2 := newTestExe(t, filepath.Join(app, "0.3.0"))
	link(filepath.Dir(v2))
	assertAutostart(t, NewAutostart(root, stable), true)
	assertAutostart(t, NewAutostart(root, v2), true)

	// A "current" folder with another program must not be taken.
	other := newTestExe(t, filepath.Join(t.TempDir(), "FlyClip"))
	newTestExe(t, filepath.Join(filepath.Dir(filepath.Dir(other)), "current"))
	if got := NewAutostart(root, other).exe; got != other {
		t.Errorf("autostart path = %s, want %s", got, other)
	}
}

func TestAutostartRefusesAPathThatWindowsWouldIgnore(t *testing.T) {
	a := NewAutostart(newTestAutostartRoot(t), `C:\`+strings.Repeat("д", 260)+`\FlyClip.exe`)
	if err := a.SetEnabled(true); !errors.Is(err, errAutostartPathTooLong) {
		t.Fatalf("SetEnabled error = %v, want errAutostartPathTooLong", err)
	}
	assertAutostart(t, a, false)
}

func TestSilentStartNeverOpensTheBrowser(t *testing.T) {
	for _, tc := range []struct{ silent, firstRun, openUI, want bool }{
		{false, false, false, false},
		{false, true, false, true},
		{false, false, true, true},
		{true, true, true, false},
		{true, false, true, false},
	} {
		if got := shouldOpenUI(tc.silent, tc.firstRun, tc.openUI); got != tc.want {
			t.Errorf("shouldOpenUI(%t, %t, %t) = %t, want %t", tc.silent, tc.firstRun, tc.openUI, got, tc.want)
		}
	}
}
