//go:build windows

package main

import (
	"bytes"
	"image/png"
	"testing"
	"unsafe"
)

func TestGenerateTrayIconPNGAndCreateHICON(t *testing.T) {
	data := generateTrayIconPNG()
	if len(data) == 0 {
		t.Fatal("generateTrayIconPNG returned empty payload")
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Fatalf("unexpected icon dimensions: %dx%d, want 32x32", b.Dx(), b.Dy())
	}

	hIcon, owns := createTrayHICON()
	if hIcon == 0 {
		t.Fatal("createTrayHICON returned 0")
	}
	if owns {
		procDestroyIcon.Call(hIcon)
	}
}

func TestNotifyIconDataWStructSize(t *testing.T) {
	size := unsafe.Sizeof(notifyIconDataW{})
	// On 64-bit Windows sizeof(NOTIFYICONDATAW) is 976 bytes; on 32-bit it is 956 bytes.
	if unsafe.Sizeof(uintptr(0)) == 8 && size != 976 {
		t.Fatalf("amd64 notifyIconDataW size = %d, want 976", size)
	}
	if unsafe.Sizeof(uintptr(0)) == 4 && size != 956 {
		t.Fatalf("386 notifyIconDataW size = %d, want 956", size)
	}
}
