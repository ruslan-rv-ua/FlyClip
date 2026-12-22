package main

import (
	"bufio"
	"bytes"
	"context"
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
	defaultConnTimeout     = 5 * time.Second // for each of the two steps of an exchange
	defaultMaxPayloadBytes = 1 << 20         // 1 MiB of JSON inside a frame

	minAcceptRetryDelay = 5 * time.Millisecond
	maxAcceptRetryDelay = time.Second
)

// ErrLANPortBind indicates that the requested LAN TCP port can't be opened.
var ErrLANPortBind = errors.New("bind LAN TCP port")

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

// LANServerConfig configures a LANServer. TokenProvider, Clipboard and HTTPHandler are required.
type LANServerConfig struct {
	Host            string // empty means all addresses of the PC; tests use "127.0.0.1"
	Port            int    // 0 means any free port
	TokenProvider   func() string
	Clipboard       Clipboard
	HTTPHandler     http.Handler // the page that transfers the plugin over Wi-Fi
	Logger          *ActivityLogger
	ConnTimeout     time.Duration
	MaxPayloadBytes int
}

// LANServer serves the one port that FlyClip opens in the local network. A connection to it is
// either a clipboard exchange or a request for the Wi-Fi transfer page. The port can change while
// FlyClip runs; nothing else depends on it, so connections from any port are served the same way.
type LANServer struct {
	host            string
	tokenProvider   func() string
	clipboard       Clipboard
	httpHandler     http.Handler
	logger          *ActivityLogger
	connTimeout     time.Duration
	maxPayloadBytes int

	switching sync.Mutex     // held for a whole port change: they go one at a time
	running   sync.WaitGroup // accept loops and connections, of all ports

	mu       sync.Mutex // guards the fields below; never held while waiting for a phone or for commit
	listener net.Listener
	closed   bool
}

// StartLANServer opens the port and serves it until Shutdown.
func StartLANServer(cfg LANServerConfig) (*LANServer, error) {
	if cfg.TokenProvider == nil || cfg.Clipboard == nil || cfg.HTTPHandler == nil {
		return nil, errors.New("LANServer requires TokenProvider, Clipboard and HTTPHandler")
	}
	s := &LANServer{
		host:            cfg.Host,
		tokenProvider:   cfg.TokenProvider,
		clipboard:       cfg.Clipboard,
		httpHandler:     cfg.HTTPHandler,
		logger:          cfg.Logger,
		connTimeout:     cfg.ConnTimeout,
		maxPayloadBytes: cfg.MaxPayloadBytes,
	}
	if s.connTimeout <= 0 {
		s.connTimeout = defaultConnTimeout
	}
	if s.maxPayloadBytes <= 0 {
		s.maxPayloadBytes = defaultMaxPayloadBytes
	}
	ln, err := s.listen(cfg.Port)
	if err != nil {
		return nil, err
	}
	s.setListener(ln)
	return s, nil
}

// SwitchPort changes the port: it opens newPort, runs commit, which saves the settings, and only
// then closes the old port. If newPort can't be opened or commit fails, the old port stays open.
// Connections to the old port are served to their end, and nothing here waits for them.
// It reports whether the port has changed; for the current port it only runs commit.
func (s *LANServer) SwitchPort(newPort int, commit func() error) (bool, error) {
	s.switching.Lock()
	defer s.switching.Unlock()

	if newPort == s.port() {
		return false, commit()
	}
	ln, err := s.listen(newPort)
	if err != nil {
		s.logger.Errorf("lan: failed to bind new TCP port %d: %v", newPort, err)
		return false, err
	}
	if err := commit(); err != nil {
		_ = ln.Close()
		return false, err
	}
	return s.setListener(ln), nil
}

// Shutdown closes the port and waits for the connections in progress, but only as long as ctx
// allows. It does not wait for a port change: that one can't open a port any more.
func (s *LANServer) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	_ = s.listener.Close()
	s.mu.Unlock()

	finished := make(chan struct{})
	go func() {
		s.running.Wait()
		close(finished)
	}()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *LANServer) listen(port int) (net.Listener, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", s.host, port))
	if err != nil {
		return nil, fmt.Errorf("%w %d: %w", ErrLANPortBind, port, err)
	}
	return ln, nil
}

func (s *LANServer) port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listener.Addr().(*net.TCPAddr).Port
}

// setListener makes ln the open port and closes the one before. After Shutdown it closes ln instead
// and returns false.
func (s *LANServer) setListener(ln net.Listener) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		_ = ln.Close()
		return false
	}
	s.running.Go(func() { s.accept(ln) })
	if s.listener != nil {
		_ = s.listener.Close()
	}
	s.listener = ln
	return true
}

// accept serves the connections to ln until ln is closed. After any other error it tries again, so
// that FlyClip is not left without its port.
func (s *LANServer) accept(ln net.Listener) {
	var delay time.Duration
	for {
		conn, err := ln.Accept()
		if err == nil {
			delay = 0
			s.running.Go(func() { s.handleConn(conn) })
			continue
		}
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if delay == 0 { // one line for the whole series of failures
			s.logger.Errorf("lan: failed to accept a connection on %s, trying again: %v", ln.Addr(), err)
		}
		delay = min(max(2*delay, minAcceptRetryDelay), maxAcceptRetryDelay)
		time.Sleep(delay)
	}
}

// handleConn serves one connection, whichever port it came from, and closes it.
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
		s.handleHTTPConn(conn, br)
		return
	}

	defer func() { _ = conn.Close() }()
	s.handleExchange(conn, br, clientAddr)
}

func (s *LANServer) handleHTTPConn(conn net.Conn, br *bufio.Reader) {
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
	Op   string  `json:"op"`
	Text *string `json:"text,omitempty"`
}

type lanResponse struct {
	OK    bool    `json:"ok"`
	Text  *string `json:"text,omitempty"`
	Error string  `json:"error,omitempty"`
}

// handleExchange serves one clipboard exchange: a ping, then one get or set. The second frame is
// bound to the random nonce in the answer to the ping, which is new on every connection. That is
// why a recorded get or set can't be sent again, not even after FlyClip was restarted.
func (s *LANServer) handleExchange(conn net.Conn, br *bufio.Reader, clientAddr string) {
	frame, err := readFrame(br, maxFrameSize(s.maxPayloadBytes))
	if err != nil {
		s.rejectFrame(conn, clientAddr, err)
		return
	}
	if !bytes.HasPrefix(frame, []byte(framePrefix)) {
		s.logger.Warnf("lan: client=%s sent something that is not a clipboard request", clientAddr)
		writePlainError(conn, "bad_request")
		return
	}

	fc, err := newFrameCipher(s.tokenProvider())
	if err != nil {
		s.logger.Errorf("lan: client=%s auth=unauthorized no usable access token on the PC: %v", clientAddr, err)
		writePlainError(conn, "unauthorized")
		return
	}

	req, ok := s.openRequest(conn, clientAddr, fc, frame)
	if !ok {
		return
	}
	if req.Op != "ping" {
		s.logger.Warnf("lan: client=%s op=%s auth=ok rejected, an exchange starts with a ping", clientAddr, safeLANOpName(req.Op))
		_ = answer(conn, fc, lanResponse{Error: "bad_request"})
		return
	}
	if err := answer(conn, fc, lanResponse{OK: true}); err != nil {
		s.logger.Warnf("lan: client=%s op=ping auth=ok failed to send the answer: %v", clientAddr, err)
		return
	}

	_ = conn.SetDeadline(time.Now().Add(s.connTimeout))
	frame, err = readFrame(br, maxFrameSize(s.maxPayloadBytes))
	if errors.Is(err, io.EOF) {
		s.logger.Infof("lan: client=%s op=ping auth=ok result=ok", clientAddr)
		return
	}
	if err != nil {
		s.rejectFrame(conn, clientAddr, err)
		return
	}
	if req, ok = s.openRequest(conn, clientAddr, fc, frame); !ok {
		return
	}
	resp := s.runRequest(req, clientAddr)
	err = answer(conn, fc, resp)
	if resp.OK {
		s.logExchange(req, resp, clientAddr, err)
	}
}

// logExchange logs a get or set that was carried out. It is called after the answer, because without
// the answer the phone shows an error; sendErr says why the answer could not be sent. No sendErr
// means only that the answer was sent: FlyClip can't know whether the phone received it.
func (s *LANServer) logExchange(req lanRequest, resp lanResponse, clientAddr string, sendErr error) {
	text, done := resp.Text, ""
	if req.Op == "set" {
		text, done = req.Text, "the text is in the PC clipboard, but "
	}
	if sendErr != nil {
		s.logger.Warnf("lan: client=%s op=%s auth=ok type=text/plain bytes=%d %sfailed to send the answer: %v", clientAddr, req.Op, len(*text), done, sendErr)
		return
	}
	s.logger.Infof("lan: client=%s op=%s auth=ok type=text/plain bytes=%d result=ok", clientAddr, req.Op, len(*text))
}

// rejectFrame reports a frame that could not be read.
func (s *LANServer) rejectFrame(conn net.Conn, clientAddr string, err error) {
	switch {
	case errors.Is(err, errPayloadTooLarge):
		s.logger.Warnf("lan: client=%s frame exceeded max size (%d bytes of data)", clientAddr, s.maxPayloadBytes)
		writePlainError(conn, "payload_too_large")
	case errors.Is(err, io.EOF):
		s.logger.Infof("lan: client=%s closed connection without a frame", clientAddr)
	case errors.Is(err, errEmptyFrame):
		s.logger.Warnf("lan: client=%s sent an empty frame", clientAddr)
		writePlainError(conn, "bad_request")
	default:
		if ne, ok := errors.AsType[net.Error](err); ok && ne.Timeout() {
			s.logger.Warnf("lan: client=%s frame read timed out", clientAddr)
			return
		}
		s.logger.Warnf("lan: client=%s frame read error", clientAddr)
		writePlainError(conn, "bad_request")
	}
}

// openRequest decrypts a request. If it can't, it answers the client itself and returns false.
func (s *LANServer) openRequest(conn net.Conn, clientAddr string, fc *frameCipher, frame []byte) (lanRequest, bool) {
	var req lanRequest
	payload, err := fc.open(frame)
	if err != nil {
		s.logger.Warnf("lan: client=%s auth=unauthorized wrong access token or damaged request", clientAddr)
		writePlainError(conn, "unauthorized")
		return req, false
	}
	if len(payload) > s.maxPayloadBytes {
		s.logger.Warnf("lan: client=%s frame exceeded max size (%d bytes of data)", clientAddr, s.maxPayloadBytes)
		_ = answer(conn, fc, lanResponse{Error: "payload_too_large"})
		return req, false
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		// Never log the request or json error snippets that could echo sensitive input.
		s.logger.Warnf("lan: client=%s malformed JSON request (bytes=%d)", clientAddr, len(payload))
		_ = answer(conn, fc, lanResponse{Error: "bad_request"})
		return req, false
	}
	return req, true
}

// runRequest carries out the get or set of an exchange. It logs only failures: a success is logged
// after the answer.
func (s *LANServer) runRequest(req lanRequest, clientAddr string) lanResponse {
	switch req.Op {
	case "get":
		text, err := s.clipboard.GetText()
		if err != nil {
			s.logger.Errorf("lan: client=%s op=get auth=ok clipboard read failed: %v", clientAddr, err)
			return lanResponse{Error: "clipboard_error"}
		}
		resp := lanResponse{OK: true, Text: &text}
		if len(encodeResponse(resp)) > s.maxPayloadBytes {
			s.logger.Warnf("lan: client=%s op=get auth=ok type=text/plain bytes=%d result=payload_too_large", clientAddr, len(text))
			return lanResponse{Error: "payload_too_large"}
		}
		return resp
	case "set":
		if req.Text == nil {
			s.logger.Warnf("lan: client=%s op=set auth=ok missing text field", clientAddr)
			return lanResponse{Error: "bad_request"}
		}
		payloadBytes := len(*req.Text)
		if err := s.clipboard.SetText(*req.Text); err != nil {
			s.logger.Errorf("lan: client=%s op=set auth=ok type=text/plain bytes=%d clipboard write failed: %v", clientAddr, payloadBytes, err)
			return lanResponse{Error: "clipboard_error"}
		}
		return lanResponse{OK: true}
	default:
		s.logger.Warnf("lan: client=%s op=%s auth=ok unsupported operation", clientAddr, safeLANOpName(req.Op))
		return lanResponse{Error: "bad_request"}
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

func encodeResponse(resp lanResponse) []byte {
	payload, _ := json.Marshal(resp) // a bool and strings always encode
	return payload
}

// answer sends an encrypted response.
func answer(w io.Writer, fc *frameCipher, resp lanResponse) error {
	return writeFrame(w, fc.seal(encodeResponse(resp)))
}

// writePlainError answers a client whose request could not be decrypted, so there is no key to
// encrypt with. The plugin accepts nothing but errors in plain JSON.
func writePlainError(w io.Writer, code string) {
	_ = writeFrame(w, encodeResponse(lanResponse{Error: code}))
}

// readFrame reads one line of up to maxBytes, without its line ending.
func readFrame(br *bufio.Reader, maxBytes int) ([]byte, error) {
	var line []byte
	for {
		chunk, err := br.ReadSlice('\n')
		line = append(line, chunk...)
		if len(line) > maxBytes+len("\r\n") {
			// Read the rest of the line too: Windows resets a connection that is closed with unread
			// data in it, and then the phone may lose the answer.
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = br.ReadSlice('\n')
			}
			return nil, errPayloadTooLarge
		}
		if err == nil {
			break
		}
		if errors.Is(err, io.EOF) && len(line) > 0 {
			break // the client closed its side without '\n'
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return nil, err
		}
	}

	line = bytes.TrimSuffix(line, []byte{'\n'})
	line = bytes.TrimSuffix(line, []byte{'\r'})
	if len(line) > maxBytes {
		return nil, errPayloadTooLarge
	}
	if len(bytes.TrimSpace(line)) == 0 {
		return nil, errEmptyFrame
	}
	return line, nil
}

// writeFrame writes one line and its '\n'.
func writeFrame(w io.Writer, line []byte) error {
	_, err := w.Write(append(line, '\n'))
	return err
}

// isHTTPConnection peeks incrementally without blocking past non-matching bytes
// to distinguish HTTP requests (GET/POST/etc.) from clipboard frames.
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
