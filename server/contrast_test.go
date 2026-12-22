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

func TestWebUIButtonContrast(t *testing.T) {
	ui, _ := newTestWebUI(t, "en", nil)
	for theme, colors := range themeColors(t, getWebUIPage(t, ui, "/static/style.css")) {
		t.Run(theme, func(t *testing.T) {
			for _, bg := range []string{"--btn-primary-top", "--btn-primary-bottom", "--btn-primary-hover"} {
				assertContrast(t, colors, "--accent-text", bg, 4.5)
			}
			for _, border := range []string{"--secondary-border", "--secondary-border-hover"} {
				for _, around := range []string{"--surface", "--surface-subtle", "--bg"} {
					assertContrast(t, colors, border, around, 3)
				}
			}
			assertContrast(t, colors, "--accent", "--surface", 3)
		})
	}
}

func TestPairingPageButtonContrast(t *testing.T) {
	var page strings.Builder
	if err := pairingFormHTML.Execute(&page, pairingFormPageData{}); err != nil {
		t.Fatalf("render pairing form: %v", err)
	}
	for theme, colors := range themeColors(t, page.String()) {
		t.Run(theme, func(t *testing.T) {
			assertContrast(t, colors, "--btn-text", "--btn-bg", 4.5)
		})
	}
}
