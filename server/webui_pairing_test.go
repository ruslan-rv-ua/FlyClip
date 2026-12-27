package main

import "testing"

// TestPairingDescription checks what the window of the Wi-Fi transfer shows, without the page around it.
func TestPairingDescription(t *testing.T) {
	const (
		noAddressEN = "No active PC LAN IP detected. Connect to Wi-Fi or LAN and open http://<PC_IP>:9000 manually."
		noAddressUK = "Активну LAN IP-адресу ПК не виявлено. Підключіть ПК до Wi-Fi або LAN і відкрийте http://<IP_ПК>:9000 вручну."
	)
	active := PairingSnapshot{Active: true, SessionID: 7, PIN: "4821", PINSpaced: "4 8 2 1", RemainingSeconds: 299, AttemptsRemaining: 2}
	ended := func(outcome PairingOutcome) PairingSnapshot {
		return PairingSnapshot{SessionID: 7, LastOutcome: outcome}
	}

	for _, test := range []struct {
		name, lang, ip string
		status         PairingSnapshot
		want           pairingView // without Status and LANPort, which are always passed on
		wantTime       string
	}{
		{
			name: "address", lang: "en", ip: "192.168.1.42", status: active, wantTime: "04:59",
			want: pairingView{
				URL:        "http://192.168.1.42:9000",
				QRImageURL: "/api/pairing/qr.svg?ip=192.168.1.42&session=7",
				PINAria:    "One-time code: 4 8 2 1",
			},
		},
		{
			name: "no address", lang: "en", status: active, wantTime: "04:59",
			want: pairingView{URLUnavailable: noAddressEN, PINAria: "One-time code: 4 8 2 1"},
		},
		{
			name: "no address, in Ukrainian", lang: "uk", status: active, wantTime: "04:59",
			want: pairingView{URLUnavailable: noAddressUK, PINAria: "Одноразовий код: 4 8 2 1"},
		},
		{
			name: "no transfer yet", lang: "en", ip: "192.168.1.42", wantTime: "00:00",
			want: pairingView{URL: "http://192.168.1.42:9000"},
		},
		{
			name: "time is over", lang: "en", ip: "192.168.1.42", status: ended(PairingOutcomeExpired), wantTime: "00:00",
			want: pairingView{URL: "http://192.168.1.42:9000", OutcomeMessage: "ui.msg_pairing_expired"},
		},
		{
			name: "too many wrong codes, no address", lang: "en", status: ended(PairingOutcomeLocked), wantTime: "00:00",
			want: pairingView{URLUnavailable: noAddressEN, OutcomeMessage: "ui.msg_pairing_locked", OutcomeIsError: true},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ui, store := newTestWebUI(t, "en", nil)
			cfg := store.Get()
			cfg.Language, cfg.LANPort = test.lang, 9000

			want := test.want
			want.Status, want.LANPort = test.status, 9000
			if want.OutcomeMessage != "" {
				want.OutcomeMessage = ui.localizer.T(test.lang, want.OutcomeMessage)
			}
			got := ui.describePairing(cfg, test.status, test.ip)
			if *got != want {
				t.Errorf("got  %+v\nwant %+v", *got, want)
			}
			if got.RemainingFormatted() != test.wantTime {
				t.Errorf("time left %s, want %s", got.RemainingFormatted(), test.wantTime)
			}
		})
	}
}
