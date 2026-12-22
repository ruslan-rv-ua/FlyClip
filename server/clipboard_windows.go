//go:build windows

package main

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	cfUnicodeText           = 13
	gmemMoveable            = 0x0002
	clipboardOpenAttempts   = 10
	clipboardOpenRetryDelay = 15 * time.Millisecond
)

var (
	user32                         = syscall.NewLazyDLL("user32.dll")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSetClipboardData           = user32.NewProc("SetClipboardData")

	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	procGlobalAlloc   = kernel32.NewProc("GlobalAlloc")
	procGlobalFree    = kernel32.NewProc("GlobalFree")
	procGlobalLock    = kernel32.NewProc("GlobalLock")
	procGlobalUnlock  = kernel32.NewProc("GlobalUnlock")
	procGlobalSize    = kernel32.NewProc("GlobalSize")
	procRtlMoveMemory = kernel32.NewProc("RtlMoveMemory")
)

// Clipboard defines UTF-8 text clipboard operations.
type Clipboard interface {
	GetText() (string, error)
	SetText(text string) error
}

// WindowsClipboard accesses the Windows clipboard directly via Win32 API without CGO.
type WindowsClipboard struct {
	mu sync.Mutex
}

// NewWindowsClipboard constructs a Win32-backed Clipboard implementation.
func NewWindowsClipboard() *WindowsClipboard {
	return &WindowsClipboard{}
}

// GetText reads UTF-8 text from the Windows clipboard.
// When the clipboard is empty or holds non-text data (such as an image or file list),
// it returns an empty string and nil error.
func (w *WindowsClipboard) GetText() (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := openClipboardWithRetry(); err != nil {
		return "", err
	}
	defer procCloseClipboard.Call()

	avail, _, _ := procIsClipboardFormatAvailable.Call(cfUnicodeText)
	if avail == 0 {
		return "", nil
	}

	hMem, _, callErr := procGetClipboardData.Call(cfUnicodeText)
	if hMem == 0 {
		// Treat missing/unavailable text handle as empty clipboard rather than crashing.
		if availNow, _, _ := procIsClipboardFormatAvailable.Call(cfUnicodeText); availNow == 0 {
			return "", nil
		}
		return "", fmt.Errorf("GetClipboardData: %w", callErr)
	}

	sizeBytes, _, _ := procGlobalSize.Call(hMem)
	if sizeBytes < 2 {
		return "", nil
	}

	ptr, _, callErr := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return "", fmt.Errorf("GlobalLock: %w", callErr)
	}
	defer procGlobalUnlock.Call(hMem)

	buf := make([]uint16, sizeBytes/2)
	procRtlMoveMemory.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		ptr,
		uintptr(len(buf)*2),
	)

	return decodeUTF16(buf), nil
}

// SetText writes UTF-8 text to the Windows clipboard.
// Passing an empty string clears the clipboard.
func (w *WindowsClipboard) SetText(text string) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := openClipboardWithRetry(); err != nil {
		return err
	}
	defer procCloseClipboard.Call()

	if r, _, callErr := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("EmptyClipboard: %w", callErr)
	}

	if text == "" {
		return nil
	}

	u16 := encodeUTF16(text)
	byteLen := uintptr(len(u16) * 2)

	hMem, _, callErr := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc: %w", callErr)
	}

	ptr, _, callErr := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock: %w", callErr)
	}

	procRtlMoveMemory.Call(
		ptr,
		uintptr(unsafe.Pointer(&u16[0])),
		byteLen,
	)
	procGlobalUnlock.Call(hMem)

	if r, _, callErr := procSetClipboardData.Call(cfUnicodeText, hMem); r == 0 {
		// Ownership stays with the caller if SetClipboardData fails.
		procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData: %w", callErr)
	}

	return nil
}

func openClipboardWithRetry() error {
	var lastErr error
	for attempt := range clipboardOpenAttempts {
		r, _, callErr := procOpenClipboard.Call(0)
		if r != 0 {
			return nil
		}
		lastErr = callErr
		if attempt+1 < clipboardOpenAttempts {
			time.Sleep(clipboardOpenRetryDelay)
		}
	}
	return fmt.Errorf("OpenClipboard: %w", lastErr)
}

// encodeUTF16 converts a UTF-8 string into a NUL-terminated UTF-16 slice suitable for CF_UNICODETEXT.
func encodeUTF16(text string) []uint16 {
	cleaned := strings.ReplaceAll(text, "\x00", "")
	encoded := utf16.Encode([]rune(cleaned))
	return append(encoded, 0)
}

// decodeUTF16 decodes a UTF-16 buffer up to the first NUL terminator (or end of buffer) into UTF-8.
func decodeUTF16(buf []uint16) string {
	n := len(buf)
	for i, v := range buf {
		if v == 0 {
			n = i
			break
		}
	}
	if n == 0 {
		return ""
	}
	return string(utf16.Decode(buf[:n]))
}
