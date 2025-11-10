# Feature: Mistral and Qwen Benchmarks Added

**Date:** 2025-11-10
**Category:** feature
**Summary:** Added benchmark support for Mistral 7B Instruct and Qwen 2.5 3B Instruct models

## Context

User requested benchmarks for Mistral and Qwen models, similar to the existing llama-3 benchmarks. Both models use CPU-based inference with FastAPI/Uvicorn servers running on port 8000.

## Changes Made

### 1. Created `benchmarks/mistral.go`
- Image: `aws_ecr + "mistral-7b-instruct"`
- Three configurations: `base`, `esgz`, `esgz-opt`
- CPU-only (no GPU support)
- Wait condition: `"Uvicorn running"` in logs
- Function: `RunMistralBenchmark(tracer, numIterations)`

### 2. Created `benchmarks/qwen.go`
- Image: `aws_ecr + "qwen2.5-3b-instruct"`
- Three configurations: `base`, `esgz`, `esgz-opt`
- CPU-only (no GPU support)
- Wait condition: `"Uvicorn running"` in logs
- Function: `RunQwenBenchmark(tracer, numIterations)`

### 3. Updated `main.go`
- Added `mistral` and `qwen` to benchmark type flag help text
- Added `mistral` and `qwen` to "all" expansion list
- Added case statements in benchmark switch for both models
- Created helper functions:
  - `runMistralBenchmark(t, iterations)` - prints "MISTRAL-7B-INSTRUCT BENCHMARK"
  - `runQwenBenchmark(t, iterations)` - prints "QWEN2.5-3B-INSTRUCT BENCHMARK"
- Updated error message to include new benchmark types

## Implementation Pattern

Both benchmarks follow the established pattern from `llama32.go`:

```go
// Run options struct
type modelRunOpts struct {
    Img      string
    LazyPull bool
}

// Main benchmark function with 3 stages (base, esgz, esgz-opt)
func RunModelBenchmark(tracer, numIterations) (*reports.TimingReport, error)

// Helper functions for each configuration
func runModelBase(tracer) (*reports.Timing, error)
func runModelESGZ(tracer) (*reports.Timing, error)
func runModelESGZOpt(tracer) (*reports.Timing, error)

// Main runner with operations: pull, create, start, remove
func runModel(tracer, opts) (*reports.Timing, error)

// Wait function checking for server ready signal
func waitForModelStart(cntId string) error
```

## Usage

```bash
# Run Mistral benchmark
./bench -benchmark=mistral -iterations=3

# Run Qwen benchmark
./bench -benchmark=qwen -iterations=3

# Run both
./bench -benchmark=mistral -benchmark=qwen -iterations=3

# Run all benchmarks (includes mistral and qwen)
./bench -benchmark=all -iterations=1
```

## Verification

```bash
# Build successful
go build -o bench .

# Help shows new benchmarks
./bench -h
# Output: ... mistral, qwen, readeck, or all
```

## Model Details

### Mistral 7B Instruct
- Base model: Mistral-7B-Instruct-v0.1
- Format: GGUF (Q4_K_M quantization)
- Model size: ~4GB
- Server: FastAPI + Uvicorn
- Port: 8000
- Endpoints: `/health`, `/infer`

### Qwen 2.5 3B Instruct
- Base model: Qwen2.5-3B-Instruct
- Format: GGUF (Q5_K_M quantization)
- Model size: ~2.5GB
- Server: FastAPI + Uvicorn
- Port: 8000
- Endpoints: `/health`, `/infer`

## Notes

- Both benchmarks use CPU inference (no GPU required)
- Both use llama-cpp-python backend
- Both follow the same 3-stage benchmark pattern (base, esgz, esgz-opt)
- Stargz statistics are collected for esgz variants
- Lazy pulling is enabled for esgz and esgz-opt variants

## Files Modified

1. `benchmarks/mistral.go` (new)
2. `benchmarks/qwen.go` (new)
3. `main.go` (updated)

## Related Images

- `images/mistral/Dockerfile` - Mistral container definition
- `images/mistral/server.py` - FastAPI server for Mistral
- `images/qwen/Dockerfile` - Qwen container definition
- `images/qwen/server.py` - FastAPI server for Qwen
