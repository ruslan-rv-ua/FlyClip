package main

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
)

const (
	unauthorizedAnswer = `{"ok":false,"error":"unauthorized"}`
	badRequestAnswer   = `{"ok":false,"error":"bad_request"}`
)

// readExchangeVector reads the sample that the plugin is tested against too.
func readExchangeVector(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile("../sandfly-plugin/testdata/exchange_vector.txt")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for line := range strings.Lines(string(data)) {
		if key, value, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "="); ok && !strings.HasPrefix(line, "#") {
			values[key] = value
		}
	}
	return values
}

func TestFrameCipherMatchesSharedVector(t *testing.T) {
	v := readExchangeVector(t)
	sender, err := newFrameCipher(v["token"])
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := newFrameCipher(v["token"])
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 4; i++ {
		nonce, err := hex.DecodeString(v[fmt.Sprintf("nonce%d", i)])
		if err != nil {
			t.Fatal(err)
		}
		json, frame := v[fmt.Sprintf("json%d", i)], v[fmt.Sprintf("frame%d", i)]
		if json == "" || frame == "" {
			t.Fatalf("frame %d is missing in the vector", i)
		}
		if got := string(sender.sealWithNonce(nonce, []byte(json))); got != frame {
			t.Errorf("frame %d = %s, want %s", i, got, frame)
		}
		if got, err := receiver.open([]byte(frame)); err != nil || string(got) != json {
			t.Errorf("open frame %d = %q, %v, want %q", i, got, err, json)
		}
	}
}

func TestFrameCipherOpensOnlyTheUntouchedNextFrame(t *testing.T) {
	newCipher := func(token string) *frameCipher {
		fc, err := newFrameCipher(token)
		if err != nil {
			t.Fatal(err)
		}
		return fc
	}
	sender := newCipher("token")
	first := sender.seal([]byte(`{"op":"ping"}`))
	second := sender.seal([]byte(`{"op":"get"}`))

	receiver := newCipher("token")
	refused := func(name string, frame []byte) {
		t.Helper()
		if payload, err := receiver.open(frame); err == nil {
			t.Errorf("%s was opened: %q", name, payload)
		}
	}

	refused("a frame out of turn", second)
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(string(first), framePrefix))
	if err != nil {
		t.Fatal(err)
	}
	for i := range raw {
		changed := bytes.Clone(raw)
		changed[i] ^= 1
		refused(fmt.Sprintf("a frame with byte %d changed", i), []byte(framePrefix+base64.StdEncoding.EncodeToString(changed)))
		refused(fmt.Sprintf("a frame cut to %d bytes", i), []byte(framePrefix+base64.StdEncoding.EncodeToString(raw[:i])))
	}
	for _, frame := range []string{"", framePrefix, framePrefix + "?", string(first[len(framePrefix):]), string(first) + "A"} {
		refused("frame "+frame, []byte(frame))
	}
	if _, err := newCipher("Token").open(first); err == nil {
		t.Error("a frame was opened with another token")
	}

	// None of this upset the receiver.
	for i, frame := range [][]byte{first, second} {
		if _, err := receiver.open(frame); err != nil {
			t.Errorf("frame %d: %v", i+1, err)
		}
	}
	refused("the same frame again", second)
}

func TestFrameCipherRefusesBlankToken(t *testing.T) {
	for _, token := range []string{"", "  ", "\t\n"} {
		if _, err := newFrameCipher(token); err == nil {
			t.Errorf("token %q was accepted", token)
		}
	}
}

func TestMaxFrameSize(t *testing.T) {
	fc, err := newFrameCipher("token")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, 1, 2, 3, 128, defaultMaxPayloadBytes} {
		if got, want := maxFrameSize(n), len(fc.seal(make([]byte, n))); got != want {
			t.Errorf("maxFrameSize(%d) = %d, want %d", n, got, want)
		}
	}
}

// tappedNetwork passes connections on to the PC and records all bytes, as anyone on the same Wi-Fi
// network could.
type tappedNetwork struct {
	addr string

	mu   sync.Mutex
	seen bytes.Buffer
}

func (n *tappedNetwork) Write(p []byte) (int, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.seen.Write(p)
}

func (n *tappedNetwork) recorded() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.seen.String()
}

func tapNetwork(t *testing.T, target string) *tappedNetwork {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	n := &tappedNetwork{addr: ln.Addr().String()}
	go func() {
		for {
			phone, err := ln.Accept()
			if err != nil {
				return
			}
			pc, err := net.Dial("tcp", target)
			if err != nil {
				_ = phone.Close()
				return
			}
			go func() {
				_, _ = io.Copy(io.MultiWriter(pc, n), phone)
				_ = pc.Close()
			}()
			go func() {
				_, _ = io.Copy(io.MultiWriter(phone, n), pc)
				_ = phone.Close()
			}()
		}
	}()
	return n
}

func TestNetworkSeesNeitherTextNorToken(t *testing.T) {
	const token = "SECRET-TOKEN-0123456789"
	const sent, received = "SECRET-TEXT-FROM-PHONE", "SECRET-TEXT-FROM-PC"
	cb := &mockClipboard{text: received}
	addr, _ := startTestLANServer(t, LANServerConfig{TokenProvider: func() string { return token }, Clipboard: cb})
	network := tapNetwork(t, addr)

	if got := lanCall(t, network.addr, token, `{"op":"get"}`); !strings.Contains(got, received) {
		t.Fatalf("get = %s", got)
	}
	if got := lanCall(t, network.addr, token, fmt.Sprintf(`{"op":"set","text":%q}`, sent)); got != `{"ok":true}` {
		t.Fatalf("set = %s", got)
	}

	lines := strings.Split(strings.TrimSpace(network.recorded()), "\n")
	if len(lines) != 8 {
		t.Fatalf("recorded %d lines, want 8", len(lines))
	}
	var traffic strings.Builder
	for _, line := range lines {
		encoded, ok := strings.CutPrefix(line, framePrefix)
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if !ok || err != nil {
			t.Errorf("not a frame: %s", line)
		}
		traffic.WriteString(line)
		traffic.Write(raw)
	}
	for _, secret := range []string{token, sent, received, "SECRET", `"op"`, `"ok"`} {
		if strings.Contains(traffic.String(), secret) {
			t.Errorf("%q is visible on the network", secret)
		}
	}
}

func TestRecordedRequestCannotBeSentAgain(t *testing.T) {
	const token = "test-token-123"
	cfg := func(cb Clipboard) LANServerConfig {
		return LANServerConfig{TokenProvider: func() string { return token }, Clipboard: cb}
	}
	cb := &mockClipboard{}
	addr, _ := startTestLANServer(t, cfg(cb))

	phone := dialPhone(t, addr, token)
	ping := string(phone.fc.seal([]byte(`{"op":"ping"}`)))
	pingAnswer := phone.sendLine(ping)
	phone.open(pingAnswer)
	set := string(phone.fc.seal([]byte(`{"op":"set","text":"old text"}`)))
	if got := phone.open(phone.sendLine(set)); got != `{"ok":true}` || cb.text != "old text" {
		t.Fatalf("set = %s, clipboard %q", got, cb.text)
	}

	// The same PC, and one with the same token whose FlyClip was restarted.
	restarted := &mockClipboard{}
	restartedAddr, _ := startTestLANServer(t, cfg(restarted))
	for name, pc := range map[string]struct {
		addr string
		cb   *mockClipboard
	}{"same": {addr, cb}, "restarted": {restartedAddr, restarted}} {
		pc.cb.text = "new text"

		attacker := dialPhone(t, pc.addr, "the attacker does not know the token")
		if answer := attacker.sendLine(ping); !strings.HasPrefix(answer, framePrefix) || answer == pingAnswer {
			t.Errorf("%s: answer to the old ping = %s, want a new frame", name, answer)
		}
		if answer := attacker.sendLine(set); answer != unauthorizedAnswer {
			t.Errorf("%s: answer to the old set = %s", name, answer)
		}

		if answer := sendRawLine(t, pc.addr, set); answer != unauthorizedAnswer {
			t.Errorf("%s: answer to the old set without a ping = %s", name, answer)
		}
		if pc.cb.text != "new text" {
			t.Errorf("%s: the old request changed the clipboard to %q", name, pc.cb.text)
		}
	}
}

func TestExchangeMustStartWithPing(t *testing.T) {
	cb := &mockClipboard{text: "pc text"}
	addr, _ := startTestLANServer(t, LANServerConfig{TokenProvider: func() string { return "secret" }, Clipboard: cb})
	for _, payload := range []string{`{"op":"get"}`, `{"op":"set","text":"x"}`} {
		if answer := dialPhone(t, addr, "secret").call(payload); answer != badRequestAnswer {
			t.Errorf("%s without a ping = %s", payload, answer)
		}
	}
	if answer := lanCall(t, addr, "secret", `{"op":"ping"}`); answer != badRequestAnswer {
		t.Errorf("a second ping = %s", answer)
	}
	if cb.text != "pc text" {
		t.Errorf("clipboard = %q", cb.text)
	}
}

func TestBlankTokenLetsNobodyIn(t *testing.T) {
	addr, _ := startTestLANServer(t, LANServerConfig{TokenProvider: func() string { return " " }, Clipboard: &mockClipboard{}})
	if answer := lanPing(t, addr, "secret"); answer != unauthorizedAnswer {
		t.Errorf("ping = %s", answer)
	}
}

func TestUnencryptedRequestIsRefused(t *testing.T) {
	const token = "test-token-123"
	cb := &mockClipboard{text: "pc text"}
	addr, _ := startTestLANServer(t, LANServerConfig{TokenProvider: func() string { return token }, Clipboard: cb})
	for _, line := range []string{
		`{"op":"ping","token":"` + token + `"}`,
		`{"op":"get","token":"` + token + `"}`,
		`{"op":"set","token":"` + token + `","text":"phone text"}`,
	} {
		if answer := sendRawLine(t, addr, line); answer != badRequestAnswer {
			t.Errorf("%s = %s", line, answer)
		}
	}

	phone := dialPhone(t, addr, token)
	phone.call(`{"op":"ping"}`)
	if answer := phone.sendLine(`{"op":"get"}`); answer != unauthorizedAnswer {
		t.Errorf("unencrypted get after an encrypted ping = %s", answer)
	}
	if cb.text != "pc text" {
		t.Errorf("clipboard = %q", cb.text)
	}
}
