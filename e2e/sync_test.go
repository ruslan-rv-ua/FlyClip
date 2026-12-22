//go:build e2e && windows

package e2e

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

type syncCase struct {
	name string
	text string
}

// syncCorpus covers the text kinds from TASK-5: Latin, Cyrillic, emoji, special characters and
// multi-line text, plus a few boundary cases.
var syncCorpus = []syncCase{
	{"latin", "Hello, FlyClip! The quick brown fox jumps over the lazy dog 0123456789."},
	{"cyrillic", "Привіт, світе! Ґанок, їжак, єнот, м’ята, сім'я — ЄҐЇІ ґєїі."},
	{"emoji", "Emoji: 🚀🔥🎉 👍🏽 👨‍👩‍👧‍👦 🇺🇦 ❤️ 1️⃣"},
	{"special_chars", "Quotes \"double\" 'single' `back` \\ backslash / slash\ttab <b>&amp;</b> {\"json\":[1,2]} %s %d $HOME ~!@#^*()_+=|?"},
	{"control_chars", "bell\x07 esc\x1b unit-sep\x1f del\x7f"},
	{"multiline_lf", "Line 1\nРядок 2\n\nLine 4 🚀\n"},
	{"multiline_crlf", "Line 1\r\nРядок 2\r\n\r\nLine 4 🎉\r\n"},
	{"whitespace_only_edges", "   leading and trailing spaces   "},
	{"mixed_scripts", "English • Українська • 日本語 • 한국어 • العربية • עברית • Ελληνικά • हिन्दी"},
	{"large_256k", strings.Repeat("Тест123🚀 рядок\n", 256*1024/24)},
}

// The longest texts that fit in 1 MiB of JSON.
var (
	longestSentText     = strings.Repeat("a", 1<<20-len(`{"op":"set","text":""}`))
	longestReceivedText = strings.Repeat("a", 1<<20-len(`{"ok":true,"text":""}`))
)

func runSyncTests(t *testing.T, in *instance) {
	addr := in.lanAddr()

	t.Run("windows_to_android", func(t *testing.T) {
		for _, tc := range syncCorpus {
			t.Run(tc.name, func(t *testing.T) {
				mustWriteClipboard(t, tc.text)
				resp, err := lanCall(addr, lanRequest{Op: "get", Token: in.cfg.Token})
				if err != nil {
					t.Fatalf("get: %v", err)
				}
				if !resp.OK || resp.Text == nil {
					t.Fatalf("get failed: %+v", resp)
				}
				assertSameText(t, "text received by Android", *resp.Text, tc.text)
			})
		}
	})

	t.Run("android_to_windows", func(t *testing.T) {
		for _, tc := range syncCorpus {
			t.Run(tc.name, func(t *testing.T) {
				mustWriteClipboard(t, "sentinel before set")
				resp, err := lanCall(addr, lanRequest{Op: "set", Token: in.cfg.Token, Text: strPtr(tc.text)})
				if err != nil {
					t.Fatalf("set: %v", err)
				}
				if !resp.OK {
					t.Fatalf("set failed: %+v", resp)
				}
				assertSameText(t, "Windows clipboard", mustReadClipboard(t), tc.text)
			})
		}
	})

	t.Run("exactly_1MiB", func(t *testing.T) {
		resp, err := lanCall(addr, lanRequest{Op: "set", Token: in.cfg.Token, Text: strPtr(longestSentText)})
		if err != nil || !resp.OK {
			t.Fatalf("set of 1 MiB: resp=%+v err=%v", resp, err)
		}
		assertSameText(t, "Windows clipboard", mustReadClipboard(t), longestSentText)

		mustWriteClipboard(t, longestReceivedText)
		resp, err = lanCall(addr, lanRequest{Op: "get", Token: in.cfg.Token})
		if err != nil || !resp.OK || resp.Text == nil {
			t.Fatalf("get of 1 MiB: ok=%v error=%q err=%v", resp.OK, resp.Error, err)
		}
		assertSameText(t, "text received by Android", *resp.Text, longestReceivedText)

		mustWriteClipboard(t, longestReceivedText+"a")
		resp, err = lanCall(addr, lanRequest{Op: "get", Token: in.cfg.Token})
		if err != nil || resp.OK || resp.Error != "payload_too_large" {
			t.Fatalf("get over 1 MiB: ok=%v error=%q err=%v, want payload_too_large", resp.OK, resp.Error, err)
		}
	})

	t.Run("over_1MiB_rejected_and_clipboard_kept", func(t *testing.T) {
		mustWriteClipboard(t, "keep me")
		for _, text := range []string{longestSentText + "a", strings.Repeat("b", 1100*1024)} {
			resp, err := lanCall(addr, lanRequest{Op: "set", Token: in.cfg.Token, Text: strPtr(text)})
			if err != nil {
				t.Fatalf("set over limit: %v", err)
			}
			if resp.OK || resp.Error != "payload_too_large" {
				t.Fatalf("want payload_too_large, got %+v", resp)
			}
		}
		assertSameText(t, "Windows clipboard", mustReadClipboard(t), "keep me")
	})

	t.Run("empty_clipboard", func(t *testing.T) {
		mustWriteClipboard(t, "")
		resp, err := lanCall(addr, lanRequest{Op: "get", Token: in.cfg.Token})
		if err != nil || !resp.OK || resp.Text == nil || *resp.Text != "" {
			t.Fatalf("get on empty clipboard: resp=%+v err=%v", resp, err)
		}
	})

	t.Run("wrong_token_rejected_and_clipboard_kept", func(t *testing.T) {
		mustWriteClipboard(t, "do not touch")
		resp, err := lanCall(addr, lanRequest{Op: "set", Token: "wrong-token", Text: strPtr("hacked")})
		if err != nil {
			t.Fatalf("set: %v", err)
		}
		if resp.OK || resp.Error != "unauthorized" {
			t.Fatalf("want unauthorized, got %+v", resp)
		}
		assertSameText(t, "Windows clipboard", mustReadClipboard(t), "do not touch")
	})

	t.Run("unencrypted_request_rejected_and_clipboard_kept", func(t *testing.T) {
		mustWriteClipboard(t, "do not touch")
		for _, line := range []string{
			fmt.Sprintf(`{"op":"get","token":%q}`, in.cfg.Token),
			fmt.Sprintf(`{"op":"set","token":%q,"text":"hacked"}`, in.cfg.Token),
		} {
			conn, err := dialLAN(addr)
			if err != nil {
				t.Fatal(err)
			}
			answer, err := conn.exchange([]byte(line + "\n"))
			_ = conn.Close()
			if want := `{"ok":false,"error":"bad_request"}` + "\n"; err != nil || string(answer) != want {
				t.Fatalf("answer to an unencrypted request = %q, %v, want %q", answer, err, want)
			}
		}
		assertSameText(t, "Windows clipboard", mustReadClipboard(t), "do not touch")
	})
}

func mustWriteClipboard(t *testing.T, text string) {
	t.Helper()
	if err := writeClipboardText(text); err != nil {
		t.Fatalf("write clipboard: %v", err)
	}
}

// mustReadClipboard reads the clipboard, retrying briefly in case another process holds it.
func mustReadClipboard(t *testing.T) string {
	t.Helper()
	var lastErr error
	for range 5 {
		text, err := readClipboardText()
		if err == nil {
			return text
		}
		lastErr = err
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("read clipboard: %v", lastErr)
	return ""
}

func assertSameText(t *testing.T, what, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	idx := 0
	for idx < len(got) && idx < len(want) && got[idx] == want[idx] {
		idx++
	}
	t.Fatalf("%s differs (len got=%d want=%d, first difference at byte %d)\n got: %q\nwant: %q",
		what, len(got), len(want), idx, truncate(got[min(idx, len(got)):], 80), truncate(want[min(idx, len(want)):], 80))
}
