package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	logFileName    = "flyclip.log"
	oldLogFileName = "flyclip.log.old"

	// DefaultMaxLogBytes caps data\flyclip.log before rotating it to data\flyclip.log.old.
	DefaultMaxLogBytes int64 = 256 * 1024 // 256 KiB

	// DefaultLogViewLines is the maximum number of recent lines shown in the Web UI log viewer.
	DefaultLogViewLines = 300
)

// LogLevel identifies the severity tag written to data\flyclip.log.
type LogLevel string

const (
	LogLevelError LogLevel = "ERROR"
	LogLevelWarn  LogLevel = "WARN"
	LogLevelInfo  LogLevel = "INFO"
)

// LogPath returns the path to data\flyclip.log inside dataDir.
func LogPath(dataDir string) string {
	return filepath.Join(dataDir, logFileName)
}

// OldLogPath returns the path to the rotated data\flyclip.log.old inside dataDir.
func OldLogPath(dataDir string) string {
	return filepath.Join(dataDir, oldLogFileName)
}

// ActivityLoggerConfig configures an ActivityLogger instance.
type ActivityLoggerConfig struct {
	DataDir   string
	MaxBytes  int64
	IsVerbose func() bool
	Now       func() time.Time
}

// ActivityLogger writes single-line diagnostic entries to data\flyclip.log with size-based
// rotation to data\flyclip.log.old. File handles are opened per write and closed immediately
// so Windows file rotation (os.Rename) and external text editors never collide on open handles.
type ActivityLogger struct {
	dataDir  string
	maxBytes int64
	now      func() time.Time

	mu        sync.Mutex
	isVerbose func() bool
}

// NewActivityLogger constructs a portable file logger rooted at cfg.DataDir.
func NewActivityLogger(cfg ActivityLoggerConfig) *ActivityLogger {
	maxBytes := cfg.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxLogBytes
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &ActivityLogger{
		dataDir:   cfg.DataDir,
		maxBytes:  maxBytes,
		now:       nowFn,
		isVerbose: cfg.IsVerbose,
	}
}

// DataDir returns the portable data directory where flyclip.log resides.
func (l *ActivityLogger) DataDir() string {
	if l == nil {
		return ""
	}
	return l.dataDir
}

// Path returns the full path to data\flyclip.log.
func (l *ActivityLogger) Path() string {
	if l == nil || l.dataDir == "" {
		return ""
	}
	return LogPath(l.dataDir)
}

// SetVerboseFunc replaces the predicate consulted by Infof to decide whether verbose
// diagnostic entries should be recorded.
func (l *ActivityLogger) SetVerboseFunc(fn func() bool) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.isVerbose = fn
	l.mu.Unlock()
}

// VerboseEnabled reports whether verbose diagnostic logging is currently active.
func (l *ActivityLogger) VerboseEnabled() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	fn := l.isVerbose
	l.mu.Unlock()
	if fn == nil {
		return false
	}
	return fn()
}

// Errorf writes an [ERROR] entry unconditionally.
func (l *ActivityLogger) Errorf(format string, args ...any) {
	l.writeEntry(LogLevelError, true, format, args...)
}

// Warnf writes a [WARN] entry unconditionally.
func (l *ActivityLogger) Warnf(format string, args ...any) {
	l.writeEntry(LogLevelWarn, true, format, args...)
}

// Infof writes an [INFO] entry only when verbose diagnostic logging is enabled.
func (l *ActivityLogger) Infof(format string, args ...any) {
	l.writeEntry(LogLevelInfo, false, format, args...)
}

// InfoAlwaysf writes an [INFO] entry regardless of the current verbose flag
// (used to record explicit transitions such as turning verbose diagnostic mode off).
func (l *ActivityLogger) InfoAlwaysf(format string, args ...any) {
	l.writeEntry(LogLevelInfo, true, format, args...)
}

func (l *ActivityLogger) writeEntry(level LogLevel, always bool, format string, args ...any) {
	if l == nil || strings.TrimSpace(l.dataDir) == "" {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if !always {
		if l.isVerbose == nil || !l.isVerbose() {
			return
		}
	}

	msg := sanitizeLogLine(fmt.Sprintf(format, args...))
	if msg == "" {
		return
	}

	ts := l.now().Format("2006-01-02 15:04:05.000")
	entry := fmt.Sprintf("%s [%s] %s\n", ts, level, msg)

	if err := os.MkdirAll(l.dataDir, 0o700); err != nil {
		return
	}

	logPath := LogPath(l.dataDir)
	if st, err := os.Stat(logPath); err == nil && st.Size() > 0 && st.Size()+int64(len(entry)) > l.maxBytes {
		oldPath := OldLogPath(l.dataDir)
		_ = os.Remove(oldPath)
		_ = os.Rename(logPath, oldPath)
	}

	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	_, _ = f.WriteString(entry)
	_ = f.Close()
}

// EnsureFile creates data\flyclip.log if it does not exist yet and returns its path.
func (l *ActivityLogger) EnsureFile() (string, error) {
	if l == nil || strings.TrimSpace(l.dataDir) == "" {
		return "", errors.New("activity logger is not configured")
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if err := os.MkdirAll(l.dataDir, 0o700); err != nil {
		return "", fmt.Errorf("create data dir %s: %w", l.dataDir, err)
	}
	logPath := LogPath(l.dataDir)
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return "", fmt.Errorf("open log file %s: %w", logPath, err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("close log file %s: %w", logPath, err)
	}
	return logPath, nil
}

// ReadEntries returns up to maxLines most recent log entries ordered newest-first.
// When flyclip.log recently rotated, entries from flyclip.log.old are included seamlessly.
// When errorsOnly is true, only [ERROR] entries are returned.
func (l *ActivityLogger) ReadEntries(maxLines int, errorsOnly bool) ([]string, error) {
	if l == nil || strings.TrimSpace(l.dataDir) == "" {
		return nil, nil
	}
	if maxLines <= 0 {
		maxLines = DefaultLogViewLines
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	oldLines, err := readLogFileLines(OldLogPath(l.dataDir))
	if err != nil {
		return nil, err
	}
	curLines, err := readLogFileLines(LogPath(l.dataDir))
	if err != nil {
		return nil, err
	}

	combined := make([]string, 0, len(oldLines)+len(curLines))
	appendMatching := func(lines []string) {
		for _, line := range lines {
			if errorsOnly && !isErrorLogLine(line) {
				continue
			}
			combined = append(combined, line)
		}
	}
	appendMatching(oldLines)
	appendMatching(curLines)

	if len(combined) == 0 {
		return nil, nil
	}
	if len(combined) > maxLines {
		combined = combined[len(combined)-maxLines:]
	}

	// Reverse in place so newest entries come first.
	for i, j := 0, len(combined)-1; i < j; i, j = i+1, j-1 {
		combined[i], combined[j] = combined[j], combined[i]
	}
	return combined, nil
}

func readLogFileLines(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read log %s: %w", path, err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	rawLines := strings.Split(text, "\n")
	out := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out, nil
}

func isErrorLogLine(line string) bool {
	return strings.Contains(line, " [ERROR] ")
}

func sanitizeLogLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " | ")
	s = strings.ReplaceAll(s, "\n", " | ")
	s = strings.ReplaceAll(s, "\r", " | ")
	return strings.TrimSpace(s)
}
