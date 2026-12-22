package main

import (
	"errors"
	"fmt"
	"strings"

	sandflyplugin "github.com/ruslan-rv-ua/FlyClip/sandfly-plugin"
)

const personalizedPluginWarningHeader = "" +
	"-- УВАГА / WARNING: Цей файл містить ваш особистий токен доступу до ПК.\n" +
	"-- Не публікуйте й не передавайте його іншим людям.\n" +
	"-- WARNING: This file contains your personal PC access token.\n" +
	"-- Do not publish or share it with anyone else.\n"

// PluginPersonalizationParams configures how the embedded flyclip.lua template is personalized.
type PluginPersonalizationParams struct {
	Host       string
	Port       int
	Token      string
	LangPref   string
	VerboseLog bool
}

type manifestI18nMarker struct {
	marker   string
	i18nKey  string
}

var manifestI18nMarkers = []manifestI18nMarker{
	{marker: "-- flyclip:i18n-description", i18nKey: "plugin.manifest_description"},
	{marker: "-- flyclip:i18n-setting-host-title", i18nKey: "plugin.manifest_host_title"},
	{marker: "-- flyclip:i18n-setting-host-summary", i18nKey: "plugin.manifest_host_summary"},
	{marker: "-- flyclip:i18n-setting-port-title", i18nKey: "plugin.manifest_port_title"},
	{marker: "-- flyclip:i18n-setting-port-summary", i18nKey: "plugin.manifest_port_summary"},
	{marker: "-- flyclip:i18n-setting-token-title", i18nKey: "plugin.manifest_token_title"},
	{marker: "-- flyclip:i18n-setting-token-summary", i18nKey: "plugin.manifest_token_summary"},
	{marker: "-- flyclip:i18n-cmd-send-title", i18nKey: "plugin.manifest_cmd_send_title"},
	{marker: "-- flyclip:i18n-cmd-get-title", i18nKey: "plugin.manifest_cmd_get_title"},
	{marker: "-- flyclip:i18n-cmd-paste-title", i18nKey: "plugin.manifest_cmd_paste_title"},
}

// PersonalizePlugin renders a personalized copy of the embedded sandfly-plugin/flyclip.lua
// with a bilingual personal-token warning header, safely Lua-escaped default connection settings,
// and localized static manifest labels for SandFly.
func PersonalizePlugin(loc *Localizer, params PluginPersonalizationParams) (string, error) {
	return personalizePluginTemplate(sandflyplugin.Template, loc, params)
}

func personalizePluginTemplate(tmpl string, loc *Localizer, params PluginPersonalizationParams) (string, error) {
	if loc == nil {
		return "", errors.New("personalize plugin: localizer is required")
	}
	if params.Port < 1 || params.Port > 65535 {
		return "", fmt.Errorf("personalize plugin: invalid port %d", params.Port)
	}
	token := strings.TrimSpace(params.Token)
	if token == "" {
		return "", errors.New("personalize plugin: token must not be empty")
	}

	host := strings.TrimSpace(params.Host)
	normalized := strings.ReplaceAll(tmpl, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	if err := replaceMarkedLuaValue(lines, "-- flyclip:default-host", formatLuaSingleQuoted(host)); err != nil {
		return "", err
	}
	if err := replaceMarkedLuaValue(lines, "-- flyclip:default-port", fmt.Sprintf("%d", params.Port)); err != nil {
		return "", err
	}
	if err := replaceMarkedLuaValue(lines, "-- flyclip:default-token", formatLuaSingleQuoted(token)); err != nil {
		return "", err
	}
	verboseLiteral := "false"
	if params.VerboseLog {
		verboseLiteral = "true"
	}
	if err := replaceMarkedLuaValue(lines, "-- flyclip:verbose-log", verboseLiteral); err != nil {
		return "", err
	}

	for _, m := range manifestI18nMarkers {
		translated := loc.T(params.LangPref, m.i18nKey)
		if err := replaceMarkedLuaValue(lines, m.marker, formatLuaSingleQuoted(translated)); err != nil {
			return "", err
		}
	}

	// Remove clean-template notice lines so the personalized file does not contradict its contents.
	filtered := make([]string, 0, len(lines))
	for _, line := range lines {
		if isCleanTemplateHeaderComment(line) {
			continue
		}
		filtered = append(filtered, line)
	}

	body := strings.Join(filtered, "\n")
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return personalizedPluginWarningHeader + "\n" + body, nil
}

func isCleanTemplateHeaderComment(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "-- Clean template with empty default host and token.") ||
		strings.HasPrefix(trimmed, "-- When downloaded from FlyClip Web UI or Wi-Fi pairing,") ||
		strings.HasPrefix(trimmed, "-- can be personalized via the trailing")
}

// replaceMarkedLuaValue locates the single line ending with marker (e.g.
// "      default = '', -- flyclip:default-host") and replaces the RHS value
// before the trailing comma with luaLiteral.
func replaceMarkedLuaValue(lines []string, marker string, luaLiteral string) error {
	matchIdx := -1
	for i, line := range lines {
		if strings.Contains(line, marker) {
			if matchIdx != -1 {
				return fmt.Errorf("personalize plugin: duplicate marker %q", marker)
			}
			matchIdx = i
		}
	}
	if matchIdx == -1 {
		return fmt.Errorf("personalize plugin: missing marker %q", marker)
	}

	line := lines[matchIdx]
	markerPos := strings.Index(line, marker)
	beforeMarker := strings.TrimRight(line[:markerPos], " \t")
	trailing := ""
	if strings.HasSuffix(beforeMarker, ",") {
		trailing = ","
		beforeMarker = beforeMarker[:len(beforeMarker)-1]
	}
	eqPos := strings.Index(beforeMarker, " = ")
	if eqPos == -1 {
		return fmt.Errorf("personalize plugin: missing assignment before marker %q", marker)
	}

	prefix := beforeMarker[:eqPos+3]
	lines[matchIdx] = prefix + luaLiteral + trailing
	return nil
}

// formatLuaSingleQuoted encodes s as a safe Lua 5.4 single-quoted string literal.
// Backslashes, single quotes, line breaks, tabs, and ASCII control bytes are escaped;
// UTF-8 multibyte characters pass through unchanged.
func formatLuaSingleQuoted(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('\'')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\':
			b.WriteString(`\\`)
		case '\'':
			b.WriteString(`\'`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 || c == 0x7f {
				fmt.Fprintf(&b, "\\%03d", c)
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('\'')
	return b.String()
}
