# Bug Fix: Cold Start Content Blob Caching

**Date**: 2025-10-17
**Type**: Bug Fix
**Status**: ✅ RESOLVED

## Problem Statement

Cold start benchmarks with multiple iterations were not providing true cold starts. After the first iteration, subsequent iterations reused cached content blobs from containerd's content store, resulting in artificially fast pull times (~170ms instead of ~9-48s for multi-GB images).

## Root Cause Analysis

### The Issue

Containerd's architecture separates:
1. **Image metadata** (namespaced) - references to images
2. **Content blobs** (global) - actual layer data stored in content store

When using `ImageService.Delete()` without options:
- ✅ Removes image metadata (reference)
- ❌ **Does NOT remove content blobs**

Content blobs remain in `/var/lib/containerd/io.containerd.content.v1.content/blobs/` and are reused on subsequent pulls.

### Evidence from Benchmarks

**Before Fix** (8GB workload):
```
Iteration 1: Pull = 48,503ms (~48s)  ← TRUE cold start
Iteration 2: Pull = 171ms           ← CACHED (bug!)
Iteration 3: Pull = 169ms           ← CACHED (bug!)
```

The dramatic drop from 48s to 0.17s indicated layer reuse.

## Solution

### Discovery: `ctr --sync` Flag

Found that `ctr images remove --sync` provides synchronous deletion with garbage collection:

```bash
ctr images remove --sync localhost:5000/image:tag
```

This uses `images.SynchronousDelete()` option in the Go API.

### Implementation

#### 1. Enhanced RemoveImage Operation

**File**: `containerd-bench/pkg/benchmark/operations.go`

```go
import (
    "github.com/containerd/containerd/images"
)

func (tc *TraceContext) RemoveImage(ctx context.Context, imageRef string, sync ...bool) error {
    syncDelete := false
    if len(sync) > 0 {
        syncDelete = sync[0]
    }

    metadata := map[string]interface{}{
        "image":       imageRef,
        "sync_delete": syncDelete,
    }

    duration, err := timeOperation(func() error {
        nsCtx := tc.withNamespace(ctx)
        imageService := tc.client.ImageService()

        // Delete with optional synchronous GC
        var deleteOpts []images.DeleteOpt
        if syncDelete {
            deleteOpts = append(deleteOpts, images.SynchronousDelete())
        }

        return imageService.Delete(nsCtx, imageRef, deleteOpts...)
    })

    tc.logResult("RemoveImage", duration, metadata, err)
    return err
}
```

**Key Change**: Added optional `sync` parameter that applies `images.SynchronousDelete()` option.

#### 2. Updated Cold Start Benchmark

**File**: `startup-bench/main.go`

```go
func runColdStartBenchmark(client *benchmark.BenchmarkClient, cfg *Config) error {
    fmt.Println("Strategy: Synchronous image deletion between iterations (triggers GC)")

    for i := 0; i < cfg.Iterations; i++ {
        // Step 1: Remove with sync GC
        err := trace.RemoveImage(ctx, cfg.Image, true) // true = sync delete

        // Step 2: Pull image (now truly cold)
        err = trace.PullImage(ctx, cfg.Image, cfg.Snapshotter)

        // ... rest of benchmark
    }
}
```

**Key Change**: Changed `RemoveImage(ctx, imageRef)` to `RemoveImage(ctx, imageRef, true)`.

## Verification Results

### Test Setup
- **Workload**: 2GB eStargz image (`workload-2048mb-few-large:esgz`)
- **Snapshotter**: stargz
- **Iterations**: 2
- **Command**:
  ```bash
  sudo ./startup-bench -image=localhost:5000/workload-2048mb-few-large:esgz \
                       -snapshotter=stargz -mode=cold -iterations=2 \
                       -log=test-sync-delete-2gb.jsonl
  ```

### Results

**Iteration 1** (TRUE cold start):
- Remove image with sync GC: 252ms
- **Pull: 9.673s** ← Downloads all 2GB of layers
- Create: 24ms
- Ready: 881ms
- **Total**: 10.58s

**Iteration 2** (ALSO TRUE cold start):
- Remove image with sync GC: 239ms
- **Pull: 9.165s** ← Downloads all 2GB AGAIN (proof of fix!)
- Create: 26ms
- Ready: 265ms
- **Total**: 9.46s

### Analysis

✅ **Both iterations show ~9-10s pull times** - proof that layers are being re-downloaded

✅ **No 170ms cached pulls** - content blobs are properly removed

✅ **Consistent cold start behavior** - both iterations measure true cold starts

The ~500ms difference between iterations (9.67s vs 9.16s) is normal variance from:
- Network conditions
- Disk I/O
- Background system activity

## Technical Details

### How images.SynchronousDelete() Works

From containerd's garbage collection design:

1. **Marks content for deletion** - Image metadata and all referenced content blobs
2. **Triggers immediate GC** - Runs garbage collector synchronously (blocks until complete)
3. **Removes unreferenced blobs** - Deletes layer blobs from content store
4. **Returns after cleanup** - Function only returns when GC is complete

### Content Store Location

Content blobs are stored at:
```
/var/lib/containerd/io.containerd.content.v1.content/blobs/sha256/
```

With synchronous delete, these files are removed before the delete operation returns.

### Why Namespaces Didn't Help

Initial attempt used unique namespaces per iteration:
```go
iterNamespace := fmt.Sprintf("bench-cold-iter%d", i)
```

**This failed because**:
- Image metadata is namespaced ✅
- Content blobs are **global** (shared across all namespaces) ❌

Even with fresh namespaces, pulls found layers in the global content store.

## Impact

### Before Fix
- Only iteration 1 was a true cold start
- Iterations 2+ measured "cached pull" performance (~170ms)
- Benchmark results were misleading for cold start scenarios
- Could not accurately measure cold start performance across iterations

### After Fix
- All iterations are true cold starts
- Each iteration downloads all layers fresh
- Accurate cold start measurements possible
- Can now measure statistical variance across multiple cold starts

## Recommendations

### For Benchmarking

1. **Use `sync=true` for cold starts**: Always use synchronous delete when measuring cold starts
   ```go
   trace.RemoveImage(ctx, imageRef, true)
   ```

2. **Use `sync=false` (default) for warm starts**: Keep content cached for warm start scenarios
   ```go
   trace.RemoveImage(ctx, imageRef) // or RemoveImage(ctx, imageRef, false)
   ```

3. **Be aware of GC overhead**: Sync delete adds ~240ms overhead for GC operation

4. **Consider iteration count**: With true cold starts, fewer iterations may be needed (3-5 instead of 10+)

### For Future Work

1. **Add GC metrics**: Track GC duration separately to understand overhead
2. **Test with larger images**: Verify behavior with 4GB, 8GB images
3. **Compare GC strategies**: Test background GC vs synchronous GC performance
4. **Document in CLAUDE.md**: Add guidance on when to use sync delete

## Related Files

### Modified
- `containerd-bench/pkg/benchmark/operations.go` - Added sync parameter to RemoveImage
- `startup-bench/main.go` - Updated to use sync delete in cold start mode

### Documentation
- `docs/work/2025-10-16-013-learnings-startup-bench-implementation.md` - Initial observations
- `docs/tasks/2025-10-16-002-feature-cold-warm-startup-benchmark.md` - Task tracking
- `CLAUDE.md` - Project overview (to be updated)

## Lessons Learned

1. **Container runtime architecture matters**: Understanding the separation between metadata and content is crucial for accurate benchmarking

2. **Read the CLI source code**: The `ctr --sync` flag led us to the `images.SynchronousDelete()` solution

3. **Verify assumptions with data**: The dramatic drop from 48s to 170ms was the smoking gun that revealed the caching issue

4. **Test with realistic workloads**: Small images (8MB) wouldn't have revealed the issue - needed multi-GB images to see clear evidence

5. **Containerd's design is deliberate**: Content sharing across namespaces is a feature (saves disk space), not a bug - we just needed to work with it correctly

## References

- [containerd Garbage Collection Documentation](https://github.com/containerd/containerd/blob/main/docs/garbage-collection.md)
- [ctr CLI Implementation](https://github.com/containerd/containerd/blob/main/cmd/ctr/commands/images/images.go)
- [images.SynchronousDelete() API](https://pkg.go.dev/github.com/containerd/containerd/images#SynchronousDelete)
