# Containerd Benchmark Framework

**Date**: 2025-10-15
**Type**: Feature
**Status**: In Progress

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
- [ ] Create `containerd-bench/` directory
- [ ] Create `pkg/benchmark/` directory
- [ ] Create `tests/integration/` directory
- [ ] Create `examples/` directory
- [ ] Initialize Go module with `go mod init github.com/[username]/benchmark-llm-estargz/containerd-bench`
- [ ] Add containerd dependencies to go.mod
  - [ ] `github.com/containerd/containerd`
  - [ ] `github.com/opencontainers/runtime-spec`
  - [ ] `github.com/opencontainers/image-spec`
- [ ] Run `go mod tidy`
- [ ] Create basic `.gitignore` for Go project

**Acceptance Criteria**:
- Directory structure exists
- `go.mod` is properly initialized with required dependencies
- Project builds without errors

---

#### Task 2: Implement Logger (logger.go)
- [ ] Define `TimingResult` struct with fields:
  - [ ] `TraceID string`
  - [ ] `Operation string`
  - [ ] `DurationMS int64`
  - [ ] `Timestamp time.Time`
  - [ ] `Metadata map[string]interface{}`
  - [ ] `Status string` (success/error)
  - [ ] `Error string` (optional error message)
- [ ] Add JSON tags to `TimingResult` fields
- [ ] Define `Logger` struct with fields:
  - [ ] `writer io.Writer` (for JSON Lines output)
  - [ ] `mu sync.Mutex` (for thread-safe writes)
- [ ] Implement `NewLogger(outputPath string) (*Logger, error)`
  - [ ] Open/create output file
  - [ ] Return Logger instance
- [ ] Implement `Logger.Log(result TimingResult) error`
  - [ ] Marshal TimingResult to JSON
  - [ ] Write JSON + newline to writer
  - [ ] Flush to ensure immediate write
- [ ] Implement `Logger.Close() error`
  - [ ] Close underlying file

**Acceptance Criteria**:
- TimingResult marshals to proper JSON format
- Logger writes JSON Lines correctly
- Concurrent writes are safe (mutex protected)
- File is properly closed on cleanup

---

#### Task 3: Implement Trace Context (trace.go)
- [ ] Define `TraceContext` struct with fields:
  - [ ] `ID string` (unique trace identifier)
  - [ ] `logger *Logger` (reference to logger)
  - [ ] `client *containerd.Client` (reference to containerd client)
  - [ ] `namespace string` (containerd namespace)
- [ ] Implement `generateTraceID() string`
  - [ ] Use UUID or timestamp-based ID generation
  - [ ] Ensure uniqueness
- [ ] Implement helper function `timeOperation(name string, fn func() error) (time.Duration, error)`
  - [ ] Capture start time
  - [ ] Execute function
  - [ ] Calculate duration
  - [ ] Return duration and any error
- [ ] Implement `TraceContext.logResult(operation string, duration time.Duration, metadata map[string]interface{}, err error)`
  - [ ] Create TimingResult
  - [ ] Set trace ID
  - [ ] Set timestamp
  - [ ] Set status based on error
  - [ ] Call logger.Log()

**Acceptance Criteria**:
- Trace IDs are unique
- timeOperation accurately measures duration
- logResult correctly formats and logs timing data
- Errors are properly captured in log

---

#### Task 4: Implement Options Pattern (options.go)
- [ ] Define `ContainerOptions` struct with fields:
  - [ ] `Snapshotter string`
  - [ ] `Namespace string`
  - [ ] `Command []string`
  - [ ] `Env map[string]string`
  - [ ] `Labels map[string]string`
  - [ ] `GPUEnabled bool`
  - [ ] `Image string`
- [ ] Define `Option` function type: `type Option func(*ContainerOptions)`
- [ ] Implement default options in `NewContainerOptions() *ContainerOptions`
  - [ ] Set Namespace to "default"
  - [ ] Initialize empty maps
- [ ] Implement option functions:
  - [ ] `WithSnapshotter(s string) Option`
  - [ ] `WithNamespace(ns string) Option`
  - [ ] `WithCommand(cmd []string) Option`
  - [ ] `WithEnv(env map[string]string) Option`
  - [ ] `WithLabels(labels map[string]string) Option`
  - [ ] `WithGPU(enabled bool) Option`
  - [ ] `WithImage(img string) Option`
- [ ] Implement `applyOptions(opts ...Option) *ContainerOptions`
  - [ ] Create default options
  - [ ] Apply each option in order
  - [ ] Return configured options

**Acceptance Criteria**:
- Options can be chained fluently
- Default values are sensible
- Options override defaults correctly
- Multiple options work together

---

#### Task 5: Implement Benchmark Client (client.go)
- [ ] Define `BenchmarkClient` struct with fields:
  - [ ] `client *containerd.Client`
  - [ ] `logger *Logger`
  - [ ] `socketPath string`
- [ ] Implement `NewClient(socketPath, logPath string) (*BenchmarkClient, error)`
  - [ ] Validate socketPath exists
  - [ ] Create containerd client connection
  - [ ] Initialize logger with logPath
  - [ ] Return BenchmarkClient instance
- [ ] Implement `BenchmarkClient.NewTrace(traceID string) *TraceContext`
  - [ ] Generate trace ID if empty
  - [ ] Create TraceContext with client and logger references
  - [ ] Return TraceContext
- [ ] Implement `BenchmarkClient.Close() error`
  - [ ] Close logger
  - [ ] Close containerd client
  - [ ] Return any errors

**Acceptance Criteria**:
- Client connects to containerd successfully
- Multiple traces can be created
- Cleanup properly closes all resources
- Errors are properly returned

---

### Phase 2: Container Operations

#### Task 6: Implement PullImage Operation
- [ ] In `operations.go`, implement `TraceContext.PullImage(ctx context.Context, imageRef string) error`
  - [ ] Create metadata map with image reference
  - [ ] Wrap pull operation in `timeOperation`
  - [ ] Use `client.Pull()` with:
    - [ ] Context with namespace
    - [ ] Image reference
    - [ ] Appropriate pull options
  - [ ] Log result with timing
  - [ ] Return error if pull fails
- [ ] Add helper to create namespaced context:
  - [ ] `func (tc *TraceContext) withNamespace(ctx context.Context) context.Context`

**Acceptance Criteria**:
- Images pull successfully from registry
- Duration is accurately measured
- Metadata includes image reference
- Errors are logged and returned

---

#### Task 7: Implement CreateContainer Operation
- [ ] Implement `TraceContext.CreateContainer(ctx context.Context, opts ...Option) (string, error)`
  - [ ] Apply options to get ContainerOptions
  - [ ] Create metadata map from options
  - [ ] Wrap container creation in `timeOperation`
  - [ ] Pull image if not present (call PullImage)
  - [ ] Create container spec:
    - [ ] Set command from options
    - [ ] Set environment variables
    - [ ] Configure GPU if enabled (add nvidia runtime)
    - [ ] Set labels
  - [ ] Create containerd container with:
    - [ ] Generated container ID
    - [ ] Image reference
    - [ ] Container spec
    - [ ] Snapshotter option
  - [ ] Log result with container ID and metadata
  - [ ] Return container ID and error
- [ ] Implement GPU configuration helper:
  - [ ] Add nvidia runtime to OCI spec
  - [ ] Set device permissions

**Acceptance Criteria**:
- Container is created with specified options
- Container ID is returned
- Snapshotter is correctly applied
- GPU configuration works when enabled
- Duration and metadata are logged

---

#### Task 8: Implement StartContainer Operation
- [ ] Implement `TraceContext.StartContainer(ctx context.Context, containerID string) error`
  - [ ] Create metadata map with container ID
  - [ ] Wrap start operation in `timeOperation`
  - [ ] Load container by ID
  - [ ] Create task from container
  - [ ] Start the task
  - [ ] Wait for task to be running
  - [ ] Log result with timing
  - [ ] Return error if start fails

**Acceptance Criteria**:
- Container starts successfully
- Task is created and running
- Duration is accurately measured
- Errors are logged and returned

---

#### Task 9: Implement StopContainer Operation
- [ ] Implement `TraceContext.StopContainer(ctx context.Context, containerID string, timeout time.Duration) error`
  - [ ] Create metadata map with container ID and timeout
  - [ ] Wrap stop operation in `timeOperation`
  - [ ] Load container by ID
  - [ ] Get task from container
  - [ ] Send SIGTERM to task
  - [ ] Wait for task to exit (with timeout)
  - [ ] If timeout, send SIGKILL
  - [ ] Log result with timing
  - [ ] Return error if stop fails

**Acceptance Criteria**:
- Container stops gracefully on SIGTERM
- SIGKILL is sent after timeout
- Duration includes full stop sequence
- Errors are logged and returned

---

#### Task 10: Implement RemoveContainer Operation
- [ ] Implement `TraceContext.RemoveContainer(ctx context.Context, containerID string) error`
  - [ ] Create metadata map with container ID
  - [ ] Wrap remove operation in `timeOperation`
  - [ ] Load container by ID
  - [ ] Delete task if exists
  - [ ] Delete container
  - [ ] Log result with timing
  - [ ] Return error if remove fails

**Acceptance Criteria**:
- Container and task are deleted
- Duration is accurately measured
- Cleanup is complete
- Errors are logged and returned

---

#### Task 11: Implement RemoveImage Operation
- [ ] Implement `TraceContext.RemoveImage(ctx context.Context, imageRef string) error`
  - [ ] Create metadata map with image reference
  - [ ] Wrap remove operation in `timeOperation`
  - [ ] Get image service
  - [ ] Delete image by reference
  - [ ] Log result with timing
  - [ ] Return error if remove fails
- [ ] Add option for synchronous deletion:
  - [ ] Use `--sync` equivalent option

**Acceptance Criteria**:
- Image is deleted from containerd
- Duration is accurately measured
- Metadata includes image reference
- Errors are logged and returned

---

### Phase 3: Testing & Documentation

#### Task 12: Integration Test Setup Documentation
- [ ] Create `tests/INTEGRATION_TEST_SETUP.md` with:
  - [ ] **Prerequisites** section:
    - [ ] containerd installation requirements
    - [ ] runc installation
    - [ ] Local registry setup (port 5000)
    - [ ] Permissions (sudo/root access needs)
  - [ ] **Containerd Configuration** section:
    - [ ] Socket path configuration
    - [ ] Namespace setup
    - [ ] Snapshotter configuration (overlayfs and stargz)
    - [ ] Registry configuration for localhost:5000
    - [ ] GPU runtime configuration (nvidia-ctk)
  - [ ] **Test Environment Setup** section:
    - [ ] Start containerd service
    - [ ] Start stargz-snapshotter service
    - [ ] Start local registry
    - [ ] Push test image to registry
  - [ ] **Running Tests** section:
    - [ ] Command to run integration tests
    - [ ] Environment variables needed
    - [ ] Expected test duration
  - [ ] **Cleanup** section:
    - [ ] Stop test containers
    - [ ] Remove test images
    - [ ] Reset containerd state
  - [ ] **Troubleshooting** section:
    - [ ] Common errors and solutions
    - [ ] Permission issues
    - [ ] Socket connection problems

**Acceptance Criteria**:
- Documentation is clear and complete
- All prerequisites are listed
- Setup steps are reproducible
- Troubleshooting covers common issues

---

#### Task 13: Integration Test - PullImage
- [ ] Create `tests/integration/pull_test.go`
- [ ] Implement test setup:
  - [ ] Check containerd is running
  - [ ] Verify registry is accessible
  - [ ] Create test client and logger
- [ ] Implement `TestPullImage` test:
  - [ ] Create new trace
  - [ ] Pull test image from local registry
  - [ ] Verify image exists in containerd
  - [ ] Check log file contains PullImage entry
  - [ ] Validate JSON format
  - [ ] Verify duration is positive
  - [ ] Cleanup: remove pulled image
- [ ] Implement `TestPullImage_AlreadyExists` test:
  - [ ] Pre-pull image
  - [ ] Pull same image again
  - [ ] Verify operation completes quickly (cached)
  - [ ] Check log entry
  - [ ] Cleanup
- [ ] Implement test cleanup helper:
  - [ ] Remove test containers
  - [ ] Remove test images
  - [ ] Close client

**Acceptance Criteria**:
- Tests pass with running containerd
- Image pull is successful
- Timing is logged correctly
- Cleanup removes all test artifacts

---

#### Task 14: Integration Test - CreateContainer with Options
- [ ] Create test in `tests/integration/pull_test.go` or new file
- [ ] Implement `TestCreateContainer_WithOptions` test:
  - [ ] Create trace
  - [ ] Pull test image
  - [ ] Create container with multiple options:
    - [ ] WithNamespace("test")
    - [ ] WithCommand([]string{"/bin/sleep", "infinity"})
    - [ ] WithEnv(map[string]string{"TEST": "value"})
    - [ ] WithSnapshotter("overlayfs")
  - [ ] Verify container exists
  - [ ] Inspect container to verify options applied
  - [ ] Check log entry has correct metadata
  - [ ] Cleanup
- [ ] Implement `TestCreateContainer_WithStargz` test:
  - [ ] Create container with stargz snapshotter
  - [ ] Verify snapshotter is used
  - [ ] Check logs
  - [ ] Cleanup
- [ ] Implement `TestCreateContainer_WithGPU` test (if GPU available):
  - [ ] Create container with WithGPU(true)
  - [ ] Verify nvidia runtime is configured
  - [ ] Check logs
  - [ ] Cleanup

**Acceptance Criteria**:
- Containers are created with specified options
- Options are correctly applied
- Metadata is logged
- Tests clean up properly

---

#### Task 15: Integration Test - Container Lifecycle
- [ ] Create `tests/integration/lifecycle_test.go`
- [ ] Implement `TestContainerLifecycle_Complete` test:
  - [ ] Create trace
  - [ ] Pull image
  - [ ] Create container
  - [ ] Start container
  - [ ] Verify container is running
  - [ ] Stop container (5 second timeout)
  - [ ] Verify container stopped
  - [ ] Remove container
  - [ ] Verify container removed
  - [ ] Remove image
  - [ ] Check all operations logged with same trace_id
  - [ ] Verify log file has 6 entries (pull, create, start, stop, remove container, remove image)
- [ ] Implement `TestContainerLifecycle_WithTrace` test:
  - [ ] Run full lifecycle
  - [ ] Parse log file
  - [ ] Verify all entries have same trace_id
  - [ ] Verify entries are in chronological order
  - [ ] Sum individual durations
  - [ ] Verify total time is reasonable
- [ ] Implement `TestStopContainer_Timeout` test:
  - [ ] Create container that ignores SIGTERM
  - [ ] Start container
  - [ ] Stop with short timeout
  - [ ] Verify SIGKILL is sent
  - [ ] Verify stop completes
  - [ ] Cleanup

**Acceptance Criteria**:
- Full lifecycle completes successfully
- All operations are logged with same trace_id
- Timings are accurate
- Cleanup is complete

---

#### Task 16: Create Example Benchmark
- [ ] Create `examples/simple_benchmark.go`
- [ ] Add package main and imports
- [ ] Implement main function:
  - [ ] Parse command line flags:
    - [ ] `-socket` (containerd socket path)
    - [ ] `-log` (output log file path)
    - [ ] `-image` (image to benchmark)
    - [ ] `-snapshotter` (snapshotter to use)
  - [ ] Create benchmark client
  - [ ] Defer client cleanup
  - [ ] Create new trace with descriptive ID
  - [ ] Run benchmark sequence:
    - [ ] Pull image
    - [ ] Create container with options
    - [ ] Start container
    - [ ] Sleep briefly (simulate workload)
    - [ ] Stop container
    - [ ] Remove container
    - [ ] Remove image
  - [ ] Print summary to stdout
  - [ ] Handle errors gracefully
- [ ] Add comments explaining each step
- [ ] Add example usage in comments at top

**Example Usage**:
```go
// Usage: go run examples/simple_benchmark.go \
//   -socket=/var/run/containerd/containerd.sock \
//   -log=benchmark.jsonl \
//   -image=localhost:5000/llama2-7b-cuda:esgz \
//   -snapshotter=stargz
```

**Acceptance Criteria**:
- Example compiles and runs
- Demonstrates all major features
- Includes helpful comments
- Handles errors properly

---

#### Task 17: Create Framework README
- [ ] Create `containerd-bench/README.md` with:
  - [ ] **Overview** section:
    - [ ] Purpose of framework
    - [ ] Key features
    - [ ] Use cases
  - [ ] **Installation** section:
    - [ ] Go version requirement
    - [ ] How to import in other projects
    - [ ] Dependencies
  - [ ] **Quick Start** section:
    - [ ] Minimal code example
    - [ ] Expected output
  - [ ] **API Documentation** section:
    - [ ] BenchmarkClient methods
    - [ ] TraceContext methods
    - [ ] Available options
  - [ ] **Options Pattern** section:
    - [ ] List of available options
    - [ ] Examples of combining options
  - [ ] **Output Format** section:
    - [ ] JSON Lines structure
    - [ ] Field descriptions
    - [ ] Example entries
  - [ ] **Testing** section:
    - [ ] Link to INTEGRATION_TEST_SETUP.md
    - [ ] How to run tests
  - [ ] **Examples** section:
    - [ ] Link to examples directory
    - [ ] Brief description of each example
  - [ ] **Contributing** section:
    - [ ] How to add new operations
    - [ ] How to add new options

**Acceptance Criteria**:
- Documentation is comprehensive
- Code examples are correct
- Links work properly
- Formatting is clean

---

#### Task 18: Update Root CLAUDE.md
- [ ] Add section: **Containerd Benchmark Framework**
- [ ] Document framework location and purpose
- [ ] Add framework architecture overview:
  - [ ] Package structure
  - [ ] Key types and their purposes
- [ ] Document common development tasks:
  - [ ] How to import framework in benchmarks
  - [ ] How to add new container options
  - [ ] How to add new operations
- [ ] Add example usage:
  - [ ] Basic benchmark setup
  - [ ] Using options pattern
  - [ ] Parsing output logs
- [ ] Document integration testing:
  - [ ] Prerequisites
  - [ ] Running tests
  - [ ] Reference to INTEGRATION_TEST_SETUP.md
- [ ] Add troubleshooting section:
  - [ ] Common import issues
  - [ ] Containerd connection problems
  - [ ] Permission issues

**Acceptance Criteria**:
- CLAUDE.md includes framework documentation
- Examples are clear and runnable
- Links to detailed docs are included
- Format matches existing CLAUDE.md style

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

- [ ] Framework compiles without errors
- [ ] All integration tests pass
- [ ] Example benchmark runs successfully
- [ ] Output logs are valid JSON Lines
- [ ] Documentation is complete and accurate
- [ ] Code follows Go best practices

## Future Enhancements

- Add more container options (volumes, networks, resource limits)
- Support for multiple containerd instances
- Parallel container operations
- Real-time progress reporting
- Metrics collection (CPU, memory, network)
- Support for different container runtimes (runc, kata, gvisor)
