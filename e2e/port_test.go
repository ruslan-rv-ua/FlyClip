//go:build e2e && windows

package e2e

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// busyPhones are connections that keep the LAN port busy, each for up to 5 seconds. One more says
// nothing at all.
type busyPhones struct {
	exchange *lanPhone  // has the answer to its ping, and has not sent its request yet
	pages    []*lanConn // have sent half a request for the page that transfers the plugin
}

func connectBusyPhones(t *testing.T, in *instance) busyPhones {
	t.Helper()
	dial := func() *lanPhone {
		t.Helper()
		phone, err := dialPhone(in.lanAddr(), in.cfg.Token)
		if err != nil {
			t.Fatalf("connect to %s: %v", in.lanAddr(), err)
		}
		t.Cleanup(func() { _ = phone.Close() })
		return phone
	}
	dial()
	phones := busyPhones{exchange: dial()}
	for range 10 {
		page := dial().lanConn
		if _, err := io.WriteString(page, "GET / HTTP/1.1\r\n"); err != nil {
			t.Fatalf("send half a page request: %v", err)
		}
		phones.pages = append(phones.pages, page)
	}
	if resp, err := phones.exchange.call(lanRequest{Op: "ping"}); err != nil || !resp.OK {
		t.Fatalf("ping: resp=%+v err=%v", resp, err)
	}
	return phones
}

// runPortChangeTests changes the LAN port of a running FlyClip.exe while phones are connected to it.
// In the end the port is not the one it was at first.
func runPortChangeTests(t *testing.T, in *instance) {
	csrf := fetchWebUICSRF(t, in.uiBase())
	firstPort, secondPort := in.cfg.LANPort, freeTCPPort(t)

	t.Run("failed_save_keeps_the_port", func(t *testing.T) {
		config := filepath.Join(in.dir, "data", "config.json")
		if err := os.Chmod(config, 0o400); err != nil {
			t.Fatal(err)
		}
		status, body := postSettings(t, in.uiBase(), csrf, secondPort, in.cfg.Token, in.cfg.Language)
		if err := os.Chmod(config, 0o600); err != nil {
			t.Fatal(err)
		}
		if status != http.StatusInternalServerError {
			t.Fatalf("POST /settings with a read-only config.json: status %d, want 500\n%s", status, truncate(string(body), 200))
		}
		if got := readConfig(t, in.dir).LANPort; got != firstPort {
			t.Errorf("LAN port in config.json = %d, want %d", got, firstPort)
		}
		assertServedPort(t, in, secondPort)
	})

	// To another port, back while phones are still connected to the first one, and there again.
	for i, port := range []int{secondPort, firstPort, secondPort} {
		t.Run(fmt.Sprintf("change_%d", i+1), func(t *testing.T) {
			phones, oldPort := connectBusyPhones(t, in), in.cfg.LANPort
			go func() { // the pages are asked for before, during and after the change
				for _, page := range phones.pages {
					_, _ = io.WriteString(page, "Host: pc\r\n\r\n")
					time.Sleep(5 * time.Millisecond)
				}
			}()
			started := time.Now()
			updateSettingsViaWebUI(t, in.uiBase(), csrf, port, in.cfg.Token, in.cfg.Language)
			took := time.Since(started)
			t.Logf("the change took %s", took.Round(time.Millisecond))
			if took > time.Second {
				t.Errorf("the change took longer than a second")
			}
			in.cfg.LANPort = port
			if got := readConfig(t, in.dir).LANPort; got != port {
				t.Errorf("LAN port in config.json = %d, want %d", got, port)
			}
			assertServedPort(t, in, oldPort)

			// What began on the old port ends as usual.
			text := fmt.Sprintf("Обмін через порт %d", oldPort)
			if resp, err := phones.exchange.call(lanRequest{Op: "set", Text: &text}); err != nil || !resp.OK {
				t.Fatalf("set on the old port: resp=%+v err=%v", resp, err)
			}
			assertSameText(t, "Windows clipboard", mustReadClipboard(t), text)
			for _, page := range phones.pages {
				resp, err := http.ReadResponse(page.br, nil)
				if err != nil {
					t.Fatalf("page on the old port: %v", err)
				}
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusForbidden {
					t.Fatalf("page on the old port: status %d, want 403 because no transfer is active", resp.StatusCode)
				}
			}
		})
	}
}

// assertServedPort checks that the clipboard is served on the port of in and not on closedPort.
func assertServedPort(t *testing.T, in *instance, closedPort int) {
	t.Helper()
	text := fmt.Sprintf("Порт %d працює", in.cfg.LANPort)
	mustWriteClipboard(t, text)
	resp, err := lanCall(in.lanAddr(), lanRequest{Op: "get", Token: in.cfg.Token})
	if err != nil || !resp.OK || resp.Text == nil {
		t.Fatalf("get on port %d: resp=%+v err=%v", in.cfg.LANPort, resp, err)
	}
	assertSameText(t, "text received by Android", *resp.Text, text)
	if conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", closedPort), time.Second); err == nil {
		_ = conn.Close()
		t.Errorf("port %d accepts connections", closedPort)
	}
}
