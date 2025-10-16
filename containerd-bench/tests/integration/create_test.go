package integration

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"containerd-bench/pkg/benchmark"
	"github.com/containerd/containerd"
	"github.com/containerd/containerd/namespaces"
	"github.com/containerd/errdefs"
)

// TestCreateContainer_WithOptions tests creating a container with multiple options
func TestCreateContainer_WithOptions(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "create_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)
	testContainerID := "test-create-container"
	cleanupContainer(t, testContainerID, testNamespace)

	// Create trace
	trace := client.NewTrace("test-create-with-options", testNamespace)
	ctx := context.Background()

	// Pull image first
	err = trace.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image: %v", err)
	}

	// Create container with multiple options
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithImage(testImage),
		benchmark.WithNamespace(testNamespace),
		benchmark.WithCommand([]string{"/bin/sh", "-c", "sleep 30"}),
		benchmark.WithEnv(map[string]string{
			"TEST_VAR":   "test_value",
			"ANOTHER_VAR": "another_value",
		}),
		benchmark.WithLabels(map[string]string{
			"test":       "true",
			"app":        "benchmark",
			"snapshotter": "overlayfs",
		}),
		benchmark.WithSnapshotter("overlayfs"),
	)
	if err != nil {
		t.Fatalf("Failed to create container: %v", err)
	}

	if containerID == "" {
		t.Fatal("Expected non-empty container ID")
	}

	// Verify container exists in containerd
	verifyContainerExists(t, containerID, testNamespace)

	// Verify log entries
	entries := readLogFile(t, logPath)
	if len(entries) != 2 { // Pull + Create
		t.Errorf("Expected 2 log entries (pull + create), got %d", len(entries))
	}

	// Check CreateContainer entry
	createEntry := entries[1]
	if createEntry.Operation != "CreateContainer" {
		t.Errorf("Expected operation 'CreateContainer', got '%s'", createEntry.Operation)
	}
	if createEntry.Status != "success" {
		t.Errorf("Expected status 'success', got '%s'", createEntry.Status)
	}

	// Verify metadata
	if cID, ok := createEntry.Metadata["container_id"].(string); !ok || cID != containerID {
		t.Errorf("Expected metadata.container_id '%s', got '%v'", containerID, createEntry.Metadata["container_id"])
	}
	if img, ok := createEntry.Metadata["image"].(string); !ok || img != testImage {
		t.Errorf("Expected metadata.image '%s', got '%v'", testImage, createEntry.Metadata["image"])
	}
	if ss, ok := createEntry.Metadata["snapshotter"].(string); !ok || ss != "overlayfs" {
		t.Errorf("Expected metadata.snapshotter 'overlayfs', got '%v'", createEntry.Metadata["snapshotter"])
	}

	// Cleanup
	cleanupContainer(t, containerID, testNamespace)
	cleanupImage(t, testImage, testNamespace)
}

// TestCreateContainer_WithStargz tests creating a container with stargz snapshotter
func TestCreateContainer_WithStargz(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Check if stargz snapshotter is available
	if !isStargzAvailable(t) {
		t.Skip("stargz snapshotter not available, skipping test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "create_stargz_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Use a pre-converted eStargz image from ghcr.io
	// See: https://github.com/containerd/stargz-snapshotter/blob/main/docs/pre-converted-images.md
	stargzImage := "ghcr.io/stargz-containers/alpine:3.10.2-esgz"

	// Ensure clean state
	cleanupImage(t, stargzImage, testNamespace)

	// Create trace
	trace := client.NewTrace("test-create-stargz", testNamespace)
	ctx := context.Background()

	// Pull eStargz image with stargz snapshotter
	err = trace.PullImage(ctx, stargzImage, "stargz")
	if err != nil {
		t.Fatalf("Failed to pull eStargz image with stargz: %v", err)
	}

	// Create container with stargz snapshotter
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithImage(stargzImage),
		benchmark.WithNamespace(testNamespace),
		benchmark.WithCommand([]string{"sleep", "10"}),
		benchmark.WithSnapshotter("stargz"),
	)
	if err != nil {
		t.Fatalf("Failed to create container with stargz: %v", err)
	}

	if containerID == "" {
		t.Fatal("Expected non-empty container ID")
	}

	// Verify log entry has correct snapshotter
	entries := readLogFile(t, logPath)
	createEntry := entries[1] // Second entry is CreateContainer

	if ss, ok := createEntry.Metadata["snapshotter"].(string); !ok || ss != "stargz" {
		t.Errorf("Expected metadata.snapshotter 'stargz', got '%v'", createEntry.Metadata["snapshotter"])
	}

	// Cleanup
	cleanupContainer(t, containerID, testNamespace)
	cleanupImage(t, stargzImage, testNamespace)
}

// TestCreateContainer_WithGPU tests creating a container with GPU support
func TestCreateContainer_WithGPU(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Check if nvidia runtime is available
	if !isNvidiaRuntimeAvailable(t) {
		t.Skip("nvidia runtime not available, skipping GPU test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "create_gpu_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)

	// Create trace
	trace := client.NewTrace("test-create-gpu", testNamespace)
	ctx := context.Background()

	// Pull image
	err = trace.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image: %v", err)
	}

	// Create container with GPU enabled
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithImage(testImage),
		benchmark.WithNamespace(testNamespace),
		benchmark.WithCommand([]string{"sleep", "5"}),
		benchmark.WithGPU(true),
	)
	if err != nil {
		t.Fatalf("Failed to create container with GPU: %v", err)
	}

	if containerID == "" {
		t.Fatal("Expected non-empty container ID")
	}

	// Verify log entry has GPU metadata
	entries := readLogFile(t, logPath)
	createEntry := entries[1] // Second entry is CreateContainer

	if gpu, ok := createEntry.Metadata["gpu_enabled"].(bool); !ok || !gpu {
		t.Errorf("Expected metadata.gpu_enabled true, got '%v'", createEntry.Metadata["gpu_enabled"])
	}

	// Cleanup
	cleanupContainer(t, containerID, testNamespace)
	cleanupImage(t, testImage, testNamespace)
}

// TestCreateContainer_MissingImage tests creating container without image option
func TestCreateContainer_MissingImage(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "create_missing_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Create trace
	trace := client.NewTrace("test-create-missing-image", testNamespace)
	ctx := context.Background()

	// Try to create container without WithImage option
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithNamespace(testNamespace),
		benchmark.WithCommand([]string{"sleep", "5"}),
	)
	if err == nil {
		t.Error("Expected error when creating container without image, got nil")
		cleanupContainer(t, containerID, testNamespace)
	}

	// Verify error was logged
	entries := readLogFile(t, logPath)
	if len(entries) != 1 {
		t.Fatalf("Expected 1 log entry, got %d", len(entries))
	}

	entry := entries[0]
	if entry.Status != "error" {
		t.Errorf("Expected status 'error', got '%s'", entry.Status)
	}
	if entry.Error == "" {
		t.Error("Expected error message in log entry, got empty string")
	}
}

// TestCreateContainer_ImageNotPulled tests creating container with unpulled image
func TestCreateContainer_ImageNotPulled(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "create_unpulled_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure image doesn't exist
	notPulledImage := "localhost:5000/notpulled:test"
	cleanupImage(t, notPulledImage, testNamespace)

	// Create trace
	trace := client.NewTrace("test-create-unpulled", testNamespace)
	ctx := context.Background()

	// Try to create container without pulling image first
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithImage(notPulledImage),
		benchmark.WithNamespace(testNamespace),
		benchmark.WithCommand([]string{"sleep", "5"}),
	)
	if err == nil {
		t.Error("Expected error when creating container with unpulled image, got nil")
		cleanupContainer(t, containerID, testNamespace)
	}

	// Verify error was logged
	entries := readLogFile(t, logPath)
	if len(entries) != 1 {
		t.Fatalf("Expected 1 log entry, got %d", len(entries))
	}

	entry := entries[0]
	if entry.Status != "error" {
		t.Errorf("Expected status 'error', got '%s'", entry.Status)
	}
}

// Helper functions

// verifyContainerExists checks if container exists in containerd
func verifyContainerExists(t *testing.T, containerID, namespace string) {
	t.Helper()

	client, err := containerd.New(testSocketPath)
	if err != nil {
		t.Fatalf("Failed to connect to containerd: %v", err)
	}
	defer client.Close()

	ctx := namespaces.WithNamespace(context.Background(), namespace)

	// Try to load the container
	_, err = client.LoadContainer(ctx, containerID)
	if err != nil {
		t.Errorf("Container %s does not exist in containerd: %v", containerID, err)
	}
}

// isStargzAvailable checks if stargz snapshotter is available
func isStargzAvailable(t *testing.T) bool {
	t.Helper()

	// Method 1: Check if stargz-snapshotter socket exists
	stargzSocket := "/run/containerd-stargz-grpc/containerd-stargz-grpc.sock"
	if _, err := os.Stat(stargzSocket); err == nil {
		return true
	}

	// Method 2: Try to use stargz snapshotter via containerd
	client, err := containerd.New(testSocketPath)
	if err != nil {
		return false
	}
	defer client.Close()

	ctx := namespaces.WithNamespace(context.Background(), testNamespace)

	// Try to list snapshots with stargz snapshotter
	// If it fails, stargz is not available
	snapshotter := client.SnapshotService("stargz")
	_, err = snapshotter.Stat(ctx, "nonexistent-snapshot")

	// If we get "not found" error, stargz is available (just the snapshot doesn't exist)
	// If we get other errors (like "unknown snapshotter"), stargz is not available
	if err != nil && !errdefs.IsNotFound(err) {
		return false
	}

	return true
}

// isNvidiaRuntimeAvailable checks if nvidia runtime is available
func isNvidiaRuntimeAvailable(t *testing.T) bool {
	t.Helper()

	// Check if nvidia-smi is available (indicates nvidia drivers installed)
	_, err := os.Stat("/usr/bin/nvidia-smi")
	return err == nil
}
