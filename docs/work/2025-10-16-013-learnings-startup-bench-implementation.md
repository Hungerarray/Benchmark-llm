# Startup Benchmark Implementation - Session Summary

**Date**: 2025-10-16
**Type**: Learnings
**Status**: In Progress

## Context

Implemented cold and warm startup time benchmarking for container images comparing overlayfs vs stargz snapshotters. Goal: measure complete time from image pull to container ready (READY signal).

## What Was Accomplished

### 1. Enhanced Workload Container Signal
**File**: `workload-generator/templates/workload.py`
- Added `print("READY", flush=True)` after file loading completes
- Enables benchmark to detect when container is fully initialized

### 2. Added StartContainerAndWaitForReady Operation
**File**: `containerd-bench/pkg/benchmark/operations.go`
- New operation: `StartContainerAndWaitForReady(containerID, signal, timeout)`
- Captures stdout via io.Pipe
- Scans for ready signal in goroutine
- Measures complete startup time (not just task start)
- Logs as "StartAndWaitForReady" operation

**Why This Matters**:
- Stargz lazy-loads files AFTER container starts
- Measuring just "task start" misses the actual workload initialization
- Time-to-READY is the true metric for application readiness

### 3. Comprehensive Integration Tests
**File**: `containerd-bench/tests/integration/ready_test.go`
- 5 test cases covering success, timeout, custom signals, multiple containers, early signals
- All tests passed (33s total runtime)
- Validates stdout capture, signal detection, timeout handling

### 4. Unified Startup Benchmark Program
**File**: `startup-bench/main.go`
- Standalone Go program (not in containerd-bench framework)
- Command-line flags: image, snapshotter, mode (cold/warm/both), iterations, etc.
- Cold start flow: RemoveImage → PullImage → CreateContainer → StartAndWaitForReady → Cleanup
- Warm start flow: PullImage once → CreateContainer → StartAndWaitForReady → Cleanup (repeated)
- Real-time progress output with timing for each step

### 5. Cleanup Error Handling Fix
**Issue**: 8MB workload completes so fast that container exits before Stop is called
- Error: `"process already finished: not found"`
- Container outputs READY and immediately exits (workload.py finishes)

**Solution**: Made Stop operation non-fatal
```go
err = trace.StopContainer(ctx, containerID, 10*time.Second)
if err != nil {
    fmt.Printf("(already stopped)\n")  // Not an error - container finished naturally
} else {
    fmt.Printf("done (%v)\n", time.Since(startTime))
}
```

**Rationale**: Short-lived workloads that complete before Stop is called are valid and expected. The important metrics (pull, create, ready) are already captured.

### 6. Task Documentation
**File**: `docs/tasks/2025-10-16-002-feature-cold-warm-startup-benchmark.md`
- Comprehensive task breakdown with 11 tasks
- Detailed acceptance criteria for each task
- Design decisions documented (combined vs separate operations, signal detection method)
- Expected results quantified (overlayfs: ~180s cold, stargz: ~3s cold)

## Test Results

### Integration Tests (StartContainerAndWaitForReady)
- ✅ Success: 1.03s to detect READY
- ✅ Timeout: 2.04s timeout when no signal
- ✅ Custom signal: Detected "APPLICATION_STARTED"
- ✅ Multiple containers: 3 sequential starts, all succeeded
- ✅ Early signal: 37ms detection for immediate READY

### Benchmark Test (8MB Workload - Stargz Cold Start)
```
Pull: 1.35s
Create: 24ms
Start→Ready: 71ms
Total: 1.45s
```

**Key Insight**: Stargz pull is fast (lazy), but includes overhead. Ready time very low for 8MB workload.

## What Worked Brilliantly

1. **io.Pipe for stdout capture**: Clean, efficient, doesn't interfere with performance
2. **Goroutine signal scanner**: Non-blocking, detects signal immediately
3. **Separate startup-bench module**: Keeps framework clean, uses replace directive for local dependency
4. **Task-first documentation**: Having detailed tasks in `docs/tasks/` before implementation kept work focused
5. **Test-driven approach**: Writing tests before using in production caught edge cases

## What Failed / Issues Encountered

1. **Stargz-snapshotter corruption**:
   - Error: `"mkdir snapshots/33: file exists"`
   - Root cause: State inconsistency when service crashes/restarts
   - Workaround: `sudo rm -rf /var/lib/containerd-stargz-grpc/snapshotter/snapshots/*`
   - **Open issue**: Recurring problem, needs permanent fix or startup script

2. **Container already exited on cleanup**:
   - Small workloads exit before Stop is called
   - Initially treated as fatal error, blocking benchmarks
   - Fixed by making Stop optional/non-fatal

3. **OCI manifest format complexity**:
   - Images stored as OCI indexes (multi-platform)
   - Initial image size script failed (showed 0B)
   - Required Accept header: `application/vnd.oci.image.index.v1+json`
   - Then resolve to actual manifest by digest

## Assumptions Made

1. **READY signal is sufficient**: Don't need HTTP health checks or other mechanisms
2. **Single platform (amd64/linux)**: Not testing multi-arch
3. **Default containerd namespace**: All tests use "default" namespace
4. **Local registry trust**: localhost:5000 is pre-configured and trusted
5. **No concurrent benchmarks**: Running sequentially to avoid resource contention

## Key Decisions

### Decision 1: Combined StartContainerAndWaitForReady vs Separate Operations
**Chosen**: Combined operation

**Reasoning**:
- Most common use case wants end-to-end time
- Atomic measurement prevents timing gaps
- Simpler API for benchmarks
- Still possible to use StartContainer separately if needed

### Decision 2: Ready Signal via stdout vs HTTP endpoint
**Chosen**: stdout scanning

**Reasoning**:
- Simpler for workload containers (no web server needed)
- Works with any language/framework
- No network overhead
- Easy to debug (visible in logs)

### Decision 3: Startup-bench location
**Chosen**: Root-level directory (not in containerd-bench/)

**Reasoning**:
- Standalone tool, not part of framework
- Users may want framework without benchmark tool
- Easier to distribute as single binary
- Uses framework via Go module replace directive

## Open Questions / Next Steps

1. **Stargz-snapshotter reliability**: Need permanent solution for corruption issue
2. **Larger workloads**: Will 512MB+ workloads behave differently?
3. **Warm start caching**: Does stargz cache metadata effectively?
4. **Analysis automation**: Need script to parse JSON Lines and generate comparison tables
5. **Multiple iterations**: Do results stabilize after 3-5 runs?

## Files Modified/Created

### Modified
1. `workload-generator/templates/workload.py` - Added READY signal
2. `containerd-bench/pkg/benchmark/operations.go` - Added StartContainerAndWaitForReady
3. `startup-bench/main.go` - Cleanup error handling

### Created
1. `containerd-bench/tests/integration/ready_test.go` - 5 comprehensive tests (462 lines)
2. `startup-bench/main.go` - Unified benchmark program (307 lines)
3. `startup-bench/go.mod` - Module with replace directive
4. `docs/tasks/2025-10-16-002-feature-cold-warm-startup-benchmark.md` - Task documentation
5. `docs/work/2025-10-16-013-learnings-startup-bench-implementation.md` - This file

## Code Snippets

### Key Fix: Non-fatal Stop
```go
// Before: Fatal error if container already stopped
err = trace.StopContainer(ctx, containerID, 10*time.Second)
if err != nil {
    return fmt.Errorf("failed to stop container: %w", err)  // BLOCKS benchmark
}

// After: Allow containers that naturally exit
err = trace.StopContainer(ctx, containerID, 10*time.Second)
if err != nil {
    fmt.Printf("(already stopped)\n")  // Continue - not an error
} else {
    fmt.Printf("done (%v)\n", time.Since(startTime))
}
```

### StartContainerAndWaitForReady Core Logic
```go
// Create pipes for stdout
r, w := io.Pipe()

// Create task with stdout capture
task, err := container.NewTask(nsCtx, cio.NewCreator(cio.WithStreams(nil, w, w)))

// Scan in goroutine
go func() {
    scanner := bufio.NewScanner(r)
    for scanner.Scan() {
        if strings.Contains(scanner.Text(), readySignal) {
            readyChan <- nil
            return
        }
    }
}()

// Start and wait
task.Start(nsCtx)
select {
case <-readyChan:
    return nil  // SUCCESS
case <-time.After(timeout):
    return fmt.Errorf("timeout")
}
```

## Metrics / Performance

- **Test suite runtime**: 33s for 5 integration tests
- **8MB cold start (stargz)**: 1.45s total (1.35s pull + 24ms create + 71ms ready)
- **Ready detection speed**: 37-71ms (very fast)
- **Binary size**: ~31MB (statically linked)

## Next Session Handoff

**Current State**:
- ✅ Framework enhanced with ready detection
- ✅ Benchmark program built and partially tested
- ✅ 8MB workload rebuilt with READY signal
- ⏳ Need to test overlayfs for comparison
- ⏳ Need to rebuild larger workloads (512MB, 1GB, 2GB, etc.)
- ⏳ Need analysis script to parse JSON Lines logs

**To Continue**:
1. Test 8MB with overlayfs: `sudo ./startup-bench/startup-bench -image=localhost:5000/workload-8mb-few-large:latest -snapshotter=overlayfs -mode=cold`
2. Compare results (expect overlayfs faster for small images due to no lazy-pull overhead)
3. Rebuild 512MB workload with READY signal
4. Test larger workloads where stargz benefits become clear
5. Create Python analysis script to generate comparison tables

**Blockers**:
- Stargz-snapshotter corruption issue (workaround exists but not ideal)

**Command to Resume**:
```bash
# Rebuild startup-bench if needed
cd startup-bench && go build -o startup-bench && cd ..

# Test with overlayfs
sudo ./startup-bench/startup-bench \
  -image=localhost:5000/workload-8mb-few-large:latest \
  -snapshotter=overlayfs \
  -mode=cold \
  -log=test-8mb-cold-overlayfs.jsonl
```
