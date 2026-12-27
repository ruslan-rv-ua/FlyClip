package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"rsc.io/qr"
)

// qrQuietZoneModules is the white border around the QR symbol required by the QR spec (4 modules).
const qrQuietZoneModules = 4

// QRCodeSVG encodes text as a QR code (error correction level M) and renders it as a small,
// self-contained SVG: black modules on an always-white background with a 4-module quiet zone,
// so phone cameras can read it regardless of the Web UI colour theme.
func QRCodeSVG(text string) (string, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", fmt.Errorf("encode QR code: %w", err)
	}
	return qrCodeToSVG(code.Size, code.Black), nil
}

// qrCodeToSVG draws a size×size module grid as one <path>, merging horizontal runs of black modules.
func qrCodeToSVG(size int, black func(x, y int) bool) string {
	total := size + 2*qrQuietZoneModules
	totalStr := strconv.Itoa(total)

	var path strings.Builder
	for y := 0; y < size; y++ {
		for x := 0; x < size; {
			if !black(x, y) {
				x++
				continue
			}
			run := 1
			for x+run < size && black(x+run, y) {
				run++
			}
			fmt.Fprintf(&path, "M%d %dh%dv1h-%dz", x+qrQuietZoneModules, y+qrQuietZoneModules, run, run)
			x += run
		}
	}

	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 `)
	b.WriteString(totalStr + " " + totalStr)
	b.WriteString(`" shape-rendering="crispEdges">`)
	b.WriteString(`<rect width="` + totalStr + `" height="` + totalStr + `" fill="#ffffff"/>`)
	b.WriteString(`<path fill="#000000" d="`)
	b.WriteString(path.String())
	b.WriteString(`"/></svg>`)
	return b.String()
}

// pairingPhoneURL is the address of the page that the user opens on the phone to get the plugin.
func pairingPhoneURL(ip string, lanPort int) string {
	return fmt.Sprintf("http://%s:%d", ip, lanPort)
}

// pairingPhoneQRURL is the address encoded in the Wi-Fi transfer QR code: the phone page on the LAN
// port with the one-time code prefilled through ?pin=. Opening it only fills in the form; the file
// is still sent only after the form button is pressed (POST), so camera previews cannot use it up.
func pairingPhoneQRURL(ip string, lanPort int, pin string) string {
	return pairingPhoneURL(ip, lanPort) + "/?pin=" + url.QueryEscape(pin)
}
