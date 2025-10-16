# Bug Fix: Namespace Support for Pull Operations

**Date**: 2025-10-16
**Type**: Bug
**Status**: Fixed
**Related**: Integration tests implementation

## Summary

Fixed critical bug where `PullImage` operations couldn't specify a namespace, causing tests to fail. Enhanced `NewTrace()` to accept optional namespace parameter, allowing operations to work in custom namespaces like `benchmark-test`.

## Problem Statement

### Initial Symptom
Integration tests were failing with "image not found" errors:
```
create_test.go:64: Failed to create container: failed to get image: image "localhost:5000/alpine:test": not found
pull_test.go:55: Image localhost:5000/alpine:test does not exist in containerd: image "localhost:5000/alpine:test": not found
```

### Root Cause Analysis

1. **Tests use custom namespace**: Tests defined `testNamespace = "benchmark-test"`
2. **Image existed in wrong namespace**: Manual `ctr` commands pulled image to `default` namespace
3. **Framework limitation**: `NewTrace()` hardcoded namespace to `"default"`:
   ```go
   // client.go:55
   return &TraceContext{
       ID:        traceID,
       logger:    bc.logger,
       client:    bc.client,
       namespace: "default", // ❌ Always default!
   }
   ```
4. **No way to override**: `PullImage()` had no mechanism to specify namespace

### Why This Matters

The framework is designed for programmatic benchmarking, but without namespace support:
- Can't isolate test artifacts from production workloads
- Tests interfere with each other
- Can't run parallel tests in different namespaces
- Defeats the purpose of having a programmatic framework

## Solution Implemented

### Enhancement: Optional Namespace Parameter

Modified `NewTrace()` to accept optional namespace as variadic parameter:

**File**: `pkg/benchmark/client.go`

```go
// Before (broken)
func (bc *BenchmarkClient) NewTrace(traceID string) *TraceContext {
    if traceID == "" {
        traceID = generateTraceID()
    }

    return &TraceContext{
        ID:        traceID,
        logger:    bc.logger,
        client:    bc.client,
        namespace: "default", // ❌ Hardcoded
    }
}

// After (fixed)
func (bc *BenchmarkClient) NewTrace(traceID string, namespace ...string) *TraceContext {
    if traceID == "" {
        traceID = generateTraceID()
    }

    ns := "default"
    if len(namespace) > 0 && namespace[0] != "" {
        ns = namespace[0]
    }

    return &TraceContext{
        ID:        traceID,
        logger:    bc.logger,
        client:    bc.client,
        namespace: ns, // ✅ Configurable
    }
}
```

### API Changes

**Backward Compatible**: Existing code continues to work
```go
// Still works - uses "default" namespace
trace := client.NewTrace("my-trace")

// New - specify custom namespace
trace := client.NewTrace("my-trace", "benchmark-test")
```

### Test Updates

Updated all 14 test functions to pass namespace:

**pull_test.go** (4 tests):
```go
trace := client.NewTrace("test-pull-image", testNamespace)
trace := client.NewTrace("test-pull-first", testNamespace)
trace := client.NewTrace("test-pull-second", testNamespace)
trace := client.NewTrace("test-pull-snapshotter", testNamespace)
trace := client.NewTrace("test-pull-invalid", testNamespace)
```

**create_test.go** (5 tests):
```go
trace := client.NewTrace("test-create-with-options", testNamespace)
trace := client.NewTrace("test-create-stargz", testNamespace)
trace := client.NewTrace("test-create-gpu", testNamespace)
trace := client.NewTrace("test-create-missing-image", testNamespace)
trace := client.NewTrace("test-create-unpulled", testNamespace)
```

**lifecycle_test.go** (5 tests):
```go
trace := client.NewTrace("test-lifecycle-complete", testNamespace)
trace := client.NewTrace("test-lifecycle-trace-123", testNamespace)
trace := client.NewTrace("test-stop-timeout", testNamespace)
trace := client.NewTrace(traceID, testNamespace) // in loop
trace := client.NewTrace("test-multiple-cleanup", testNamespace)
```

## Verification

### Build Status
```bash
$ go build ./pkg/benchmark
✅ Success - no errors

$ go test -c ./tests/integration/
✅ Success - compiles
```

### Test Results

**PullImage Tests**: ✅ 4/4 PASS
```
=== RUN   TestPullImage
--- PASS: TestPullImage (0.04s)
=== RUN   TestPullImage_AlreadyExists
    pull_test.go:142: First pull: 32ms, Second pull: 37ms
--- PASS: TestPullImage_AlreadyExists (0.08s)
=== RUN   TestPullImage_WithSnapshotter
--- PASS: TestPullImage_WithSnapshotter (0.04s)
=== RUN   TestPullImage_InvalidImage
--- PASS: TestPullImage_InvalidImage (0.01s)
```

**Before Fix**: All 4 failed with "image not found"
**After Fix**: All 4 pass successfully

## Key Learnings

### 1. User Insight Was Correct
User asked: "Isn't there a programmatic way using our framework to pull images into the namespace?"

This question revealed the bug - we were bypassing the framework with manual `ctr` commands because the framework couldn't handle namespaces properly.

### 2. Programmatic > Manual
The entire point of the framework is to avoid manual operations. The bug forced us to use manual `ctr` commands, which:
- Defeats the framework's purpose
- Doesn't test the actual framework behavior
- Creates dependencies on external tools

### 3. Variadic Parameters for Optional Config
Using `...string` for optional namespace maintains backward compatibility:
```go
func NewTrace(traceID string, namespace ...string)
```

Benefits:
- Existing code works unchanged
- No breaking changes
- Clean API (no `nil` or empty string checks at call site)

### 4. Test Isolation Requires Namespace Support
Integration tests MUST use separate namespaces:
- `benchmark-test` for tests
- `default` for production/manual work
- Prevents interference and cleanup issues

## Impact

### What Was Fixed
- ✅ Framework can now operate in any namespace
- ✅ All PullImage tests pass
- ✅ Tests properly isolated in `benchmark-test` namespace
- ✅ Backward compatible API (no breaking changes)

### What Remains
Container creation tests still fail with mount permission errors (separate issue - see `2025-10-16-006-bug-mount-permission-container-operations.md`)

## Files Modified

1. **pkg/benchmark/client.go** (lines 47-63)
   - Enhanced `NewTrace()` signature
   - Added optional namespace parameter
   - Default to "default" if not specified

2. **tests/integration/pull_test.go** (5 locations)
   - Updated all NewTrace() calls to pass testNamespace

3. **tests/integration/create_test.go** (5 locations)
   - Updated all NewTrace() calls to pass testNamespace

4. **tests/integration/lifecycle_test.go** (5 locations)
   - Updated all NewTrace() calls to pass testNamespace

## Usage Examples

### Basic Usage (Default Namespace)
```go
client, _ := benchmark.NewClient("/run/containerd/containerd.sock", "bench.jsonl")
trace := client.NewTrace("my-benchmark")
// Uses "default" namespace
```

### Custom Namespace
```go
client, _ := benchmark.NewClient("/run/containerd/containerd.sock", "bench.jsonl")
trace := client.NewTrace("my-benchmark", "my-namespace")
// Uses "my-namespace" namespace
```

### Test Pattern
```go
const testNamespace = "benchmark-test"

func TestSomething(t *testing.T) {
    client, _ := benchmark.NewClient(socketPath, logPath)
    trace := client.NewTrace("test-id", testNamespace)

    // All operations use testNamespace
    trace.PullImage(ctx, "image:tag", "")
    trace.CreateContainer(ctx, benchmark.WithImage("image:tag"))
}
```

## Verification Commands

```bash
# Check framework compiles
go build ./pkg/benchmark

# Run pull tests (should all pass)
go test ./tests/integration/... -v -run TestPullImage

# Check namespace is used correctly
ctr -n benchmark-test images ls  # Should show test images
ctr -n default images ls         # Should NOT show test images
```

## Prevention

To prevent similar issues in future:

1. **Design Principle**: All operations should support namespace configuration
2. **Test First**: Write tests with custom namespace before implementation
3. **API Review**: Check if common containerd patterns (namespace, snapshotter, etc.) are supported
4. **Documentation**: Document namespace behavior in README

## Related Issues

- **Next**: Mount permission issue (2025-10-16-006-bug-mount-permission-container-operations.md)
- **Previous**: Integration tests implementation (2025-10-16-002-feature-integration-tests-implementation.md)

## Status

✅ **FIXED** - All PullImage operations now work correctly with custom namespaces
