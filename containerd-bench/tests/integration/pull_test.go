package integration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"containerd-bench/pkg/benchmark"
	"github.com/containerd/containerd"
	"github.com/containerd/containerd/namespaces"
)

const (
	testSocketPath = "/run/containerd/containerd.sock"
	testRegistry   = "localhost:5000"
	testImage      = "localhost:5000/alpine:test"
	testNamespace  = "benchmark-test"
)

// TestPullImage tests pulling an image from registry
func TestPullImage(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "pull_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state - remove image if exists
	cleanupImage(t, testImage, testNamespace)

	// Create trace with namespace
	trace := client.NewTrace("test-pull-image", testNamespace)
	ctx := context.Background()

	// Pull image
	err = trace.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image: %v", err)
	}

	// Verify image exists in containerd
	verifyImageExists(t, testImage, testNamespace)

	// Verify log file contains PullImage entry
	entries := readLogFile(t, logPath)
	if len(entries) != 1 {
		t.Errorf("Expected 1 log entry, got %d", len(entries))
	}

	entry := entries[0]
	if entry.Operation != "PullImage" {
		t.Errorf("Expected operation 'PullImage', got '%s'", entry.Operation)
	}
	if entry.TraceID != "test-pull-image" {
		t.Errorf("Expected trace_id 'test-pull-image', got '%s'", entry.TraceID)
	}
	if entry.DurationMS <= 0 {
		t.Errorf("Expected positive duration, got %d", entry.DurationMS)
	}
	if entry.Status != "success" {
		t.Errorf("Expected status 'success', got '%s'", entry.Status)
	}

	// Verify metadata
	if imageRef, ok := entry.Metadata["image"].(string); !ok || imageRef != testImage {
		t.Errorf("Expected metadata.image '%s', got '%v'", testImage, entry.Metadata["image"])
	}

	// Cleanup
	cleanupImage(t, testImage, testNamespace)
}

// TestPullImage_AlreadyExists tests pulling an image that's already cached
func TestPullImage_AlreadyExists(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "pull_cached_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)

	ctx := context.Background()

	// First pull
	trace1 := client.NewTrace("test-pull-first", testNamespace)
	err = trace1.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image (first time): %v", err)
	}

	// Read first pull timing
	entries := readLogFile(t, logPath)
	if len(entries) != 1 {
		t.Fatalf("Expected 1 log entry after first pull, got %d", len(entries))
	}
	firstPullDuration := entries[0].DurationMS

	// Second pull (should be faster as image is cached)
	trace2 := client.NewTrace("test-pull-second", testNamespace)
	err = trace2.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image (second time): %v", err)
	}

	// Read both entries
	entries = readLogFile(t, logPath)
	if len(entries) != 2 {
		t.Fatalf("Expected 2 log entries, got %d", len(entries))
	}
	secondPullDuration := entries[1].DurationMS

	// Second pull should complete (may not be significantly faster for small images)
	if secondPullDuration < 0 {
		t.Errorf("Second pull duration should be positive, got %d", secondPullDuration)
	}

	t.Logf("First pull: %dms, Second pull: %dms", firstPullDuration, secondPullDuration)

	// Verify both entries have correct trace IDs
	if entries[0].TraceID != "test-pull-first" {
		t.Errorf("Expected first trace_id 'test-pull-first', got '%s'", entries[0].TraceID)
	}
	if entries[1].TraceID != "test-pull-second" {
		t.Errorf("Expected second trace_id 'test-pull-second', got '%s'", entries[1].TraceID)
	}

	// Cleanup
	cleanupImage(t, testImage, testNamespace)
}

// TestPullImage_WithSnapshotter tests pulling with specific snapshotter
func TestPullImage_WithSnapshotter(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "pull_snapshotter_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)

	// Create trace with namespace
	trace := client.NewTrace("test-pull-snapshotter", testNamespace)
	ctx := context.Background()

	// Pull with overlayfs snapshotter
	err = trace.PullImage(ctx, testImage, "overlayfs")
	if err != nil {
		t.Fatalf("Failed to pull image with overlayfs: %v", err)
	}

	// Verify log entry has snapshotter metadata
	entries := readLogFile(t, logPath)
	if len(entries) != 1 {
		t.Fatalf("Expected 1 log entry, got %d", len(entries))
	}

	entry := entries[0]
	if snapshotter, ok := entry.Metadata["snapshotter"].(string); !ok || snapshotter != "overlayfs" {
		t.Errorf("Expected metadata.snapshotter 'overlayfs', got '%v'", entry.Metadata["snapshotter"])
	}

	// Cleanup
	cleanupImage(t, testImage, testNamespace)
}

// TestPullImage_InvalidImage tests pulling non-existent image
func TestPullImage_InvalidImage(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "pull_invalid_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Create trace with namespace
	trace := client.NewTrace("test-pull-invalid", testNamespace)
	ctx := context.Background()

	// Try to pull non-existent image
	invalidImage := "localhost:5000/nonexistent:notfound"
	err = trace.PullImage(ctx, invalidImage, "")
	if err == nil {
		t.Error("Expected error when pulling non-existent image, got nil")
	}

	// Verify log entry has error status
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

// Helper functions

// LogEntry represents a JSON log entry
type LogEntry struct {
	TraceID    string                 `json:"trace_id"`
	Operation  string                 `json:"operation"`
	DurationMS int64                  `json:"duration_ms"`
	Timestamp  string                 `json:"timestamp"`
	Metadata   map[string]interface{} `json:"metadata"`
	Status     string                 `json:"status"`
	Error      string                 `json:"error,omitempty"`
}

// readLogFile reads and parses JSON Lines log file
func readLogFile(t *testing.T, logPath string) []LogEntry {
	t.Helper()

	file, err := os.Open(logPath)
	if err != nil {
		t.Fatalf("Failed to open log file: %v", err)
	}
	defer file.Close()

	var entries []LogEntry
	decoder := json.NewDecoder(file)
	for decoder.More() {
		var entry LogEntry
		if err := decoder.Decode(&entry); err != nil {
			t.Fatalf("Failed to parse log entry: %v", err)
		}
		entries = append(entries, entry)
	}

	return entries
}

// verifyImageExists checks if image exists in containerd
func verifyImageExists(t *testing.T, imageRef, namespace string) {
	t.Helper()

	client, err := containerd.New(testSocketPath)
	if err != nil {
		t.Fatalf("Failed to connect to containerd: %v", err)
	}
	defer client.Close()

	ctx := namespaces.WithNamespace(context.Background(), namespace)

	// Try to get the image
	_, err = client.ImageService().Get(ctx, imageRef)
	if err != nil {
		t.Errorf("Image %s does not exist in containerd: %v", imageRef, err)
	}
}

// cleanupImage removes an image from containerd if it exists
func cleanupImage(t *testing.T, imageRef, namespace string) {
	t.Helper()

	client, err := containerd.New(testSocketPath)
	if err != nil {
		// If we can't connect, skip cleanup
		return
	}
	defer client.Close()

	ctx := namespaces.WithNamespace(context.Background(), namespace)

	// Try to delete the image (ignore errors if it doesn't exist)
	_ = client.ImageService().Delete(ctx, imageRef)
}

// cleanupContainer removes a container from containerd if it exists
func cleanupContainer(t *testing.T, containerID, namespace string) {
	t.Helper()

	client, err := containerd.New(testSocketPath)
	if err != nil {
		return
	}
	defer client.Close()

	ctx := namespaces.WithNamespace(context.Background(), namespace)

	// Try to load and delete container
	container, err := client.LoadContainer(ctx, containerID)
	if err != nil {
		return // Container doesn't exist
	}

	// Try to delete task first
	task, err := container.Task(ctx, nil)
	if err == nil {
		// Kill task if running
		_ = task.Kill(ctx, 9) // SIGKILL
		_, _ = task.Delete(ctx)
	}

	// Delete container
	_ = container.Delete(ctx, containerd.WithSnapshotCleanup)
}

// waitForCondition waits for a condition to be true with timeout
func waitForCondition(t *testing.T, timeout time.Duration, condition func() bool) bool {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}
