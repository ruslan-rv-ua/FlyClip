//go:build windows

package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

var (
	procGetMenuItemCount = user32.NewProc("GetMenuItemCount")
	procGetMenuItemID    = user32.NewProc("GetMenuItemID")
	procGetMenuStringW   = user32.NewProc("GetMenuStringW")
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
				OpenLog:      "Open log",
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

func TestWindowsTrayPopupMenuIncludesOpenLogAndCreatesFileOnDemand(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	logger := NewActivityLogger(ActivityLoggerConfig{DataDir: dataDir})

	openedCh := make(chan string, 1)
	tray, err := NewWindowsTray(TrayConfig{
		LabelsProvider: func() TrayLabels {
			return TrayLabels{
				Tooltip:      "FlyClip",
				OpenSettings: "Відкрити налаштування",
				OpenLog:      "Відкрити журнал",
				Exit:         "Вихід",
			}
		},
		OnOpenLog: func() {
			var gotPath string
			if err := openActivityLogFile(logger, func(p string) error {
				gotPath = p
				return nil
			}); err == nil {
				openedCh <- gotPath
			}
		},
	})
	if err != nil {
		t.Fatalf("NewWindowsTray: %v", err)
	}

	hMenu := tray.buildPopupMenu()
	if hMenu == 0 {
		t.Fatal("buildPopupMenu returned 0")
	}
	defer procDestroyMenu.Call(hMenu)

	count, _, _ := procGetMenuItemCount.Call(hMenu)
	// Expected items: 0=OpenSettings, 1=OpenLog, 2=Separator, 3=Exit.
	if count != 4 {
		t.Fatalf("menu item count = %d, want 4", count)
	}

	readMenuLabel := func(pos uintptr) string {
		const mfByPosition = 0x00000400
		var buf [128]uint16
		n, _, _ := procGetMenuStringW.Call(hMenu, pos, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), mfByPosition)
		return syscall.UTF16ToString(buf[:n])
	}

	id0, _, _ := procGetMenuItemID.Call(hMenu, 0)
	id1, _, _ := procGetMenuItemID.Call(hMenu, 1)
	id3, _, _ := procGetMenuItemID.Call(hMenu, 3)
	if id0 != cmdOpenSettings || id1 != cmdOpenLog || id3 != cmdExit {
		t.Fatalf("unexpected menu IDs: pos0=%d pos1=%d pos3=%d", id0, id1, id3)
	}
	if got := readMenuLabel(1); got != "Відкрити журнал" {
		t.Fatalf("menu pos 1 label = %q, want %q", got, "Відкрити журнал")
	}

	tray.dispatchMenuCommand(cmdOpenLog)
	select {
	case gotPath := <-openedCh:
		if gotPath != LogPath(dataDir) {
			t.Fatalf("opened log path = %q, want %q", gotPath, LogPath(dataDir))
		}
		if _, err := os.Stat(gotPath); err != nil {
			t.Fatalf("expected flyclip.log to be created when absent: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for OnOpenLog callback")
	}
}
