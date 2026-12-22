package sandflyplugin

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestTemplateMatchesFile(t *testing.T) {
	raw, err := os.ReadFile("flyclip.lua")
	if err != nil {
		t.Fatalf("read flyclip.lua: %v", err)
	}
	if Template == "" {
		t.Fatal("embedded Template must not be empty")
	}
	if Template != string(raw) {
		t.Fatal("embedded Template differs from flyclip.lua on disk")
	}
}

func extractManifestBlock(t *testing.T, src string) string {
	t.Helper()
	start := strings.Index(src, "local manifest = {")
	if start == -1 {
		t.Fatal("flyclip.lua must declare 'local manifest = {'")
	}
	braceStart := strings.Index(src[start:], "{") + start
	depth := 0
	inSingle := false
	inDouble := false
	inComment := false
	escaped := false

	for i := braceStart; i < len(src); i++ {
		ch := src[i]
		if inComment {
			if ch == '\n' {
				inComment = false
			}
			continue
		}
		if inSingle {
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '\'' {
				inSingle = false
			}
			continue
		}
		if inDouble {
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inDouble = false
			}
			continue
		}
		if ch == '-' && i+1 < len(src) && src[i+1] == '-' {
			inComment = true
			i++
			continue
		}
		switch ch {
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[start : i+1]
			}
		}
	}
	t.Fatal("unterminated local manifest table")
	return ""
}

func TestManifestStaticContractAndMarkers(t *testing.T) {
	manifest := extractManifestBlock(t, Template)

	requiredSnippets := []string{
		"id = 'flyclip'",
		"name = 'FlyClip'",
		"author = 'ruslan-rv-ua'",
		"homepage = 'https://github.com/ruslan-rv-ua/FlyClip'",
		"minApiVersion = 7",
		"testedApiVersion = 10",
		"onDemand = true",
		"permissions = { 'clipboard', 'speech', 'java', 'screen', 'actions' }",
		"key = 'host'",
		"key = 'port'",
		"key = 'token'",
		"default = '', -- flyclip:default-host",
		"default = 8765, -- flyclip:default-port",
		"default = '', -- flyclip:default-token",
		"id = 'send_to_pc'",
		"id = 'get_from_pc'",
		"id = 'paste_from_pc'",
		"overKeyboard = true",
	}
	for _, want := range requiredSnippets {
		if !strings.Contains(manifest, want) {
			t.Errorf("manifest missing required snippet: %s", want)
		}
	}

	// Ensure clean template never ships populated host/token or disallowed permissions.
	if strings.Contains(manifest, "'input'") {
		t.Error("onDemand manifest must not request 'input' permission")
	}

	// Every personalization/i18n marker for TASK-7 must appear exactly once inside manifest.
	markers := []string{
		"-- flyclip:default-host",
		"-- flyclip:default-port",
		"-- flyclip:default-token",
		"-- flyclip:i18n-description",
		"-- flyclip:i18n-setting-host-title",
		"-- flyclip:i18n-setting-host-summary",
		"-- flyclip:i18n-setting-port-title",
		"-- flyclip:i18n-setting-port-summary",
		"-- flyclip:i18n-setting-token-title",
		"-- flyclip:i18n-setting-token-summary",
		"-- flyclip:i18n-cmd-send-title",
		"-- flyclip:i18n-cmd-get-title",
		"-- flyclip:i18n-cmd-paste-title",
	}
	for _, marker := range markers {
		if got := strings.Count(manifest, marker); got != 1 {
			t.Errorf("marker %q count in manifest = %d, want 1", marker, got)
		}
		if got := strings.Count(Template, marker); got != 1 {
			t.Errorf("marker %q count in entire file = %d, want 1", marker, got)
		}
	}

	// Clean release template must ship with verbose diagnostic logging disabled.
	const verboseTemplateLine = "local VERBOSE_LOG = false -- flyclip:verbose-log"
	if !strings.Contains(Template, verboseTemplateLine) {
		t.Errorf("Template missing clean verbose marker line %q", verboseTemplateLine)
	}
	if got := strings.Count(Template, "-- flyclip:verbose-log"); got != 1 {
		t.Errorf("marker -- flyclip:verbose-log count = %d, want 1", got)
	}
}

// The plugin and FlyClip.exe are released together under one version, the one in VERSION.
func TestManifestVersionMatchesVersionFile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "VERSION"))
	if err != nil {
		t.Fatalf("read VERSION: %v", err)
	}
	want := strings.TrimSpace(string(raw))
	m := regexp.MustCompile(`(?m)^  version = '([^']*)',`).FindStringSubmatch(extractManifestBlock(t, Template))
	if m == nil {
		t.Fatal("manifest has no version")
	}
	if m[1] != want {
		t.Fatalf("flyclip.lua manifest version is %q, VERSION is %q", m[1], want)
	}
}

func TestTranslationKeysParity(t *testing.T) {
	extractBlock := func(lang string) map[string]string {
		re := regexp.MustCompile(`(?s)\n  ` + lang + ` = \{\r?\n(.*?)\r?\n  \},`)
		m := re.FindStringSubmatch(Template)
		if len(m) < 2 {
			t.Fatalf("could not find TRANSLATIONS.%s block", lang)
		}
		kvRe := regexp.MustCompile(`(?m)^\s+([a-z_]+)\s*=\s*'([^']*)',`)
		matches := kvRe.FindAllStringSubmatch(m[1], -1)
		if len(matches) == 0 {
			t.Fatalf("TRANSLATIONS.%s has no keys", lang)
		}
		res := make(map[string]string, len(matches))
		for _, kv := range matches {
			if strings.TrimSpace(kv[2]) == "" {
				t.Errorf("TRANSLATIONS.%s.%s must not be empty", lang, kv[1])
			}
			res[kv[1]] = kv[2]
		}
		return res
	}

	en := extractBlock("en")
	uk := extractBlock("uk")

	var enKeys, ukKeys []string
	for k := range en {
		enKeys = append(enKeys, k)
	}
	for k := range uk {
		ukKeys = append(ukKeys, k)
	}
	sort.Strings(enKeys)
	sort.Strings(ukKeys)

	for _, k := range enKeys {
		if _, ok := uk[k]; !ok {
			t.Errorf("missing uk translation for key %q", k)
		}
	}
	for _, k := range ukKeys {
		if _, ok := en[k]; !ok {
			t.Errorf("extra uk translation key %q not present in en", k)
		}
	}
}

func TestLuaBehaviorSuite(t *testing.T) {
	luaBin, err := exec.LookPath("lua")
	if err != nil {
		// The release workflow sets this, so a release never goes out with these tests skipped.
		if os.Getenv("FLYCLIP_REQUIRE_LUA") != "" {
			t.Fatal("lua interpreter not found in PATH, and FLYCLIP_REQUIRE_LUA is set")
		}
		t.Skip("lua interpreter not found in PATH; skipping Lua runtime behavioral tests")
	}

	scriptPath, err := filepath.Abs("flyclip.lua")
	if err != nil {
		t.Fatalf("abs flyclip.lua: %v", err)
	}
	harnessPath, err := filepath.Abs(filepath.Join("testdata", "plugin_test.lua"))
	if err != nil {
		t.Fatalf("abs test harness: %v", err)
	}

	cmd := exec.Command(luaBin, harnessPath, scriptPath)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("Lua test suite failed (%v):\n%s", err, out.String())
	}
}
