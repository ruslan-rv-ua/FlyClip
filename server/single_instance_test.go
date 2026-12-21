//go:build windows

package main

import (
	"fmt"
	"os"
	"testing"
)

func TestAcquireSingleInstanceMutex(t *testing.T) {
	name := fmt.Sprintf(`Local\FlyClip_TestMutex_%d`, os.Getpid())

	first, already, err := AcquireSingleInstance(name)
	if err != nil {
		t.Fatalf("first AcquireSingleInstance: %v", err)
	}
	if already || first == nil {
		t.Fatalf("expected first lock acquisition to succeed, already=%v lock=%v", already, first)
	}

	second, already2, err := AcquireSingleInstance(name)
	if err != nil {
		first.Release()
		t.Fatalf("second AcquireSingleInstance: %v", err)
	}
	if !already2 || second != nil {
		first.Release()
		if second != nil {
			second.Release()
		}
		t.Fatalf("expected second acquisition to report alreadyRunning=true, got already=%v lock=%v", already2, second)
	}

	first.Release()

	third, already3, err := AcquireSingleInstance(name)
	if err != nil {
		t.Fatalf("third AcquireSingleInstance after release: %v", err)
	}
	if already3 || third == nil {
		t.Fatalf("expected acquisition after release to succeed, already=%v lock=%v", already3, third)
	}
	third.Release()
}

func TestReadExistingUIPort(t *testing.T) {
	dir := t.TempDir()
	if got := ReadExistingUIPort(dir); got != DefaultUIPort {
		t.Fatalf("missing config ReadExistingUIPort = %d, want %d", got, DefaultUIPort)
	}

	cfg := Config{
		LANPort: DefaultLANPort,
		UIPort:  9123,
		Token:   "test-token-12345",
	}
	if err := SaveConfigAtomic(dir, cfg); err != nil {
		t.Fatalf("SaveConfigAtomic: %v", err)
	}
	if got := ReadExistingUIPort(dir); got != 9123 {
		t.Fatalf("ReadExistingUIPort = %d, want 9123", got)
	}

	if err := os.WriteFile(ConfigPath(dir), []byte("{corrupt"), 0o600); err != nil {
		t.Fatalf("write corrupt config: %v", err)
	}
	if got := ReadExistingUIPort(dir); got != DefaultUIPort {
		t.Fatalf("corrupt config ReadExistingUIPort = %d, want %d", got, DefaultUIPort)
	}
}
