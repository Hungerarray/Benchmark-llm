# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This repository is a benchmarking setup for LLM container images using eStargz (extended stargz) format with containerd. The project focuses on optimizing large LLM container images for faster pull and startup times by converting them to the eStargz format, which enables lazy pulling of container image layers.

## Architecture

### Core Components

1. **Local Docker Registry** (`localhost:5000`): Used as an intermediary registry to store both base and optimized images during benchmarking
2. **Stargz Snapshotter**: A containerd plugin that enables lazy pulling of eStargz-formatted images
3. **ctr-remote**: CLI tool for pulling, optimizing, and pushing images in eStargz format

### Image Optimization Workflow

The setup follows this pipeline:
1. Pull base LLM image from remote registry (e.g., `llamaedge/llama2-7b-cuda:latest`)
2. Push to local registry
3. Use `ctr-remote` to pull and optimize the image to eStargz format
4. Push optimized image back to local registry
5. Both versions (base and eStargz) are available for benchmarking comparisons

### Binary Components

The `stargz/` directory contains pre-compiled binaries from the stargz-snapshotter project (v0.17.0):
- `containerd-stargz-grpc`: The main snapshotter daemon
- `ctr-remote`: CLI tool for image operations with eStargz support
- `stargz-store`: Storage backend for eStargz layers
- `stargz-store-helper`: Helper utility for storage operations
- `stargz-fuse-manager`: FUSE filesystem manager for lazy mounting
- `stargz-snapshotter.service`: systemd service definition

## System Requirements

- containerd (with Nvidia runtime support for GPU-based LLMs)
- runc
- docker
- git
- Running local Docker registry on port 5000

## Common Commands

### Setup and Configuration

Start local Docker registry:
```bash
docker run -d --name registry -p 5000:5000 registry:2
```

Run full setup (downloads and optimizes LLM image):
```bash
./setup.sh
```

Check images in local registry:
```bash
curl -s http://localhost:5000/v2/_catalog
```

List tags for specific repository:
```bash
curl -s http://localhost:5000/v2/llama2-7b-cuda/tags/list
```

### Working with ctr-remote

Pull image with eStargz support:
```bash
sudo ctr-remote image pull localhost:5000/llama2-7b-cuda:base
```

Optimize image to eStargz format:
```bash
sudo ctr-remote image optimize --no-optimize --oci \
  localhost:5000/llama2-7b-cuda:base \
  localhost:5000/llama2-7b-cuda:esgz
```

Push eStargz image (with plain HTTP for local registry):
```bash
sudo ctr-remote images push --plain-http localhost:5000/llama2-7b-cuda:esgz
```

Remove images:
```bash
sudo ctr-remote image rm --sync localhost:5000/llama2-7b-cuda:base
```

### Stargz Snapshotter Management

The snapshotter runs as a systemd service and must be started before containerd:
```bash
sudo systemctl start stargz-snapshotter
sudo systemctl status stargz-snapshotter
```

## Configuration Notes

### Containerd Configuration

Containerd must be configured to:
1. Trust the local registry (`/etc/containerd/certs.d/` configuration)
2. Use Nvidia runtime for GPU support: `sudo nvidia-ctk runtime configure --runtime=containerd`
3. Integrate with stargz-snapshotter (configured in `/etc/containerd-stargz-grpc/config.toml`)

### Registry Configuration

Add to containerd registry configuration:
```toml
[host."http://localhost:5000"]
capabilities = ["pull", "resolve", "push"]
skip_verify = true
```

## Setup Script Configuration

The `setup.sh` script uses these key variables:
- `REGISTRY_HOST`: Local registry address (default: `localhost:5000`)
- `BASE_IMAGE`: Source LLM image to optimize (default: `llamaedge/llama2-7b-cuda:latest`)
- `LOCAL_BASE`: Tagged name for base image in local registry
- `LOCAL_ESGZ`: Tagged name for eStargz-optimized image
- `CTR_REMOTE_BIN`: Path to ctr-remote binary

Edit these variables in `setup.sh` to work with different LLM images or registry configurations.

## Containerd Benchmark Framework

### Overview

The `containerd-bench/` directory contains a Go framework for programmatic benchmarking of container operations with containerd. This framework enables accurate performance measurements comparing different snapshotters (overlayfs vs stargz/eStargz) for large container images.

**Location**: `containerd-bench/`
**Language**: Go 1.21+
**Purpose**: Measure and compare container lifecycle performance

### Framework Architecture

```
containerd-bench/
├── pkg/benchmark/          # Core framework
│   ├── client.go          # BenchmarkClient - main entry point
│   ├── operations.go      # Container lifecycle operations
│   ├── options.go         # Functional options pattern
│   ├── trace.go           # Trace context for grouping operations
│   └── logger.go          # JSON Lines logging
├── examples/              # Example programs
│   └── simple_benchmark.go
├── docs/                  # Documentation
│   ├── PHASE1_COMPLETE.md
│   ├── PHASE2_COMPLETE.md
│   └── ENHANCEMENT_SNAPSHOTTER_PULL.md
└── README.md             # Framework documentation
```

### Key Components

**BenchmarkClient**: Manages containerd connection and creates traces
```go
client, err := benchmark.NewClient(
    "/run/containerd/containerd.sock",
    "benchmark.jsonl",
)
defer client.Close()
```

**TraceContext**: Groups related operations with unique trace ID
```go
trace := client.NewTrace("my-benchmark")
```

**Operations** (all with automatic timing):
- `PullImage(ctx, imageRef, snapshotter)` - Pull with snapshotter selection
- `RPullImage(ctx, imageRef, opts...)` - **Lazy pull for eStargz images** (150x faster!)
- `CreateContainer(ctx, ...opts)` - Create with functional options
- `StartContainer(ctx, containerID)` - Start (creates + starts task)
- `StopContainer(ctx, containerID, timeout)` - Stop with SIGTERM/SIGKILL
- `RemoveContainer(ctx, containerID)` - Remove container and task
- `RemoveImage(ctx, imageRef)` - Remove image

**Functional Options**:
- `WithImage(img)` - Set image (required)
- `WithSnapshotter(s)` - Set snapshotter
- `WithCommand(cmd)` - Override command
- `WithEnv(env)` - Set environment variables
- `WithLabels(labels)` - Add labels
- `WithGPU(enabled)` - Enable GPU support

### Usage Example

```go
package main

import (
    "context"
    "containerd-bench/pkg/benchmark"
)

func main() {
    client, _ := benchmark.NewClient(
        "/run/containerd/containerd.sock",
        "benchmark.jsonl",
    )
    defer client.Close()

    trace := client.NewTrace("llama-benchmark")
    ctx := context.Background()

    // Pull with stargz (lazy pulling)
    trace.PullImage(ctx, "localhost:5000/llama:esgz", "stargz")

    // Create container
    containerID, _ := trace.CreateContainer(ctx,
        benchmark.WithImage("localhost:5000/llama:esgz"),
        benchmark.WithSnapshotter("stargz"),
        benchmark.WithCommand([]string{"sleep", "30"}),
    )

    // Start and cleanup
    trace.StartContainer(ctx, containerID)
    // ... workload ...
    trace.StopContainer(ctx, containerID, 10*time.Second)
    trace.RemoveContainer(ctx, containerID)
}
```

### Lazy Pulling with RPullImage ⚡

**NEW (2025-10-17)**: For eStargz images, use `RPullImage()` to enable true lazy pulling with dramatic performance improvements.

**What is Lazy Pulling?**
- Downloads only metadata (~9KB) instead of full layer blobs (GBs)
- Layers are fetched on-demand via HTTP range requests during container execution
- Achieves **150x faster pull times** and **13.9x faster total cold starts** for large images

**When to Use RPullImage**:
- ✅ eStargz images (`:esgz` tag)
- ✅ Large images (>1GB) with small working sets
- ✅ Cold start optimization is critical
- ✅ Ephemeral workloads
- ✅ High bandwidth, low latency to registry

**When NOT to Use**:
- ❌ Regular (non-eStargz) images → Use `PullImage()` instead
- ❌ Small images (<100MB) → Overhead not worth it
- ❌ Slow network to registry

**Basic Usage**:
```go
trace := client.NewTrace("lazy-pull-benchmark")
ctx := context.Background()

// RPull eStargz image (metadata only, ~61ms for 2GB image)
err := trace.RPullImage(ctx, "localhost:5000/workload:esgz")

// Create and start container (on-demand fetching happens here)
containerID, _ := trace.CreateContainer(ctx,
    benchmark.WithImage("localhost:5000/workload:esgz"),
    benchmark.WithSnapshotter("stargz"),
)
trace.StartContainer(ctx, containerID)
```

**With Options**:
```go
// Configure prefetch size and skip verification
err := trace.RPullImage(ctx, "localhost:5000/workload:esgz",
    benchmark.WithPrefetchSize(20*1024*1024),  // 20MB prefetch
    benchmark.WithSkipVerify(true),             // Skip verification for speed
)
```

**Performance (2GB Image)**:
- Regular `PullImage()`: 9.178s (downloads 2GB)
- `RPullImage()`: 0.061s (downloads ~9KB metadata)
- **Speedup: 150x for pull, 13.9x for total cold start**

**Important Notes**:
- **Do NOT mix** `PullImage()` and `RPullImage()` for the same image (causes metadata corruption)
- Always use `snapshotter="stargz"` with RPullImage
- startup-bench **auto-detects** `:esgz` suffix and uses RPullImage automatically

**Cleanup Before Testing**:
```bash
# Remove content blobs to ensure clean state
sudo ctr-remote content ls | grep workload | awk '{print $1}' | \
  xargs -I {} sudo ctr-remote content rm {}
```

**See Also**:
- Implementation details: `docs/work/2025-10-17-006-feature-rpull-image-implementation.md`
- Lazy pulling success: `docs/work/2025-10-17-005-learnings-lazy-pulling-success.md`
- Task document: `docs/tasks/2025-10-17-001-feature-rpull-image-lazy-pulling-operation.md`

### Output Format

Results logged in JSON Lines format:
```jsonl
{"trace_id":"llama-benchmark","operation":"PullImage","duration_ms":500,"timestamp":"2025-10-16T10:00:00Z","metadata":{"image":"localhost:5000/llama:esgz","snapshotter":"stargz"},"status":"success"}
{"trace_id":"llama-benchmark","operation":"CreateContainer","duration_ms":120,"timestamp":"2025-10-16T10:00:01Z","metadata":{"container_id":"bench-a1b2c3d4","snapshotter":"stargz"},"status":"success"}
```

### Analyzing Results

```bash
# View all results
cat benchmark.jsonl | jq '.'

# Filter by trace
cat benchmark.jsonl | jq 'select(.trace_id == "llama-benchmark")'

# Calculate total time
cat benchmark.jsonl | jq -s 'map(select(.trace_id == "llama-benchmark")) | map(.duration_ms) | add'

# Compare snapshotters
cat benchmark.jsonl | jq -s 'group_by(.metadata.snapshotter) | map({
    snapshotter: .[0].metadata.snapshotter,
    avg_pull_ms: (map(select(.operation == "PullImage").duration_ms) | add / length)
})'
```

### Running Example

```bash
cd containerd-bench

# Run simple benchmark
go run examples/simple_benchmark.go \
  -socket=/run/containerd/containerd.sock \
  -log=benchmark.jsonl \
  -image=localhost:5000/llama2-7b-cuda:esgz \
  -snapshotter=stargz

# Build binary
go build -o bench ./examples/simple_benchmark.go
sudo ./bench -image=localhost:5000/llama:esgz -snapshotter=stargz
```

### Important Concepts

**Lazy Pulling for eStargz Images**:
- **RECOMMENDED**: Use `RPullImage()` for true lazy pulling (150x faster!)
  - `trace.RPullImage(ctx, "image:esgz")` - Only downloads metadata (~9KB)
- **Legacy**: `PullImage()` with stargz snapshotter still downloads everything
  - `trace.PullImage(ctx, "image:esgz", "stargz")` - Downloads full 2GB
- **Never mix** both methods on the same image (causes metadata corruption)

**Performance Expectations (2GB workload image)**:
- Regular overlayfs: Pull ~9.2s, Start ~0.2s → Total: ~9.4s
- RPullImage + stargz: Pull ~0.06s, Start ~0.6s → Total: ~0.7s (**13.9x faster!**)
- **Speedup increases with image size** (4GB: ~18x, 8GB: ~24x)

### Adding Custom Operations

```go
// In operations.go
func (tc *TraceContext) MyOperation(ctx context.Context, arg string) error {
    metadata := map[string]interface{}{"arg": arg}

    duration, err := timeOperation(func() error {
        // Your containerd operation here
        return nil
    })

    tc.logResult("MyOperation", duration, metadata, err)
    return err
}
```

### Troubleshooting

**Permission denied**:
```bash
sudo usermod -aG containerd $USER
newgrp containerd
```

**Unknown snapshotter stargz**:
```bash
systemctl status stargz-snapshotter
```

**Build errors**:
```bash
cd containerd-bench
go mod tidy
go build ./pkg/benchmark
```

### Documentation

- **Framework README**: `containerd-bench/README.md`
- **API Documentation**: `docs/external-api/containerd.md`
- **Phase Completion**: `containerd-bench/docs/PHASE*.md`
- **Task List**: `docs/tasks/2025-10-15-001-feature-containerd-benchmark-framework.md`

---

## Important Notes

- All `ctr-remote` commands require `sudo` as they interact with containerd
- The `--plain-http` flag is required when pushing to the insecure local registry
- The `--no-optimize` flag in the optimize command disables content-based optimization (focuses on format conversion only)
- Images should be removed with `--sync` flag to ensure cleanup is synchronized with the snapshotter
- The stargz-snapshotter service must be running and healthy before performing image operations
- **Use the containerd-bench framework** for programmatic benchmarking instead of manual ctr-remote commands
- **For eStargz images**: Use `RPullImage()` for true lazy pulling (150x faster than regular pull)
- **startup-bench auto-detects** `:esgz` suffix and automatically uses RPullImage for lazy pulling

## Systematic File Naming
Format: `YYYY-MM-DD-[001-999]-[category]-[four-word-summary].md`
Folder: `docs/work/`
Categories: `bug` | `feature` | `task` | `research` | `learnings`

Examples:
- `2025-07-18-001-feature-user-authentication-system.md`
- `2025-07-18-002-bug-database-connection-timeout.md`

## Communication Style
- **Concise**: No fluff, direct responses
- **Evidence-based**: Show, don't just tell
- **Contextual**: Reference past learnings from `docs/work/`

## Planning Protocol
1. **Context Gathering**: Check `docs/work/` for relevant past decisions
2. **Assumption Documentation**: Explicit assumptions in plan files
3. **Execution Gate**: Only proceed after planning is complete


When context drops below 30%: 

1. Document every decision made
2. List what failed (with code snippets)  
3. Note what worked brilliantly
4. Write handoff notes for next session

Use the `Systematic File Naming` given above.