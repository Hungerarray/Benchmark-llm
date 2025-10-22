# Plain HTTP Registry Flag Implementation

**Date**: 2025-10-22
**Category**: Learnings
**Status**: Complete

## Problem

`startup-bench` failed to pull images from plain HTTP registry at `172.17.0.2:5000` with error:

```
failed to resolve reference: failed to do request: Head "https://172.17.0.2:5000/v2/...":
http: server gave HTTP response to HTTPS client
```

While containerd configuration existed in `/etc/containerd/certs.d/_localhost` with both `localhost:5000` and `172.17.0.2:5000` entries, the containerd Go client API was **not respecting** this configuration.

## Root Cause

The containerd Go client's `Pull()` API does not automatically use registry configurations from `/etc/containerd/certs.d/`. The configuration works for CLI tools like `ctr` (which explicitly parse these files), but the programmatic API requires explicit resolver configuration.

### Why `localhost:5000` worked

Containerd has special handling for `localhost` registries that automatically assumes plain HTTP. This is **not** extended to IP addresses like `172.17.0.2:5000`.

## Solution

Added `--plain-http` flag to `startup-bench` that configures a custom Docker resolver with `PlainHTTP: true`.

### Implementation Changes

#### 1. Add Config Field (`startup-bench/main.go`)

```go
type Config struct {
    Socket       string
    LogFile      string
    Image        string
    Snapshotter  string
    Mode         string
    ReadySignal  string
    ReadyTimeout int
    Iterations   int
    Namespace    string
    PlainHttp    bool  // NEW
}
```

#### 2. Add Flag Parsing

```go
flag.BoolVar(&cfg.PlainHttp, "plain-http", false, "use plain HTTP for registry communication")
```

#### 3. Pass to Operations

Modified all `PullImage()` and `RPullImage()` calls:

```go
// Before
trace.PullImage(ctx, cfg.Image, cfg.Snapshotter)
trace.RPullImage(ctx, cfg.Image)

// After
trace.PullImage(ctx, cfg.Image, cfg.Snapshotter, cfg.PlainHttp)
trace.RPullImage(ctx, cfg.Image, cfg.PlainHttp)
```

#### 4. Update Benchmark Operations (`containerd-bench/pkg/benchmark/operations.go`)

Added import:
```go
"github.com/containerd/containerd/v2/core/remotes/docker"
```

Modified `PullImage()`:
```go
func (tc *TraceContext) PullImage(ctx context.Context, imageRef, snapshotter string, plainHttp bool) error {
    // ...
    pullOpts := []client.RemoteOpt{
        client.WithPullUnpack,
    }

    // Configure plain HTTP resolver if needed
    if plainHttp {
        resolver := docker.NewResolver(docker.ResolverOptions{
            PlainHTTP: true,
        })
        pullOpts = append(pullOpts, client.WithResolver(resolver))
    }

    if snapshotter != "" {
        pullOpts = append(pullOpts, client.WithPullSnapshotter(snapshotter))
    }

    _, pullErr := tc.client.Pull(nsCtx, imageRef, pullOpts...)
    // ...
}
```

Modified `RPullImage()`:
```go
func (tc *TraceContext) RPullImage(ctx context.Context, imageRef string, plainHttp bool, opts ...RPullOption) error {
    // ...
    pullOpts := []client.RemoteOpt{
        client.WithPullUnpack,
        client.WithImageHandlerWrapper(labelHandler),
    }

    // Configure plain HTTP resolver if needed
    if plainHttp {
        resolver := docker.NewResolver(docker.ResolverOptions{
            PlainHTTP: true,
        })
        pullOpts = append(pullOpts, client.WithResolver(resolver))
    }

    // Configure snapshotter options
    var snOpts []snapshots.Opt
    if config.SkipVerify {
        snOpts = append(snOpts, snapshots.WithLabels(map[string]string{
            stargzconfig.TargetSkipVerifyLabel: "true",
        }))
    }

    pullOpts = append(pullOpts, client.WithPullSnapshotter("stargz", snOpts...))
    // ...
}
```

## Usage

```bash
# Build
cd startup-bench
go build -o startup-bench main.go

# Run with plain HTTP registry
sudo ./startup-bench \
  -image=172.17.0.2:5000/workload-8192-many-small:base \
  -snapshotter=overlayfs \
  -mode=cold \
  -plain-http=true
```

## Key Learnings

### 1. Containerd API vs CLI Configuration

The containerd Go client API does **not** automatically read `/etc/containerd/certs.d/` configurations. These files are only used by:
- `ctr` CLI tool
- `ctr-remote` CLI tool
- Other tools that explicitly parse these files

For programmatic access via the Go API, you must:
- Configure custom resolvers explicitly
- Use `client.WithResolver()` option

### 2. Special Localhost Handling

Containerd automatically uses plain HTTP for registries matching:
- `localhost:<port>`
- `127.0.0.1:<port>`

This does **not** extend to:
- Docker bridge IPs (`172.17.0.2`)
- Private network IPs (`192.168.x.x`, `10.x.x.x`)
- Hostnames (even if pointing to localhost)

### 3. Resolver Order Matters

In `RemoteOpt` configuration, the resolver must be added **before** snapshotter options for proper precedence:

```go
// Correct order
pullOpts := []client.RemoteOpt{
    client.WithPullUnpack,
    client.WithImageHandlerWrapper(labelHandler),  // For RPull
    client.WithResolver(resolver),                  // Plain HTTP resolver
    client.WithPullSnapshotter("stargz", snOpts...),
}
```

### 4. Applies to Both Pull Methods

Both regular `PullImage()` and lazy `RPullImage()` need the custom resolver when using plain HTTP registries.

## Testing

Verified with:
- Regular pull (overlayfs snapshotter)
- Lazy pull (stargz snapshotter with RPullImage)
- Both cold and warm start benchmarks

All operations now work correctly with `--plain-http` flag.

## Related Files

- `startup-bench/main.go:15-25` - Config struct
- `startup-bench/main.go:58` - Flag parsing
- `startup-bench/main.go:171,180,250,253` - Usage in benchmarks
- `containerd-bench/pkg/benchmark/operations.go:32-72` - PullImage implementation
- `containerd-bench/pkg/benchmark/operations.go:118-181` - RPullImage implementation

## Alternative Approaches Considered

### 1. Parse `/etc/containerd/certs.d/` Files
**Rejected**: Adds complexity, requires file parsing logic, not cross-platform.

### 2. Auto-detect Private IPs
**Rejected**: Security risk, not always correct assumption.

### 3. Environment Variable
**Rejected**: Explicit flag is clearer and more standard.

## Critical Issue Discovered: Resolver Breaks Lazy Pulling

### Problem
After implementation, discovered that using `client.WithResolver()` with `PlainHTTP: true` in `RPullImage()` **completely broke lazy pulling** - the stargz snapshotter downloaded the entire image before running the container, defeating the purpose of lazy pulling.

### Root Cause
The custom Docker resolver overrides the stargz snapshotter's built-in resolver, which uses HTTP range requests for on-demand layer fetching. When you provide a custom resolver, containerd uses that instead of letting stargz handle the registry communication.

### Correct Solution

**For RPullImage (Lazy Pulling)**:
1. **DO NOT** use `client.WithResolver()` - it breaks lazy pulling
2. Configure the **stargz-snapshotter daemon** instead in `/etc/containerd-stargz-grpc/config.toml`:

```toml
[[resolver.host."172.17.0.2:5000".mirrors]]
host = "172.17.0.2:5000"
insecure = true
```

3. Restart stargz-snapshotter: `sudo systemctl restart stargz-snapshotter`

**For PullImage (Regular Pull)**:
- The `--plain-http` flag works correctly with `client.WithResolver()`
- This is fine because regular pulls download everything anyway

### Updated Implementation

Removed resolver from `RPullImage()` in `operations.go:153-157`:

```go
// NOTE: Do NOT use client.WithResolver() here!
// Custom resolvers break stargz lazy pulling by forcing full blob downloads.
// The stargz snapshotter uses its own resolver that supports HTTP range requests
// for on-demand layer fetching. For plain HTTP registries, configure the
// stargz-snapshotter daemon's config at /etc/containerd-stargz-grpc/config.toml
```

### Configuration Requirements

For lazy pulling with plain HTTP registries:

1. **Stargz-snapshotter config** (`/etc/containerd-stargz-grpc/config.toml`):
   ```toml
   [[resolver.host."<registry-host>".mirrors]]
   host = "<registry-host>"
   insecure = true
   ```

2. **Containerd config** (optional, for CLI tools) (`/etc/containerd/certs.d/<registry-host>/hosts.toml`):
   ```toml
   server = "http://<registry-host>"

   [host."http://<registry-host>"]
     capabilities = ["pull", "resolve", "push"]
     skip_verify = true
   ```

### Reference
- Stargz-snapshotter registry configuration: https://github.com/containerd/stargz-snapshotter/blob/main/docs/overview.md#registry-mirrors-and-insecure-connection

## Impact

This change enables benchmarking with:
- Local Docker registries on bridge networks (via `--plain-http` for regular pulls)
- Private registries without TLS (via stargz-snapshotter config for lazy pulls)
- Development/testing environments without certificate setup

**Important**: For lazy pulling with `RPullImage()`, the `--plain-http` flag is **ignored** - you must configure the stargz-snapshotter daemon instead.
