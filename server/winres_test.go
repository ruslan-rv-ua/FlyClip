package main

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"testing"
)

// The exe icon is the tray drawing enlarged 8 times. If the tray drawing changes, this
// fails until winres/icon.png is redrawn from it.
func TestExeIconMatchesTrayIcon(t *testing.T) {
	tray, err := png.Decode(bytes.NewReader(generateTrayIconPNG()))
	if err != nil {
		t.Fatalf("decode tray icon: %v", err)
	}
	raw, err := os.ReadFile("winres/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	exe, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode winres/icon.png: %v", err)
	}
	const scale = 8
	if got, want := exe.Bounds().Size(), tray.Bounds().Size().Mul(scale); got != want {
		t.Fatalf("winres/icon.png is %v, want %v", got, want)
	}
	for y := range exe.Bounds().Dy() {
		for x := range exe.Bounds().Dx() {
			got := color.NRGBAModel.Convert(exe.At(x, y))
			want := color.NRGBAModel.Convert(tray.At(x/scale, y/scale))
			if got != want {
				t.Fatalf("winres/icon.png pixel (%d,%d) = %v, tray icon has %v", x, y, got, want)
			}
		}
	}
}
