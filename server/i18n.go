package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
)

const (
	DefaultLocale  = "en"
	localeNameKey  = "lang.name"
	localesSubDir  = "locales"
)

//go:embed locales/*.json
var embeddedLocalesFS embed.FS

// LocaleInfo describes a discovered localization dictionary.
type LocaleInfo struct {
	Code string
	Name string
}

// Localizer manages embedded localization dictionaries with dynamic language discovery,
// OS locale auto-detection, and deterministic fallback to English.
type Localizer struct {
	bundles      map[string]map[string]string
	languages    []LocaleInfo
	systemLocale string
}

// NewDefaultLocalizer loads all embedded server/locales/*.json dictionaries
// and detects the active Windows UI language.
func NewDefaultLocalizer() (*Localizer, error) {
	sub, err := fs.Sub(embeddedLocalesFS, localesSubDir)
	if err != nil {
		return nil, fmt.Errorf("open embedded locales: %w", err)
	}
	return NewLocalizer(sub, detectSystemLocale())
}

// NewLocalizer loads all *.json dictionaries from fsys and records systemLocale
// for "Auto" resolution.
func NewLocalizer(fsys fs.FS, systemLocale string) (*Localizer, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read locales dir: %w", err)
	}

	bundles := make(map[string]map[string]string)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		code := NormalizeLocale(strings.TrimSuffix(entry.Name(), path.Ext(entry.Name())))
		if code == "" {
			continue
		}
		raw, readErr := fs.ReadFile(fsys, entry.Name())
		if readErr != nil {
			return nil, fmt.Errorf("read locale %s: %w", entry.Name(), readErr)
		}
		var dict map[string]string
		if unmarshalErr := json.Unmarshal(raw, &dict); unmarshalErr != nil {
			return nil, fmt.Errorf("parse locale %s: %w", entry.Name(), unmarshalErr)
		}
		bundles[code] = dict
	}

	if _, ok := bundles[DefaultLocale]; !ok {
		return nil, fmt.Errorf("required fallback locale %q not found", DefaultLocale)
	}

	codes := make([]string, 0, len(bundles))
	for code := range bundles {
		codes = append(codes, code)
	}
	sort.Strings(codes)

	languages := make([]LocaleInfo, 0, len(codes))
	for _, code := range codes {
		name := strings.TrimSpace(bundles[code][localeNameKey])
		if name == "" {
			name = strings.ToUpper(code)
		}
		languages = append(languages, LocaleInfo{
			Code: code,
			Name: name,
		})
	}

	resolvedSystem := NormalizeLocale(systemLocale)
	if _, ok := bundles[resolvedSystem]; !ok {
		resolvedSystem = DefaultLocale
	}

	return &Localizer{
		bundles:      bundles,
		languages:    languages,
		systemLocale: resolvedSystem,
	}, nil
}

// NormalizeLocale extracts the lowercase primary language tag (e.g. "uk-UA" -> "uk").
func NormalizeLocale(tag string) string {
	cleaned := strings.TrimSpace(strings.ToLower(tag))
	if cleaned == "" {
		return ""
	}
	cleaned = strings.ReplaceAll(cleaned, "_", "-")
	if idx := strings.IndexByte(cleaned, '-'); idx >= 0 {
		cleaned = cleaned[:idx]
	}
	return cleaned
}

// Languages returns a copy of all discovered locales sorted by code.
func (l *Localizer) Languages() []LocaleInfo {
	out := make([]LocaleInfo, len(l.languages))
	copy(out, l.languages)
	return out
}

// SystemLocale returns the resolved supported locale detected from the OS (or DefaultLocale).
func (l *Localizer) SystemLocale() string {
	return l.systemLocale
}

// SystemLocaleName returns the human-readable native name of the resolved OS locale.
func (l *Localizer) SystemLocaleName() string {
	return l.LanguageName(l.systemLocale)
}

// LanguageName returns the native display name for a locale code.
func (l *Localizer) LanguageName(code string) string {
	resolved := l.Resolve(code)
	if dict, ok := l.bundles[resolved]; ok {
		if name := strings.TrimSpace(dict[localeNameKey]); name != "" {
			return name
		}
	}
	return strings.ToUpper(resolved)
}

// IsValidPreference reports whether pref is "" (Auto) or a discovered locale code.
func (l *Localizer) IsValidPreference(pref string) bool {
	if strings.TrimSpace(pref) == "" {
		return true
	}
	_, ok := l.bundles[NormalizeLocale(pref)]
	return ok
}

// Resolve maps a stored preference ("" for Auto, or a language code/tag) to a supported locale code.
func (l *Localizer) Resolve(pref string) string {
	norm := NormalizeLocale(pref)
	if norm == "" {
		return l.systemLocale
	}
	if _, ok := l.bundles[norm]; ok {
		return norm
	}
	return DefaultLocale
}

// ResolveHTTP resolves the language for an HTTP client (such as a phone browser):
// an explicit non-empty PC preference always wins; when PC language is Auto (""),
// Accept-Language is matched against supported locales with fallback to the PC locale.
func (l *Localizer) ResolveHTTP(pref, acceptLanguage string) string {
	if strings.TrimSpace(pref) != "" {
		return l.Resolve(pref)
	}
	if matched := l.matchAcceptLanguage(acceptLanguage); matched != "" {
		return matched
	}
	return l.Resolve("")
}

type acceptLangCandidate struct {
	code  string
	q     float64
	order int
}

func (l *Localizer) matchAcceptLanguage(header string) string {
	if strings.TrimSpace(header) == "" {
		return ""
	}
	parts := strings.Split(header, ",")
	candidates := make([]acceptLangCandidate, 0, len(parts))
	for idx, raw := range parts {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		tag := part
		q := 1.0
		if semi := strings.IndexByte(part, ';'); semi >= 0 {
			tag = strings.TrimSpace(part[:semi])
			for _, param := range strings.Split(part[semi+1:], ";") {
				p := strings.TrimSpace(param)
				if strings.HasPrefix(strings.ToLower(p), "q=") {
					val, err := strconv.ParseFloat(strings.TrimSpace(p[2:]), 64)
					if err == nil {
						q = val
					} else {
						q = 0
					}
				}
			}
		}
		if q <= 0 || tag == "" || tag == "*" {
			continue
		}
		code := NormalizeLocale(tag)
		if _, ok := l.bundles[code]; !ok {
			continue
		}
		candidates = append(candidates, acceptLangCandidate{
			code:  code,
			q:     q,
			order: idx,
		})
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].q != candidates[j].q {
			return candidates[i].q > candidates[j].q
		}
		return candidates[i].order < candidates[j].order
	})
	return candidates[0].code
}

// T looks up a translation string for the given language preference with fallback to en and then key.
func (l *Localizer) T(pref, key string) string {
	resolved := l.Resolve(pref)
	if dict, ok := l.bundles[resolved]; ok {
		if val, exists := dict[key]; exists && val != "" {
			return val
		}
	}
	if fallback, ok := l.bundles[DefaultLocale]; ok {
		if val, exists := fallback[key]; exists && val != "" {
			return val
		}
	}
	return key
}

// Tf formats a translated string using fmt.Sprintf.
func (l *Localizer) Tf(pref, key string, args ...any) string {
	return fmt.Sprintf(l.T(pref, key), args...)
}

// Keys returns the sorted list of translation keys in the given locale bundle.
func (l *Localizer) Keys(code string) []string {
	dict := l.bundles[NormalizeLocale(code)]
	keys := make([]string, 0, len(dict))
	for k := range dict {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
