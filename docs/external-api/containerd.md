# Containerd Go API Documentation

**Purpose**: Reference documentation for containerd Go client API usage in our benchmark framework.

**Last Updated**: 2025-10-15

## Overview

containerd is an industry-standard container runtime that provides a complete container lifecycle management API. This document covers the Go client API that we use in our benchmarking framework.

## Installation

```bash
go get github.com/containerd/containerd@latest
go get github.com/opencontainers/runtime-spec@latest
go get github.com/opencontainers/image-spec@latest
```

**Package Documentation**:
- [containerd](https://pkg.go.dev/github.com/containerd/containerd)
- [containerd/namespaces](https://pkg.go.dev/github.com/containerd/containerd/namespaces)
- [containerd/oci](https://pkg.go.dev/github.com/containerd/containerd/oci)
- [containerd/cio](https://pkg.go.dev/github.com/containerd/containerd/cio)
- [OCI Runtime Spec](https://pkg.go.dev/github.com/opencontainers/runtime-spec/specs-go)

## Core Concepts

### 1. Client
The main entry point for interacting with containerd daemon via gRPC over a Unix socket.

### 2. Container
A metadata object that holds:
- [OCI runtime specification](https://github.com/opencontainers/runtime-spec/blob/main/spec.md)
- Image reference
- Root filesystem snapshot
- Labels and metadata

**Important**: A container is NOT a running process - it's just configuration.

**Reference**: [Container Interface Documentation](https://pkg.go.dev/github.com/containerd/containerd#Container)

### 3. Task
The actual runnable instance of a container. A task represents a running process with its own lifecycle.

**Reference**: [Task Interface Documentation](https://pkg.go.dev/github.com/containerd/containerd#Task)

### 4. Snapshot
The root filesystem for a container. Snapshots are created from images and can be managed by different snapshotters (overlayfs, stargz, etc.).

**Reference**: [Snapshotter Documentation](https://pkg.go.dev/github.com/containerd/containerd/snapshots)

### 5. Namespace
Logical isolation within containerd. Multiple users can share the same daemon without conflicts. Common namespaces:
- `default` - Default namespace
- `moby` - Used by Docker
- Custom namespaces for isolation

### 6. Image
Container images stored in containerd's content store. Can be pulled from registries and used to create containers.

## Basic API Usage

### Creating a Client

```go
import (
    "github.com/containerd/containerd"
    "github.com/containerd/containerd/namespaces"
)

// Connect to containerd socket
client, err := containerd.New("/run/containerd/containerd.sock")
if err != nil {
    return err
}
defer client.Close()

// Set namespace in context
ctx := namespaces.WithNamespace(context.Background(), "default")
```

**Socket Paths**:
- Linux: `/run/containerd/containerd.sock` or `/var/run/containerd/containerd.sock`
- Custom: Can be configured in containerd config

## Container Lifecycle Operations

### 1. Pull Image

```go
import "github.com/containerd/containerd"

// Pull image with unpack (prepares rootfs)
image, err := client.Pull(ctx, "docker.io/library/redis:latest",
    containerd.WithPullUnpack)
if err != nil {
    return err
}

fmt.Printf("Pulled image: %s\n", image.Name())
```

**Pull Options**:
- `WithPullUnpack` - Unpack image layers into snapshotter
- `WithPullSnapshotter(name)` - Specify snapshotter for unpacking
- `WithPullLabel(key, val)` - Add labels to pulled image
- `WithResolver(resolver)` - Custom registry resolver

**Registry Format**: `[registry]/[repository]:[tag]`
- `docker.io/library/redis:latest`
- `localhost:5000/myimage:tag`
- `ghcr.io/user/image:v1.0`

### 2. Create Container

```go
import (
    "github.com/containerd/containerd"
    "github.com/containerd/containerd/oci"
)

// Create container with image and spec
container, err := client.NewContainer(ctx, "my-container-id",
    containerd.WithImage(image),
    containerd.WithNewSnapshot("my-snapshot-id", image),
    containerd.WithNewSpec(oci.WithImageConfig(image)),
)
if err != nil {
    return err
}
defer container.Delete(ctx)
```

**NewContainer Options**:

#### Required Options:
- `WithImage(image)` - Set container image
- `WithNewSnapshot(id, image)` - Create new rootfs snapshot
- `WithNewSpec(...)` - Create OCI runtime specification

#### Optional Options:
- `WithSnapshotter(name)` - Use specific snapshotter (e.g., "stargz", "overlayfs")
- `WithRuntime(name, options)` - Set runtime (default: "io.containerd.runc.v2")
- `WithContainerLabels(map[string]string)` - Add metadata labels
- `WithContainerExtension(name, ext)` - Add custom extensions

#### OCI Spec Options (used with `WithNewSpec`):
```go
import "github.com/containerd/containerd/oci"

containerd.WithNewSpec(
    oci.WithImageConfig(image),           // Use image's default config
    oci.WithProcessArgs("redis-server"),  // Override command
    oci.WithEnv([]string{"KEY=value"}),   // Set environment variables
    oci.WithHostNamespace(specs.NetworkNamespace), // Use host network
    oci.WithCgroup("custom-cgroup"),      // Set cgroup path
)
```

**Container ID**: Must be unique within the namespace. Common patterns:
- UUID: `"550e8400-e29b-41d4-a716-446655440000"`
- Descriptive: `"redis-master-1"`
- Generated: `fmt.Sprintf("bench-%d", time.Now().Unix())`

### 3. Create Task

A task must be created before the container can run.

```go
import "github.com/containerd/containerd/cio"

// Create task with stdio
task, err := container.NewTask(ctx, cio.NewCreator(cio.WithStdio))
if err != nil {
    return err
}
defer task.Delete(ctx)
```

**Task Creation Options**:

#### IO Options (cio package):
- `cio.WithStdio` - Attach stdin/stdout/stderr to current process
- `cio.WithTerminal` - Allocate a TTY
- `cio.WithStreams(stdin, stdout, stderr)` - Custom streams
- `cio.NullIO` - Discard all IO

```go
// Discard output
task, err := container.NewTask(ctx, cio.NullIO)

// Log to files
logURI := fmt.Sprintf("file:///var/log/container-%s.log", containerID)
task, err := container.NewTask(ctx, cio.LogURI(logURI))
```

**Task State**: After creation, task is in "created" state (not running yet).

### 4. Start Task

```go
// Start the task (runs the container process)
err = task.Start(ctx)
if err != nil {
    return err
}

fmt.Printf("Task started with PID: %d\n", task.Pid())
```

**State Transition**: created → running

### 5. Wait for Task

```go
// Wait for task to exit (non-blocking with channel)
exitStatusC, err := task.Wait(ctx)
if err != nil {
    return err
}

// Do other work...

// Block until exit
status := <-exitStatusC
code, exitTime, err := status.Result()
fmt.Printf("Task exited with code: %d at %v\n", code, exitTime)
```

### 6. Stop Task

```go
import "syscall"

// Send SIGTERM (graceful shutdown)
err = task.Kill(ctx, syscall.SIGTERM)
if err != nil {
    return err
}

// Wait for task to exit (with timeout)
ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
defer cancel()

status := <-exitStatusC
if ctx.Err() == context.DeadlineExceeded {
    // Force kill if timeout
    err = task.Kill(ctx, syscall.SIGKILL)
}
```

**Kill Signals**:
- `syscall.SIGTERM` (15) - Graceful shutdown request
- `syscall.SIGKILL` (9) - Force kill (cannot be caught)
- `syscall.SIGHUP` (1) - Hangup (often used for reload)

### 7. Delete Task

```go
// Task must be stopped before deletion
_, err = task.Delete(ctx)
if err != nil {
    return err
}
```

**Note**: Delete cleans up task resources. Use `WithProcessKill` option to force kill if still running:
```go
task.Delete(ctx, containerd.WithProcessKill)
```

### 8. Delete Container

```go
// Delete container metadata
err = container.Delete(ctx)
if err != nil {
    return err
}
```

**Delete Options**:
- `WithSnapshotCleanup` - Also delete the snapshot

### 9. Remove Image

```go
// Delete image
err = client.ImageService().Delete(ctx, image.Name())
if err != nil {
    return err
}
```

**Synchronous Delete**: Use `Synchronous()` option for immediate cleanup
```go
err = client.ImageService().Delete(ctx, image.Name(), images.SynchronousDelete())
```

## Complete Lifecycle Example

```go
package main

import (
    "context"
    "fmt"
    "syscall"
    "time"

    "github.com/containerd/containerd"
    "github.com/containerd/containerd/cio"
    "github.com/containerd/containerd/namespaces"
    "github.com/containerd/containerd/oci"
)

func main() {
    // 1. Create client
    client, err := containerd.New("/run/containerd/containerd.sock")
    if err != nil {
        panic(err)
    }
    defer client.Close()

    ctx := namespaces.WithNamespace(context.Background(), "default")

    // 2. Pull image
    image, err := client.Pull(ctx, "docker.io/library/redis:alpine",
        containerd.WithPullUnpack)
    if err != nil {
        panic(err)
    }

    // 3. Create container
    container, err := client.NewContainer(ctx, "redis-test",
        containerd.WithImage(image),
        containerd.WithNewSnapshot("redis-snapshot", image),
        containerd.WithNewSpec(oci.WithImageConfig(image)))
    if err != nil {
        panic(err)
    }
    defer container.Delete(ctx)

    // 4. Create task
    task, err := container.NewTask(ctx, cio.NewCreator(cio.WithStdio))
    if err != nil {
        panic(err)
    }
    defer task.Delete(ctx)

    // 5. Start task
    err = task.Start(ctx)
    if err != nil {
        panic(err)
    }
    fmt.Printf("Container started with PID: %d\n", task.Pid())

    // 6. Wait for task (async)
    exitStatusC, err := task.Wait(ctx)
    if err != nil {
        panic(err)
    }

    // Simulate some work
    time.Sleep(5 * time.Second)

    // 7. Stop task
    err = task.Kill(ctx, syscall.SIGTERM)
    if err != nil {
        panic(err)
    }

    // 8. Wait for exit
    status := <-exitStatusC
    code, _, err := status.Result()
    fmt.Printf("Container exited with code: %d\n", code)

    // 9. Cleanup happens in defers
}
```

## Advanced Topics

### Understanding Snapshotters

#### What is a Snapshotter?

A **snapshotter** is a pluggable storage backend in containerd that manages the **root filesystem** for containers. It's responsible for:

1. **Unpacking image layers** into a usable filesystem
2. **Creating snapshots** (filesystem states) for containers
3. **Managing copy-on-write** operations efficiently
4. **Cleaning up** when containers are removed

Think of it as the "storage driver" that turns layered container images into actual filesystems that containers can use.

#### The Problem Snapshotters Solve

Container images are made of layers (base OS + libraries + application + data). When you pull an image, containerd needs to:
1. Download each layer
2. Extract/unpack them
3. Stack them together to create a unified filesystem
4. Make it available to the container

**The snapshotter handles steps 2-4.**

#### Snapshot Hierarchy

```
Image Layers (read-only, shared across containers)
    ↓
Base Snapshot (created from image)
    ↓
Container Snapshot (copy-on-write layer for this container)
    ↓
Container sees: unified filesystem view
```

**Example**:
```go
// When you create a container
container, err := client.NewContainer(ctx, "my-container",
    containerd.WithImage(image),
    containerd.WithNewSnapshot("snap-123", image),  // Snapshotter creates this
    containerd.WithSnapshotter("overlayfs"),        // Which snapshotter to use
)
```

**What happens**:
1. Snapshotter unpacks image layers into a "base snapshot"
2. Creates a new "active snapshot" for the container (copy-on-write layer)
3. Container sees a unified filesystem but writes go to its own layer
4. When container is removed, only the container's layer is deleted (image layers remain for reuse)

---

### Available Snapshotters

#### 1. overlayfs (Default)

**Technology**: Linux OverlayFS filesystem

**How it works**:
- Stacks multiple directories as "layers"
- Lower layers (from image) are read-only
- Upper layer (for container) is read-write
- Union mount presents them as one filesystem

**Usage**:
```go
// Use overlayfs (default, fast)
container, err := client.NewContainer(ctx, id,
    containerd.WithSnapshotter("overlayfs"),
    containerd.WithNewSnapshot(snapshotID, image),
    // ...
)
```

**Pros**:
- Fast and efficient
- Standard on most Linux systems
- Low overhead
- Good for normal use cases

**Cons**:
- Requires full image download before container starts
- All layers must be unpacked locally
- Not suitable for very large images (10GB+)

**Use case**: Standard containers, when image is fully available locally

**Directory structure**:
```
/var/lib/containerd/io.containerd.snapshotter.v1.overlayfs/
├── snapshots/
│   ├── 1/          (base layer - OS)
│   ├── 2/          (layer 2 - libraries)
│   ├── 3/          (layer 3 - application)
│   └── 4/          (layer 4 - data/models)
```

---

#### 2. stargz (Lazy Pulling)

**Technology**: Stargz Snapshotter with eStargz format

**How it works**:
- Image layers stored in seekable tar.gz format (stargz)
- Only downloads the file table of contents (TOC) initially
- Fetches individual files/chunks on-demand via HTTP range requests
- Caches fetched data locally for subsequent access

**Usage**:
```go
// Pull with stargz snapshotter
image, err := client.Pull(ctx, "localhost:5000/llama:esgz",
    containerd.WithPullUnpack,
    containerd.WithPullSnapshotter("stargz"))  // Important for lazy pulling!

// Create container with stargz
container, err := client.NewContainer(ctx, id,
    containerd.WithImage(image),
    containerd.WithSnapshotter("stargz"),
    containerd.WithNewSnapshot(snapshotID, image),
    // ...
)
```

**Pros**:
- Container starts in seconds (doesn't wait for full pull)
- Only downloads data that's actually accessed
- Huge benefit for large images (multi-GB LLM models)
- Reduces bandwidth and storage usage

**Cons**:
- First access to files has network latency
- Requires special image format (eStargz)
- Needs stargz-snapshotter daemon running
- Slightly more complex setup

**Use case**: Large images (7GB+ LLM models), fast startup critical, bandwidth-constrained environments

**Pull behavior comparison**:
```
overlayfs (7GB image):
- Download all layers: 180 seconds
- Container start: 1 second
- Total: 181 seconds

stargz (same 7GB image in eStargz format):
- Download TOC only: 0.5 seconds
- Container start: 0.5 seconds
- Runtime: fetch chunks on-demand (2-10s total over time)
- Total to running: 1 second (180x faster!)
```

**References**:
- [stargz-snapshotter GitHub](https://github.com/containerd/stargz-snapshotter)
- [eStargz Format Spec](https://github.com/containerd/stargz-snapshotter/blob/main/docs/stargz-estargz.md)

---

#### 3. native

**Technology**: Simple directory-based snapshots

**How it works**:
- Full copies of filesystem for each snapshot
- No overlay or copy-on-write

**Usage**:
```go
container, err := client.NewContainer(ctx, id,
    containerd.WithSnapshotter("native"),
    // ...
)
```

**Pros**:
- Simple, works everywhere
- No special kernel features needed

**Cons**:
- Very inefficient (full copies consume lots of space)
- Slow snapshot creation

**Use case**: Compatibility fallback, testing, systems without overlayfs support

---

#### 4. Advanced Snapshotters

**devmapper** - Device mapper thin provisioning at block level - [Docs](https://pkg.go.dev/github.com/containerd/containerd/snapshots/devmapper)

**btrfs** - Btrfs filesystem snapshots (copy-on-write at filesystem level)

**zfs** - ZFS snapshots and clones (copy-on-write with compression)

These use advanced storage features for efficient snapshotting but require specific filesystem/device setup.

---

### Snapshotter Selection: Pull vs Create

**Critical for benchmarking**: You must specify the snapshotter at **BOTH** pull and container creation for optimal behavior.

#### During Pull (WithPullSnapshotter)

```go
// Tells containerd HOW to unpack image layers
image, err := client.Pull(ctx, imageRef,
    containerd.WithPullUnpack,
    containerd.WithPullSnapshotter("stargz"))  // Specifies unpacking strategy
```

- Determines **how image layers are processed**
- For stargz: Sets up remote mounts instead of unpacking all data
- For overlayfs: Unpacks all layers to local disk
- **This is where lazy pulling is enabled!**

#### During Container Creation (WithSnapshotter)

```go
// Tells containerd which snapshotter manages this container
container, err := client.NewContainer(ctx, id,
    containerd.WithSnapshotter("stargz"))  // Must match pull snapshotter
```

- Determines **which snapshotter manages the container's snapshot**
- Must match the one used during pull for compatibility
- Creates the container's read-write layer

#### Why Both Matter

**Correct** (enables lazy pulling for eStargz):
```go
// Pull with stargz - downloads TOC only
image, _ := client.Pull(ctx, "image:esgz",
    containerd.WithPullUnpack,
    containerd.WithPullSnapshotter("stargz"))  // Lazy pulling enabled!

// Create with stargz - uses lazy-pulled data
container, _ := client.NewContainer(ctx, id,
    containerd.WithSnapshotter("stargz"))
```

**Incorrect** (loses lazy pulling benefit):
```go
// Pull without snapshotter - uses default (overlayfs)
image, _ := client.Pull(ctx, "image:esgz",
    containerd.WithPullUnpack)  // Downloads everything! ❌

// Create with stargz - too late, already downloaded
container, _ := client.NewContainer(ctx, id,
    containerd.WithSnapshotter("stargz"))
```

---

### Snapshotter Comparison for LLM Benchmarking

| Aspect | overlayfs | stargz (eStargz) |
|--------|-----------|------------------|
| **Pull Time** (7GB image) | ~180s | ~0.5s |
| **Start Time** | ~1s | ~2s (includes initial fetch) |
| **Total to Running** | ~181s | ~2.5s |
| **Runtime Behavior** | All local, no latency | Fetches on-demand (cached) |
| **Disk Usage** | Full 7GB | Only accessed data (~2-4GB) |
| **Best For** | Repeated runs, local dev | First run, CI/CD, fast startup |

**For benchmarking LLM containers**: Use both to compare the performance difference!

```go
// Benchmark 1: Traditional approach with overlayfs
trace1 := client.NewTrace("bench-overlayfs")
trace1.PullImage(ctx, "localhost:5000/llama:base", "overlayfs")
// Measures: 180 seconds pull time

// Benchmark 2: Lazy pulling with stargz
trace2 := client.NewTrace("bench-stargz")
trace2.PullImage(ctx, "localhost:5000/llama:esgz", "stargz")
// Measures: 0.5 seconds pull time (60x faster!)
```

---

### Snapshotter Resources

**Documentation**:
- [overlayfs](https://pkg.go.dev/github.com/containerd/containerd/snapshots/overlay)
- [native](https://pkg.go.dev/github.com/containerd/containerd/snapshots/native)
- [stargz-snapshotter](https://github.com/containerd/stargz-snapshotter)
- [devmapper](https://pkg.go.dev/github.com/containerd/containerd/snapshots/devmapper)

### GPU Support (Nvidia Runtime)

For GPU support, you need to install [nvidia-container-toolkit](https://github.com/NVIDIA/nvidia-container-toolkit).

```go
import (
    "github.com/containerd/containerd/oci"
    specs "github.com/opencontainers/runtime-spec/specs-go"
)

// Add Nvidia runtime
container, err := client.NewContainer(ctx, id,
    containerd.WithRuntime("io.containerd.runc.v2", &runctypes.RuncOptions{
        Runtime: "nvidia-container-runtime",
    }),
    containerd.WithNewSpec(
        oci.WithImageConfig(image),
        oci.WithDevices("/dev/nvidia0", "rwm"),
        oci.WithEnv([]string{"NVIDIA_VISIBLE_DEVICES=all"}),
    ),
    // ...
)
```

**References**:
- [Nvidia Container Toolkit](https://github.com/NVIDIA/nvidia-container-toolkit)
- [Nvidia Container Runtime](https://github.com/NVIDIA/nvidia-container-runtime)
- [containerd GPU Guide](https://github.com/containerd/containerd/blob/main/docs/gpu-support.md)

### Custom Environment Variables

```go
container, err := client.NewContainer(ctx, id,
    containerd.WithNewSpec(
        oci.WithImageConfig(image),
        oci.WithEnv([]string{
            "MY_VAR=value",
            "DEBUG=true",
            "PORT=8080",
        }),
    ),
    // ...
)
```

### Container Labels

```go
// Add labels for metadata/filtering
container, err := client.NewContainer(ctx, id,
    containerd.WithContainerLabels(map[string]string{
        "app":         "redis",
        "environment": "production",
        "version":     "7.0",
    }),
    // ...
)

// Query by labels later
containers, err := client.Containers(ctx, "labels.app==redis")
```

### Registry Authentication

For private registries, you need authentication credentials.

```go
import (
    "github.com/containerd/containerd/remotes/docker"
    "github.com/docker/cli/cli/config"
)

// Load Docker config for auth
cfg, err := config.Load(os.Getenv("DOCKER_CONFIG"))
authCreds := docker.NewResolver(docker.ResolverOptions{
    Credentials: func(host string) (string, string, error) {
        auth, err := cfg.GetAuthConfig(host)
        return auth.Username, auth.Password, err
    },
})

image, err := client.Pull(ctx, "private.registry.com/image:tag",
    containerd.WithPullUnpack,
    containerd.WithResolver(authCreds))
```

**References**:
- [Docker Registry Authentication](https://docs.docker.com/registry/spec/auth/)
- [containerd remotes/docker](https://pkg.go.dev/github.com/containerd/containerd/remotes/docker)

### Plain HTTP (Insecure) Registries

```go
import "github.com/containerd/containerd/remotes/docker"

// For local registries without TLS
resolver := docker.NewResolver(docker.ResolverOptions{
    PlainHTTP: true,
})

image, err := client.Pull(ctx, "localhost:5000/myimage:tag",
    containerd.WithPullUnpack,
    containerd.WithResolver(resolver))
```

## Error Handling

### Common Errors

```go
import "github.com/containerd/containerd/errdefs"

// Check error types
if errdefs.IsNotFound(err) {
    fmt.Println("Container or image not found")
}

if errdefs.IsAlreadyExists(err) {
    fmt.Println("Container with this ID already exists")
}

if errdefs.IsFailedPrecondition(err) {
    fmt.Println("Operation not allowed in current state")
}
```

**Common Error Types**:
- `IsNotFound` - Resource doesn't exist
- `IsAlreadyExists` - Duplicate resource
- `IsInvalidArgument` - Bad parameter
- `IsFailedPrecondition` - Wrong state for operation
- `IsUnavailable` - Service not available

## Resource Cleanup Best Practices

### Pattern 1: Defer Chain
```go
task, err := container.NewTask(ctx, cio.NullIO)
if err != nil {
    return err
}
defer task.Delete(ctx)

err = task.Start(ctx)
if err != nil {
    return err
}
// Task automatically cleaned up on return
```

### Pattern 2: Explicit Cleanup
```go
func runContainer(ctx context.Context, client *containerd.Client) error {
    container, err := client.NewContainer(ctx, id, /* ... */)
    if err != nil {
        return err
    }

    task, err := container.NewTask(ctx, cio.NullIO)
    if err != nil {
        container.Delete(ctx)
        return err
    }

    // ... operations ...

    // Cleanup in reverse order
    if task != nil {
        task.Kill(ctx, syscall.SIGKILL)
        task.Delete(ctx)
    }
    if container != nil {
        container.Delete(ctx)
    }
    return nil
}
```

## Performance Considerations

### 1. Image Pull Optimization
- Use `WithPullUnpack` to prepare rootfs during pull
- Pull once, create multiple containers from same image
- Use local registry mirror to reduce latency

### 2. Snapshot Reuse
- Snapshots are copy-on-write
- Multiple containers can share same base snapshot
- Only differences are stored

### 3. Namespace Isolation
- Use separate namespaces for different workloads
- Prevents accidental cross-contamination
- Allows parallel operations without conflicts

## Troubleshooting

### Check containerd is Running
```bash
systemctl status containerd
sudo containerd --version
```

### Verify Socket Permissions
```bash
ls -l /run/containerd/containerd.sock
# Should be accessible by your user or add to containerd group
sudo usermod -aG containerd $USER
```

### Debug Mode
```go
import "github.com/sirupsen/logrus"

// Enable debug logging
logrus.SetLevel(logrus.DebugLevel)
```

### List Resources
```go
// List all containers in namespace
containers, err := client.Containers(ctx)

// List all images
images, err := client.ListImages(ctx)

// List all tasks
tasks, err := client.TaskService().List(ctx)
```

## References

### Official Documentation
- [containerd Official Website](https://containerd.io/)
- [containerd Documentation](https://containerd.io/docs/)
- [Getting Started Guide](https://github.com/containerd/containerd/blob/main/docs/getting-started.md)
- [containerd Architecture](https://github.com/containerd/containerd/blob/main/docs/architecture.md)

### Go Package Documentation
- [containerd Client](https://pkg.go.dev/github.com/containerd/containerd)
- [containerd/namespaces](https://pkg.go.dev/github.com/containerd/containerd/namespaces)
- [containerd/oci](https://pkg.go.dev/github.com/containerd/containerd/oci)
- [containerd/cio](https://pkg.go.dev/github.com/containerd/containerd/cio)
- [containerd/errdefs](https://pkg.go.dev/github.com/containerd/containerd/errdefs)

### Source Code
- [GitHub Repository](https://github.com/containerd/containerd)
- [Examples Directory](https://github.com/containerd/containerd/tree/main/docs/examples)
- [ctr Command Source](https://github.com/containerd/containerd/tree/main/cmd/ctr) (Reference implementation)

### Specifications
- [OCI Runtime Spec](https://github.com/opencontainers/runtime-spec)
- [OCI Image Spec](https://github.com/opencontainers/image-spec)
- [OCI Distribution Spec](https://github.com/opencontainers/distribution-spec)

### Related Projects
- [stargz-snapshotter](https://github.com/containerd/stargz-snapshotter) - Lazy pulling snapshotter
- [nerdctl](https://github.com/containerd/nerdctl) - Docker-compatible CLI for containerd
- [buildkit](https://github.com/moby/buildkit) - Build images with containerd

### Community
- [containerd Slack](https://slack.containerd.io/)
- [CNCF containerd Project](https://www.cncf.io/projects/containerd/)

## Version Compatibility

This documentation is based on:
- containerd v1.7.28
- Go 1.25+
- OCI Runtime Spec v1.2.1
- OCI Image Spec v1.1.1
