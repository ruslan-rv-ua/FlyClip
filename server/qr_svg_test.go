package main

import (
	"strings"
	"testing"

	"rsc.io/qr"
)

func TestQRCodeToSVGMergesRunsInsideWhiteQuietZone(t *testing.T) {
	// 3×3 grid:
	//   X X .
	//   . . .
	//   X . X
	black := map[[2]int]bool{{0, 0}: true, {1, 0}: true, {0, 2}: true, {2, 2}: true}
	got := qrCodeToSVG(3, func(x, y int) bool { return black[[2]int{x, y}] })

	want := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 11 11" shape-rendering="crispEdges">` +
		`<rect width="11" height="11" fill="#ffffff"/>` +
		`<path fill="#000000" d="M4 4h2v1h-2zM4 6h1v1h-1zM6 6h1v1h-1z"/></svg>`
	if got != want {
		t.Fatalf("qrCodeToSVG =\n%s\nwant\n%s", got, want)
	}
}

func TestPairingPhoneQRURLPrefillsPIN(t *testing.T) {
	if got, want := pairingPhoneQRURL("192.168.1.42", 8765, "0429"), "http://192.168.1.42:8765/?pin=0429"; got != want {
		t.Fatalf("pairingPhoneQRURL = %q, want %q", got, want)
	}
}

func TestQRCodeSVGForPairingURL(t *testing.T) {
	text := pairingPhoneQRURL("192.168.100.123", 48291, "0429")
	svg, err := QRCodeSVG(text)
	if err != nil {
		t.Fatalf("QRCodeSVG: %v", err)
	}
	again, err := QRCodeSVG(text)
	if err != nil || again != svg {
		t.Fatalf("QRCodeSVG must be deterministic (err=%v)", err)
	}

	code, err := qr.Encode(text, qr.M)
	if err != nil {
		t.Fatalf("qr.Encode: %v", err)
	}
	if want := qrCodeToSVG(code.Size, code.Black); svg != want {
		t.Fatal("QRCodeSVG must draw exactly the modules of the level-M QR code for the text")
	}

	// The longest phone address (15-character IPv4, 5-digit port) must stay a small, easy to scan
	// symbol: version 3 (29 modules) or less at level M.
	if code.Size > 29 {
		t.Errorf("QR code for %q has %d modules per side, want at most 29", text, code.Size)
	}
	for _, want := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg"`,
		`shape-rendering="crispEdges"`,
		`fill="#ffffff"`,
		`fill="#000000"`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("QR SVG missing %q", want)
		}
	}
	// The colours are fixed so the code stays readable in the dark theme: no currentColor or CSS.
	for _, unwanted := range []string{"currentColor", "<style", "<script"} {
		if strings.Contains(svg, unwanted) {
			t.Errorf("QR SVG must not contain %q", unwanted)
		}
	}
}
