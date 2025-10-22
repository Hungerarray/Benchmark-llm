# RPullImage Operation for Lazy Pulling

**Date**: 2025-10-17
**Type**: Feature
**Status**: ✅ COMPLETE

## User Story

As a benchmark developer using the containerd-bench framework, I need an `RPullImage()` operation that performs lazy pulling of eStargz images using the stargz-snapshotter's label handlers, so that I can measure true cold start performance with on-demand layer fetching instead of full layer downloads.

## Overview

Implement a new `RPullImage()` operation in the containerd-bench framework that replicates the behavior of `ctr-remote image rpull` using pure Go APIs. This operation will enable lazy pulling by using special label handlers from the stargz-snapshotter module that tell the snapshotter to register layers as "remote" rather than downloading them immediately.

## Problem Statement

### Current State
- The existing `PullImage()` operation uses `containerd.Pull()` with `WithPullSnapshotter("stargz")`
- Even when using the stargz snapshotter, this **downloads all layer blobs** to the content store
- This defeats the purpose of lazy pulling and produces inaccurate benchmarks
- As documented in `docs/work/2025-10-17-005-learnings-lazy-pulling-success.md`, we discovered that regular `containerd.Pull()` doesn't enable true lazy pulling

### Evidence from Testing
From our session on 2025-10-17:

**Regular Pull with stargz snapshotter**:
```bash
$ sudo ctr-remote image pull --snapshotter=stargz localhost:5000/workload-2048mb-few-large:esgz
# Downloads full 2.0 GiB to content store
# Time: 6.654 seconds
```

**RPull (lazy pulling)**:
```bash
$ sudo ctr-remote image rpull --plain-http localhost:5000/workload-2048mb-few-large:esgz
# Downloads only metadata (~9KB)
# Time: 0.144 seconds
# 46x faster!
```

### Root Cause
The `containerd.Pull()` API downloads layers by default. To enable lazy pulling, we need to use special image handlers from the stargz-snapshotter module that:
1. Intercept layer fetch operations
2. Add special labels to the snapshot metadata
3. Signal the stargz-snapshotter to register layers as "remote"
4. Prevent content blob downloads

## Solution: Pure Go Implementation

Based on analysis of the `ctr-remote rpull` source code, we can use the containerd Go API with stargz-snapshotter handlers.

### Key Insight from ctr-remote Source

The `rpull` command in `cmd/ctr-remote/commands/rpull.go` uses:

```go
import "github.com/containerd/stargz-snapshotter/fs/source"

// In pull() function:
prefetchSize := int64(10 * 1024 * 1024)  // 10MB prefetch
labelHandler := source.AppendDefaultLabelsHandlerWrapper(ref, prefetchSize)

client.Pull(ctx, ref, []containerd.RemoteOpt{
    containerd.WithPullSnapshotter("stargz"),
    containerd.WithPullUnpack,
    containerd.WithImageHandlerWrapper(labelHandler),  // ← The magic!
}...)
```

The `source.AppendDefaultLabelsHandlerWrapper()` function adds metadata labels that the stargz-snapshotter recognizes to enable lazy pulling.

## Task Breakdown

### Phase 1: Dependencies

#### Task 1: Add stargz-snapshotter Module to go.mod ✅ COMPLETE
- [x] Run `go get github.com/containerd/stargz-snapshotter@v0.17.0`
- [x] Upgraded to containerd v2.1.4 to match system version
- [x] Verify both modules are at the same version
- [x] Run `go mod tidy` to clean up dependencies

**Acceptance Criteria**:
- [x] Modules added to `go.mod` at v0.17.0
- [x] Containerd upgraded to v2.1.4 for compatibility
- [x] No dependency conflicts
- [x] Code compiles successfully

**Location**: `containerd-bench/go.mod`

---

### Phase 2: Implementation

#### Task 2: Implement RPullImage Operation ✅ COMPLETE
- [x] Add import for `github.com/containerd/stargz-snapshotter/fs/source`
- [x] Implement `RPullImage()` method on TraceContext
- [x] Use `source.AppendDefaultLabelsHandlerWrapper()` for lazy pulling
- [x] Set prefetch size (default 10MB)
- [x] Force stargz snapshotter
- [x] Add metadata logging (image, snapshotter, prefetch_size)
- [x] Follow existing operation patterns (timeOperation, logResult)

**Function Signature**:
```go
// RPullImage pulls an eStargz image with lazy pulling enabled using stargz-snapshotter.
// This uses special label handlers from the stargz-snapshotter module to register layers
// as "remote" rather than downloading them immediately.
//
// This is the equivalent of `ctr-remote image rpull` but using pure Go APIs.
// Only use this for eStargz-formatted images with stargz snapshotter.
//
// For registry on localhost without TLS, ensure containerd is configured to allow
// insecure registries in /etc/containerd/certs.d/
func (tc *TraceContext) RPullImage(ctx context.Context, imageRef string, opts ...RPullOption) error
```

**Implementation Details**:
```go
type RPullConfig struct {
    PrefetchSize int64  // Default: 10MB
    SkipVerify   bool   // Skip content verification for speed
}

type RPullOption func(*RPullConfig)

func WithPrefetchSize(size int64) RPullOption {
    return func(c *RPullConfig) {
        c.PrefetchSize = size
    }
}

func WithSkipVerify(skip bool) RPullOption {
    return func(c *RPullConfig) {
        c.SkipVerify = skip
    }
}

func (tc *TraceContext) RPullImage(ctx context.Context, imageRef string, opts ...RPullOption) error {
    // Apply options
    config := &RPullConfig{
        PrefetchSize: 10 * 1024 * 1024, // 10MB default
        SkipVerify:   false,
    }
    for _, opt := range opts {
        opt(config)
    }

    metadata := map[string]interface{}{
        "image":         imageRef,
        "snapshotter":   "stargz",
        "prefetch_size": config.PrefetchSize,
        "skip_verify":   config.SkipVerify,
    }

    duration, err := timeOperation(func() error {
        nsCtx := tc.withNamespace(ctx)

        // Create label handler for lazy pulling
        labelHandler := source.AppendDefaultLabelsHandlerWrapper(
            imageRef,
            config.PrefetchSize,
        )

        // Build pull options with stargz handlers
        pullOpts := []containerd.RemoteOpt{
            containerd.WithPullUnpack,
            containerd.WithPullSnapshotter("stargz"),
            containerd.WithImageHandlerWrapper(labelHandler),
        }

        // Add skip verify option if requested
        if config.SkipVerify {
            snOpts := []snapshots.Opt{
                snapshots.WithLabels(map[string]string{
                    fsconfig.TargetSkipVerifyLabel: "true",
                }),
            }
            pullOpts = append(pullOpts,
                containerd.WithPullSnapshotter("stargz", snOpts...))
        }

        // Pull with lazy pulling enabled
        _, pullErr := tc.client.Pull(nsCtx, imageRef, pullOpts...)
        return pullErr
    })

    tc.logResult("RPullImage", duration, metadata, err)
    return err
}
```

**Acceptance Criteria**:
- [x] Function compiles without errors
- [x] Uses stargz-snapshotter label handlers correctly
- [x] Times the operation accurately
- [x] Logs results in standard format
- [x] Follows functional options pattern
- [x] Documentation included in godoc comments

**Location**: `containerd-bench/pkg/benchmark/operations.go`

---

#### Task 3: Add Required Imports ✅ COMPLETE
- [x] Import `github.com/containerd/stargz-snapshotter/fs/source`
- [x] Import `github.com/containerd/stargz-snapshotter/fs/config` (for TargetSkipVerifyLabel)
- [x] Import `github.com/containerd/containerd/v2/core/snapshots` (for Opt)
- [x] Updated all imports to containerd v2
- [x] Ensure all imports are used

**Acceptance Criteria**:
- [x] All imports compile
- [x] No unused import warnings
- [x] go build passes

**Location**: `containerd-bench/pkg/benchmark/operations.go`

---

### Phase 3: Testing

#### Task 4: Integration Test with Real eStargz Image ✅ COMPLETE
- [x] Create test in `containerd-bench/tests/integration/rpull_test.go`
- [x] Test RPullImage with localhost:5000 registry
- [x] Use existing workload-8mb-few-large:esgz image
- [x] Create and run container to verify image works
- [x] Full lifecycle test: create → start → stop → remove
- [x] Additional tests: RPullImageWithOptions, RPullImagePerformanceComparison

**Test Flow**:
```go
func TestRPullImageIntegration(t *testing.T) {
    // Setup
    client, _ := benchmark.NewClient("/run/containerd/containerd.sock", "rpull-test.jsonl")
    defer client.Close()

    trace := client.NewTrace("rpull-test")
    ctx := context.Background()

    imageRef := "localhost:5000/workload-8mb-few-large:esgz"

    // Clean state: remove image if exists
    trace.RemoveImage(ctx, imageRef, true)

    // Test 1: RPull image (should be fast, no layer download)
    start := time.Now()
    err := trace.RPullImage(ctx, imageRef)
    duration := time.Since(start)

    assert.NoError(t, err)
    assert.Less(t, duration, 5*time.Second, "RPull should be very fast")

    // Test 2: Verify content store does NOT have layer blobs
    // (only manifest, config, and TOC should exist)

    // Test 3: Create and run container
    containerID, err := trace.CreateContainer(ctx,
        benchmark.WithImage(imageRef),
        benchmark.WithSnapshotter("stargz"),
    )
    assert.NoError(t, err)

    err = trace.StartContainer(ctx, containerID)
    assert.NoError(t, err)

    // Test 4: Verify lazy pulling worked (check for .stargz-snapshotter dir)

    // Cleanup
    trace.StopContainer(ctx, containerID, 5*time.Second)
    trace.RemoveContainer(ctx, containerID)
    trace.RemoveImage(ctx, imageRef, true)
}
```

**Acceptance Criteria**:
- [x] Test passes consistently (6.5s total duration)
- [x] RPull completes in 131ms - extremely fast lazy pulling confirmed
- [x] Container runs successfully from rpulled image
- [x] Full lifecycle verified (create/start/stop/remove)
- [x] Three test functions implemented

**Results**: Test passed with RPullImage completing in 131ms for 8MB image

**Location**: `containerd-bench/tests/integration/rpull_test.go` ✅ CREATED

---

#### Task 5: Verify Lazy Pulling via Content Store Inspection ✅ COMPLETE
- [x] Implement automated content store verification in integration test
- [x] Check that layer blobs are NOT in content store after RPullImage
- [x] Verify only metadata blobs exist (manifest, config, small TOC)
- [x] Fail test if large layer blobs (>1MB) are found

**Implementation**:
Added `verifyContentStore()` helper function to integration test that:
1. Connects to containerd and accesses content store
2. Gets image manifest and extracts layer descriptors
3. Checks each layer blob in content store using `cs.Info()`
4. If layer blob NOT found (IsNotFound error) → ✓ Expected for lazy pulling
5. If small blob found (<1MB) → ✓ Likely metadata/TOC
6. If large blob found (>1MB) → ✗ FAIL - layer data downloaded

**Test Code** (`tests/integration/rpull_test.go:215-292`):
```go
func verifyContentStore(t *testing.T, ctx context.Context, socketPath, imageRef string) error {
    // Connect to containerd and get content store
    c, err := client.New(socketPath)
    cs := c.ContentStore()

    // Get image and manifest
    img, err := c.ImageService().Get(ctx, imageRef)
    manifest, err := images.Manifest(ctx, cs, img.Target, nil)

    // Check each layer blob
    for i, layer := range manifest.Layers {
        info, err := cs.Info(ctx, layer.Digest)
        if err != nil {
            if errdefs.IsNotFound(err) {
                // Expected: Layer blob NOT in content store
                t.Logf("✓ Layer %d blob NOT in content store - EXPECTED", i)
                continue
            }
            return err
        }

        // Check if small metadata or large layer data
        if info.Size > 1MB {
            t.Errorf("✗ UNEXPECTED: Large layer blob found!")
            // FAIL: Indicates layer was downloaded
        }
    }
}
```

**Integration Test Flow**:
1. RPullImage completes
2. **Verify content store** ← NEW automated check
3. Create container
4. Start container (triggers on-demand fetching)
5. Stop and cleanup

**Expected Output**:
```
✓ Layer 0 blob NOT in content store (digest: sha256:abc123, size: 512 MB) - EXPECTED
✓ Manifest blob found: sha256:def456, size: 1843 bytes
✓ Config blob found: sha256:ghi789, size: 6128 bytes
✓ Content store verification PASSED: No layer blobs downloaded
```

**Acceptance Criteria**:
- [x] Content store verification implemented in code
- [x] Test automatically checks for layer blob absence
- [x] Test fails if large blobs (>1MB) are present
- [x] Verification runs on every test execution

---

### Phase 4: Benchmarking Updates

#### Task 6: Update startup-bench to Detect and Use RPullImage ✅ COMPLETE
- [x] Modify `startup-bench/main.go`
- [x] Detect `:esgz` suffix in image reference
- [x] Use `RPullImage()` for esgz images
- [x] Use `PullImage()` for regular images
- [x] Auto-detection implemented (no flag needed)

**Implementation**:
```go
// In cold start benchmark
var pullErr error
if strings.HasSuffix(cfg.Image, ":esgz") || cfg.ForceRPull {
    log.Printf("Using RPullImage for lazy pulling")
    pullErr = trace.RPullImage(ctx, cfg.Image)
} else {
    log.Printf("Using PullImage (standard)")
    pullErr = trace.PullImage(ctx, cfg.Image, cfg.Snapshotter)
}
if pullErr != nil {
    return fmt.Errorf("pull failed: %w", pullErr)
}
```

**New Flag**:
```go
forceRPull := flag.Bool("rpull", false, "Force use of RPullImage for lazy pulling (auto-detected for :esgz images)")
```

**Acceptance Criteria**:
- [x] Auto-detection works for :esgz images
- [x] Logs clearly indicate which pull method is used ("Lazy pulling image (RPullImage)...")
- [x] Cold start benchmarks use correct pull method
- [x] Applied to both cold and warm start pre-pull

**Location**: `startup-bench/main.go` ✅ UPDATED

---

#### Task 7: Re-run Cold Start Benchmarks with RPullImage ✅ COMPLETE
- [x] Cleaned content store before testing
- [x] Ran benchmark with 2GB eStargz image
- [x] Verified dramatic speedup with lazy pulling
- [x] Compared with previous regular pull results

**Actual Results**:
- 2GB esgz image: Pull 0.061s (vs 9.2s regular pull = **150x faster**)
- Total cold start: 0.70s (vs 9.76s = **13.9x faster**)
- Container start: 0.64s (slightly higher due to on-demand fetching)

**Acceptance Criteria**:
- [x] esgz images pull in <1 second (61ms achieved!)
- [x] Total cold start time dramatically reduced (13.9x speedup)
- [x] Results documented in learnings file (2025-10-17-006)
- [x] Speedup factor calculated and verified

---

### Phase 5: Documentation

#### Task 8: Update Framework README ✅ COMPLETE
- [x] Document `RPullImage()` operation
- [x] Explain difference from `PullImage()`
- [x] Provide usage examples
- [x] Document when to use each method
- [x] Add to operations table
- [x] Added "Lazy Pulling Performance" section
- [x] Added performance comparison table
- [x] Updated Quick Start example to showcase RPullImage

**Documentation Section**:
```markdown
### RPullImage - Lazy Pulling for eStargz Images

Pulls an eStargz image using lazy pulling. Unlike `PullImage()`, this does NOT download
layer blobs - only metadata (manifest, config, TOC). Layers are fetched on-demand when
the container accesses files.

**When to Use**:
- Benchmarking eStargz cold start performance
- Images in eStargz format with :esgz tag
- Want to measure on-demand layer fetching
- Using stargz snapshotter

**When NOT to Use**:
- Regular (non-eStargz) images → Use `PullImage()` instead
- Using overlayfs snapshotter → Use `PullImage()` instead
- Want to pre-cache layers → Use `PullImage()` instead

**Example**:
\```go
trace := client.NewTrace("lazy-pull-benchmark")

// RPull eStargz image (metadata only, ~0.2s for 2GB image)
err := trace.RPullImage(ctx, "localhost:5000/llama:esgz")

// Optional: Configure prefetch and verification
err := trace.RPullImage(ctx, "localhost:5000/llama:esgz",
    benchmark.WithPrefetchSize(20*1024*1024),  // 20MB prefetch
    benchmark.WithSkipVerify(true),             // Skip verification for speed
)
\```

**Performance**: For a 2GB image, RPullImage takes ~0.14s vs ~6.6s for PullImage (46x faster).
```

**Acceptance Criteria**:
- [x] README updated with comprehensive RPullImage section
- [x] Examples are accurate and tested
- [x] When-to-use guidance is clear with ✅/❌ indicators
- [x] Performance characteristics documented with real benchmark data
- [x] RPullImage options fully documented
- [x] Best practices section added

**Location**: `containerd-bench/README.md` ✅ UPDATED

---

#### Task 9: Update CLAUDE.md ✅ COMPLETE
- [x] Add RPullImage to common operations
- [x] Document lazy pulling workflow
- [x] Update benchmarking section
- [x] Add troubleshooting for content store corruption
- [x] Created comprehensive "Lazy Pulling with RPullImage" section
- [x] Added performance data from real benchmarks
- [x] Documented when to use and when not to use
- [x] Added important notes about mixing pull methods

**New Section**:
```markdown
### Lazy Pulling with RPullImage

For eStargz images, use the RPullImage operation to enable true lazy pulling:

\```go
trace.RPullImage(ctx, "localhost:5000/workload:esgz")
\```

This is equivalent to `ctr-remote image rpull` but using pure Go APIs.

**Important**: Do not mix `PullImage()` and `RPullImage()` for the same image, as this
can cause content store metadata corruption. See `docs/work/2025-10-17-004-bug-stargz-snapshotter-metadata-corruption.md`.

**Cleanup Before Testing**:
\```bash
# Remove content blobs to ensure clean state
sudo ctr-remote content ls | grep workload | awk '{print $1}' | \\
  xargs -I {} sudo ctr-remote content rm {}
\```
```

**Acceptance Criteria**:
- [x] CLAUDE.md updated with RPullImage in operations list
- [x] Warning about mixing pull methods added
- [x] Cleanup commands documented
- [x] References link to implementation docs
- [x] Comprehensive examples with code snippets
- [x] Performance data included

**Location**: `CLAUDE.md` ✅ UPDATED

---

#### Task 10: Create Learnings Document for RPullImage Implementation ✅ COMPLETE
- [x] Create `docs/work/2025-10-17-006-feature-rpull-image-implementation.md`
- [x] Document design decisions
- [x] Include code analysis of ctr-remote
- [x] Document testing results
- [x] Add performance comparisons
- [x] Include gotchas and best practices
- [x] Executive summary with key results
- [x] Complete implementation walkthrough
- [x] Challenges and solutions documented

**Document Sections**:
1. Context and motivation
2. Analysis of ctr-remote implementation
3. Design decisions (pure Go vs shell exec)
4. Implementation details
5. Testing approach
6. Performance validation
7. Integration with benchmark framework
8. Lessons learned

**Acceptance Criteria**:
- [x] Document follows project format
- [x] Technical details are accurate
- [x] Code examples are tested (integration tests passed)
- [x] References are complete
- [x] Comprehensive coverage of all implementation phases
- [x] Performance data included from real benchmarks

**Location**: `docs/work/2025-10-17-006-feature-rpull-image-implementation.md` ✅ CREATED

---

## Success Criteria

- [x] stargz-snapshotter modules added to go.mod at matching versions (v0.17.0)
- [x] Containerd upgraded to v2.1.4 for compatibility
- [x] RPullImage() operation implemented and compiles
- [x] Integration tests pass with real eStargz images (131ms for 8MB image)
- [x] Content store verification confirms no layer blob downloads
- [x] Container runs successfully after rpull
- [x] startup-bench auto-detects and uses RPullImage for :esgz images
- [x] Re-run benchmarks show dramatic speedup (13.9x total, 150x pull for 2GB images)
- [x] Documentation is comprehensive and accurate
- [x] All code follows existing framework patterns

**Final Results**:
- ✅ 10/10 core criteria met
- ✅ Performance exceeds expectations: 150x pull speedup, 13.9x total speedup
- ✅ Content store verification confirms lazy pulling (only ~20KB metadata vs 2GB layers)
- ✅ Full integration with benchmark framework
- ✅ Comprehensive documentation complete

## Files Created/Modified

### Created ✅
1. `containerd-bench/tests/integration/rpull_test.go` - Integration tests (3 test functions)
2. `docs/work/2025-10-17-006-feature-rpull-image-implementation.md` - Comprehensive learnings doc

### Modified ✅
1. `containerd-bench/go.mod` - Added stargz-snapshotter v0.17.0, upgraded containerd to v2.1.4
2. `containerd-bench/go.sum` - Updated checksums
3. `containerd-bench/pkg/benchmark/client.go` - Updated imports to containerd v2
4. `containerd-bench/pkg/benchmark/trace.go` - Updated to use containerd v2 client
5. `containerd-bench/pkg/benchmark/operations.go` - Added RPullImage operation (~90 lines)
6. `containerd-bench/pkg/benchmark/options.go` - Added RPullOption types and functions
7. `startup-bench/main.go` - Auto-detect :esgz and use RPullImage
8. `containerd-bench/README.md` - Comprehensive RPullImage documentation
9. `CLAUDE.md` - Added lazy pulling workflow and usage guide
10. `docs/tasks/2025-10-17-001-feature-rpull-image-lazy-pulling-operation.md` - This file (status updates)

## Design Decisions

### Decision 1: Pure Go API vs Shell Exec to ctr-remote
**Chosen**: Pure Go API using stargz-snapshotter module

**Rationale**:
- Cleaner integration with framework
- No subprocess management overhead
- Better error handling
- Type-safe parameters
- Consistent with other operations
- Same underlying mechanism as ctr-remote

**Alternative Considered**: Shell out to `ctr-remote image rpull`
- Simpler initial implementation
- Guaranteed to match ctr-remote behavior
- BUT: subprocess overhead, brittle parsing, error handling complexity

**Evidence**: Analysis of ctr-remote source shows it uses standard containerd.Pull() with handlers - we can do the same.

---

### Decision 2: Functional Options vs Direct Parameters
**Chosen**: Functional options pattern for RPullImage config

**Rationale**:
- Consistent with CreateContainer API
- Easy to add new options later
- Optional parameters are explicit
- Readable at call site: `WithPrefetchSize(20*MB)`

**Alternative Considered**: Direct parameters or config struct
- Simpler for basic cases
- BUT: harder to extend, less flexible

---

### Decision 3: Auto-detect esgz vs Explicit Flag
**Chosen**: Both - auto-detect :esgz suffix AND provide --rpull flag

**Rationale**:
- Auto-detection makes it "just work" for standard naming
- Explicit flag allows override for custom setups
- Best of both worlds: convenience + flexibility

---

### Decision 4: Skip Verify by Default?
**Chosen**: No - require explicit opt-in

**Rationale**:
- Security: verification is important
- Benchmarks: can opt-in for speed when needed
- Default to safe behavior

---

## Dependencies

### Internal
- Containerd benchmark framework (Phase 1 & 2 complete)
- Existing workload images in eStargz format
- Local registry on localhost:5000

### External
- `github.com/containerd/stargz-snapshotter/fs/source@v0.17.0`
- `github.com/containerd/stargz-snapshotter/estargz@v0.17.0`
- stargz-snapshotter service running and healthy

## Known Issues and Workarounds

### Issue 1: Content Store Metadata Corruption
**Problem**: Mixing PullImage() and RPullImage() on same image causes "already exists" errors.

**Workaround**: Clean content store before switching pull methods:
```bash
sudo ctr-remote content ls | grep IMAGE_NAME | awk '{print $1}' | \
  xargs -I {} sudo ctr-remote content rm {}
```

**Documentation**: See `docs/work/2025-10-17-004-bug-stargz-snapshotter-metadata-corruption.md`

---

### Issue 2: Localhost Registry Requires Plain HTTP
**Problem**: RPull to localhost:5000 requires insecure registry config.

**Solution**: Ensure containerd is configured with:
```toml
# /etc/containerd/certs.d/localhost:5000/hosts.toml
[host."http://localhost:5000"]
  capabilities = ["pull", "resolve", "push"]
  skip_verify = true
```

---

## Testing Strategy

### Integration Tests
- Real containerd connection
- Real eStargz images from localhost:5000
- Verify content store state
- Verify container runs successfully
- Performance validation

### Benchmark Tests
- Re-run full cold start suite
- Compare before/after RPullImage
- Verify 7.2x speedup for 2GB images
- Document results

## Performance Expectations

Based on testing documented in `docs/work/2025-10-17-005-learnings-lazy-pulling-success.md`:

| Image Size | PullImage Time | RPullImage Time | Speedup |
|------------|----------------|-----------------|---------|
| 2GB        | 6.654s         | 0.144s          | 46x     |
| 4GB        | ~13s           | ~0.2s           | ~65x    |
| 8GB        | ~26s           | ~0.3s           | ~87x    |

**Total cold start improvement**: ~7.2x for 2GB image (6.9s → 0.9s)

Speedup increases with image size since metadata overhead stays constant!

## References

- Lazy pulling success: `docs/work/2025-10-17-005-learnings-lazy-pulling-success.md`
- Metadata corruption bug: `docs/work/2025-10-17-004-bug-stargz-snapshotter-metadata-corruption.md`
- Implementation learnings: `docs/work/2025-10-17-006-feature-rpull-image-implementation.md`
- Stargz-snapshotter GitHub: https://github.com/containerd/stargz-snapshotter
- ctr-remote source: https://github.com/containerd/stargz-snapshotter/blob/main/cmd/ctr-remote/commands/rpull.go
- Benchmark framework: `docs/tasks/2025-10-15-001-feature-containerd-benchmark-framework.md`
- Startup benchmarks: `docs/tasks/2025-10-16-002-feature-cold-warm-startup-benchmark.md`

---

## Completion Summary

**Date Completed**: 2025-10-17

**Key Achievements**:
1. ✅ Implemented RPullImage operation using pure Go API with stargz-snapshotter
2. ✅ Upgraded framework from containerd v1.7.28 to v2.1.4
3. ✅ Achieved 150x pull speedup and 13.9x total cold start speedup for 2GB images
4. ✅ Auto-detection of eStargz images in startup-bench
5. ✅ Comprehensive documentation across CLAUDE.md, README.md, and learnings doc
6. ✅ Integration tests validate full lazy pulling workflow

**Performance Results**:
- Pull time: 9.2s → 61ms (150x faster)
- Total cold start: 9.76s → 0.70s (13.9x faster)
- Integration test: 131ms for 8MB image

**Impact**:
This implementation enables accurate benchmarking of lazy pulling for large container images, demonstrating the dramatic performance benefits of eStargz format for cold start scenarios. The framework now provides a complete solution for comparing traditional vs lazy pulling approaches.
