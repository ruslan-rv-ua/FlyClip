//go:build windows

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	// silentFlag marks a start by Windows at sign-in: FlyClip then never opens the browser.
	silentFlag = "--silent"

	autostartValueName = "FlyClip"
	// Windows ignores longer commands in the Run key.
	autostartMaxCommandLen = 260

	hkeyCurrentUser = uintptr(0x80000001)
	regSZ           = 1

	rrfRegSZ       = 0x00000002
	rrfRegExpandSZ = 0x00000004
	rrfRegBinary   = 0x00000008
	rrfNoExpand    = 0x10000000

	errRegNotFound = syscall.Errno(2)
	errRegMoreData = syscall.Errno(234)
)

// autostartKeyRoot is the key under HKEY_CURRENT_USER that holds the Run key. The e2e tests build
// FlyClip.exe with another root (-ldflags -X), so they never touch the real autostart.
var autostartKeyRoot = `Software\Microsoft\Windows\CurrentVersion`

var errAutostartPathTooLong = errors.New("the autostart command is longer than Windows allows")

var (
	advapi32               = syscall.NewLazyDLL("advapi32.dll")
	procRegGetValueW       = advapi32.NewProc("RegGetValueW")
	procRegSetKeyValueW    = advapi32.NewProc("RegSetKeyValueW")
	procRegDeleteKeyValueW = advapi32.NewProc("RegDeleteKeyValueW")
)

// Autostart starts this copy of FlyClip when the user signs in to Windows. The registry is the
// source of truth: nothing is written there until the user turns the setting on.
type Autostart struct {
	runKey string
	// approvedKey is where Task Manager and Windows Settings note that the user disabled an entry.
	approvedKey string
	exe         string
}

// NewAutostart manages the autostart entry of the given executable under keyRoot.
func NewAutostart(keyRoot, exe string) *Autostart {
	return &Autostart{
		runKey:      keyRoot + `\Run`,
		approvedKey: keyRoot + `\Explorer\StartupApproved\Run`,
		exe:         stableExePath(exe),
	}
}

// stableExePath returns the path that survives updates. Scoop puts every version into its own
// folder and links "current" beside them to the installed one.
func stableExePath(exe string) string {
	dir, name := filepath.Split(exe)
	current := filepath.Join(filepath.Dir(filepath.Clean(dir)), "current", name)
	if sameFile(current, exe) {
		return current
	}
	return exe
}

func sameFile(a, b string) bool {
	infoA, err := os.Stat(a)
	if err != nil {
		return false
	}
	infoB, err := os.Stat(b)
	return err == nil && os.SameFile(infoA, infoB)
}

func (a *Autostart) command() string {
	return `"` + a.exe + `" ` + silentFlag
}

// isOwn reports whether an autostart command starts this copy of FlyClip.
func (a *Autostart) isOwn(command string) bool {
	exe := autostartCommandExe(command)
	return strings.EqualFold(exe, a.exe) || sameFile(exe, a.exe)
}

func autostartCommandExe(command string) string {
	command = strings.TrimSpace(command)
	if rest, quoted := strings.CutPrefix(command, `"`); quoted {
		exe, _, _ := strings.Cut(rest, `"`)
		return exe
	}
	return command
}

// Enabled reports whether Windows really starts this copy of FlyClip at sign-in.
func (a *Autostart) Enabled() (bool, error) {
	command, found, err := regReadString(a.runKey, autostartValueName)
	if err != nil || !found || !a.isOwn(command) {
		return false, err
	}
	disabled, err := a.disabledInWindows()
	return !disabled && err == nil, err
}

func (a *Autostart) disabledInWindows() (bool, error) {
	data, found, err := regRead(a.approvedKey, autostartValueName, rrfRegBinary)
	if err != nil || !found || len(data) == 0 {
		return false, err
	}
	return data[0]&1 != 0, nil // an odd first byte means "disabled"
}

// SetEnabled adds or completely removes the autostart entry. Turning it off leaves the entry of
// another copy of FlyClip alone.
func (a *Autostart) SetEnabled(on bool) error {
	command, found, err := regReadString(a.runKey, autostartValueName)
	if err != nil {
		return err
	}
	if on {
		if err := a.write(command, found); err != nil {
			return err
		}
	} else {
		if !found || !a.isOwn(command) {
			return nil
		}
		if err := regDelete(a.runKey, autostartValueName); err != nil {
			return err
		}
	}
	return regDelete(a.approvedKey, autostartValueName)
}

// RepairPath corrects the entry after the FlyClip folder was moved. turnedOnHere comes from the
// config.json that moved with it, so another copy of FlyClip never takes the entry over. Without
// an entry, for example on a new PC, it adds nothing.
func (a *Autostart) RepairPath(turnedOnHere bool) (repaired bool, err error) {
	if !turnedOnHere {
		return false, nil
	}
	command, found, err := regReadString(a.runKey, autostartValueName)
	if err != nil || !found || command == a.command() {
		return false, err
	}
	if !a.isOwn(command) {
		if _, statErr := os.Stat(autostartCommandExe(command)); !errors.Is(statErr, fs.ErrNotExist) {
			return false, nil
		}
	}
	if err := a.write(command, true); err != nil {
		return false, err
	}
	return true, nil
}

func (a *Autostart) write(old string, found bool) error {
	command := a.command()
	if found && old == command {
		return nil
	}
	text, err := syscall.UTF16FromString(command)
	if err != nil {
		return err
	}
	if len(text)-1 > autostartMaxCommandLen {
		return errAutostartPathTooLong
	}
	return regWrite(a.runKey, autostartValueName, regSZ, unsafe.Slice((*byte)(unsafe.Pointer(&text[0])), len(text)*2))
}

// ---------------------------------------------------------------------------------------------
// Values under HKEY_CURRENT_USER

func regReadString(key, name string) (string, bool, error) {
	data, found, err := regRead(key, name, rrfRegSZ|rrfRegExpandSZ|rrfNoExpand)
	if err != nil || !found || len(data) < 2 {
		return "", found, err
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&data[0])), len(data)/2)), true, nil
}

func regRead(key, name string, flags uint32) (data []byte, found bool, err error) {
	keyPtr, namePtr, err := regNames(key, name)
	if err != nil {
		return nil, false, err
	}
	size := uint32(1024)
	for {
		buf := make([]byte, size)
		r, _, _ := procRegGetValueW.Call(
			hkeyCurrentUser,
			uintptr(unsafe.Pointer(keyPtr)),
			uintptr(unsafe.Pointer(namePtr)),
			uintptr(flags),
			0,
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(&size)),
		)
		switch code := syscall.Errno(r); code {
		case 0:
			return buf[:size], true, nil
		case errRegNotFound:
			return nil, false, nil
		case errRegMoreData: // size now holds the needed length
		default:
			return nil, false, fmt.Errorf("read registry value %s\\%s: %w", key, name, code)
		}
	}
}

func regWrite(key, name string, valueType uint32, data []byte) error {
	keyPtr, namePtr, err := regNames(key, name)
	if err != nil {
		return err
	}
	r, _, _ := procRegSetKeyValueW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(keyPtr)),
		uintptr(unsafe.Pointer(namePtr)),
		uintptr(valueType),
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(len(data)),
	)
	if r != 0 {
		return fmt.Errorf("write registry value %s\\%s: %w", key, name, syscall.Errno(r))
	}
	return nil
}

func regDelete(key, name string) error {
	keyPtr, namePtr, err := regNames(key, name)
	if err != nil {
		return err
	}
	r, _, _ := procRegDeleteKeyValueW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(keyPtr)),
		uintptr(unsafe.Pointer(namePtr)),
	)
	if r != 0 && syscall.Errno(r) != errRegNotFound {
		return fmt.Errorf("delete registry value %s\\%s: %w", key, name, syscall.Errno(r))
	}
	return nil
}

func regNames(key, name string) (keyPtr, namePtr *uint16, err error) {
	if keyPtr, err = syscall.UTF16PtrFromString(key); err != nil {
		return nil, nil, err
	}
	namePtr, err = syscall.UTF16PtrFromString(name)
	return keyPtr, namePtr, err
}
