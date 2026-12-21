package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
)

var version = "dev"

func main() {
	dataDir, err := DefaultDataDir()
	if err != nil {
		log.Fatalf("FlyClip %s: resolve data dir: %v", version, err)
	}

	store, isFirstRun, err := NewConfigStore(dataDir)
	if err != nil {
		log.Fatalf("FlyClip %s: load config: %v", version, err)
	}

	cfg := store.Get()
	log.Printf(
		"FlyClip %s starting (data_dir=%s, first_run=%t, lan_port=%d)",
		version,
		store.DataDir(),
		isFirstRun,
		cfg.LANPort,
	)

	lanSrv, err := NewLANServer(LANServerConfig{
		Addr:          fmt.Sprintf(":%d", cfg.LANPort),
		TokenProvider: store.Token,
		Clipboard:     NewWindowsClipboard(),
		HTTPHandler:   nil,
	})
	if err != nil {
		log.Fatalf("FlyClip %s: init LAN server: %v", version, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := lanSrv.ListenAndServe(ctx); err != nil {
		log.Fatalf("FlyClip %s: LAN server failed: %v", version, err)
	}

	log.Printf("FlyClip %s stopped", version)
}
