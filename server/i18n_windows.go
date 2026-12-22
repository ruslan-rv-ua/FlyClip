//go:build windows

package main

import (
	"unicode/utf16"
	"unsafe"
)

const (
	muiLanguageName     = 0x08
	localeNameMaxLength = 85
)

var (
	procGetUserPreferredUILanguages = kernel32.NewProc("GetUserPreferredUILanguages")
	procGetUserDefaultLocaleName    = kernel32.NewProc("GetUserDefaultLocaleName")
)

// detectSystemLocale queries Windows for the current user's preferred UI language
// (with fallback to regional locale name) and returns a normalized primary tag (e.g. "uk").
func detectSystemLocale() string {
	var numLangs uint32
	var bufSize uint32
	r, _, _ := procGetUserPreferredUILanguages.Call(
		muiLanguageName,
		uintptr(unsafe.Pointer(&numLangs)),
		0,
		uintptr(unsafe.Pointer(&bufSize)),
	)
	if r != 0 && bufSize > 1 {
		buf := make([]uint16, bufSize)
		r2, _, _ := procGetUserPreferredUILanguages.Call(
			muiLanguageName,
			uintptr(unsafe.Pointer(&numLangs)),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(&bufSize)),
		)
		if r2 != 0 {
			// Buffer is double-NUL terminated; the first NUL-terminated string is the top UI language.
			first := decodeUTF16(buf)
			if norm := NormalizeLocale(first); norm != "" {
				return norm
			}
		}
	}

	var buf [localeNameMaxLength]uint16
	n, _, _ := procGetUserDefaultLocaleName.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	if n > 1 {
		tag := string(utf16.Decode(buf[:n-1]))
		if norm := NormalizeLocale(tag); norm != "" {
			return norm
		}
	}
	return DefaultLocale
}
