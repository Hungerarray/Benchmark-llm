package benchmark

import (
	"context"
	"fmt"
	"os"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/namespaces"
)

// BenchmarkClient is the main client for running benchmarks
type BenchmarkClient struct {
	client     *client.Client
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
	ctdClient, err := client.New(socketPath)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to containerd: %w", err)
	}

	// Initialize logger
	logger, err := NewLogger(logPath)
	if err != nil {
		ctdClient.Close()
		return nil, fmt.Errorf("failed to create logger: %w", err)
	}

	return &BenchmarkClient{
		client:     ctdClient,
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

// CleanupNamespace removes all resources from a namespace and optionally deletes the namespace
// This is useful for ensuring true cold starts by removing all cached content.
// Note: Content blobs are shared globally and will be garbage collected by containerd's background GC.
// Using unique namespaces per iteration ensures fresh image pulls regardless of content store state.
func (bc *BenchmarkClient) CleanupNamespace(ctx context.Context, namespace string, deleteNamespace bool) error {
	nsCtx := namespaces.WithNamespace(ctx, namespace)

	// List and remove all containers
	containers, err := bc.client.Containers(nsCtx)
	if err == nil {
		for _, container := range containers {
			// Try to delete task if it exists
			task, err := container.Task(nsCtx, nil)
			if err == nil {
				task.Delete(nsCtx)
			}
			// Delete container
			container.Delete(nsCtx)
		}
	}

	// List and remove all images
	images, err := bc.client.ImageService().List(nsCtx)
	if err == nil {
		for _, image := range images {
			bc.client.ImageService().Delete(nsCtx, image.Name)
		}
	}

	// If requested, delete the namespace itself
	// Note: This doesn't delete content blobs, but removes namespace metadata
	if deleteNamespace {
		nsService := bc.client.NamespaceService()
		return nsService.Delete(ctx, namespace)
	}

	return nil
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
