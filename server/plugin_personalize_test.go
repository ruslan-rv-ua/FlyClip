package main

import (
	"bytes"
	"encoding/hex"
	"io/fs"
	"os/exec"
	"strings"
	"testing"
)

func newTestLocalizer(t *testing.T, sysLocale string) *Localizer {
	t.Helper()
	sub, err := fs.Sub(embeddedLocalesFS, localesSubDir)
	if err != nil {
		t.Fatalf("fs.Sub: %v", err)
	}
	loc, err := NewLocalizer(sub, sysLocale)
	if err != nil {
		t.Fatalf("NewLocalizer: %v", err)
	}
	return loc
}

func TestPersonalizePluginUkrainianAndEnglish(t *testing.T) {
	loc := newTestLocalizer(t, "en")

	ukScript, err := PersonalizePlugin(loc, PluginPersonalizationParams{
		Host:     "192.168.1.42",
		Port:     9001,
		Token:    "my-secret-token-123",
		LangPref: "uk",
	})
	if err != nil {
		t.Fatalf("PersonalizePlugin(uk): %v", err)
	}

	if !strings.HasPrefix(ukScript, "-- УВАГА / WARNING:") {
		t.Fatalf("personalized script must begin with bilingual security warning, got:\n%s", ukScript[:min(120, len(ukScript))])
	}
	if !strings.Contains(ukScript, "-- WARNING: This file contains your personal PC access token.") {
		t.Error("missing English security warning in header")
	}
	if strings.Contains(ukScript, "-- Clean template with empty default host and token.") {
		t.Error("clean template notice should be stripped from personalized output")
	}
	if strings.Contains(ukScript, "-- flyclip:") {
		t.Error("all internal -- flyclip: template markers must be replaced")
	}

	wantUK := []string{
		"default = '192.168.1.42',",
		"default = 9001,",
		"default = 'my-secret-token-123',",
		"local VERBOSE_LOG = false",
		"title = 'IP-адреса ПК',",
		"title = 'Надіслати на ПК',",
		"title = 'Отримати з ПК',",
		"title = 'Вставити з ПК',",
	}
	for _, s := range wantUK {
		if !strings.Contains(ukScript, s) {
			t.Errorf("UK personalized script missing %q", s)
		}
	}

	enScript, err := PersonalizePlugin(loc, PluginPersonalizationParams{
		Host:       "",
		Port:       8765,
		Token:      "tok-en-456",
		LangPref:   "en",
		VerboseLog: true,
	})
	if err != nil {
		t.Fatalf("PersonalizePlugin(en): %v", err)
	}
	wantEN := []string{
		"default = '',",
		"default = 8765,",
		"default = 'tok-en-456',",
		"local VERBOSE_LOG = true",
		"title = 'PC IP address',",
		"title = 'Send to PC',",
		"title = 'Get from PC',",
		"title = 'Paste from PC',",
	}
	for _, s := range wantEN {
		if !strings.Contains(enScript, s) {
			t.Errorf("EN personalized script missing %q", s)
		}
	}
}

func TestPersonalizePluginLuaEscapingAndInjectionSafety(t *testing.T) {
	loc := newTestLocalizer(t, "uk")

	// Adversarial token with single quotes, backslashes, newlines, tabs, control bytes, Cyrillic, emoji, and Lua syntax.
	trickyToken := "a'b\\c\nd\re\tf\x000]]; os.execute('calc') -- Привіт 🚀"
	trickyHost := "my'pc\\test.local"

	script, err := PersonalizePlugin(loc, PluginPersonalizationParams{
		Host:     trickyHost,
		Port:     8765,
		Token:    trickyToken,
		LangPref: "uk",
	})
	if err != nil {
		t.Fatalf("PersonalizePlugin: %v", err)
	}

	wantHostLine := `default = 'my\'pc\\test.local',`
	if !strings.Contains(script, wantHostLine) {
		t.Errorf("escaped host line not found; want %s", wantHostLine)
	}
	wantTokenLine := `default = 'a\'b\\c\nd\re\tf\0000]]; os.execute(\'calc\') -- Привіт 🚀',`
	if !strings.Contains(script, wantTokenLine) {
		t.Errorf("escaped token line not found; want %s", wantTokenLine)
	}

	// Verify with real Lua interpreter if available in PATH: syntax check + byte-for-byte round-trip equality.
	if luaBin, lookErr := exec.LookPath("lua"); lookErr == nil {
		wantHostHex := hex.EncodeToString([]byte(trickyHost))
		wantTokenHex := hex.EncodeToString([]byte(trickyToken))
		wantUKCmdHex := hex.EncodeToString([]byte("Надіслати на ПК"))

		checkLua := `
local function tohex(s)
  return (s:gsub('.', function(c) return string.format('%02x', c:byte()) end))
end
local src = io.read('*a')
local mStart = assert(src:find('local manifest = {', 1, true))
sf = { onCommand = function() end }
local chunk, err = load(src, 'flyclip.lua', 't')
assert(chunk, 'Lua syntax error: ' .. tostring(err))
chunk()
local fn, merr = load(src:sub(mStart):gsub('\nlocal TIMEOUT_MS.*', '\nreturn manifest'), 'manifest', 't')
assert(fn, 'Manifest load error: ' .. tostring(merr))
local m = fn()
local vals = {}
for _, s in ipairs(m.settings) do vals[s.key] = s.default end
assert(tohex(vals.host) == '` + wantHostHex + `', 'host mismatch: ' .. tohex(vals.host))
assert(vals.port == 8765, 'port mismatch')
assert(tohex(vals.token) == '` + wantTokenHex + `', 'token mismatch: ' .. tohex(vals.token))
assert(tohex(m.commands[1].title) == '` + wantUKCmdHex + `', 'uk cmd title mismatch')
`
		cmd := exec.Command(luaBin, "-e", checkLua)
		cmd.Stdin = strings.NewReader(script)
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if runErr := cmd.Run(); runErr != nil {
			t.Fatalf("Lua verification of personalized script failed (%v):\n%s", runErr, out.String())
		}
	}
}

func TestPersonalizePluginValidationErrors(t *testing.T) {
	loc := newTestLocalizer(t, "en")

	if _, err := PersonalizePlugin(nil, PluginPersonalizationParams{Port: 8765, Token: "abc"}); err == nil {
		t.Error("expected error for nil localizer")
	}
	if _, err := PersonalizePlugin(loc, PluginPersonalizationParams{Port: 0, Token: "abc"}); err == nil {
		t.Error("expected error for port 0")
	}
	if _, err := PersonalizePlugin(loc, PluginPersonalizationParams{Port: 70000, Token: "abc"}); err == nil {
		t.Error("expected error for port > 65535")
	}
	if _, err := PersonalizePlugin(loc, PluginPersonalizationParams{Port: 8765, Token: "   "}); err == nil {
		t.Error("expected error for empty token")
	}
	if _, err := personalizePluginTemplate("local manifest = {}", loc, PluginPersonalizationParams{Port: 8765, Token: "abc"}); err == nil {
		t.Error("expected error when template is missing required markers")
	}
}
