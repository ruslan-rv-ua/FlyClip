//go:build windows

package main

import (
	"bytes"
	"image/png"
	"testing"
	"time"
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

func TestWindowsTrayRunAndQuitLifecycle(t *testing.T) {
	tray, err := NewWindowsTray(TrayConfig{
		LabelsProvider: func() TrayLabels {
			return TrayLabels{
				Tooltip:      "FlyClip",
				OpenSettings: "Open settings",
				Exit:         "Exit",
			}
		},
	})
	if err != nil {
		t.Fatalf("NewWindowsTray: %v", err)
	}

	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- tray.Run(func() {
			close(ready)
		})
	}()

	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("tray.Run exited before onReady: %v", err)
	case <-time.After(5 * time.Second):
		tray.Quit()
		t.Fatal("timed out waiting for tray.Run onReady")
	}

	tray.RefreshLabels()
	tray.Quit()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("tray.Run returned error after Quit: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for tray.Run to exit after Quit")
	}
}
