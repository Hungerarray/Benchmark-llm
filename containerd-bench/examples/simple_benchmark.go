package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"containerd-bench/pkg/benchmark"
)

// Usage: go run examples/simple_benchmark.go \
//   -socket=/run/containerd/containerd.sock \
//   -log=benchmark.jsonl \
//   -image=docker.io/library/redis:alpine \
//   -snapshotter=overlayfs

func main() {
	// Parse command line flags
	socketPath := flag.String("socket", "/run/containerd/containerd.sock", "containerd socket path")
	logPath := flag.String("log", "benchmark.jsonl", "output log file path")
	image := flag.String("image", "docker.io/library/redis:alpine", "image to benchmark")
	snapshotter := flag.String("snapshotter", "overlayfs", "snapshotter to use (overlayfs, stargz, native)")
	flag.Parse()

	fmt.Printf("Starting benchmark...\n")
	fmt.Printf("  Socket: %s\n", *socketPath)
	fmt.Printf("  Log: %s\n", *logPath)
	fmt.Printf("  Image: %s\n", *image)
	fmt.Printf("  Snapshotter: %s\n\n", *snapshotter)

	// Create benchmark client
	client, err := benchmark.NewClient(*socketPath, *logPath)
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	// Create new trace with descriptive ID
	traceID := fmt.Sprintf("simple-benchmark-%d", time.Now().Unix())
	trace := client.NewTrace(traceID)

	ctx := context.Background()

	// Run benchmark sequence
	fmt.Println("=== Benchmark Sequence ===")

	// 1. Pull image with snapshotter
	fmt.Printf("1. Pulling image: %s with %s snapshotter...\n", *image, *snapshotter)
	if err := trace.PullImage(ctx, *image, *snapshotter); err != nil {
		log.Fatalf("Failed to pull image: %v", err)
	}
	fmt.Println("   ✓ Image pulled")

	// 2. Create container with options
	fmt.Printf("2. Creating container with %s snapshotter...\n", *snapshotter)
	containerID, err := trace.CreateContainer(ctx,
		benchmark.WithImage(*image),
		benchmark.WithSnapshotter(*snapshotter),
		benchmark.WithCommand([]string{"sleep", "10"}),
		benchmark.WithLabels(map[string]string{
			"benchmark": "simple",
			"snapshotter": *snapshotter,
		}),
	)
	if err != nil {
		log.Fatalf("Failed to create container: %v", err)
	}
	fmt.Printf("   ✓ Container created: %s\n", containerID)

	// 3. Start container
	fmt.Println("3. Starting container...")
	if err := trace.StartContainer(ctx, containerID); err != nil {
		log.Fatalf("Failed to start container: %v", err)
	}
	fmt.Println("   ✓ Container started")

	// 4. Let it run for a bit
	fmt.Println("4. Container running (waiting 5 seconds)...")
	time.Sleep(5 * time.Second)
	fmt.Println("   ✓ Wait complete")

	// 5. Stop container
	fmt.Println("5. Stopping container...")
	if err := trace.StopContainer(ctx, containerID, 10*time.Second); err != nil {
		log.Fatalf("Failed to stop container: %v", err)
	}
	fmt.Println("   ✓ Container stopped")

	// 6. Remove container
	fmt.Println("6. Removing container...")
	if err := trace.RemoveContainer(ctx, containerID); err != nil {
		log.Fatalf("Failed to remove container: %v", err)
	}
	fmt.Println("   ✓ Container removed")

	// 7. Remove image
	fmt.Printf("7. Removing image: %s...\n", *image)
	if err := trace.RemoveImage(ctx, *image); err != nil {
		log.Fatalf("Failed to remove image: %v", err)
	}
	fmt.Println("   ✓ Image removed")

	// Print summary
	fmt.Println("\n=== Benchmark Complete ===")
	fmt.Printf("Trace ID: %s\n", traceID)
	fmt.Printf("Results logged to: %s\n", *logPath)
	fmt.Println("\nYou can analyze the results with:")
	fmt.Printf("  cat %s | jq '.'\n", *logPath)
	fmt.Printf("  cat %s | jq 'select(.trace_id == \"%s\")'\n", *logPath, traceID)

	// Check if log file exists and show first entry
	if _, err := os.Stat(*logPath); err == nil {
		fmt.Println("\nExample log entry:")
		fmt.Printf("  cat %s | head -1 | jq '.'\n", *logPath)
	}
}
