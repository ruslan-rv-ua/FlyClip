//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	singleInstanceMutexName = `Local\FlyClip_SingleInstance`
	errAlreadyExists        = syscall.Errno(183)

	swShowNormal    = 1
	seErrNoAssoc    = 31
	mbOK            = 0x00000000
	mbIconError     = 0x00000010
	mbSetForeground = 0x00010000
)

var (
	procCreateMutexW = kernel32.NewProc("CreateMutexW")
	procMessageBoxW  = user32.NewProc("MessageBoxW")

	shell32           = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
)

// SingleInstanceLock holds a Win32 named mutex handle for the lifetime of the process.
type SingleInstanceLock struct {
	handle syscall.Handle
}

// AcquireSingleInstance acquires a named Win32 mutex to ensure only one FlyClip instance
// runs per Windows user session. When another instance already holds the mutex, it returns
// (nil, true, nil).
func AcquireSingleInstance(name string) (*SingleInstanceLock, bool, error) {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, false, fmt.Errorf("encode mutex name: %w", err)
	}

	h, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	if h == 0 {
		return nil, false, fmt.Errorf("CreateMutexW: %w", callErr)
	}

	if callErr == errAlreadyExists {
		_ = syscall.CloseHandle(syscall.Handle(h))
		return nil, true, nil
	}

	return &SingleInstanceLock{handle: syscall.Handle(h)}, false, nil
}

// Release closes the underlying Win32 mutex handle.
func (l *SingleInstanceLock) Release() {
	if l == nil || l.handle == 0 {
		return
	}
	_ = syscall.CloseHandle(l.handle)
	l.handle = 0
}

// ReadExistingUIPort reads ui_port from dataDir\config.json if present and valid,
// otherwise returning DefaultUIPort.
func ReadExistingUIPort(dataDir string) int {
	raw, err := os.ReadFile(ConfigPath(dataDir))
	if err != nil {
		return DefaultUIPort
	}
	var partial struct {
		UIPort int `json:"ui_port"`
	}
	if err := json.Unmarshal(raw, &partial); err != nil {
		return DefaultUIPort
	}
	if partial.UIPort < 1 || partial.UIPort > 65535 {
		return DefaultUIPort
	}
	return partial.UIPort
}

// OpenBrowserURL launches rawURL in the user's default Windows web browser via ShellExecuteW.
func OpenBrowserURL(rawURL string) error {
	return shellExecuteOpen(rawURL, "")
}

// OpenLocalPath opens a local file or directory using the default Windows shell handler
// (File Explorer for folders, default text/.log editor for files), falling back to notepad.exe
// when .log has no registered file association.
func OpenLocalPath(targetPath string) error {
	err := shellExecuteOpen(targetPath, "")
	if err == nil {
		return nil
	}
	if strings.EqualFold(filepath.Ext(targetPath), ".log") && strings.Contains(err.Error(), fmt.Sprintf("code=%d ", seErrNoAssoc)) {
		quotedArg := `"` + strings.ReplaceAll(targetPath, `"`, `\"`) + `"`
		return shellExecuteOpen("notepad.exe", quotedArg)
	}
	return err
}

func shellExecuteOpen(target, params string) error {
	verbPtr, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	targetPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var paramsPtr uintptr
	if params != "" {
		p, pErr := syscall.UTF16PtrFromString(params)
		if pErr != nil {
			return pErr
		}
		paramsPtr = uintptr(unsafe.Pointer(p))
	}

	r, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(targetPtr)),
		paramsPtr,
		0,
		swShowNormal,
	)
	if r <= 32 {
		return fmt.Errorf("ShellExecuteW(%s): code=%d (%w)", target, r, callErr)
	}
	return nil
}

// ShowErrorDialog displays a native accessible Win32 error MessageBoxW (used in -H windowsgui builds).
func ShowErrorDialog(title, message string) {
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	msgPtr, err := syscall.UTF16PtrFromString(message)
	if err != nil {
		return
	}
	procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(msgPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		mbOK|mbIconError|mbSetForeground,
	)
}
