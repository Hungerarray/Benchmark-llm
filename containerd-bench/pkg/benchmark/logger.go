package benchmark

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// TimingResult represents a single timed operation in the benchmark
type TimingResult struct {
	TraceID    string                 `json:"trace_id"`
	Operation  string                 `json:"operation"`
	DurationMS int64                  `json:"duration_ms"`
	Timestamp  time.Time              `json:"timestamp"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
	Status     string                 `json:"status"`
	Error      string                 `json:"error,omitempty"`
}

// Logger handles writing timing results in JSON Lines format
type Logger struct {
	writer io.WriteCloser
	mu     sync.Mutex
}

// NewLogger creates a new Logger that writes to the specified file path
func NewLogger(outputPath string) (*Logger, error) {
	file, err := os.OpenFile(outputPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open log file: %w", err)
	}

	return &Logger{
		writer: file,
	}, nil
}

// Log writes a TimingResult as a JSON line to the output file
func (l *Logger) Log(result TimingResult) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	data, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("failed to marshal timing result: %w", err)
	}

	// Write JSON + newline (JSON Lines format)
	if _, err := l.writer.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("failed to write to log: %w", err)
	}

	// Ensure immediate write
	if syncer, ok := l.writer.(*os.File); ok {
		if err := syncer.Sync(); err != nil {
			return fmt.Errorf("failed to sync log file: %w", err)
		}
	}

	return nil
}

// Close closes the underlying file
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if err := l.writer.Close(); err != nil {
		return fmt.Errorf("failed to close log file: %w", err)
	}

	return nil
}
