package integration

import (
	"context"
	"os"
	"testing"
	"time"

	"containerd-bench/pkg/benchmark"
	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/images"
	"github.com/containerd/errdefs"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

// TestRPullImage tests the RPullImage operation with a real eStargz image
func TestRPullImage(t *testing.T) {
	// Setup
	socketPath := "/run/containerd/containerd.sock"
	logPath := "rpull-test.jsonl"
	imageRef := "localhost:5000/workload-8mb-few-large:esgz"

	client, err := benchmark.NewClient(socketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()
	defer os.Remove(logPath)

	trace := client.NewTrace("rpull-integration-test")
	ctx := context.Background()

	// Clean state: remove image if exists
	t.Log("Cleaning up existing image...")
	_ = trace.RemoveImage(ctx, imageRef, true)
	time.Sleep(1 * time.Second)

	// Test 1: RPull image (should be fast, no layer download)
	t.Log("Testing RPullImage...")
	start := time.Now()
	err = trace.RPullImage(ctx, imageRef)
	duration := time.Since(start)

	if err != nil {
		t.Fatalf("RPullImage failed: %v", err)
	}

	t.Logf("✓ RPullImage completed in %v", duration)

	// Verify pull was fast (lazy pulling should be < 5 seconds even for large images)
	if duration > 10*time.Second {
		t.Errorf("RPullImage took too long (%v), expected < 10s for lazy pulling", duration)
	}

	// Test 2: Verify content store - layer blobs should NOT be present
	t.Log("Verifying content store (layer blobs should be absent)...")
	err = verifyContentStore(t, ctx, socketPath, imageRef)
	if err != nil {
		t.Errorf("Content store verification failed: %v", err)
	}

	// Test 3: Verify we can create and run a container from the rpulled image
	t.Log("Creating container from rpulled image...")
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithImage(imageRef),
		benchmark.WithSnapshotter("stargz"),
		benchmark.WithCommand([]string{"sleep", "5"}),
	)
	if err != nil {
		t.Fatalf("Failed to create container: %v", err)
	}
	t.Logf("✓ Created container: %s", containerID)

	// Test 4: Start container (this will trigger on-demand layer fetching)
	t.Log("Starting container...")
	err = trace.StartContainer(ctx, containerID)
	if err != nil {
		// Cleanup on error
		trace.RemoveContainer(ctx, containerID)
		trace.RemoveImage(ctx, imageRef, true)
		t.Fatalf("Failed to start container: %v", err)
	}
	t.Log("✓ Container started successfully")

	// Wait for container to run
	time.Sleep(2 * time.Second)

	// Test 5: Stop container
	t.Log("Stopping container...")
	err = trace.StopContainer(ctx, containerID, 5*time.Second)
	if err != nil {
		t.Errorf("Failed to stop container: %v", err)
	}

	// Test 6: Remove container
	t.Log("Removing container...")
	err = trace.RemoveContainer(ctx, containerID)
	if err != nil {
		t.Errorf("Failed to remove container: %v", err)
	}

	// Cleanup: Remove image
	t.Log("Cleaning up: removing image...")
	err = trace.RemoveImage(ctx, imageRef, true)
	if err != nil {
		t.Errorf("Failed to remove image: %v", err)
	}

	t.Log("✓ RPullImage integration test completed successfully")
}

// TestRPullImageWithOptions tests RPullImage with custom options
func TestRPullImageWithOptions(t *testing.T) {
	socketPath := "/run/containerd/containerd.sock"
	logPath := "rpull-options-test.jsonl"
	imageRef := "localhost:5000/workload-8mb-few-large:esgz"

	client, err := benchmark.NewClient(socketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()
	defer os.Remove(logPath)

	trace := client.NewTrace("rpull-options-test")
	ctx := context.Background()

	// Clean state
	_ = trace.RemoveImage(ctx, imageRef, true)
	time.Sleep(1 * time.Second)

	// Test with custom options
	t.Log("Testing RPullImage with custom prefetch size and skip verify...")
	err = trace.RPullImage(ctx, imageRef,
		benchmark.WithPrefetchSize(20*1024*1024), // 20MB prefetch
		benchmark.WithSkipVerify(true),           // Skip verification
	)

	if err != nil {
		t.Fatalf("RPullImage with options failed: %v", err)
	}

	t.Log("✓ RPullImage with options completed successfully")

	// Cleanup
	_ = trace.RemoveImage(ctx, imageRef, true)
}

// TestRPullImagePerformanceComparison compares RPullImage vs PullImage
func TestRPullImagePerformanceComparison(t *testing.T) {
	socketPath := "/run/containerd/containerd.sock"
	logPath := "rpull-perf-test.jsonl"
	imageRef := "localhost:5000/workload-8mb-few-large:esgz"

	client, err := benchmark.NewClient(socketPath, logPath)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()
	defer os.Remove(logPath)

	ctx := context.Background()

	// Test 1: Regular PullImage with stargz snapshotter
	t.Log("Testing regular PullImage with stargz snapshotter...")
	trace1 := client.NewTrace("pull-regular")
	_ = trace1.RemoveImage(ctx, imageRef, true)
	time.Sleep(1 * time.Second)

	start1 := time.Now()
	err = trace1.PullImage(ctx, imageRef, "stargz")
	regularDuration := time.Since(start1)

	if err != nil {
		t.Fatalf("Regular PullImage failed: %v", err)
	}
	t.Logf("Regular PullImage: %v", regularDuration)

	// Clean up
	_ = trace1.RemoveImage(ctx, imageRef, true)
	time.Sleep(1 * time.Second)

	// Test 2: RPullImage (lazy pulling)
	t.Log("Testing RPullImage (lazy pulling)...")
	trace2 := client.NewTrace("pull-lazy")

	start2 := time.Now()
	err = trace2.RPullImage(ctx, imageRef)
	lazyDuration := time.Since(start2)

	if err != nil {
		t.Fatalf("RPullImage failed: %v", err)
	}
	t.Logf("RPullImage (lazy): %v", lazyDuration)

	// Compare
	speedup := float64(regularDuration) / float64(lazyDuration)
	t.Logf("Performance comparison:")
	t.Logf("  Regular PullImage: %v", regularDuration)
	t.Logf("  Lazy RPullImage:   %v", lazyDuration)
	t.Logf("  Speedup:           %.2fx", speedup)

	// RPull should be significantly faster (at least 2x for even small images)
	if speedup < 2.0 {
		t.Logf("Warning: RPullImage speedup (%.2fx) is less than expected (2x). This may indicate lazy pulling is not working correctly.", speedup)
	}

	// Cleanup
	_ = trace2.RemoveImage(ctx, imageRef, true)
}

// verifyContentStore checks that layer blobs are NOT in the content store after RPullImage
// Only metadata (manifest, config, index/TOC) should be present
func verifyContentStore(t *testing.T, ctx context.Context, socketPath, imageRef string) error {
	// Connect to containerd
	c, err := client.New(socketPath)
	if err != nil {
		return err
	}
	defer c.Close()

	// Get content store
	cs := c.ContentStore()

	// Get the image
	img, err := c.ImageService().Get(ctx, imageRef)
	if err != nil {
		return err
	}

	// Get manifest
	manifest, err := images.Manifest(ctx, cs, img.Target, nil)
	if err != nil {
		return err
	}

	t.Logf("  Image has %d layers", len(manifest.Layers))

	// Check each layer blob in content store
	var layerBlobsFound []string
	var metadataFound []ocispec.Descriptor

	for i, layer := range manifest.Layers {
		info, err := cs.Info(ctx, layer.Digest)
		if err != nil {
			if errdefs.IsNotFound(err) {
				// Layer blob NOT found - this is expected for lazy pulling
				t.Logf("  ✓ Layer %d blob NOT in content store (digest: %s, size: %d MB) - EXPECTED",
					i, layer.Digest.String()[:12], layer.Size/(1024*1024))
				continue
			}
			return err
		}

		// Layer blob found - check if it's metadata or actual layer data
		if info.Size < 1024*1024 { // < 1MB likely metadata (TOC, etc)
			metadataFound = append(metadataFound, layer)
			t.Logf("  ✓ Small blob found (likely metadata): %s, size: %d KB",
				layer.Digest.String()[:12], info.Size/1024)
		} else {
			// Large blob found - this indicates layer data was downloaded
			layerBlobsFound = append(layerBlobsFound, layer.Digest.String())
			t.Errorf("  ✗ UNEXPECTED: Large layer blob found in content store: %s, size: %d MB",
				layer.Digest.String()[:12], info.Size/(1024*1024))
		}
	}

	// Check manifest itself
	manifestInfo, err := cs.Info(ctx, img.Target.Digest)
	if err != nil {
		return err
	}
	t.Logf("  ✓ Manifest blob found: %s, size: %d bytes", img.Target.Digest.String()[:12], manifestInfo.Size)

	// Check config
	configInfo, err := cs.Info(ctx, manifest.Config.Digest)
	if err != nil {
		return err
	}
	t.Logf("  ✓ Config blob found: %s, size: %d bytes", manifest.Config.Digest.String()[:12], configInfo.Size)

	// Summary
	if len(layerBlobsFound) > 0 {
		t.Errorf("Content store verification FAILED: %d large layer blobs found (expected 0)", len(layerBlobsFound))
		t.Errorf("This indicates layer data was downloaded during RPullImage, not lazy pulled!")
		return nil // Don't return error, just log - test should continue
	}

	t.Logf("✓ Content store verification PASSED: No layer blobs downloaded, only metadata present")
	return nil
}
