package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// generateTrayIconPNG renders a crisp 32x32 RGBA clipboard icon encoded as PNG bytes
// suitable for Win32 CreateIconFromResourceEx (Vista+ supports PNG icon payloads natively).
func generateTrayIconPNG() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	boardBg := color.NRGBA{R: 37, G: 99, B: 235, A: 255}     // Blue board
	boardBorder := color.NRGBA{R: 29, G: 78, B: 216, A: 255} // Darker blue outline
	clipMetal := color.NRGBA{R: 226, G: 232, B: 240, A: 255} // Light clip top
	paper := color.NRGBA{R: 255, G: 255, B: 255, A: 255}     // White clipboard sheet
	line := color.NRGBA{R: 37, G: 99, B: 235, A: 255}        // Text/signal lines

	fillRect := func(x0, y0, x1, y1 int, c color.NRGBA) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}

	// Clipboard body (rounded corners via inset).
	fillRect(5, 6, 27, 30, boardBorder)
	fillRect(6, 7, 26, 29, boardBg)
	// Clip header at top center.
	fillRect(11, 2, 21, 9, boardBorder)
	fillRect(12, 3, 20, 8, clipMetal)
	// Inner paper sheet.
	fillRect(9, 10, 23, 26, paper)
	// Three horizontal lines representing clipboard text.
	fillRect(11, 13, 21, 15, line)
	fillRect(11, 17, 21, 19, line)
	fillRect(11, 21, 18, 23, line)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}
