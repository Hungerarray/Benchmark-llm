package integration

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"containerd-bench/pkg/benchmark"
)

// TestStartAndWaitForReady_Success tests successful ready signal detection
func TestStartAndWaitForReady_Success(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "ready_success_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)

	// Create trace
	trace := client.NewTrace("test-ready-success", testNamespace)
	ctx := context.Background()

	// Pull image
	t.Log("Pulling image...")
	err = trace.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image: %v", err)
	}

	// Create container that outputs READY
	t.Log("Creating container...")
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithImage(testImage),
		benchmark.WithNamespace(testNamespace),
		benchmark.WithCommand([]string{"/bin/sh", "-c", "echo 'Starting...'; sleep 1; echo 'READY'; sleep 10"}),
	)
	if err != nil {
		t.Fatalf("Failed to create container: %v", err)
	}
	defer cleanupContainer(t, containerID, testNamespace)

	// Start and wait for READY signal
	t.Log("Starting container and waiting for READY...")
	startTime := time.Now()
	err = trace.StartContainerAndWaitForReady(ctx, containerID, "READY", 10*time.Second)
	duration := time.Since(startTime)

	if err != nil {
		t.Fatalf("Failed to start and wait for ready: %v", err)
	}

	t.Logf("Container became ready in %v", duration)

	// Verify duration is reasonable (should be ~1 second plus overhead)
	if duration < 500*time.Millisecond {
		t.Errorf("Duration too short: %v (expected at least 500ms)", duration)
	}
	if duration > 5*time.Second {
		t.Errorf("Duration too long: %v (expected less than 5s)", duration)
	}

	// Stop container before removing (it has sleep 10, so still running)
	trace.StopContainer(ctx, containerID, 5*time.Second)
	trace.RemoveContainer(ctx, containerID)

	// Verify log entries
	entries := readLogFile(t, logPath)

	// Find StartAndWaitForReady entry
	var readyEntry *LogEntry
	for i := range entries {
		if entries[i].Operation == "StartAndWaitForReady" {
			readyEntry = &entries[i]
			break
		}
	}

	if readyEntry == nil {
		t.Fatal("StartAndWaitForReady entry not found in log")
	}

	if readyEntry.Status != "success" {
		t.Errorf("Expected status 'success', got '%s'", readyEntry.Status)
	}

	if readyEntry.DurationMS <= 0 {
		t.Errorf("Expected positive duration, got %d", readyEntry.DurationMS)
	}

	// Verify metadata
	if containerIDMeta, ok := readyEntry.Metadata["container_id"].(string); !ok || containerIDMeta != containerID {
		t.Errorf("Expected container_id '%s' in metadata, got %v", containerID, readyEntry.Metadata["container_id"])
	}

	if signal, ok := readyEntry.Metadata["ready_signal"].(string); !ok || signal != "READY" {
		t.Errorf("Expected ready_signal 'READY' in metadata, got %v", readyEntry.Metadata["ready_signal"])
	}

	// Cleanup
	cleanupImage(t, testImage, testNamespace)

	t.Log("Test completed successfully")
}

// TestStartAndWaitForReady_Timeout tests timeout when signal never arrives
func TestStartAndWaitForReady_Timeout(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "ready_timeout_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)

	// Create trace
	trace := client.NewTrace("test-ready-timeout", testNamespace)
	ctx := context.Background()

	// Pull image
	err = trace.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image: %v", err)
	}

	// Create container that never outputs READY
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithImage(testImage),
		benchmark.WithNamespace(testNamespace),
		benchmark.WithCommand([]string{"/bin/sh", "-c", "echo 'Starting...'; sleep 30"}),
	)
	if err != nil {
		t.Fatalf("Failed to create container: %v", err)
	}
	defer cleanupContainer(t, containerID, testNamespace)

	// Start and wait for READY with short timeout
	t.Log("Starting container and waiting for READY (should timeout)...")
	startTime := time.Now()
	err = trace.StartContainerAndWaitForReady(ctx, containerID, "READY", 2*time.Second)
	duration := time.Since(startTime)

	// Should get timeout error
	if err == nil {
		t.Fatal("Expected timeout error, got nil")
	}

	if !strings.Contains(err.Error(), "timeout") {
		t.Errorf("Expected timeout error, got: %v", err)
	}

	t.Logf("Timed out after %v as expected", duration)

	// Duration should be approximately the timeout duration
	if duration < 1500*time.Millisecond {
		t.Errorf("Duration too short for timeout: %v", duration)
	}
	if duration > 3*time.Second {
		t.Errorf("Duration too long for 2s timeout: %v", duration)
	}

	// Stop and remove
	trace.StopContainer(ctx, containerID, 5*time.Second)
	trace.RemoveContainer(ctx, containerID)

	// Verify log entries
	entries := readLogFile(t, logPath)

	// Find StartAndWaitForReady entry
	var readyEntry *LogEntry
	for i := range entries {
		if entries[i].Operation == "StartAndWaitForReady" {
			readyEntry = &entries[i]
			break
		}
	}

	if readyEntry == nil {
		t.Fatal("StartAndWaitForReady entry not found in log")
	}

	// Should be logged as error
	if readyEntry.Status != "error" {
		t.Errorf("Expected status 'error', got '%s'", readyEntry.Status)
	}

	if readyEntry.Error == "" {
		t.Error("Expected error message in log entry")
	}

	// Cleanup
	cleanupImage(t, testImage, testNamespace)

	t.Log("Timeout test completed successfully")
}

// TestStartAndWaitForReady_CustomSignal tests with custom ready signal
func TestStartAndWaitForReady_CustomSignal(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "ready_custom_signal_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)

	// Create trace
	trace := client.NewTrace("test-ready-custom", testNamespace)
	ctx := context.Background()

	// Pull image
	err = trace.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image: %v", err)
	}

	// Create container that outputs custom signal
	customSignal := "APPLICATION_STARTED"
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithImage(testImage),
		benchmark.WithNamespace(testNamespace),
		benchmark.WithCommand([]string{"/bin/sh", "-c", "echo 'Initializing...'; sleep 1; echo '" + customSignal + "'; sleep 10"}),
	)
	if err != nil {
		t.Fatalf("Failed to create container: %v", err)
	}
	defer cleanupContainer(t, containerID, testNamespace)

	// Start and wait for custom signal
	t.Log("Starting container and waiting for custom signal...")
	err = trace.StartContainerAndWaitForReady(ctx, containerID, customSignal, 10*time.Second)

	if err != nil {
		t.Fatalf("Failed to start and wait for ready: %v", err)
	}

	// Stop and remove
	trace.StopContainer(ctx, containerID, 5*time.Second)
	trace.RemoveContainer(ctx, containerID)

	// Verify log entry has custom signal in metadata
	entries := readLogFile(t, logPath)

	var readyEntry *LogEntry
	for i := range entries {
		if entries[i].Operation == "StartAndWaitForReady" {
			readyEntry = &entries[i]
			break
		}
	}

	if readyEntry == nil {
		t.Fatal("StartAndWaitForReady entry not found in log")
	}

	if signal, ok := readyEntry.Metadata["ready_signal"].(string); !ok || signal != customSignal {
		t.Errorf("Expected ready_signal '%s' in metadata, got %v", customSignal, readyEntry.Metadata["ready_signal"])
	}

	// Cleanup
	cleanupImage(t, testImage, testNamespace)

	t.Log("Custom signal test completed successfully")
}

// TestStartAndWaitForReady_MultipleContainers tests starting multiple containers with ready signal
func TestStartAndWaitForReady_MultipleContainers(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "ready_multiple_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)

	ctx := context.Background()
	iterations := 3
	var containerIDs []string

	// Pull image once
	trace := client.NewTrace("test-ready-multiple-pull", testNamespace)
	err = trace.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image: %v", err)
	}

	// Start multiple containers
	for i := 0; i < iterations; i++ {
		t.Logf("Starting container %d/%d", i+1, iterations)

		traceID := "test-ready-multiple-" + string(rune('a'+i))
		trace := client.NewTrace(traceID, testNamespace)

		// Create container
		containerID, err := trace.CreateContainer(ctx,
			benchmark.WithImage(testImage),
			benchmark.WithNamespace(testNamespace),
			benchmark.WithCommand([]string{"/bin/sh", "-c", "sleep 1; echo 'READY'; sleep 5"}),
		)
		if err != nil {
			t.Fatalf("Iteration %d: Failed to create container: %v", i, err)
		}
		containerIDs = append(containerIDs, containerID)

		// Start and wait for READY
		err = trace.StartContainerAndWaitForReady(ctx, containerID, "READY", 10*time.Second)
		if err != nil {
			t.Fatalf("Iteration %d: Failed to start and wait for ready: %v", i, err)
		}

		t.Logf("Container %d is ready", i+1)
	}

	// Stop and remove all containers
	for i, containerID := range containerIDs {
		trace := client.NewTrace("test-ready-multiple-cleanup-"+string(rune('a'+i)), testNamespace)
		trace.StopContainer(ctx, containerID, 5*time.Second)
		trace.RemoveContainer(ctx, containerID)
	}

	// Verify log entries
	entries := readLogFile(t, logPath)

	// Count StartAndWaitForReady operations
	readyCount := 0
	for _, entry := range entries {
		if entry.Operation == "StartAndWaitForReady" {
			readyCount++
			if entry.Status != "success" {
				t.Errorf("Container ready operation failed: %s", entry.Error)
			}
		}
	}

	if readyCount != iterations {
		t.Errorf("Expected %d StartAndWaitForReady operations, got %d", iterations, readyCount)
	}

	// Cleanup
	cleanupImage(t, testImage, testNamespace)

	t.Logf("Multiple containers test completed successfully (%d iterations)", iterations)
}

// TestStartAndWaitForReady_EarlySignal tests when signal appears immediately
func TestStartAndWaitForReady_EarlySignal(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "ready_early_signal_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)

	// Create trace
	trace := client.NewTrace("test-ready-early", testNamespace)
	ctx := context.Background()

	// Pull image
	err = trace.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image: %v", err)
	}

	// Create container that outputs READY immediately
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithImage(testImage),
		benchmark.WithNamespace(testNamespace),
		benchmark.WithCommand([]string{"/bin/sh", "-c", "echo 'READY'; sleep 10"}),
	)
	if err != nil {
		t.Fatalf("Failed to create container: %v", err)
	}
	defer cleanupContainer(t, containerID, testNamespace)

	// Start and wait for READY
	t.Log("Starting container with immediate READY signal...")
	startTime := time.Now()
	err = trace.StartContainerAndWaitForReady(ctx, containerID, "READY", 10*time.Second)
	duration := time.Since(startTime)

	if err != nil {
		t.Fatalf("Failed to start and wait for ready: %v", err)
	}

	t.Logf("Container became ready in %v", duration)

	// Should complete very quickly (< 1 second)
	if duration > 2*time.Second {
		t.Errorf("Duration too long for immediate signal: %v", duration)
	}

	// Stop and remove
	trace.StopContainer(ctx, containerID, 5*time.Second)
	trace.RemoveContainer(ctx, containerID)

	// Cleanup
	cleanupImage(t, testImage, testNamespace)

	t.Log("Early signal test completed successfully")
}
