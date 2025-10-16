package benchmark

import (
	"fmt"
	"os"

	"github.com/containerd/containerd"
)

// BenchmarkClient is the main client for running benchmarks
type BenchmarkClient struct {
	client     *containerd.Client
	logger     *Logger
	socketPath string
}

// NewClient creates a new BenchmarkClient connected to containerd
func NewClient(socketPath, logPath string) (*BenchmarkClient, error) {
	// Validate socket path exists
	if _, err := os.Stat(socketPath); err != nil {
		return nil, fmt.Errorf("containerd socket not found at %s: %w", socketPath, err)
	}

	// Create containerd client connection
	client, err := containerd.New(socketPath)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to containerd: %w", err)
	}

	// Initialize logger
	logger, err := NewLogger(logPath)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("failed to create logger: %w", err)
	}

	return &BenchmarkClient{
		client:     client,
		logger:     logger,
		socketPath: socketPath,
	}, nil
}

// NewTrace creates a new trace context for a benchmark run
// If traceID is empty, a new UUID will be generated
// Optional namespace can be provided as second parameter, defaults to "default"
func (bc *BenchmarkClient) NewTrace(traceID string, namespace ...string) *TraceContext {
	if traceID == "" {
		traceID = generateTraceID()
	}

	ns := "default"
	if len(namespace) > 0 && namespace[0] != "" {
		ns = namespace[0]
	}

	return &TraceContext{
		ID:        traceID,
		logger:    bc.logger,
		client:    bc.client,
		namespace: ns,
	}
}

// Close closes the benchmark client and all its resources
func (bc *BenchmarkClient) Close() error {
	var errs []error

	// Close logger first
	if err := bc.logger.Close(); err != nil {
		errs = append(errs, fmt.Errorf("failed to close logger: %w", err))
	}

	// Close containerd client
	if err := bc.client.Close(); err != nil {
		errs = append(errs, fmt.Errorf("failed to close containerd client: %w", err))
	}

	// Return combined errors if any
	if len(errs) > 0 {
		return fmt.Errorf("errors during close: %v", errs)
	}

	return nil
}
