package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	defaultConnTimeout   = 5 * time.Second
	defaultMaxFrameBytes = 1 << 20 // 1 MiB
)

var (
	errPayloadTooLarge = errors.New("frame payload too large")
	errEmptyFrame      = errors.New("empty frame")

	httpMethodPrefixes = []string{
		"GET ",
		"POST ",
		"HEAD ",
		"PUT ",
		"DELETE ",
		"OPTIONS ",
		"PATCH ",
	}
)

const forbiddenHTTPResponse = "HTTP/1.1 403 Forbidden\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"Connection: close\r\n" +
	"Content-Length: 9\r\n" +
	"\r\n" +
	"Forbidden"

// LANServerConfig configures a LANServer instance.
type LANServerConfig struct {
	Addr          string
	TokenProvider func() string
	Clipboard     Clipboard
	HTTPHandler   http.Handler
	Logger        *ActivityLogger
	ConnTimeout   time.Duration
	MaxFrameBytes int
}

// LANServer serves the single LAN TCP port, multiplexing NDJSON clipboard requests
// and optional temporary HTTP pairing requests via bufio.Reader.Peek.
type LANServer struct {
	addr          string
	tokenProvider func() string
	clipboard     Clipboard
	httpHandler   http.Handler
	logger        *ActivityLogger
	connTimeout   time.Duration
	maxFrameBytes int

	mu       sync.Mutex
	listener net.Listener
	wg       sync.WaitGroup
}

// NewLANServer constructs a LANServer with safe defaults.
func NewLANServer(cfg LANServerConfig) (*LANServer, error) {
	if cfg.TokenProvider == nil {
		return nil, errors.New("LANServer requires TokenProvider")
	}
	if cfg.Clipboard == nil {
		return nil, errors.New("LANServer requires Clipboard")
	}
	timeout := cfg.ConnTimeout
	if timeout <= 0 {
		timeout = defaultConnTimeout
	}
	maxBytes := cfg.MaxFrameBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxFrameBytes
	}
	addr := cfg.Addr
	if addr == "" {
		addr = fmt.Sprintf(":%d", DefaultLANPort)
	}
	return &LANServer{
		addr:          addr,
		tokenProvider: cfg.TokenProvider,
		clipboard:     cfg.Clipboard,
		httpHandler:   cfg.HTTPHandler,
		logger:        cfg.Logger,
		connTimeout:   timeout,
		maxFrameBytes: maxBytes,
	}, nil
}

// ListenAndServe binds the configured TCP address and serves until ctx is cancelled or Shutdown is called.
func (s *LANServer) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.addr, err)
	}
	return s.Serve(ctx, ln)
}

// Serve accepts connections from ln until ctx is cancelled or Shutdown is called.
func (s *LANServer) Serve(ctx context.Context, ln net.Listener) error {
	s.mu.Lock()
	s.listener = ln
	s.mu.Unlock()

	serveDone := make(chan struct{})
	defer close(serveDone)

	go func() {
		select {
		case <-ctx.Done():
			_ = ln.Close()
		case <-serveDone:
		}
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				s.wg.Wait()
				return nil
			}
			s.logger.Errorf("lan: listener accept failed on %s: %v", s.addr, err)
			s.wg.Wait()
			return fmt.Errorf("accept connection: %w", err)
		}

		s.wg.Add(1)
		go func(c net.Conn) {
			defer s.wg.Done()
			s.handleConn(c)
		}(conn)
	}
}

// Shutdown closes the active listener and waits for in-flight connections to finish
// or until ctx expires.
func (s *LANServer) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	ln := s.listener
	s.mu.Unlock()

	if ln != nil {
		_ = ln.Close()
	}

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *LANServer) handleConn(conn net.Conn) {
	clientAddr := remoteAddrString(conn.RemoteAddr())
	if err := conn.SetDeadline(time.Now().Add(s.connTimeout)); err != nil {
		s.logger.Warnf("lan: client=%s failed to set connection deadline: %v", clientAddr, err)
		_ = conn.Close()
		return
	}

	br := bufio.NewReader(conn)
	isHTTP, err := isHTTPConnection(br)
	if err != nil {
		if errors.Is(err, io.EOF) {
			s.logger.Infof("lan: client=%s closed connection without sending data", clientAddr)
		} else if ne, ok := errors.AsType[net.Error](err); ok && ne.Timeout() {
			s.logger.Warnf("lan: client=%s connection read timed out", clientAddr)
		} else {
			s.logger.Warnf("lan: client=%s connection read error", clientAddr)
		}
		_ = conn.Close()
		return
	}

	if isHTTP {
		s.handleHTTPConn(conn, br, clientAddr)
		return
	}

	defer func() { _ = conn.Close() }()
	s.handleNDJSONConn(conn, br, clientAddr)
}

func (s *LANServer) handleHTTPConn(conn net.Conn, br *bufio.Reader, clientAddr string) {
	if s.httpHandler == nil {
		s.logger.Warnf("lan: client=%s HTTP request rejected (403 Forbidden)", clientAddr)
		_, _ = io.WriteString(conn, forbiddenHTTPResponse)
		_ = conn.Close()
		return
	}

	// Reset overall deadline and let http.Server enforce per-phase timeouts.
	_ = conn.SetDeadline(time.Time{})

	wrapped := newPeekedConn(conn, br)
	ln := newOneShotListener(wrapped)

	httpSrv := &http.Server{
		Handler:           s.httpHandler,
		ReadHeaderTimeout: s.connTimeout,
		ReadTimeout:       s.connTimeout,
		WriteTimeout:      s.connTimeout,
	}
	httpSrv.SetKeepAlivesEnabled(false)

	_ = httpSrv.Serve(ln)
	_ = wrapped.Close()
}

type lanRequest struct {
	Op    string  `json:"op"`
	Token string  `json:"token"`
	Text  *string `json:"text,omitempty"`
}

type lanResponse struct {
	OK    bool    `json:"ok"`
	Text  *string `json:"text,omitempty"`
	Error string  `json:"error,omitempty"`
}

func (s *LANServer) handleNDJSONConn(conn net.Conn, br *bufio.Reader, clientAddr string) {
	frame, err := readFrame(br, s.maxFrameBytes)
	if err != nil {
		switch {
		case errors.Is(err, errPayloadTooLarge):
			s.logger.Warnf("lan: client=%s frame exceeded max size (%d bytes)", clientAddr, s.maxFrameBytes)
			s.writeError(conn, "payload_too_large")
		case errors.Is(err, io.EOF):
			s.logger.Infof("lan: client=%s closed NDJSON connection without frame", clientAddr)
			return
		case errors.Is(err, errEmptyFrame):
			s.logger.Warnf("lan: client=%s sent empty NDJSON frame", clientAddr)
			s.writeError(conn, "bad_request")
		default:
			if ne, ok := errors.AsType[net.Error](err); ok && ne.Timeout() {
				s.logger.Warnf("lan: client=%s NDJSON frame read timed out", clientAddr)
				return
			}
			s.logger.Warnf("lan: client=%s NDJSON frame read error", clientAddr)
			s.writeError(conn, "bad_request")
		}
		return
	}

	var req lanRequest
	if err := json.Unmarshal(frame, &req); err != nil {
		// Never log raw frame bytes or json error snippets that could echo sensitive input.
		s.logger.Warnf("lan: client=%s malformed JSON request (frame_bytes=%d)", clientAddr, len(frame))
		s.writeError(conn, "bad_request")
		return
	}

	opName := safeLANOpName(req.Op)
	expectedToken := s.tokenProvider()
	if !tokensMatch(req.Token, expectedToken) {
		s.logger.Warnf("lan: client=%s op=%s auth=unauthorized", clientAddr, opName)
		s.writeError(conn, "unauthorized")
		return
	}

	switch req.Op {
	case "ping":
		s.logger.Infof("lan: client=%s op=ping auth=ok result=ok", clientAddr)
		s.writeJSON(conn, lanResponse{OK: true})
	case "get":
		text, err := s.clipboard.GetText()
		if err != nil {
			s.logger.Errorf("lan: client=%s op=get auth=ok clipboard read failed: %v", clientAddr, err)
			s.writeError(conn, "clipboard_error")
			return
		}
		s.logger.Infof("lan: client=%s op=get auth=ok type=text/plain bytes=%d result=ok", clientAddr, len(text))
		s.writeJSON(conn, lanResponse{OK: true, Text: &text})
	case "set":
		if req.Text == nil {
			s.logger.Warnf("lan: client=%s op=set auth=ok missing text field", clientAddr)
			s.writeError(conn, "bad_request")
			return
		}
		payloadBytes := len(*req.Text)
		if err := s.clipboard.SetText(*req.Text); err != nil {
			s.logger.Errorf("lan: client=%s op=set auth=ok type=text/plain bytes=%d clipboard write failed: %v", clientAddr, payloadBytes, err)
			s.writeError(conn, "clipboard_error")
			return
		}
		s.logger.Infof("lan: client=%s op=set auth=ok type=text/plain bytes=%d result=ok", clientAddr, payloadBytes)
		s.writeJSON(conn, lanResponse{OK: true})
	default:
		s.logger.Warnf("lan: client=%s op=%s auth=ok unsupported operation", clientAddr, opName)
		s.writeError(conn, "bad_request")
	}
}

func safeLANOpName(op string) string {
	switch strings.TrimSpace(op) {
	case "ping":
		return "ping"
	case "get":
		return "get"
	case "set":
		return "set"
	case "":
		return "empty"
	default:
		return "unknown"
	}
}

func remoteAddrString(addr net.Addr) string {
	if addr == nil {
		return "unknown"
	}
	return addr.String()
}

func (s *LANServer) writeError(w io.Writer, code string) {
	s.writeJSON(w, lanResponse{OK: false, Error: code})
}

func (s *LANServer) writeJSON(w io.Writer, resp lanResponse) {
	payload, err := json.Marshal(resp)
	if err != nil {
		return
	}
	_ = writeFrame(w, payload)
}

func tokensMatch(provided, expected string) bool {
	if strings.TrimSpace(provided) == "" || strings.TrimSpace(expected) == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

// readFrame reads a single NDJSON line up to '\n' enforcing maxBytes.
// Isolated as a seam for TASK-19 (AES-256-GCM framing in v0.2).
func readFrame(br *bufio.Reader, maxBytes int) ([]byte, error) {
	// Allow up to maxBytes payload + "\r\n" (2 bytes).
	limit := int64(maxBytes) + 2
	lr := io.LimitReader(br, limit+1)
	bufSize := min(4096, maxBytes+3)
	lineReader := bufio.NewReaderSize(lr, bufSize)

	line, err := lineReader.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(line) == 0 && errors.Is(err, io.EOF) {
		return nil, io.EOF
	}

	hasNewline := len(line) > 0 && line[len(line)-1] == '\n'
	trimmed := bytes.TrimSuffix(line, []byte{'\n'})
	trimmed = bytes.TrimSuffix(trimmed, []byte{'\r'})

	if len(trimmed) > maxBytes {
		return nil, errPayloadTooLarge
	}
	if !hasNewline && int64(len(line)) > limit {
		return nil, errPayloadTooLarge
	}
	if len(bytes.TrimSpace(trimmed)) == 0 {
		return nil, errEmptyFrame
	}

	return trimmed, nil
}

// writeFrame writes a single NDJSON payload terminated by '\n'.
// Isolated as a seam for TASK-19 (AES-256-GCM framing in v0.2).
func writeFrame(w io.Writer, payload []byte) error {
	buf := make([]byte, len(payload)+1)
	copy(buf, payload)
	buf[len(payload)] = '\n'
	_, err := w.Write(buf)
	return err
}

// isHTTPConnection peeks incrementally without blocking past non-matching bytes
// to distinguish HTTP requests (GET/POST/etc.) from NDJSON frames.
func isHTTPConnection(br *bufio.Reader) (bool, error) {
	first, err := br.Peek(1)
	if err != nil {
		return false, err
	}

	var candidates []string
	for _, prefix := range httpMethodPrefixes {
		if prefix[0] == first[0] {
			candidates = append(candidates, prefix)
		}
	}
	if len(candidates) == 0 {
		return false, nil
	}

	maxLen := 0
	for _, c := range candidates {
		if len(c) > maxLen {
			maxLen = len(c)
		}
	}

	for n := 2; n <= maxLen; n++ {
		peeked, peekErr := br.Peek(n)
		var next []string
		for _, c := range candidates {
			if len(peeked) >= len(c) && string(peeked[:len(c)]) == c {
				return true, nil
			}
			if len(c) >= len(peeked) && strings.HasPrefix(c, string(peeked)) {
				next = append(next, c)
			}
		}
		if len(next) == 0 {
			return false, nil
		}
		if peekErr != nil {
			if errors.Is(peekErr, io.EOF) {
				return false, nil
			}
			return false, peekErr
		}
		candidates = next
	}

	return false, nil
}

// peekedConn replays buffered bytes from bufio.Reader before reading from the underlying net.Conn.
type peekedConn struct {
	net.Conn
	br        *bufio.Reader
	closeOnce sync.Once
	closed    chan struct{}
}

func newPeekedConn(conn net.Conn, br *bufio.Reader) *peekedConn {
	return &peekedConn{
		Conn:   conn,
		br:     br,
		closed: make(chan struct{}),
	}
}

func (c *peekedConn) Read(p []byte) (int, error) {
	return c.br.Read(p)
}

func (c *peekedConn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		err = c.Conn.Close()
		close(c.closed)
	})
	return err
}

// oneShotListener serves exactly one connection to http.Server and waits until
// that connection closes before signaling net.ErrClosed.
type oneShotListener struct {
	conn *peekedConn
	once sync.Once
}

func newOneShotListener(conn *peekedConn) *oneShotListener {
	return &oneShotListener{conn: conn}
}

func (l *oneShotListener) Accept() (net.Conn, error) {
	var accepted net.Conn
	l.once.Do(func() {
		accepted = l.conn
	})
	if accepted != nil {
		return accepted, nil
	}
	<-l.conn.closed
	return nil, net.ErrClosed
}

func (l *oneShotListener) Close() error {
	return nil
}

func (l *oneShotListener) Addr() net.Addr {
	return l.conn.LocalAddr()
}
