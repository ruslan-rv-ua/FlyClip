package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"
)

const lanRebindShutdownTimeout = 3 * time.Second

// ErrLANPortBind indicates that binding the requested LAN TCP port failed.
var ErrLANPortBind = errors.New("bind LAN TCP port")

// LANManager supervises a running LANServer and supports atomic hot-rebind when lan_port changes.
type LANManager struct {
	tokenProvider func() string
	clipboard     Clipboard
	listenHost    string // empty means all interfaces (":<port>"); tests may use "127.0.0.1"

	mu          sync.Mutex
	logger      *ActivityLogger
	httpHandler http.Handler
	parentCtx   context.Context
	port        int
	server      *LANServer
	cancel      context.CancelFunc
	serveDone   chan struct{}
}

// NewLANManager constructs a LANManager backed by tokenProvider and clipboard.
func NewLANManager(tokenProvider func() string, clipboard Clipboard) (*LANManager, error) {
	if tokenProvider == nil {
		return nil, errors.New("LANManager requires tokenProvider")
	}
	if clipboard == nil {
		return nil, errors.New("LANManager requires clipboard")
	}
	return &LANManager{
		tokenProvider: tokenProvider,
		clipboard:     clipboard,
	}, nil
}

// SetLogger attaches an optional ActivityLogger used by managed LANServer instances.
func (m *LANManager) SetLogger(logger *ActivityLogger) {
	m.mu.Lock()
	m.logger = logger
	m.mu.Unlock()
}

// SetHTTPHandler configures the optional LAN HTTP handler (used by TASK-7 Wi-Fi pairing).
func (m *LANManager) SetHTTPHandler(h http.Handler) {
	m.mu.Lock()
	m.httpHandler = h
	m.mu.Unlock()
}

func (m *LANManager) currentHTTPHandler() http.Handler {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.httpHandler
}

func (m *LANManager) listenAddr(port int) string {
	return fmt.Sprintf("%s:%d", m.listenHost, port)
}

// Start binds the initial LAN TCP port synchronously and serves requests until Shutdown or ctx cancellation.
func (m *LANManager) Start(ctx context.Context, port int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.server != nil {
		return errors.New("LANManager already started")
	}

	ln, err := net.Listen("tcp", m.listenAddr(port))
	if err != nil {
		return fmt.Errorf("%w %d: %w", ErrLANPortBind, port, err)
	}

	srv, childCtx, cancel, done, err := m.startOnListener(ctx, ln)
	if err != nil {
		_ = ln.Close()
		return err
	}

	actualPort := port
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok && tcpAddr.Port > 0 {
		actualPort = tcpAddr.Port
	}

	m.parentCtx = ctx
	m.port = actualPort
	m.server = srv
	m.cancel = cancel
	m.serveDone = done
	_ = childCtx
	return nil
}

// SwitchPort atomically binds newPort (if different from the active port), runs commitFn
// (such as persisting config.json), and swaps the live LANServer only after both succeed.
// If binding newPort fails, commitFn is not called and the existing LANServer keeps running.
func (m *LANManager) SwitchPort(newPort int, commitFn func() error) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.server == nil {
		return false, errors.New("LANManager is not started")
	}

	if newPort == m.port {
		if commitFn != nil {
			if err := commitFn(); err != nil {
				return false, err
			}
		}
		return false, nil
	}

	ln, err := net.Listen("tcp", m.listenAddr(newPort))
	if err != nil {
		m.logger.Errorf("lan: failed to bind new TCP port %d: %v", newPort, err)
		return false, fmt.Errorf("%w %d: %w", ErrLANPortBind, newPort, err)
	}

	if commitFn != nil {
		if err := commitFn(); err != nil {
			_ = ln.Close()
			return false, err
		}
	}

	newSrv, _, newCancel, newDone, err := m.startOnListener(m.parentCtx, ln)
	if err != nil {
		_ = ln.Close()
		return false, err
	}

	oldSrv := m.server
	oldCancel := m.cancel
	oldDone := m.serveDone

	m.port = newPort
	m.server = newSrv
	m.cancel = newCancel
	m.serveDone = newDone

	// Gracefully stop the previous listener without blocking forever.
	oldCancel()
	shutCtx, shutCancel := context.WithTimeout(context.Background(), lanRebindShutdownTimeout)
	defer shutCancel()
	_ = oldSrv.Shutdown(shutCtx)
	<-oldDone

	return true, nil
}

// Port returns the currently bound LAN TCP port.
func (m *LANManager) Port() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.port
}

// Shutdown stops the active LANServer and waits for active connections to drain.
func (m *LANManager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	srv := m.server
	cancel := m.cancel
	done := m.serveDone
	m.server = nil
	m.cancel = nil
	m.serveDone = nil
	m.mu.Unlock()

	if srv == nil {
		return nil
	}
	if cancel != nil {
		cancel()
	}
	err := srv.Shutdown(ctx)
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			if err == nil {
				err = ctx.Err()
			}
		}
	}
	return err
}

func (m *LANManager) startOnListener(parent context.Context, ln net.Listener) (*LANServer, context.Context, context.CancelFunc, chan struct{}, error) {
	srv, err := NewLANServer(LANServerConfig{
		Addr:          ln.Addr().String(),
		TokenProvider: m.tokenProvider,
		Clipboard:     m.clipboard,
		Logger:        m.logger,
		HTTPHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if h := m.currentHTTPHandler(); h != nil {
				h.ServeHTTP(w, r)
				return
			}
			m.logger.Warnf("lan: client=%s HTTP request rejected (403 Forbidden)", r.RemoteAddr)
			http.Error(w, "Forbidden", http.StatusForbidden)
		}),
	})
	if err != nil {
		return nil, nil, nil, nil, err
	}

	childCtx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(childCtx, ln)
	}()

	return srv, childCtx, cancel, done, nil
}
