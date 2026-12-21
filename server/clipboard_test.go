//go:build windows

package main

import (
	"os"
	"testing"
)

func TestUTF16RoundTrip(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "ascii", in: "hello FlyClip 123", want: "hello FlyClip 123"},
		{name: "ukrainian", in: "Привіт, FlyClip! ЇїЄєҐґ", want: "Привіт, FlyClip! ЇїЄєҐґ"},
		{name: "multiline", in: "line1\r\nline2\nline3", want: "line1\r\nline2\nline3"},
		{name: "emoji surrogate pairs", in: "🚀📋🇺🇦 OK", want: "🚀📋🇺🇦 OK"},
		{name: "embedded nul stripped", in: "abc\x00def", want: "abcdef"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u16 := encodeUTF16(tc.in)
			if len(u16) == 0 || u16[len(u16)-1] != 0 {
				t.Fatalf("encodeUTF16(%q) must end with NUL terminator", tc.in)
			}
			got := decodeUTF16(u16)
			if got != tc.want {
				t.Fatalf("round-trip got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDecodeUTF16EdgeCases(t *testing.T) {
	// Buffer without NUL terminator must decode safely without out-of-bounds access.
	noNul := []uint16{'O', 'K'}
	if got := decodeUTF16(noNul); got != "OK" {
		t.Fatalf("decodeUTF16(noNul) = %q, want %q", got, "OK")
	}

	// Trailing garbage after first NUL must be ignored.
	withGarbage := []uint16{'H', 'i', 0, 'X', 'Y', 'Z'}
	if got := decodeUTF16(withGarbage); got != "Hi" {
		t.Fatalf("decodeUTF16(withGarbage) = %q, want %q", got, "Hi")
	}

	// Empty slice returns empty string.
	if got := decodeUTF16(nil); got != "" {
		t.Fatalf("decodeUTF16(nil) = %q, want empty", got)
	}
}

func TestWindowsClipboardLive(t *testing.T) {
	if os.Getenv("FLYCLIP_TEST_WIN32_CLIPBOARD") != "1" {
		t.Skip("set FLYCLIP_TEST_WIN32_CLIPBOARD=1 to run live Win32 clipboard test")
	}

	cb := NewWindowsClipboard()
	want := "Привіт із FlyClip! 🚀\nРядок 2"

	if err := cb.SetText(want); err != nil {
		t.Fatalf("SetText: %v", err)
	}
	got, err := cb.GetText()
	if err != nil {
		t.Fatalf("GetText: %v", err)
	}
	if got != want {
		t.Fatalf("GetText() = %q, want %q", got, want)
	}

	if err := cb.SetText(""); err != nil {
		t.Fatalf("SetText empty: %v", err)
	}
	gotEmpty, err := cb.GetText()
	if err != nil {
		t.Fatalf("GetText after clear: %v", err)
	}
	if gotEmpty != "" {
		t.Fatalf("GetText() after clear = %q, want empty", gotEmpty)
	}
}
