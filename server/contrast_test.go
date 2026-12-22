package main

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// themeColors returns the #rrggbb custom properties of the light theme and of the dark theme,
// where the dark one starts from the light values, as in the browser.
func themeColors(t *testing.T, css string) map[string]map[string]string {
	t.Helper()
	lightCSS, rest, ok := strings.Cut(css, "@media (prefers-color-scheme: dark)")
	if !ok {
		t.Fatal("styles have no dark theme")
	}
	// The dark :root block ends at the first closing brace.
	darkCSS, _, _ := strings.Cut(rest, "}")

	property := regexp.MustCompile(`(--[\w-]+)\s*:\s*(#[0-9a-fA-F]{6})\s*;`)
	light, dark := map[string]string{}, map[string]string{}
	for _, m := range property.FindAllStringSubmatch(lightCSS, -1) {
		light[m[1]], dark[m[1]] = m[2], m[2]
	}
	for _, m := range property.FindAllStringSubmatch(darkCSS, -1) {
		dark[m[1]] = m[2]
	}
	return map[string]map[string]string{"light": light, "dark": dark}
}

// luminance is the WCAG relative luminance of a #rrggbb colour.
func luminance(t *testing.T, color string) float64 {
	t.Helper()
	sum := 0.0
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		if len(color) != 7 {
			t.Fatalf("not a #rrggbb colour: %q", color)
		}
		n, err := strconv.ParseUint(color[1+2*i:3+2*i], 16, 8)
		if err != nil {
			t.Fatalf("colour %q: %v", color, err)
		}
		c := float64(n) / 255
		if c <= 0.04045 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		sum += weight * c
	}
	return sum
}

func assertContrast(t *testing.T, colors map[string]string, a, b string, min float64) {
	t.Helper()
	la, lb := luminance(t, colors[a]), luminance(t, colors[b])
	ratio := (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
	if ratio < min {
		t.Errorf("contrast of %s to %s is %.2f:1, want at least %.1f:1", a, b, ratio, min)
	}
}

// TestWebUIContrast checks every pair of colours that style.css puts next to each other.
func TestWebUIContrast(t *testing.T) {
	const text, edge = 4.5, 3 // WCAG AA: text; borders of controls and the focus outline
	// The page, the windows and fields, the window of the transfer in place, the log.
	backgrounds := []string{"--bg", "--surface", "--surface-subtle", "--code-bg"}

	ui, _ := newTestWebUI(t, "en", nil)
	for theme, colors := range themeColors(t, getWebUIPage(t, ui, "/static/style.css")) {
		t.Run(theme, func(t *testing.T) {
			for _, bg := range backgrounds {
				for _, color := range []string{"--text", "--muted", "--accent", "--err-text"} {
					assertContrast(t, colors, color, bg, text)
				}
				for _, color := range []string{
					"--control-border", "--control-border-hover", "--accent", "--ok-border", "--err-border", "--focus",
				} {
					assertContrast(t, colors, color, bg, edge)
				}
			}

			// Buttons: blue, and the others under the pointer.
			for _, bg := range []string{"--accent", "--accent-hover"} {
				assertContrast(t, colors, "--accent-text", bg, text)
			}
			for _, color := range []string{"--text", "--accent"} {
				assertContrast(t, colors, color, "--control-hover", text)
			}

			// Messages, the "copied" button, the red button under the pointer.
			for _, kind := range []string{"--ok", "--err", "--warn"} {
				assertContrast(t, colors, kind+"-text", kind+"-bg", text)
			}
		})
	}
}

func TestPairingPageButtonContrast(t *testing.T) {
	for theme, colors := range themeColors(t, pairingFormHTML) {
		t.Run(theme, func(t *testing.T) {
			assertContrast(t, colors, "--btn-text", "--btn-bg", 4.5)
		})
	}
}
