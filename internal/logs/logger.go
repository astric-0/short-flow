package logs

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Logger appends timestamped daily diagnostic lines into logsDir.
type Logger struct {
	mu      sync.Mutex
	logsDir string
}

// New creates a Logger writing to logsDir (created on first write).
func New(logsDir string) *Logger {
	return &Logger{logsDir: logsDir}
}

// Dir returns the configured log directory.
func (l *Logger) Dir() string {
	return l.logsDir
}

// Info logs an informational message.
func (l *Logger) Info(format string, args ...any) {
	l.write("INFO", format, args...)
}

// Warn logs a warning message.
func (l *Logger) Warn(format string, args ...any) {
	l.write("WARN", format, args...)
}

// Error logs an error message.
func (l *Logger) Error(format string, args ...any) {
	l.write("ERROR", format, args...)
}

func (l *Logger) write(level, format string, args ...any) {
	if l == nil || l.logsDir == "" {
		return
	}
	now := time.Now()
	line := fmt.Sprintf("%s [%s] %s\n", now.Format(time.RFC3339), level, fmt.Sprintf(format, args...))
	file := filepath.Join(l.logsDir, fmt.Sprintf("short-flow-%s.log", now.Format("2006-01-02")))

	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(l.logsDir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}
