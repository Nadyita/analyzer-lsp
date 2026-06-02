package logger

import (
	"fmt"
	"log"
	"os"
	"sync"
	"time"
)

var (
	globalLogger *Logger
	mu           sync.Mutex
)

// Logger writes structured log lines to a file.
type Logger struct {
	file *os.File
}

// Init opens the log file and sets up the global logger.
func Init(path string) error {
	mu.Lock()
	defer mu.Unlock()

	if globalLogger != nil {
		globalLogger.file.Close()
		globalLogger = nil
	}

	if path == "" {
		return nil
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("failed to open log file %q: %w", path, err)
	}

	globalLogger = &Logger{file: f}
	return nil
}

// Close flushes and closes the log file.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if globalLogger != nil {
		globalLogger.file.Close()
		globalLogger = nil
	}
}

// Infof writes an informational log line.
func Infof(format string, args ...interface{}) {
	mu.Lock()
	l := globalLogger
	mu.Unlock()

	msg := fmt.Sprintf(format, args...)
	ts := time.Now().Format("2006-01-02T15:04:05.000")
	line := fmt.Sprintf("[%s] INFO %s\n", ts, msg)

	if l != nil {
		l.file.WriteString(line)
	} else {
		log.Print(line)
	}
}

// Errorf writes an error log line.
func Errorf(format string, args ...interface{}) {
	mu.Lock()
	l := globalLogger
	mu.Unlock()

	msg := fmt.Sprintf(format, args...)
	ts := time.Now().Format("2006-01-02T15:04:05.000")
	line := fmt.Sprintf("[%s] ERROR %s\n", ts, msg)

	if l != nil {
		l.file.WriteString(line)
	} else {
		log.Print(line)
	}
}
