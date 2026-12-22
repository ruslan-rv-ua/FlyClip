package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"
)

func pingLAN(t *testing.T, addr, token string) lanResponse {
	t.Helper()
	raw := sendRawNDJSON(t, addr, fmt.Sprintf(`{"op":"ping","token":%q}`+"\n", token))
	var resp lanResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("unmarshal ping response %q: %v", raw, err)
	}
	return resp
}

func pickFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pickFreePort: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestLANManagerStartAndHotRebind(t *testing.T) {
	store, _, err := NewConfigStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	clip := &mockClipboard{text: "hello-lan"}
	mgr, err := NewLANManager(store.Token, clip)
	if err != nil {
		t.Fatalf("NewLANManager: %v", err)
	}
	mgr.listenHost = "127.0.0.1"

	port1 := pickFreePort(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := mgr.Start(ctx, port1); err != nil {
		t.Fatalf("Start(%d): %v", port1, err)
	}
	defer func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer shutCancel()
		_ = mgr.Shutdown(shutCtx)
	}()

	// Verify port1 serves ping.
	resp := pingLAN(t, fmt.Sprintf("127.0.0.1:%d", port1), store.Token())
	if !resp.OK {
		t.Fatalf("ping on port1 failed: %+v", resp)
	}

	// Switch to port2.
	port2 := pickFreePort(t)
	if port2 == port1 {
		port2 = pickFreePort(t)
	}
	committed := false
	rebound, err := mgr.SwitchPort(port2, func() error {
		committed = true
		return nil
	})
	if err != nil {
		t.Fatalf("SwitchPort(%d): %v", port2, err)
	}
	if !rebound || !committed {
		t.Fatalf("expected rebound=true, committed=true; got rebound=%v, committed=%v", rebound, committed)
	}
	if mgr.Port() != port2 {
		t.Fatalf("mgr.Port() = %d, want %d", mgr.Port(), port2)
	}

	// Verify port2 serves ping.
	resp2 := pingLAN(t, fmt.Sprintf("127.0.0.1:%d", port2), store.Token())
	if !resp2.OK {
		t.Fatalf("ping on port2 failed: %+v", resp2)
	}

	// Verify port1 is no longer listening.
	conn, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port1), 300*time.Millisecond)
	if dialErr == nil {
		_ = conn.Close()
		t.Fatalf("expected old port %d to be closed after rebind", port1)
	}
}

func TestLANManagerSwitchPortRollbackWhenBusy(t *testing.T) {
	store, _, err := NewConfigStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	mgr, err := NewLANManager(store.Token, &mockClipboard{})
	if err != nil {
		t.Fatalf("NewLANManager: %v", err)
	}
	mgr.listenHost = "127.0.0.1"

	port1 := pickFreePort(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := mgr.Start(ctx, port1); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer shutCancel()
		_ = mgr.Shutdown(shutCtx)
	}()

	// Occupy a second port to simulate port conflict.
	busyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen busy port: %v", err)
	}
	defer func() { _ = busyLn.Close() }()
	busyPort := busyLn.Addr().(*net.TCPAddr).Port

	committed := false
	rebound, err := mgr.SwitchPort(busyPort, func() error {
		committed = true
		return nil
	})
	if !errors.Is(err, ErrLANPortBind) {
		t.Fatalf("expected ErrLANPortBind, got %v", err)
	}
	if rebound || committed {
		t.Fatalf("expected rebound=false, committed=false on bind failure")
	}
	if mgr.Port() != port1 {
		t.Fatalf("active port changed to %d, want %d", mgr.Port(), port1)
	}

	// Original port must still work.
	resp := pingLAN(t, fmt.Sprintf("127.0.0.1:%d", port1), store.Token())
	if !resp.OK {
		t.Fatalf("original port stopped working after failed rebind: %+v", resp)
	}
}
