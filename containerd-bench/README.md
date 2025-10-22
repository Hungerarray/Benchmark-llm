# containerd-bench

A Go framework for benchmarking container lifecycle operations with containerd, designed for comparing performance of different snapshotters (overlayfs vs stargz/eStargz) with large container images.

## Overview

`containerd-bench` provides a clean API for programmatically:
- Pulling container images with different snapshotters
- **Lazy pulling eStargz images with RPullImage** (150x faster pulls!)
- Creating and managing containers
- Starting and stopping containers
- Measuring timing for each operation
- Logging results in JSON Lines format for analysis
- Tracing related operations with unique trace IDs

Built specifically for benchmarking large LLM container images (multi-GB) to measure the performance impact of lazy pulling with eStargz format.

## Features

- **Clean API**: Simple, idiomatic Go interface
- **Timing Instrumentation**: Automatic timing of all operations
- **Trace Support**: Group related operations with trace IDs
- **Flexible Configuration**: Functional options pattern for container setup
- **Snapshotter Selection**: Support for overlayfs, stargz, and other snapshotters
- **JSON Lines Output**: Easy parsing and analysis of benchmark results
- **Thread-Safe Logging**: Concurrent benchmark runs supported

## Installation

```bash
# Clone the repository
git clone <repository-url>
cd benchmark-llm-estargz/containerd-bench

# Initialize Go module
go mod download

# Build
go build ./pkg/benchmark
```

## Requirements

- Go 1.21+
- containerd v2.1.4+ (or v1.7+)
- Linux (overlayfs support)
- For stargz/lazy pulling: stargz-snapshotter daemon (v0.17.0+)

## Quick Start

### Basic Example with Lazy Pulling

```go
package main

import (
    "context"
    "log"
    "time"

    "containerd-bench/pkg/benchmark"
)

func main() {
    // Create client
    client, err := benchmark.NewClient(
        "/run/containerd/containerd.sock",
        "benchmark.jsonl",
    )
    if err != nil {
        log.Fatal(err)
    }
    defer client.Close()

    // Create trace for this benchmark run
    trace := client.NewTrace("my-benchmark")
    ctx := context.Background()

    // Lazy pull eStargz image (150x faster!)
    trace.RPullImage(ctx, "localhost:5000/myimage:esgz")

    // Create container
    containerID, _ := trace.CreateContainer(ctx,
        benchmark.WithImage("localhost:5000/myimage:esgz"),
        benchmark.WithSnapshotter("stargz"),
        benchmark.WithCommand([]string{"sleep", "10"}),
    )

    // Start, wait, stop, cleanup
    trace.StartContainer(ctx, containerID)
    time.Sleep(5 * time.Second)
    trace.StopContainer(ctx, containerID, 10*time.Second)
    trace.RemoveContainer(ctx, containerID)
    trace.RemoveImage(ctx, "localhost:5000/myimage:esgz")
}
```

### Regular Pull Example

For non-eStargz images, use `PullImage`:

```go
// Regular pull with snapshotter selection
trace.PullImage(ctx, "localhost:5000/myimage:latest", "overlayfs")
```

## API Documentation

### BenchmarkClient

Main entry point for benchmarking.

#### NewClient

```go
func NewClient(socketPath, logPath string) (*BenchmarkClient, error)
```

Creates a new benchmark client connected to containerd.

**Parameters**:
- `socketPath`: Path to containerd socket (usually `/run/containerd/containerd.sock`)
- `logPath`: Path to output JSON Lines log file

**Returns**: Client instance or error

#### NewTrace

```go
func (bc *BenchmarkClient) NewTrace(traceID string) *TraceContext
```

Creates a new trace context for grouping operations.

**Parameters**:
- `traceID`: Unique identifier for this benchmark run (generated if empty)

**Returns**: TraceContext for executing operations

#### Close

```go
func (bc *BenchmarkClient) Close() error
```

Closes client and cleans up resources.

### TraceContext Operations

All operations automatically measure timing and log results.

#### PullImage

```go
func (tc *TraceContext) PullImage(ctx context.Context, imageRef, snapshotter string) error
```

Pulls container image from registry with specified snapshotter.

**Parameters**:
- `imageRef`: Image reference (e.g., `localhost:5000/llama:esgz`)
- `snapshotter`: Snapshotter to use (`overlayfs`, `stargz`, or empty for default)

**Important**: For eStargz images, use `RPullImage()` for true lazy pulling. Regular `PullImage()` with stargz still downloads layers.

#### RPullImage ⚡

```go
func (tc *TraceContext) RPullImage(ctx context.Context, imageRef string, opts ...RPullOption) error
```

**Lazy pulls eStargz-formatted images** - downloads only metadata (~9KB) instead of full layers (GBs). Provides massive speedup for large images.

**Parameters**:
- `imageRef`: eStargz image reference (e.g., `localhost:5000/llama:esgz`)
- `opts`: Optional configuration (see RPullImage Options below)

**Performance**: 150x faster pulls for large images (2GB image: 9.2s → 0.061s)

**When to use**:
- ✅ eStargz-formatted images (`:esgz` tag)
- ✅ Cold start benchmarks
- ✅ Large images (>100MB)
- ❌ Regular/OCI images (use `PullImage` instead)
- ❌ If you need full image downloaded upfront

**Example**:
```go
// Basic lazy pull
err := trace.RPullImage(ctx, "localhost:5000/llama:esgz")

// With options
err := trace.RPullImage(ctx, "localhost:5000/llama:esgz",
    benchmark.WithPrefetchSize(50*1024*1024),  // 50MB prefetch
    benchmark.WithSkipVerify(true),             // Skip verification
)
```

**How it works**: Downloads only the TOC (Table of Contents) metadata, fetches actual layer data on-demand during container runtime using HTTP range requests.

#### CreateContainer

```go
func (tc *TraceContext) CreateContainer(ctx context.Context, opts ...Option) (string, error)
```

Creates container with functional options.

**Parameters**:
- `opts`: Configuration options (see Options Pattern below)

**Returns**: Container ID or error

#### StartContainer

```go
func (tc *TraceContext) StartContainer(ctx context.Context, containerID string) error
```

Creates task from container and starts it.

#### StopContainer

```go
func (tc *TraceContext) StopContainer(ctx context.Context, containerID string, timeout time.Duration) error
```

Stops container gracefully (SIGTERM), with SIGKILL fallback after timeout.

#### RemoveContainer

```go
func (tc *TraceContext) RemoveContainer(ctx context.Context, containerID string) error
```

Removes container and its task.

#### RemoveImage

```go
func (tc *TraceContext) RemoveImage(ctx context.Context, imageRef string) error
```

Removes image from containerd.

## Options Pattern

Configure containers using functional options:

### WithImage

```go
benchmark.WithImage("localhost:5000/myimage:tag")
```

**Required**. Specifies the container image.

### WithSnapshotter

```go
benchmark.WithSnapshotter("stargz")
```

Sets the snapshotter. Options: `overlayfs`, `stargz`, `native`, etc.

### WithNamespace

```go
benchmark.WithNamespace("benchmark")
```

Sets containerd namespace (default: `default`).

### WithCommand

```go
benchmark.WithCommand([]string{"/bin/sh", "-c", "sleep 30"})
```

Overrides container command.

### WithEnv

```go
benchmark.WithEnv(map[string]string{
    "MODEL_PATH": "/models",
    "DEBUG": "true",
})
```

Sets environment variables.

### WithLabels

```go
benchmark.WithLabels(map[string]string{
    "app": "llm",
    "snapshotter": "stargz",
})
```

Adds container labels for metadata.

### WithGPU

```go
benchmark.WithGPU(true)
```

Enables GPU support (requires nvidia-container-toolkit).

## RPullImage Options

Configure lazy pulling behavior with these functional options:

### WithPrefetchSize

```go
benchmark.WithPrefetchSize(50 * 1024 * 1024)  // 50MB
```

Sets the amount of data to prefetch from each layer during pull. Higher values reduce on-demand fetches during container start but increase initial pull time.

**Default**: 10MB
**Recommended**: 10-50MB for most workloads

### WithSkipVerify

```go
benchmark.WithSkipVerify(true)
```

Skips content verification during lazy pulling. Improves performance but reduces security guarantees.

**Default**: false
**Use when**: Benchmarking in trusted environments only

## Output Format

Results are logged in JSON Lines format:

```jsonl
{"trace_id":"bench-123","operation":"PullImage","duration_ms":500,"timestamp":"2025-10-16T10:00:00Z","metadata":{"image":"localhost:5000/llama:esgz","snapshotter":"stargz"},"status":"success"}
{"trace_id":"bench-123","operation":"CreateContainer","duration_ms":120,"timestamp":"2025-10-16T10:00:01Z","metadata":{"container_id":"bench-a1b2c3d4","image":"localhost:5000/llama:esgz","snapshotter":"stargz","gpu_enabled":false},"status":"success"}
{"trace_id":"bench-123","operation":"StartContainer","duration_ms":2500,"timestamp":"2025-10-16T10:00:03Z","metadata":{"container_id":"bench-a1b2c3d4"},"status":"success"}
```

### Fields

- `trace_id`: Links related operations
- `operation`: Operation name (PullImage, CreateContainer, etc.)
- `duration_ms`: Operation duration in milliseconds
- `timestamp`: ISO 8601 timestamp
- `metadata`: Operation-specific data
- `status`: `success` or `error`
- `error`: Error message (if status is error)

### Analysis

```bash
# View all results
cat benchmark.jsonl | jq '.'

# Filter by trace ID
cat benchmark.jsonl | jq 'select(.trace_id == "bench-123")'

# Calculate total time for a trace
cat benchmark.jsonl | jq -s 'map(select(.trace_id == "bench-123")) | map(.duration_ms) | add'

# Compare pull times by snapshotter
cat benchmark.jsonl | jq -s 'group_by(.metadata.snapshotter) | map({snapshotter: .[0].metadata.snapshotter, avg_pull_ms: (map(select(.operation == "PullImage").duration_ms) | add / length)})'
```

## Lazy Pulling Performance

### Performance Comparison

Real-world benchmark results comparing regular pull vs lazy pull:

**2GB eStargz Image**:
| Method | Pull Time | Container Start | Total Cold Start | Speedup |
|--------|-----------|----------------|------------------|---------|
| Regular PullImage | 9.2s | 0.56s | 9.76s | 1x |
| Lazy RPullImage | 0.061s | 0.64s | 0.70s | **13.9x** |

**150x faster pulls**, **13.9x faster total cold start time**

### When to Use Lazy Pulling

**Use RPullImage when**:
- Working with eStargz-formatted images (`:esgz` tag)
- Image size > 100MB
- Cold start benchmarking
- Container needs only a fraction of image data

**Use regular PullImage when**:
- Working with standard OCI images
- Small images (< 100MB)
- Need entire image downloaded upfront
- Network is unreliable (lazy pull requires network during runtime)

### Example: Lazy vs Regular Pull

```go
package main

import (
    "context"
    "fmt"
    "time"
    "containerd-bench/pkg/benchmark"
)

func main() {
    client, _ := benchmark.NewClient(
        "/run/containerd/containerd.sock",
        "lazy-comparison.jsonl",
    )
    defer client.Close()

    ctx := context.Background()
    imageRef := "localhost:5000/llama-2gb:esgz"

    // Test 1: Regular pull with stargz (downloads layers)
    trace1 := client.NewTrace("regular-pull")
    start1 := time.Now()
    trace1.PullImage(ctx, imageRef, "stargz")
    regularTime := time.Since(start1)
    trace1.RemoveImage(ctx, imageRef)

    // Test 2: Lazy pull (downloads only metadata)
    trace2 := client.NewTrace("lazy-pull")
    start2 := time.Now()
    trace2.RPullImage(ctx, imageRef)
    lazyTime := time.Since(start2)

    fmt.Printf("Regular PullImage: %v\n", regularTime)
    fmt.Printf("Lazy RPullImage:   %v\n", lazyTime)
    fmt.Printf("Speedup:           %.1fx\n", float64(regularTime)/float64(lazyTime))

    // Cleanup
    trace2.RemoveImage(ctx, imageRef)
}
```

**Expected output** (2GB image):
```
Regular PullImage: 9.2s
Lazy RPullImage:   61ms
Speedup:           150.8x
```

### Important Notes

1. **Don't mix methods**: Once an image is pulled with one method, re-pulling with another requires image removal first
2. **Network dependency**: Lazy pulling requires network access during container runtime for on-demand fetches
3. **Prefetch tuning**: Adjust `WithPrefetchSize` based on your workload's access patterns
4. **eStargz only**: RPullImage only works with eStargz-formatted images

## Example: Comparing Snapshotters

```go
package main

import (
    "context"
    "fmt"
    "containerd-bench/pkg/benchmark"
)

func benchmarkSnapshotter(client *benchmark.BenchmarkClient, image, snapshotter string) {
    trace := client.NewTrace(fmt.Sprintf("bench-%s", snapshotter))
    ctx := context.Background()

    // Pull with specific snapshotter
    trace.PullImage(ctx, image, snapshotter)

    // Create and start
    containerID, _ := trace.CreateContainer(ctx,
        benchmark.WithImage(image),
        benchmark.WithSnapshotter(snapshotter),
        benchmark.WithCommand([]string{"sleep", "5"}),
    )
    trace.StartContainer(ctx, containerID)

    // Cleanup
    trace.StopContainer(ctx, containerID, 10*time.Second)
    trace.RemoveContainer(ctx, containerID)
    trace.RemoveImage(ctx, image)
}

func main() {
    client, _ := benchmark.NewClient(
        "/run/containerd/containerd.sock",
        "comparison.jsonl",
    )
    defer client.Close()

    // Benchmark overlayfs
    benchmarkSnapshotter(client, "localhost:5000/llama:base", "overlayfs")

    // Benchmark stargz
    benchmarkSnapshotter(client, "localhost:5000/llama:esgz", "stargz")

    fmt.Println("Results logged to comparison.jsonl")
}
```

## Example Programs

See `examples/` directory:

- `simple_benchmark.go`: Complete lifecycle demonstration with command-line flags

Run example:
```bash
go run examples/simple_benchmark.go \
  -socket=/run/containerd/containerd.sock \
  -log=benchmark.jsonl \
  -image=localhost:5000/myimage:esgz \
  -snapshotter=stargz
```

## Testing

Integration tests require a running containerd daemon and local registry.

See `tests/INTEGRATION_TEST_SETUP.md` for setup instructions.

```bash
# Run integration tests
go test ./tests/integration/... -v
```

## Project Structure

```
containerd-bench/
├── pkg/benchmark/          # Core framework code
│   ├── client.go          # BenchmarkClient
│   ├── operations.go      # Container operations
│   ├── options.go         # Configuration options
│   ├── trace.go           # Trace context
│   └── logger.go          # JSON Lines logging
├── examples/              # Example programs
│   └── simple_benchmark.go
├── tests/                 # Integration tests
│   ├── integration/
│   └── INTEGRATION_TEST_SETUP.md
├── docs/                  # Additional documentation
└── README.md             # This file
```

## Performance Tips

### For Accurate Benchmarks

1. **Clean state between runs**:
   ```bash
   sudo ctr -n default images rm <image>
   sudo ctr -n default containers rm <container>
   ```

2. **Use separate traces** for each benchmark run

3. **Use RPullImage for eStargz images** for true lazy pulling:
   ```go
   // Best - lazy pulling, 150x faster
   trace.RPullImage(ctx, "image:esgz")

   // Slower - still downloads layers even with stargz
   trace.PullImage(ctx, "image:esgz", "stargz")
   ```

4. **Remove images with sync** to ensure clean GC:
   ```go
   trace.RemoveImage(ctx, imageRef, true)  // Synchronous GC
   ```

5. **Warm up caches** or clear them consistently

6. **Run multiple iterations** and calculate averages

### Lazy Pulling Best Practices

1. **Auto-detect eStargz images** by checking for `:esgz` suffix
2. **Tune prefetch size** based on workload (10-50MB typical)
3. **Ensure network stability** during container runtime
4. **Don't mix pull methods** for the same image (remove first)
5. **Monitor on-demand fetches** during container start

## Troubleshooting

### "permission denied" on socket

```bash
# Add user to containerd group
sudo usermod -aG containerd $USER
newgrp containerd

# Or run with sudo
sudo go run examples/simple_benchmark.go ...
```

### "failed to connect to containerd"

```bash
# Check containerd is running
systemctl status containerd

# Check socket exists
ls -l /run/containerd/containerd.sock
```

### "unknown snapshotter stargz"

```bash
# Check stargz-snapshotter is running
systemctl status stargz-snapshotter

# Verify containerd configuration
cat /etc/containerd/config.toml | grep stargz
```

### Images not pulling

```bash
# For local registries, ensure HTTP is enabled
# /etc/containerd/config.toml:
[plugins."io.containerd.grpc.v1.cri".registry.mirrors."localhost:5000"]
  endpoint = ["http://localhost:5000"]
```

## Contributing

### Adding New Operations

1. Add method to `TraceContext` in `operations.go`
2. Use `timeOperation()` helper for timing
3. Call `tc.logResult()` to log timing
4. Return error if operation fails

```go
func (tc *TraceContext) MyOperation(ctx context.Context, arg string) error {
    metadata := map[string]interface{}{"arg": arg}

    duration, err := timeOperation(func() error {
        // Your operation code here
        return nil
    })

    tc.logResult("MyOperation", duration, metadata, err)
    return err
}
```

### Adding New Options

1. Add field to `ContainerOptions` struct in `options.go`
2. Create `WithXxx()` function returning `Option`
3. Document in this README

## License

[Your license here]

## References

- [containerd Documentation](https://containerd.io/docs/)
- [stargz-snapshotter](https://github.com/containerd/stargz-snapshotter)
- [eStargz Format](https://github.com/containerd/stargz-snapshotter/blob/main/docs/stargz-estargz.md)
- [RPullImage Implementation](../docs/work/2025-10-17-006-feature-rpull-image-implementation.md) - Detailed implementation guide
- [RPullImage Task](../docs/tasks/2025-10-17-001-feature-rpull-image-lazy-pulling-operation.md) - Complete task breakdown

## Version

Current version: 0.2.0 (development)

Based on:
- containerd v2.1.4
- stargz-snapshotter v0.17.0
- Go 1.21+

### Changelog

**v0.2.0** (2025-10-17):
- Added `RPullImage()` operation for lazy pulling eStargz images
- Upgraded to containerd v2.1.4 API
- Added `WithPrefetchSize()` and `WithSkipVerify()` options
- Performance: 150x faster pulls for large eStargz images

**v0.1.0** (2025-10-16):
- Initial framework with core operations
- Support for PullImage, CreateContainer, StartContainer, StopContainer, RemoveContainer, RemoveImage
- JSON Lines logging with trace support
