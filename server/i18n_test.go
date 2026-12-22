package main

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	sandflyplugin "github.com/ruslan-rv-ua/FlyClip/sandfly-plugin"
)

func TestEmbeddedLocalesKeyCompleteness(t *testing.T) {
	sub, err := fs.Sub(embeddedLocalesFS, localesSubDir)
	if err != nil {
		t.Fatalf("fs.Sub: %v", err)
	}
	loc, err := NewLocalizer(sub, "en")
	if err != nil {
		t.Fatalf("NewLocalizer: %v", err)
	}

	langs := loc.Languages()
	if len(langs) < 2 {
		t.Fatalf("expected at least 2 embedded languages (en, uk), got %d", len(langs))
	}

	baseKeys := loc.Keys(DefaultLocale)
	if len(baseKeys) == 0 {
		t.Fatal("base locale en has no keys")
	}

	for _, info := range langs {
		dict := loc.bundles[info.Code]
		for _, k := range baseKeys {
			val, ok := dict[k]
			if !ok {
				t.Errorf("locale %q is missing key %q", info.Code, k)
			} else if strings.TrimSpace(val) == "" {
				t.Errorf("locale %q has empty translation for key %q", info.Code, k)
			}
		}
		for k := range dict {
			if !slices.Contains(baseKeys, k) {
				t.Errorf("locale %q has extra key %q not present in %q", info.Code, k, DefaultLocale)
			}
		}
	}
}

// helpKeys returns every locale key used in blocks, in reading order.
func helpKeys(blocks []helpBlock) []string {
	var keys []string
	for _, b := range blocks {
		for _, key := range slices.Concat([]string{b.Title, b.Intro}, b.Steps, b.Points, []string{b.Note}) {
			if key != "" {
				keys = append(keys, key)
			}
		}
		keys = append(keys, helpKeys(b.Parts)...)
	}
	return keys
}

func newEmbeddedLocalizer(t *testing.T) *Localizer {
	t.Helper()
	sub, err := fs.Sub(embeddedLocalesFS, localesSubDir)
	if err != nil {
		t.Fatalf("fs.Sub: %v", err)
	}
	loc, err := NewLocalizer(sub, "en")
	if err != nil {
		t.Fatalf("NewLocalizer: %v", err)
	}
	return loc
}

func TestHelpUsesEveryHelpText(t *testing.T) {
	used := append(helpKeys(helpContent(8765)), "ui.help_button", "ui.help_title", "ui.help_intro", "ui.help_close")
	var want []string
	for _, key := range newEmbeddedLocalizer(t).Keys(DefaultLocale) {
		if strings.HasPrefix(key, "ui.help_") {
			want = append(want, key)
		}
	}
	slices.Sort(used)
	slices.Sort(want)
	if !slices.Equal(used, want) {
		t.Errorf("help keys on the page and in the locales differ:\n page    %q\n locales %q", used, want)
	}
}

// The help tells the user what to press and what SandFly says, so its names must stay the same as
// on the page, on the phone page and in the plugin.
func TestHelpNamesMatchInterface(t *testing.T) {
	loc := newEmbeddedLocalizer(t)
	named := map[string][]string{
		"ui.help_intro":          {"ui.help_trouble_title"},
		"ui.help_get_pc_1":       {"ui.plugin_section", "ui.plugin_download_pc"},
		"ui.help_get_wifi_1":     {"ui.plugin_wifi_start"},
		"ui.help_get_wifi_2":     {"pairing.submit"},
		"ui.help_get_wifi_qr":    {"pairing.submit"},
		"ui.help_import_3":       {"plugin.manifest_cmd_send_title", "plugin.manifest_cmd_get_title", "plugin.manifest_cmd_paste_title"},
		"ui.help_check_1":        {"plugin.manifest_cmd_send_title"},
		"ui.help_check_3":        {"plugin.manifest_cmd_get_title"},
		"ui.help_check_paste":    {"plugin.manifest_cmd_paste_title"},
		"ui.help_token_1":        {"ui.settings_section", "ui.token_regenerate", "ui.save"},
		"ui.help_address_1":      {"ui.settings_section", "ui.lan_ip_label", "ui.lan_port_label"},
		"ui.help_address_2":      {"plugin.manifest_host_title", "plugin.manifest_port_title"},
		"ui.help_address_result": {"pairing.closed_heading"},
		"ui.help_pin_2":          {"ui.plugin_wifi_start"},
		"ui.help_networks_2":     {"ui.plugin_ip_label"},
		"ui.token_short_warning": {"ui.token_regenerate"},
	}
	quote := map[string][2]string{"uk": {"«", "»"}, "en": {"“", "”"}}
	spoken := map[string]map[string][]string{
		"uk": {
			"ui.help_check_1":     {"Надіслано на ПК"},
			"ui.help_check_3":     {"Отримано з ПК"},
			"ui.help_nopc_intro":  {"Не вдалося підключитися до ПК", "Час очікування підключення до ПК вичерпано"},
			"ui.help_stale_intro": {"Некоректна відповідь сервера ПК", "Невірний токен доступу"},
		},
		"en": {
			"ui.help_check_1":     {"Sent to PC"},
			"ui.help_check_3":     {"Received from PC"},
			"ui.help_nopc_intro":  {"Could not connect to PC", "Connection to PC timed out"},
			"ui.help_stale_intro": {"Invalid response from PC", "Invalid access token"},
		},
	}
	for lang, q := range quote {
		for helpKey, names := range named {
			for _, name := range names {
				if want := q[0] + loc.T(lang, name) + q[1]; !strings.Contains(loc.T(lang, helpKey), want) {
					t.Errorf("%s: %s must name %s", lang, helpKey, want)
				}
			}
		}
		for helpKey, phrases := range spoken[lang] {
			for _, phrase := range phrases {
				if !strings.Contains(loc.T(lang, helpKey), q[0]+phrase+q[1]) {
					t.Errorf("%s: %s must quote %q", lang, helpKey, phrase)
				}
				if !strings.Contains(sandflyplugin.Template, "= '"+phrase+"'") {
					t.Errorf("the plugin does not say %q", phrase)
				}
			}
		}
	}
}

func TestLocalizerDynamicDiscoveryAndResolution(t *testing.T) {
	memFS := fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{"lang.name":"English","greeting":"Hello","only_en":"Fallback"}`)},
		"uk.json": &fstest.MapFile{Data: []byte(`{"lang.name":"Українська","greeting":"Привіт"}`)},
		"pl.json": &fstest.MapFile{Data: []byte(`{"lang.name":"Polski","greeting":"Cześć"}`)},
	}

	loc, err := NewLocalizer(memFS, "uk-UA")
	if err != nil {
		t.Fatalf("NewLocalizer: %v", err)
	}

	langs := loc.Languages()
	if len(langs) != 3 {
		t.Fatalf("expected 3 dynamically discovered languages, got %d: %+v", len(langs), langs)
	}
	if langs[0].Code != "en" || langs[1].Code != "pl" || langs[2].Code != "uk" {
		t.Fatalf("unexpected sorted languages: %+v", langs)
	}
	if langs[1].Name != "Polski" {
		t.Fatalf("expected language name Polski, got %q", langs[1].Name)
	}

	if got := loc.SystemLocale(); got != "uk" {
		t.Fatalf("SystemLocale = %q, want uk", got)
	}
	if got := loc.Resolve(""); got != "uk" {
		t.Fatalf("Resolve(auto) = %q, want uk", got)
	}
	if got := loc.Resolve("pl-PL"); got != "pl" {
		t.Fatalf("Resolve(pl-PL) = %q, want pl", got)
	}
	if got := loc.Resolve("fr"); got != "en" {
		t.Fatalf("Resolve(unknown) = %q, want en", got)
	}
	if got := loc.T("", "greeting"); got != "Привіт" {
		t.Fatalf("T(auto, greeting) = %q, want Привіт", got)
	}
	if got := loc.T("uk", "only_en"); got != "Fallback" {
		t.Fatalf("T(uk, only_en) = %q, want Fallback", got)
	}
	if got := loc.T("uk", "missing.key"); got != "missing.key" {
		t.Fatalf("T(uk, missing.key) = %q, want missing.key", got)
	}
	if !loc.IsValidPreference("") || !loc.IsValidPreference("pl") || loc.IsValidPreference("de") {
		t.Fatal("IsValidPreference returned unexpected result")
	}
}

func TestLocalizerUnsupportedSystemLocaleFallsBackToEnglish(t *testing.T) {
	memFS := fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{"lang.name":"English","hello":"Hi"}`)},
		"uk.json": &fstest.MapFile{Data: []byte(`{"lang.name":"Українська","hello":"Привіт"}`)},
	}

	loc, err := NewLocalizer(memFS, "de-DE")
	if err != nil {
		t.Fatalf("NewLocalizer: %v", err)
	}
	if got := loc.SystemLocale(); got != "en" {
		t.Fatalf("SystemLocale = %q, want en", got)
	}
	if got := loc.Resolve(""); got != "en" {
		t.Fatalf("Resolve(auto) = %q, want en", got)
	}
}

func TestNormalizeLocale(t *testing.T) {
	cases := map[string]string{
		"uk-UA":   "uk",
		"en_US":   "en",
		"  PL  ":  "pl",
		"":        "",
		"uk":      "uk",
		"sr-Latn": "sr",
	}
	for in, want := range cases {
		if got := NormalizeLocale(in); got != want {
			t.Errorf("NormalizeLocale(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLocalizerResolveHTTP(t *testing.T) {
	memFS := fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{"lang.name":"English"}`)},
		"uk.json": &fstest.MapFile{Data: []byte(`{"lang.name":"Українська"}`)},
	}
	loc, err := NewLocalizer(memFS, "en-US")
	if err != nil {
		t.Fatalf("NewLocalizer: %v", err)
	}

	// Explicit PC preference always overrides Accept-Language.
	if got := loc.ResolveHTTP("uk", "en-US,en;q=0.9"); got != "uk" {
		t.Errorf("ResolveHTTP(uk, en-US) = %q, want uk", got)
	}
	// Auto ("") uses highest-q supported Accept-Language.
	if got := loc.ResolveHTTP("", "fr-FR,uk-UA;q=0.8,en;q=0.5"); got != "uk" {
		t.Errorf("ResolveHTTP(auto, fr/uk/en) = %q, want uk", got)
	}
	// q=0 excludes language.
	if got := loc.ResolveHTTP("", "uk;q=0,en;q=0.5"); got != "en" {
		t.Errorf("ResolveHTTP(auto, uk;q=0) = %q, want en", got)
	}
	// Unsupported Accept-Language falls back to PC system locale.
	locUK, _ := NewLocalizer(memFS, "uk-UA")
	if got := locUK.ResolveHTTP("", "de-DE,fr;q=0.9"); got != "uk" {
		t.Errorf("ResolveHTTP(auto, de/fr) on uk PC = %q, want uk", got)
	}
}
