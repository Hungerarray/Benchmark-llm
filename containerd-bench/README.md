# containerd-bench

A Go framework for benchmarking container lifecycle operations with containerd, designed for comparing performance of different snapshotters (overlayfs vs stargz/eStargz) with large container images.

## Overview

`containerd-bench` provides a clean API for programmatically:
- Pulling container images with different snapshotters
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
- containerd 1.7+
- Linux (overlayfs support)
- For stargz benchmarks: stargz-snapshotter daemon

## Quick Start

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

    // Pull image with specific snapshotter
    trace.PullImage(ctx, "localhost:5000/myimage:esgz", "stargz")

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

**Important**: For eStargz images, specify `"stargz"` to enable lazy pulling!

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

3. **Specify snapshotter during pull** for eStargz images:
   ```go
   // Correct - enables lazy pulling
   trace.PullImage(ctx, "image:esgz", "stargz")

   // Incorrect - downloads everything
   trace.PullImage(ctx, "image:esgz", "")
   ```

4. **Warm up caches** or clear them consistently

5. **Run multiple iterations** and calculate averages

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

## Version

Current version: 0.1.0 (development)

Based on:
- containerd v1.7.28
- Go 1.21+
