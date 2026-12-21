//go:build windows

package main

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	wmNull           = 0x0000
	wmDestroy        = 0x0002
	wmContextMenu    = 0x007B
	wmLButtonUp      = 0x0202
	wmRButtonUp      = 0x0205
	wmApp            = 0x8000
	wmTrayCallback   = wmApp + 1
	wmTrayRefreshTip = wmApp + 2
	wmTrayQuit       = wmApp + 3

	ninSelect    = 0x0400
	ninKeySelect = 0x0401

	nimAdd        = 0x00000000
	nimModify     = 0x00000001
	nimDelete     = 0x00000002
	nimSetVersion = 0x00000004

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	notifyIconVersion4 = 4
	trayIconID         = 1

	mfString       = 0x00000000
	mfSeparator    = 0x00000800
	tpmRightButton = 0x0002
	tpmNoNotify    = 0x0080
	tpmReturnCmd   = 0x0100

	idiApplication = 32512
	lrDefaultColor = 0x00000000
	iconVersion3   = 0x00030000

	cmdOpenSettings = 1001
	cmdExit         = 1002
	cmdOpenLog      = 1003
)

var (
	procGetModuleHandleW        = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW        = user32.NewProc("RegisterClassExW")
	procUnregisterClassW        = user32.NewProc("UnregisterClassW")
	procCreateWindowExW         = user32.NewProc("CreateWindowExW")
	procDestroyWindow           = user32.NewProc("DestroyWindow")
	procDefWindowProcW          = user32.NewProc("DefWindowProcW")
	procGetMessageW             = user32.NewProc("GetMessageW")
	procTranslateMessage        = user32.NewProc("TranslateMessage")
	procDispatchMessageW        = user32.NewProc("DispatchMessageW")
	procPostMessageW            = user32.NewProc("PostMessageW")
	procPostQuitMessage         = user32.NewProc("PostQuitMessage")
	procRegisterWindowMessageW  = user32.NewProc("RegisterWindowMessageW")
	procCreatePopupMenu         = user32.NewProc("CreatePopupMenu")
	procAppendMenuW             = user32.NewProc("AppendMenuW")
	procTrackPopupMenuEx        = user32.NewProc("TrackPopupMenuEx")
	procDestroyMenu             = user32.NewProc("DestroyMenu")
	procSetForegroundWindow     = user32.NewProc("SetForegroundWindow")
	procGetCursorPos            = user32.NewProc("GetCursorPos")
	procLoadIconW               = user32.NewProc("LoadIconW")
	procCreateIconFromResource  = user32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon             = user32.NewProc("DestroyIcon")
	procFindWindowW             = user32.NewProc("FindWindowW")
	procShellNotifyIconW        = shell32.NewProc("Shell_NotifyIconW")
)

type winPoint struct {
	x int32
	y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      winPoint
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         winGUID
	hBalloonIcon     uintptr
}

// TrayLabels holds the localized strings shown by the system tray icon and popup menu.
type TrayLabels struct {
	Tooltip      string
	OpenSettings string
	OpenLog      string
	Exit         string
}

// TrayConfig configures the Win32 system tray icon.
type TrayConfig struct {
	LabelsProvider func() TrayLabels
	OnOpenSettings func()
	OnOpenLog      func()
	OnExit         func()
}

// WindowsTray manages a pure-Win32 notification area icon and context menu.
type WindowsTray struct {
	labelsProvider func() TrayLabels
	onOpenSettings func()
	onOpenLog      func()
	onExit         func()

	mu               sync.Mutex
	hwnd             uintptr
	hIcon            uintptr
	ownsIcon         bool
	iconAdded        bool
	useVersion4      bool
	taskbarCreatedID uint32
	quitPending      bool
	closed           bool
}

var (
	activeTrayMu sync.RWMutex
	activeTray   *WindowsTray
)

// NewWindowsTray constructs a WindowsTray controller.
func NewWindowsTray(cfg TrayConfig) (*WindowsTray, error) {
	if cfg.LabelsProvider == nil {
		return nil, errors.New("WindowsTray requires LabelsProvider")
	}
	return &WindowsTray{
		labelsProvider: cfg.LabelsProvider,
		onOpenSettings: cfg.OnOpenSettings,
		onOpenLog:      cfg.OnOpenLog,
		onExit:         cfg.OnExit,
	}, nil
}

// Run creates the hidden tray window, registers the notification icon, and pumps
// the Win32 message loop until Quit is called or the user selects Exit.
// It calls onReady (if non-nil) once the tray icon is registered.
func (t *WindowsTray) Run(onReady func()) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	activeTrayMu.Lock()
	activeTray = t
	activeTrayMu.Unlock()
	defer func() {
		activeTrayMu.Lock()
		if activeTray == t {
			activeTray = nil
		}
		activeTrayMu.Unlock()
	}()

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	className, err := syscall.UTF16PtrFromString("FlyClipTrayWindowClass")
	if err != nil {
		return err
	}
	windowTitle, err := syscall.UTF16PtrFromString("FlyClip")
	if err != nil {
		return err
	}

	taskbarMsgName, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	tbID, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(taskbarMsgName)))
	t.taskbarCreatedID = uint32(tbID)

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(trayWndProc),
		hInstance:     hInstance,
		lpszClassName: className,
	}
	if atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return fmt.Errorf("RegisterClassExW: %w", callErr)
	}
	defer procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), hInstance)

	hwnd, _, callErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(windowTitle)),
		0,
		0, 0, 0, 0,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW: %w", callErr)
	}

	hIcon, ownsIcon := createTrayHICON()

	t.mu.Lock()
	t.hwnd = hwnd
	t.hIcon = hIcon
	t.ownsIcon = ownsIcon
	t.mu.Unlock()

	defer func() {
		t.removeIcon()
		t.mu.Lock()
		icon := t.hIcon
		owns := t.ownsIcon
		t.hwnd = 0
		t.hIcon = 0
		t.closed = true
		t.mu.Unlock()
		if owns && icon != 0 {
			procDestroyIcon.Call(icon)
		}
	}()

	if err := t.addIcon(); err != nil {
		if hasShellTrayWindow() {
			procDestroyWindow.Call(hwnd)
			return err
		}
		// Explorer taskbar is not present on this desktop yet (e.g. early Windows logon
		// before explorer.exe finishes starting, Explorer restart, or headless desktop).
		// Keep the message loop running and register the icon on TaskbarCreated.
	}

	t.mu.Lock()
	shouldQuit := t.quitPending
	t.mu.Unlock()
	if shouldQuit {
		procPostMessageW.Call(hwnd, wmTrayQuit, 0, 0)
	} else if onReady != nil {
		onReady()
	}

	var msg winMsg
	for {
		ret, _, getErr := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		switch int32(ret) {
		case -1:
			return fmt.Errorf("GetMessageW: %w", getErr)
		case 0:
			return nil
		default:
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
}

// RefreshLabels updates the tray icon tooltip safely on the UI thread.
// Menu strings are refreshed dynamically every time the popup menu is opened.
func (t *WindowsTray) RefreshLabels() {
	t.mu.Lock()
	hwnd := t.hwnd
	closed := t.closed
	t.mu.Unlock()
	if hwnd != 0 && !closed {
		procPostMessageW.Call(hwnd, wmTrayRefreshTip, 0, 0)
	}
}

// Quit requests the tray message loop to remove the icon and exit cleanly.
func (t *WindowsTray) Quit() {
	t.mu.Lock()
	t.quitPending = true
	hwnd := t.hwnd
	closed := t.closed
	t.mu.Unlock()
	if hwnd != 0 && !closed {
		procPostMessageW.Call(hwnd, wmTrayQuit, 0, 0)
	}
}

func (t *WindowsTray) addIcon() error {
	labels := t.labelsProvider()
	nid := t.newNotifyIconData(labels.Tooltip)
	nid.uFlags = nifMessage | nifIcon | nifTip

	r, _, callErr := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	if r == 0 {
		return fmt.Errorf("Shell_NotifyIconW(NIM_ADD): %w", callErr)
	}

	nid.uVersion = notifyIconVersion4
	vRet, _, _ := procShellNotifyIconW.Call(nimSetVersion, uintptr(unsafe.Pointer(&nid)))
	t.mu.Lock()
	t.iconAdded = true
	t.useVersion4 = vRet != 0
	t.mu.Unlock()
	return nil
}

func hasShellTrayWindow() bool {
	cls, err := syscall.UTF16PtrFromString("Shell_TrayWnd")
	if err != nil {
		return false
	}
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
	return hwnd != 0
}

func (t *WindowsTray) modifyTooltip() {
	t.mu.Lock()
	added := t.iconAdded
	t.mu.Unlock()
	if !added {
		_ = t.addIcon()
		return
	}
	labels := t.labelsProvider()
	nid := t.newNotifyIconData(labels.Tooltip)
	nid.uFlags = nifTip
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (t *WindowsTray) removeIcon() {
	t.mu.Lock()
	hwnd := t.hwnd
	added := t.iconAdded
	t.iconAdded = false
	t.mu.Unlock()
	if hwnd == 0 || !added {
		return
	}
	nid := notifyIconDataW{
		cbSize: uint32(unsafe.Sizeof(notifyIconDataW{})),
		hWnd:   hwnd,
		uID:    trayIconID,
	}
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func (t *WindowsTray) newNotifyIconData(tooltip string) notifyIconDataW {
	t.mu.Lock()
	hwnd := t.hwnd
	hIcon := t.hIcon
	t.mu.Unlock()

	nid := notifyIconDataW{
		cbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		hWnd:             hwnd,
		uID:              trayIconID,
		uCallbackMessage: wmTrayCallback,
		hIcon:            hIcon,
	}
	copyUTF16Z(nid.szTip[:], tooltip)
	return nid
}

func (t *WindowsTray) buildPopupMenu() uintptr {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return 0
	}

	labels := t.labelsProvider()
	openPtr, _ := syscall.UTF16PtrFromString(labels.OpenSettings)
	procAppendMenuW.Call(hMenu, mfString, cmdOpenSettings, uintptr(unsafe.Pointer(openPtr)))

	if strings.TrimSpace(labels.OpenLog) != "" {
		openLogPtr, _ := syscall.UTF16PtrFromString(labels.OpenLog)
		procAppendMenuW.Call(hMenu, mfString, cmdOpenLog, uintptr(unsafe.Pointer(openLogPtr)))
	}

	exitPtr, _ := syscall.UTF16PtrFromString(labels.Exit)
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	procAppendMenuW.Call(hMenu, mfString, cmdExit, uintptr(unsafe.Pointer(exitPtr)))
	return hMenu
}

func (t *WindowsTray) dispatchMenuCommand(cmd uintptr) {
	switch cmd {
	case cmdOpenSettings:
		if t.onOpenSettings != nil {
			go t.onOpenSettings()
		}
	case cmdOpenLog:
		if t.onOpenLog != nil {
			go t.onOpenLog()
		}
	case cmdExit:
		if t.onExit != nil {
			go t.onExit()
		}
		t.Quit()
	}
}

func (t *WindowsTray) showContextMenu(anchorWParam uintptr) {
	t.mu.Lock()
	hwnd := t.hwnd
	useV4 := t.useVersion4
	t.mu.Unlock()
	if hwnd == 0 {
		return
	}

	hMenu := t.buildPopupMenu()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	var pt winPoint
	if useV4 && anchorWParam != 0 {
		pt.x = int32(int16(anchorWParam & 0xFFFF))
		pt.y = int32(int16((anchorWParam >> 16) & 0xFFFF))
	} else {
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	}

	procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenuEx.Call(
		hMenu,
		tpmReturnCmd|tpmRightButton|tpmNoNotify,
		uintptr(pt.x),
		uintptr(pt.y),
		hwnd,
		0,
	)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)

	t.dispatchMenuCommand(cmd)
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	activeTrayMu.RLock()
	tray := activeTray
	activeTrayMu.RUnlock()

	if tray == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return ret
	}

	if tray.taskbarCreatedID != 0 && msg == tray.taskbarCreatedID {
		_ = tray.addIcon()
		return 0
	}

	switch msg {
	case wmTrayCallback:
		event := uint32(lParam & 0xFFFF)
		tray.mu.Lock()
		useV4 := tray.useVersion4
		tray.mu.Unlock()

		if useV4 {
			switch event {
			case ninSelect, ninKeySelect:
				if tray.onOpenSettings != nil {
					go tray.onOpenSettings()
				}
			case wmContextMenu:
				tray.showContextMenu(wParam)
			}
		} else {
			switch uint32(lParam) {
			case wmLButtonUp:
				if tray.onOpenSettings != nil {
					go tray.onOpenSettings()
				}
			case wmRButtonUp, wmContextMenu:
				tray.showContextMenu(0)
			}
		}
		return 0

	case wmTrayRefreshTip:
		tray.modifyTooltip()
		return 0

	case wmTrayQuit:
		tray.removeIcon()
		procDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func createTrayHICON() (uintptr, bool) {
	pngBytes := generateTrayIconPNG()
	if len(pngBytes) > 0 {
		hIcon, _, _ := procCreateIconFromResource.Call(
			uintptr(unsafe.Pointer(&pngBytes[0])),
			uintptr(len(pngBytes)),
			1, // fIcon = TRUE
			iconVersion3,
			32,
			32,
			lrDefaultColor,
		)
		if hIcon != 0 {
			return hIcon, true
		}
	}
	hIcon, _, _ := procLoadIconW.Call(0, idiApplication)
	return hIcon, false
}

func copyUTF16Z(dst []uint16, s string) {
	if len(dst) == 0 {
		return
	}
	encoded := utf16.Encode([]rune(s))
	maxChars := len(dst) - 1
	if len(encoded) > maxChars {
		encoded = encoded[:maxChars]
	}
	copy(dst, encoded)
	dst[len(encoded)] = 0
}
