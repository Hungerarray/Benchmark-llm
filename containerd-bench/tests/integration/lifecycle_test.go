package integration

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"containerd-bench/pkg/benchmark"
	"github.com/containerd/containerd"
	"github.com/containerd/containerd/cio"
	"github.com/containerd/containerd/namespaces"
	"github.com/containerd/containerd/oci"
)

// TestContainerLifecycle_Complete tests full container lifecycle
func TestContainerLifecycle_Complete(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "lifecycle_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)

	// Create trace
	traceID := "test-lifecycle-complete"
	trace := client.NewTrace(traceID, testNamespace)
	ctx := context.Background()

	// Step 1: Pull image
	t.Log("Step 1: Pulling image...")
	err = trace.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image: %v", err)
	}

	// Step 2: Create container
	t.Log("Step 2: Creating container...")
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithImage(testImage),
		benchmark.WithNamespace(testNamespace),
		benchmark.WithCommand([]string{"/bin/sh", "-c", "sleep 30"}),
	)
	if err != nil {
		t.Fatalf("Failed to create container: %v", err)
	}
	t.Logf("Created container: %s", containerID)

	// Step 3: Start container
	t.Log("Step 3: Starting container...")
	err = trace.StartContainer(ctx, containerID)
	if err != nil {
		cleanupContainer(t, containerID, testNamespace)
		t.Fatalf("Failed to start container: %v", err)
	}

	// Verify container is running
	if !verifyContainerRunning(t, containerID, testNamespace) {
		cleanupContainer(t, containerID, testNamespace)
		t.Fatal("Container is not running after start")
	}
	t.Log("Container is running")

	// Step 4: Stop container
	t.Log("Step 4: Stopping container...")
	err = trace.StopContainer(ctx, containerID, 5*time.Second)
	if err != nil {
		cleanupContainer(t, containerID, testNamespace)
		t.Fatalf("Failed to stop container: %v", err)
	}

	// Verify container stopped
	if verifyContainerRunning(t, containerID, testNamespace) {
		cleanupContainer(t, containerID, testNamespace)
		t.Fatal("Container is still running after stop")
	}
	t.Log("Container stopped")

	// Step 5: Remove container
	t.Log("Step 5: Removing container...")
	err = trace.RemoveContainer(ctx, containerID)
	if err != nil {
		t.Fatalf("Failed to remove container: %v", err)
	}

	// Verify container removed
	if verifyContainerExists_noFail(t, containerID, testNamespace) {
		t.Error("Container still exists after removal")
	}
	t.Log("Container removed")

	// Step 6: Remove image
	t.Log("Step 6: Removing image...")
	err = trace.RemoveImage(ctx, testImage)
	if err != nil {
		t.Fatalf("Failed to remove image: %v", err)
	}
	t.Log("Image removed")

	// Verify all operations logged with same trace_id
	entries := readLogFile(t, logPath)
	expectedOps := []string{"PullImage", "CreateContainer", "StartContainer", "StopContainer", "RemoveContainer", "RemoveImage"}

	if len(entries) != len(expectedOps) {
		t.Errorf("Expected %d log entries, got %d", len(expectedOps), len(entries))
	}

	// Verify trace IDs and operations
	for i, entry := range entries {
		if entry.TraceID != traceID {
			t.Errorf("Entry %d: expected trace_id '%s', got '%s'", i, traceID, entry.TraceID)
		}
		if i < len(expectedOps) && entry.Operation != expectedOps[i] {
			t.Errorf("Entry %d: expected operation '%s', got '%s'", i, expectedOps[i], entry.Operation)
		}
		if entry.Status != "success" {
			t.Errorf("Entry %d (%s): expected status 'success', got '%s' with error: %s",
				i, entry.Operation, entry.Status, entry.Error)
		}
	}

	t.Log("All lifecycle operations completed successfully")
}

// TestContainerLifecycle_WithTrace tests full lifecycle and verifies trace linking
func TestContainerLifecycle_WithTrace(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "lifecycle_trace_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)

	// Create trace with specific ID
	traceID := "test-lifecycle-trace-123"
	trace := client.NewTrace(traceID, testNamespace)
	ctx := context.Background()

	// Run full lifecycle
	trace.PullImage(ctx, testImage, "")
	containerID, _ := trace.CreateContainer(ctx,
		benchmark.WithImage(testImage),
		benchmark.WithNamespace(testNamespace),
		benchmark.WithCommand([]string{"sleep", "5"}),
	)
	trace.StartContainer(ctx, containerID)
	trace.StopContainer(ctx, containerID, 5*time.Second)
	trace.RemoveContainer(ctx, containerID)
	trace.RemoveImage(ctx, testImage)

	// Parse log file and verify trace linking
	entries := readLogFile(t, logPath)

	// All entries should have same trace_id
	for i, entry := range entries {
		if entry.TraceID != traceID {
			t.Errorf("Entry %d: expected trace_id '%s', got '%s'", i, traceID, entry.TraceID)
		}
	}

	// Verify entries are in chronological order
	for i := 1; i < len(entries); i++ {
		prev := entries[i-1].Timestamp
		curr := entries[i].Timestamp
		if curr < prev {
			t.Errorf("Entries not in chronological order: entry %d (%s) before entry %d (%s)",
				i-1, prev, i, curr)
		}
	}

	// Sum individual durations
	var totalDuration int64
	for _, entry := range entries {
		totalDuration += entry.DurationMS
	}

	if totalDuration <= 0 {
		t.Errorf("Expected positive total duration, got %d", totalDuration)
	}

	t.Logf("Total duration across all operations: %dms", totalDuration)
	t.Logf("Average operation duration: %dms", totalDuration/int64(len(entries)))
}

// TestStopContainer_Timeout tests stopping container with timeout and SIGKILL
func TestStopContainer_Timeout(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "stop_timeout_test.jsonl")

	// Create benchmark client
	client, err := benchmark.NewClient(testSocketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create benchmark client: %v", err)
	}
	defer client.Close()

	// Ensure clean state
	cleanupImage(t, testImage, testNamespace)

	ctx := context.Background()

	// Create a container that ignores SIGTERM
	// We'll create it manually to have more control
	ctrdClient, err := containerd.New(testSocketPath)
	if err != nil {
		t.Fatalf("Failed to connect to containerd: %v", err)
	}
	defer ctrdClient.Close()

	nsCtx := namespaces.WithNamespace(ctx, testNamespace)

	// Pull image using our benchmark framework
	trace := client.NewTrace("test-stop-timeout", testNamespace)
	err = trace.PullImage(ctx, testImage, "")
	if err != nil {
		t.Fatalf("Failed to pull image: %v", err)
	}

	// Get the image
	image, err := ctrdClient.GetImage(nsCtx, testImage)
	if err != nil {
		t.Fatalf("Failed to get image: %v", err)
	}

	// Create container that traps SIGTERM (ignores it)
	// This simulates a container that doesn't respond to graceful shutdown
	containerID := "test-timeout-container"
	cleanupContainer(t, containerID, testNamespace)

	container, err := ctrdClient.NewContainer(nsCtx, containerID,
		containerd.WithImage(image),
		containerd.WithNewSnapshot(containerID+"-snapshot", image),
		containerd.WithNewSpec(oci.WithImageConfig(image),
			oci.WithProcessArgs("/bin/sh", "-c", "trap '' TERM; sleep 300"), // Ignore SIGTERM
		),
	)
	if err != nil {
		t.Fatalf("Failed to create container: %v", err)
	}

	// Create and start task
	task, err := container.NewTask(nsCtx, cio.NullIO)
	if err != nil {
		cleanupContainer(t, containerID, testNamespace)
		t.Fatalf("Failed to create task: %v", err)
	}

	err = task.Start(nsCtx)
	if err != nil {
		cleanupContainer(t, containerID, testNamespace)
		t.Fatalf("Failed to start task: %v", err)
	}

	// Wait a bit to ensure container is running
	time.Sleep(500 * time.Millisecond)

	// Now use benchmark framework to stop with short timeout
	// This should send SIGTERM, wait, then SIGKILL
	t.Log("Stopping container with 1 second timeout (should trigger SIGKILL)...")
	startTime := time.Now()
	err = trace.StopContainer(ctx, containerID, 1*time.Second)
	stopDuration := time.Since(startTime)

	if err != nil {
		cleanupContainer(t, containerID, testNamespace)
		t.Fatalf("Failed to stop container: %v", err)
	}

	// Stop should complete (SIGKILL should work)
	t.Logf("Container stopped in %v", stopDuration)

	// Verify container stopped
	if verifyContainerRunning(t, containerID, testNamespace) {
		cleanupContainer(t, containerID, testNamespace)
		t.Fatal("Container still running after stop with timeout")
	}

	// Cleanup
	cleanupContainer(t, containerID, testNamespace)
	cleanupImage(t, testImage, testNamespace)

	t.Log("Stop with timeout test completed successfully")
}

// TestContainerLifecycle_MultipleIterations tests running lifecycle multiple times
func TestContainerLifecycle_MultipleIterations(t *testing.T) {
	// Check if containerd is running
	if _, err := os.Stat(testSocketPath); os.IsNotExist(err) {
		t.Skip("containerd socket not found, skipping integration test")
	}

	// Create temporary log file
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "lifecycle_multiple_test.jsonl")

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

	// Run lifecycle multiple times
	for i := 0; i < iterations; i++ {
		t.Logf("Iteration %d/%d", i+1, iterations)

		traceID := "test-multiple-" + string(rune(i))
		trace := client.NewTrace(traceID, testNamespace)

		// Pull image (only first time)
		if i == 0 {
			err = trace.PullImage(ctx, testImage, "")
			if err != nil {
				t.Fatalf("Iteration %d: Failed to pull image: %v", i, err)
			}
		}

		// Create, start, stop, remove
		containerID, err := trace.CreateContainer(ctx,
			benchmark.WithImage(testImage),
			benchmark.WithNamespace(testNamespace),
			benchmark.WithCommand([]string{"sleep", "2"}),
		)
		if err != nil {
			t.Fatalf("Iteration %d: Failed to create container: %v", i, err)
		}

		err = trace.StartContainer(ctx, containerID)
		if err != nil {
			cleanupContainer(t, containerID, testNamespace)
			t.Fatalf("Iteration %d: Failed to start container: %v", i, err)
		}

		err = trace.StopContainer(ctx, containerID, 3*time.Second)
		if err != nil {
			cleanupContainer(t, containerID, testNamespace)
			t.Fatalf("Iteration %d: Failed to stop container: %v", i, err)
		}

		err = trace.RemoveContainer(ctx, containerID)
		if err != nil {
			t.Fatalf("Iteration %d: Failed to remove container: %v", i, err)
		}
	}

	// Remove image once at the end
	trace := client.NewTrace("test-multiple-cleanup", testNamespace)
	err = trace.RemoveImage(ctx, testImage)
	if err != nil {
		t.Fatalf("Failed to remove image: %v", err)
	}

	// Verify logs
	entries := readLogFile(t, logPath)

	// Should have: 1 pull + (3 iterations * 4 ops) + 1 remove image = 14 entries
	expectedEntries := 1 + (iterations * 4) + 1
	if len(entries) != expectedEntries {
		t.Errorf("Expected %d log entries, got %d", expectedEntries, len(entries))
	}

	// All should be successful
	for i, entry := range entries {
		if entry.Status != "success" {
			t.Errorf("Entry %d (%s): expected status 'success', got '%s'",
				i, entry.Operation, entry.Status)
		}
	}

	t.Logf("Completed %d iterations successfully", iterations)
}

// Helper functions

// verifyContainerRunning checks if container task is running
func verifyContainerRunning(t *testing.T, containerID, namespace string) bool {
	t.Helper()

	client, err := containerd.New(testSocketPath)
	if err != nil {
		t.Logf("Failed to connect to containerd: %v", err)
		return false
	}
	defer client.Close()

	ctx := namespaces.WithNamespace(context.Background(), namespace)

	container, err := client.LoadContainer(ctx, containerID)
	if err != nil {
		t.Logf("Failed to load container: %v", err)
		return false
	}

	task, err := container.Task(ctx, nil)
	if err != nil {
		t.Logf("Failed to get task: %v", err)
		return false
	}

	status, err := task.Status(ctx)
	if err != nil {
		t.Logf("Failed to get task status: %v", err)
		return false
	}

	return status.Status == containerd.Running
}

// verifyContainerExists_noFail checks if container exists without failing test
func verifyContainerExists_noFail(t *testing.T, containerID, namespace string) bool {
	t.Helper()

	client, err := containerd.New(testSocketPath)
	if err != nil {
		return false
	}
	defer client.Close()

	ctx := namespaces.WithNamespace(context.Background(), namespace)

	_, err = client.LoadContainer(ctx, containerID)
	return err == nil
}
