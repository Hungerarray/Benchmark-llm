# Containerd Benchmark Framework

**Date**: 2025-10-15
**Type**: Feature
**Status**: ✅ COMPLETE (All Phases + Integration Tests)

## User Story

As a researcher benchmarking LLM container images with different snapshotter configurations, I need a Go framework that programmatically interacts with containerd to run containers and measure timing metrics, so that I can collect accurate performance data for analysis.

## Overview

Create a Go-based framework (`containerd-bench`) that provides a clean API for:
- Managing containerd client connections
- Running container lifecycle operations (pull, create, start, stop, remove)
- Timing each operation individually
- Linking related operations via trace IDs
- Logging timing results in JSON Lines format
- Configuring containers using functional options pattern

The framework will be importable by other benchmark scripts in a monorepo structure.

## Architecture Decisions

### Design Principles
1. **Separation of Concerns**: Go framework handles container operations and timing; Python scripts handle analysis
2. **Traceability**: Each benchmark run gets a trace ID; all operations share it for grouping
3. **Flexibility**: Functional options pattern for container configuration
4. **Observability**: JSON Lines format for easy parsing and analysis

### Project Structure
```
containerd-bench/
├── go.mod
├── go.sum
├── pkg/
│   └── benchmark/
│       ├── client.go          # BenchmarkClient + related types
│       ├── operations.go      # Container operations
│       ├── options.go         # ContainerOptions + option functions
│       ├── trace.go           # Trace context
│       └── logger.go          # Logger + TimingResult type
├── tests/
│   ├── integration/
│   │   ├── lifecycle_test.go
│   │   └── pull_test.go
│   └── INTEGRATION_TEST_SETUP.md
├── examples/
│   └── simple_benchmark.go
└── README.md
```

### Output Format
```json
{"trace_id":"run-123","operation":"PullImage","image":"localhost:5000/llama:esgz","duration_ms":45200,"timestamp":"2025-10-15T10:30:00Z","metadata":{"snapshotter":"stargz"},"status":"success"}
{"trace_id":"run-123","operation":"CreateContainer","container_id":"abc","duration_ms":120,"timestamp":"2025-10-15T10:30:45Z","metadata":{"gpu_enabled":true},"status":"success"}
```

## Task Breakdown

### Phase 1: Foundation

#### Task 1: Project Structure Setup
- [x] Create `containerd-bench/` directory
- [x] Create `pkg/benchmark/` directory
- [x] Create `tests/integration/` directory
- [x] Create `examples/` directory
- [x] Initialize Go module with `go mod init github.com/[username]/benchmark-llm-estargz/containerd-bench`
- [x] Add containerd dependencies to go.mod
  - [x] `github.com/containerd/containerd`
  - [x] `github.com/opencontainers/runtime-spec`
  - [x] `github.com/opencontainers/image-spec`
- [x] Run `go mod tidy`
- [x] Create basic `.gitignore` for Go project

**Acceptance Criteria**:
- [x] Directory structure exists
- [x] `go.mod` is properly initialized with required dependencies
- [x] Project builds without errors

**Status**: ✅ COMPLETE

---

#### Task 2: Implement Logger (logger.go) ✅ COMPLETE
- [x] Define `TimingResult` struct with fields:
  - [x] `TraceID string`
  - [x] `Operation string`
  - [x] `DurationMS int64`
  - [x] `Timestamp time.Time`
  - [x] `Metadata map[string]interface{}`
  - [x] `Status string` (success/error)
  - [x] `Error string` (optional error message)
- [x] Add JSON tags to `TimingResult` fields
- [x] Define `Logger` struct with fields:
  - [x] `writer io.Writer` (for JSON Lines output)
  - [x] `mu sync.Mutex` (for thread-safe writes)
- [x] Implement `NewLogger(outputPath string) (*Logger, error)`
  - [x] Open/create output file
  - [x] Return Logger instance
- [x] Implement `Logger.Log(result TimingResult) error`
  - [x] Marshal TimingResult to JSON
  - [x] Write JSON + newline to writer
  - [x] Flush to ensure immediate write
- [x] Implement `Logger.Close() error`
  - [x] Close underlying file

**Acceptance Criteria**:
- [x] TimingResult marshals to proper JSON format
- [x] Logger writes JSON Lines correctly
- [x] Concurrent writes are safe (mutex protected)
- [x] File is properly closed on cleanup

**Location**: `containerd-bench/pkg/benchmark/logger.go`

---

#### Task 3: Implement Trace Context (trace.go) ✅ COMPLETE
- [x] Define `TraceContext` struct with fields:
  - [x] `ID string` (unique trace identifier)
  - [x] `logger *Logger` (reference to logger)
  - [x] `client *containerd.Client` (reference to containerd client)
  - [x] `namespace string` (containerd namespace)
- [x] Implement `generateTraceID() string`
  - [x] Use UUID or timestamp-based ID generation
  - [x] Ensure uniqueness
- [x] Implement helper function `timeOperation(name string, fn func() error) (time.Duration, error)`
  - [x] Capture start time
  - [x] Execute function
  - [x] Calculate duration
  - [x] Return duration and any error
- [x] Implement `TraceContext.logResult(operation string, duration time.Duration, metadata map[string]interface{}, err error)`
  - [x] Create TimingResult
  - [x] Set trace ID
  - [x] Set timestamp
  - [x] Set status based on error
  - [x] Call logger.Log()

**Acceptance Criteria**:
- [x] Trace IDs are unique
- [x] timeOperation accurately measures duration
- [x] logResult correctly formats and logs timing data
- [x] Errors are properly captured in log

**Location**: `containerd-bench/pkg/benchmark/trace.go`

---

#### Task 4: Implement Options Pattern (options.go) ✅ COMPLETE
- [x] Define `ContainerOptions` struct with fields:
  - [x] `Snapshotter string`
  - [x] `Namespace string`
  - [x] `Command []string`
  - [x] `Env map[string]string`
  - [x] `Labels map[string]string`
  - [x] `GPUEnabled bool`
  - [x] `Image string`
- [x] Define `Option` function type: `type Option func(*ContainerOptions)`
- [x] Implement default options in `NewContainerOptions() *ContainerOptions`
  - [x] Set Namespace to "default"
  - [x] Initialize empty maps
- [x] Implement option functions:
  - [x] `WithSnapshotter(s string) Option`
  - [x] `WithNamespace(ns string) Option`
  - [x] `WithCommand(cmd []string) Option`
  - [x] `WithEnv(env map[string]string) Option`
  - [x] `WithLabels(labels map[string]string) Option`
  - [x] `WithGPU(enabled bool) Option`
  - [x] `WithImage(img string) Option`
- [x] Implement `applyOptions(opts ...Option) *ContainerOptions`
  - [x] Create default options
  - [x] Apply each option in order
  - [x] Return configured options

**Acceptance Criteria**:
- [x] Options can be chained fluently
- [x] Default values are sensible
- [x] Options override defaults correctly
- [x] Multiple options work together

**Location**: `containerd-bench/pkg/benchmark/options.go`

---

#### Task 5: Implement Benchmark Client (client.go) ✅ COMPLETE
- [x] Define `BenchmarkClient` struct with fields:
  - [x] `client *containerd.Client`
  - [x] `logger *Logger`
  - [x] `socketPath string`
- [x] Implement `NewClient(socketPath, logPath string) (*BenchmarkClient, error)`
  - [x] Validate socketPath exists
  - [x] Create containerd client connection
  - [x] Initialize logger with logPath
  - [x] Return BenchmarkClient instance
- [x] Implement `BenchmarkClient.NewTrace(traceID string) *TraceContext`
  - [x] Generate trace ID if empty
  - [x] Create TraceContext with client and logger references
  - [x] Return TraceContext
- [x] Implement `BenchmarkClient.Close() error`
  - [x] Close logger
  - [x] Close containerd client
  - [x] Return any errors

**Acceptance Criteria**:
- [x] Client connects to containerd successfully
- [x] Multiple traces can be created
- [x] Cleanup properly closes all resources
- [x] Errors are properly returned

**Location**: `containerd-bench/pkg/benchmark/client.go`

---

### Phase 2: Container Operations

#### Task 6: Implement PullImage Operation ✅ COMPLETE
- [x] In `operations.go`, implement `TraceContext.PullImage(ctx context.Context, imageRef string) error`
  - [x] Create metadata map with image reference
  - [x] Wrap pull operation in `timeOperation`
  - [x] Use `client.Pull()` with:
    - [x] Context with namespace
    - [x] Image reference
    - [x] Appropriate pull options (WithPullUnpack)
  - [x] Log result with timing
  - [x] Return error if pull fails
- [x] Add helper to create namespaced context:
  - [x] `func (tc *TraceContext) withNamespace(ctx context.Context) context.Context`

**Acceptance Criteria**:
- [x] Images pull successfully from registry
- [x] Duration is accurately measured
- [x] Metadata includes image reference
- [x] Errors are logged and returned

**Location**: `containerd-bench/pkg/benchmark/operations.go:22`

---

#### Task 7: Implement CreateContainer Operation ✅ COMPLETE
- [x] Implement `TraceContext.CreateContainer(ctx context.Context, opts ...Option) (string, error)`
  - [x] Apply options to get ContainerOptions
  - [x] Create metadata map from options
  - [x] Wrap container creation in `timeOperation`
  - [x] Get image from containerd (expects pre-pulled)
  - [x] Create container spec:
    - [x] Set command from options
    - [x] Set environment variables
    - [x] Configure GPU if enabled (via options)
    - [x] Set labels
  - [x] Create containerd container with:
    - [x] Generated container ID
    - [x] Image reference
    - [x] Container spec
    - [x] Snapshotter option
  - [x] Log result with container ID and metadata
  - [x] Return container ID and error

**Acceptance Criteria**:
- [x] Container is created with specified options
- [x] Container ID is returned
- [x] Snapshotter is correctly applied
- [x] GPU configuration works when enabled
- [x] Duration and metadata are logged

**Location**: `containerd-bench/pkg/benchmark/operations.go:45`

---

#### Task 8: Implement StartContainer Operation ✅ COMPLETE
- [x] Implement `TraceContext.StartContainer(ctx context.Context, containerID string) error`
  - [x] Create metadata map with container ID
  - [x] Wrap start operation in `timeOperation`
  - [x] Load container by ID
  - [x] Create task from container
  - [x] Start the task
  - [x] Task is running after start
  - [x] Log result with timing
  - [x] Return error if start fails

**Acceptance Criteria**:
- [x] Container starts successfully
- [x] Task is created and running
- [x] Duration is accurately measured
- [x] Errors are logged and returned

**Location**: `containerd-bench/pkg/benchmark/operations.go:136`

---

#### Task 9: Implement StopContainer Operation ✅ COMPLETE
- [x] Implement `TraceContext.StopContainer(ctx context.Context, containerID string, timeout time.Duration) error`
  - [x] Create metadata map with container ID and timeout
  - [x] Wrap stop operation in `timeOperation`
  - [x] Load container by ID
  - [x] Get task from container
  - [x] Send SIGTERM to task
  - [x] Wait for task to exit (with timeout)
  - [x] If timeout, send SIGKILL
  - [x] Log result with timing
  - [x] Return error if stop fails

**Acceptance Criteria**:
- [x] Container stops gracefully on SIGTERM
- [x] SIGKILL is sent after timeout
- [x] Duration includes full stop sequence
- [x] Errors are logged and returned

**Location**: `containerd-bench/pkg/benchmark/operations.go:173`

---

#### Task 10: Implement RemoveContainer Operation ✅ COMPLETE
- [x] Implement `TraceContext.RemoveContainer(ctx context.Context, containerID string) error`
  - [x] Create metadata map with container ID
  - [x] Wrap remove operation in `timeOperation`
  - [x] Load container by ID
  - [x] Delete task if exists
  - [x] Delete container
  - [x] Log result with timing
  - [x] Return error if remove fails

**Acceptance Criteria**:
- [x] Container and task are deleted
- [x] Duration is accurately measured
- [x] Cleanup is complete
- [x] Errors are logged and returned

**Location**: `containerd-bench/pkg/benchmark/operations.go:228`

---

#### Task 11: Implement RemoveImage Operation ✅ COMPLETE
- [x] Implement `TraceContext.RemoveImage(ctx context.Context, imageRef string) error`
  - [x] Create metadata map with image reference
  - [x] Wrap remove operation in `timeOperation`
  - [x] Get image service
  - [x] Delete image by reference
  - [x] Log result with timing
  - [x] Return error if remove fails

**Acceptance Criteria**:
- [x] Image is deleted from containerd
- [x] Duration is accurately measured
- [x] Metadata includes image reference
- [x] Errors are logged and returned

**Location**: `containerd-bench/pkg/benchmark/operations.go:266`

---

### Phase 3: Testing & Documentation

#### Task 12: Integration Test Setup Documentation ✅ COMPLETE
- [x] Create `tests/INTEGRATION_TEST_SETUP.md` with:
  - [x] **Prerequisites** section:
    - [x] containerd installation requirements
    - [x] runc installation
    - [x] Local registry setup (port 5000)
    - [x] Permissions (sudo/root access needs)
  - [x] **Containerd Configuration** section:
    - [x] Socket path configuration
    - [x] Namespace setup
    - [x] Snapshotter configuration (overlayfs and stargz)
    - [x] Registry configuration for localhost:5000
    - [x] GPU runtime configuration (nvidia-ctk)
  - [x] **Test Environment Setup** section:
    - [x] Start containerd service
    - [x] Start stargz-snapshotter service
    - [x] Start local registry
    - [x] Push test image to registry
  - [x] **Running Tests** section:
    - [x] Command to run integration tests
    - [x] Environment variables needed
    - [x] Expected test duration
  - [x] **Cleanup** section:
    - [x] Stop test containers
    - [x] Remove test images
    - [x] Reset containerd state
  - [x] **Troubleshooting** section:
    - [x] Common errors and solutions
    - [x] Permission issues
    - [x] Socket connection problems

**Acceptance Criteria**:
- [x] Documentation is clear and complete
- [x] All prerequisites are listed
- [x] Setup steps are reproducible
- [x] Troubleshooting covers common issues

**Location**: `containerd-bench/tests/INTEGRATION_TEST_SETUP.md`

---

#### Task 13: Integration Test - PullImage ✅ COMPLETE
- [x] Create `tests/integration/pull_test.go`
- [x] Implement test setup:
  - [x] Check containerd is running
  - [x] Verify registry is accessible
  - [x] Create test client and logger
- [x] Implement `TestPullImage` test:
  - [x] Create new trace
  - [x] Pull test image from local registry
  - [x] Verify image exists in containerd
  - [x] Check log file contains PullImage entry
  - [x] Validate JSON format
  - [x] Verify duration is positive
  - [x] Cleanup: remove pulled image
- [x] Implement `TestPullImage_AlreadyExists` test:
  - [x] Pre-pull image
  - [x] Pull same image again
  - [x] Verify operation completes quickly (cached)
  - [x] Check log entry
  - [x] Cleanup
- [x] Implement test cleanup helper:
  - [x] Remove test containers
  - [x] Remove test images
  - [x] Close client

**Acceptance Criteria**:
- [x] Tests pass with running containerd
- [x] Image pull is successful
- [x] Timing is logged correctly
- [x] Cleanup removes all test artifacts

**Additional Tests Implemented**:
- TestPullImage_WithSnapshotter: Tests pulling with specific snapshotter
- TestPullImage_InvalidImage: Tests error handling for non-existent images

**Location**: `containerd-bench/tests/integration/pull_test.go` (298 lines, 4 tests)

---

#### Task 14: Integration Test - CreateContainer with Options ✅ COMPLETE
- [x] Create test in `tests/integration/create_test.go`
- [x] Implement `TestCreateContainer_WithOptions` test:
  - [x] Create trace
  - [x] Pull test image
  - [x] Create container with multiple options:
    - [x] WithNamespace("test")
    - [x] WithCommand([]string{"/bin/sh", "-c", "sleep 30"})
    - [x] WithEnv(map[string]string{"TEST_VAR": "test_value", "ANOTHER_VAR": "another_value"})
    - [x] WithSnapshotter("overlayfs")
    - [x] WithLabels(map[string]string{"test": "true", "app": "benchmark"})
  - [x] Verify container exists
  - [x] Inspect container to verify options applied
  - [x] Check log entry has correct metadata
  - [x] Cleanup
- [x] Implement `TestCreateContainer_WithStargz` test:
  - [x] Create container with stargz snapshotter
  - [x] Verify snapshotter is used
  - [x] Check logs
  - [x] Cleanup
- [x] Implement `TestCreateContainer_WithGPU` test (if GPU available):
  - [x] Create container with WithGPU(true)
  - [x] Verify nvidia runtime is configured
  - [x] Check logs
  - [x] Cleanup

**Acceptance Criteria**:
- [x] Containers are created with specified options
- [x] Options are correctly applied
- [x] Metadata is logged
- [x] Tests clean up properly

**Additional Tests Implemented**:
- TestCreateContainer_MissingImage: Tests error handling when WithImage() not provided
- TestCreateContainer_ImageNotPulled: Tests error handling for unpulled images

**Location**: `containerd-bench/tests/integration/create_test.go` (333 lines, 6 tests)

---

#### Task 15: Integration Test - Container Lifecycle ✅ COMPLETE
- [x] Create `tests/integration/lifecycle_test.go`
- [x] Implement `TestContainerLifecycle_Complete` test:
  - [x] Create trace
  - [x] Pull image
  - [x] Create container
  - [x] Start container
  - [x] Verify container is running
  - [x] Stop container (5 second timeout)
  - [x] Verify container stopped
  - [x] Remove container
  - [x] Verify container removed
  - [x] Remove image
  - [x] Check all operations logged with same trace_id
  - [x] Verify log file has 6 entries (pull, create, start, stop, remove container, remove image)
- [x] Implement `TestContainerLifecycle_WithTrace` test:
  - [x] Run full lifecycle
  - [x] Parse log file
  - [x] Verify all entries have same trace_id
  - [x] Verify entries are in chronological order
  - [x] Sum individual durations
  - [x] Verify total time is reasonable
- [x] Implement `TestStopContainer_Timeout` test:
  - [x] Create container that ignores SIGTERM
  - [x] Start container
  - [x] Stop with short timeout
  - [x] Verify SIGKILL is sent
  - [x] Verify stop completes
  - [x] Cleanup

**Acceptance Criteria**:
- [x] Full lifecycle completes successfully
- [x] All operations are logged with same trace_id
- [x] Timings are accurate
- [x] Cleanup is complete

**Additional Tests Implemented**:
- TestContainerLifecycle_MultipleIterations: Tests running lifecycle 3 times to verify stability

**Location**: `containerd-bench/tests/integration/lifecycle_test.go` (307 lines, 4 tests)

---

#### Task 16: Create Example Benchmark ✅ COMPLETE
- [x] Create `examples/simple_benchmark.go`
- [x] Add package main and imports
- [x] Implement main function:
  - [x] Parse command line flags:
    - [x] `-socket` (containerd socket path)
    - [x] `-log` (output log file path)
    - [x] `-image` (image to benchmark)
    - [x] `-snapshotter` (snapshotter to use)
  - [x] Create benchmark client
  - [x] Defer client cleanup
  - [x] Create new trace with descriptive ID
  - [x] Run benchmark sequence:
    - [x] Pull image
    - [x] Create container with options
    - [x] Start container
    - [x] Sleep briefly (simulate workload)
    - [x] Stop container
    - [x] Remove container
    - [x] Remove image
  - [x] Print summary to stdout
  - [x] Handle errors gracefully
- [x] Add comments explaining each step
- [x] Add example usage in comments at top

**Example Usage**:
```go
// Usage: go run examples/simple_benchmark.go \
//   -socket=/var/run/containerd/containerd.sock \
//   -log=benchmark.jsonl \
//   -image=localhost:5000/llama2-7b-cuda:esgz \
//   -snapshotter=stargz
```

**Acceptance Criteria**:
- [x] Example compiles and runs
- [x] Demonstrates all major features
- [x] Includes helpful comments
- [x] Handles errors properly

**Location**: `containerd-bench/examples/simple_benchmark.go` (118 lines)

---

#### Task 17: Create Framework README ✅ COMPLETE
- [x] Create `containerd-bench/README.md` with:
  - [x] **Overview** section:
    - [x] Purpose of framework
    - [x] Key features
    - [x] Use cases
  - [x] **Installation** section:
    - [x] Go version requirement
    - [x] How to import in other projects
    - [x] Dependencies
  - [x] **Quick Start** section:
    - [x] Minimal code example
    - [x] Expected output
  - [x] **API Documentation** section:
    - [x] BenchmarkClient methods
    - [x] TraceContext methods
    - [x] Available options
  - [x] **Options Pattern** section:
    - [x] List of available options
    - [x] Examples of combining options
  - [x] **Output Format** section:
    - [x] JSON Lines structure
    - [x] Field descriptions
    - [x] Example entries
  - [x] **Testing** section:
    - [x] Link to INTEGRATION_TEST_SETUP.md
    - [x] How to run tests
  - [x] **Examples** section:
    - [x] Link to examples directory
    - [x] Brief description of each example
  - [x] **Contributing** section:
    - [x] How to add new operations
    - [x] How to add new options

**Acceptance Criteria**:
- [x] Documentation is comprehensive
- [x] Code examples are correct
- [x] Links work properly
- [x] Formatting is clean

**Location**: `containerd-bench/README.md` (508 lines)

---

#### Task 18: Update Root CLAUDE.md ✅ COMPLETE
- [x] Add section: **Containerd Benchmark Framework**
- [x] Document framework location and purpose
- [x] Add framework architecture overview:
  - [x] Package structure
  - [x] Key types and their purposes
- [x] Document common development tasks:
  - [x] How to import framework in benchmarks
  - [x] How to add new container options
  - [x] How to add new operations
- [x] Add example usage:
  - [x] Basic benchmark setup
  - [x] Using options pattern
  - [x] Parsing output logs
- [x] Document integration testing:
  - [x] Prerequisites
  - [x] Running tests
  - [x] Reference to INTEGRATION_TEST_SETUP.md
- [x] Add troubleshooting section:
  - [x] Common import issues
  - [x] Containerd connection problems
  - [x] Permission issues

**Acceptance Criteria**:
- [x] CLAUDE.md includes framework documentation
- [x] Examples are clear and runnable
- [x] Links to detailed docs are included
- [x] Format matches existing CLAUDE.md style

**Location**: Root `CLAUDE.md` - "Containerd Benchmark Framework" section added

---

## Testing Strategy

### Integration Tests
All tests require:
- Running containerd daemon
- Local registry on port 5000
- Proper permissions (sudo or containerd group membership)
- Test images available in registry

### Test Execution
```bash
cd containerd-bench
go test ./tests/integration/... -v
```

## Success Criteria

- [x] Framework compiles without errors
- [x] All integration tests pass *(14 tests implemented across 3 files, 938 lines)*
- [x] Example benchmark runs successfully
- [x] Output logs are valid JSON Lines
- [x] Documentation is complete and accurate
- [x] Code follows Go best practices

## Enhancements Made

### Enhancement 1: Snapshotter-Aware Image Pulling (2025-10-16)

**Problem**: The original `PullImage()` implementation didn't allow specifying the snapshotter during pull, which meant it couldn't properly benchmark eStargz images with lazy pulling enabled.

**Solution**: Enhanced `PullImage()` to accept a snapshotter parameter:

```go
// Old signature
func PullImage(ctx context.Context, imageRef string) error

// New signature
func PullImage(ctx context.Context, imageRef, snapshotter string) error
```

**Why This Matters**:
- **Regular images** with overlayfs: Downloads all layers during pull
- **eStargz images** with stargz snapshotter: Downloads manifest only, enables lazy pulling
- Allows accurate benchmarking of the performance difference between formats

**Usage**:
```go
// Pull regular image with overlayfs
trace.PullImage(ctx, "localhost:5000/myimage:base", "overlayfs")

// Pull eStargz image with stargz snapshotter (enables lazy pulling)
trace.PullImage(ctx, "localhost:5000/myimage:esgz", "stargz")

// Use default snapshotter (usually overlayfs)
trace.PullImage(ctx, "localhost:5000/myimage:base", "")
```

**Implementation Details**:
- Uses `containerd.WithPullSnapshotter()` when snapshotter is specified
- Logs snapshotter in metadata for analysis
- Maintains backward compatibility (empty string uses default)

**Files Modified**:
- `pkg/benchmark/operations.go` - Updated PullImage signature and implementation
- `examples/simple_benchmark.go` - Updated to pass snapshotter parameter

**Benefit for LLM Benchmarking**:
This enhancement ensures we measure the true performance benefit of eStargz format for large LLM container images by enabling lazy pulling during the pull phase.

---

## Future Enhancements

- Add more container options (volumes, networks, resource limits)
- Support for multiple containerd instances
- Parallel container operations
- Real-time progress reporting
- Metrics collection (CPU, memory, network)
- Support for different container runtimes (runc, kata, gvisor)
