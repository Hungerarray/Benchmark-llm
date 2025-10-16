# Session Checkpoint - Stargz Benchmarking Design Discussion

**Date**: 2025-10-16
**Time**: Discussion in progress
**Type**: Checkpoint
**Status**: Design phase - awaiting decisions

## Session Summary

Successfully completed containerd-bench framework implementation (all 14 tests passing). Now moving to next milestone: **systematic benchmarking of stargz vs overlayfs performance**.

## What Was Accomplished

### 1. Framework Completion ✅

**All integration tests passing**:
- 14/14 tests PASS (previously 13/14 with 1 skipped)
- Container creation tests: 5/5 ✅
- Lifecycle tests: 4/4 ✅
- Pull tests: 4/4 ✅
- Total runtime: ~22 seconds

**Key fixes made this session**:
1. Fixed stargz compilation error (`errdefs.IsNotFound` instead of `containerd.IsNotFoundError`)
2. Updated stargz test to use pre-converted eStargz image (`ghcr.io/stargz-containers/alpine:3.10.2-esgz`)
3. Fixed snapshotter ordering in `operations.go` (WithSnapshotter before WithNewSnapshot)
4. Implemented actual stargz detection in `isStargzAvailable()`
5. Fixed and documented mount permission requirement (client-side mounting needs sudo)

### 2. Framework Status

**100% Feature Complete**:
- All planned operations implemented ✅
- All tests passing ✅
- Documentation complete ✅
- Example code working ✅
- Both overlayfs and stargz snapshotters supported ✅

**Framework is production-ready for benchmarking!**

## Next Milestone: Stargz Benchmarking

### User's Vision

**Goal**: Test the performance difference between stargz and regular overlayfs using **controlled synthetic workloads** rather than arbitrary LLM images.

**Key Insight**: Create workloads with known characteristics to scientifically measure performance differences.

### Proposed Approach

#### **Test Variables**

1. **File Patterns**:
   - **many-small**: Large number of small files (tests metadata overhead, many fetch requests)
   - **few-large**: Small number of large files (tests streaming, chunking behavior)

2. **Image Sizes** (scaling from MBs to 8GB):
   - 8MB, 64MB, 512MB, 1GB, 2GB, 4GB, 8GB
   - 7 sizes × 2 patterns = 14 base images
   - Each converted to eStargz = 28 total images

3. **Metrics to Measure**:
   - Image pull time (primary - expected huge difference)
   - Container create time (should be similar)
   - Container start time (includes workload execution)
   - Total time to ready (pull + create + start)

#### **Expected Results**

- **overlayfs**: Slow pull (~180s for 7GB), fast start (~1s)
- **stargz**: Fast pull (~0.5s lazy), slower start (~2-3s fetches on-demand)
- **Overall**: stargz should be 60-80x faster for cold start scenarios

### Proposed Directory Structure

```
benchmark-llm-estargz/
├── containerd-bench/              # Our framework (COMPLETE ✅)
│   └── pkg/benchmark/
├── workload-generator/            # NEW: Synthetic workload creation
│   ├── generate.py                # Creates test images
│   ├── convert_to_estargz.sh     # Converts to eStargz format
│   ├── Dockerfile.template
│   └── README.md
├── benchmarks/                    # NEW: Benchmark execution & results
│   ├── overlayfs-snapshotter/     # overlayfs benchmarks
│   │   ├── run_benchmark.go
│   │   └── results/
│   │       ├── 8mb_many.jsonl
│   │       ├── 1gb_few.jsonl
│   │       └── ...
│   ├── stargz-snapshotter/        # stargz benchmarks
│   │   ├── run_benchmark.go
│   │   └── results/
│   ├── analysis/                  # Analysis scripts
│   │   ├── compare.py             # Compare results
│   │   ├── generate_report.py     # Create reports
│   │   └── visualize.py           # Create graphs
│   └── results/                   # Consolidated results
│       ├── comparison_report.md
│       └── charts/
│           └── scaling_graph.png
└── docs/
    └── benchmarks/
        └── methodology.md
```

### Current Assets

**Available in local registry** (`localhost:5000`):
- `llama2-7b-cuda:base` (regular OCI format)
- `llama2-7b-cuda:esgz` (eStargz format)
- `alpine` images

**Services running**:
- containerd ✅
- stargz-snapshotter ✅ (fixed corrupted state, now working)
- Local Docker registry on port 5000 ✅

## Design Discussion Focus: Workload Generation

Currently discussing the **workload-generator** component design. This is the foundation - we need to decide on characteristics before implementation.

### Key Design Questions (AWAITING DECISIONS)

#### **1. File Pattern: "many-small"**

**Question**: What file size per file?

**Options**:
- 1KB files (extreme case: 8MB image = ~8000 files)
- 100KB files (8MB image = ~80 files)
- 1MB files (8MB image = 8 files) ⭐ **Recommended**
- Variable sizes (10KB-100KB random)

**My Recommendation**: **1MB per file**
- Good scaling progression (8 files → 8192 files)
- Not too extreme, not too few
- Clear comparison across sizes

**Directory Structure**:
- Flat (all files in `/workload/`) ⭐ **Recommended for simplicity**
- Nested (files in subdirectories)
- Deep nesting (multiple levels)

---

#### **2. File Pattern: "few-large"**

**Question**: How many files?

**Options**:
- Fixed count (always 8 files) ⭐ **Recommended**
  - 8MB image = 8 files × 1MB each
  - 8GB image = 8 files × 1GB each
- Scale with size (1 file per GB)

**My Recommendation**: **Fixed 8 files**
- Consistent file count across all sizes
- Makes comparison clearer

**Example for 1GB image**:
| Pattern | File Count | File Size | Purpose |
|---------|------------|-----------|---------|
| many-small | 1024 files | 1MB each | Tests many fetch requests |
| few-large | 8 files | 128MB each | Tests large chunk handling |

---

#### **3. File Content Type**

**Question**: What data should files contain?

**Options**:
- **Random data** (`/dev/urandom`) ⭐ **Recommended**
  - Pros: Realistic, not compressible, true size
  - Cons: Slow to generate
- **Zero data** (`/dev/zero`)
  - Pros: Fast, compresses well
  - Cons: Not realistic
- **Sparse files** (with holes)
- **Pattern data** (repeating text)

**My Recommendation**: **Random data**
- Most realistic (logs, models, binaries don't compress)
- Tests true network transfer and storage
- Fair comparison for both snapshotters

**Alternative**: Test both random (primary) and zero (validation)?

---

#### **4. Workload Script Behavior**

**Question**: What should Python script do inside container?

**Options**:
- **A. Minimal Read** (1KB per file) ⭐ **Recommended**
  ```python
  for file in files:
      with open(file, 'rb') as f:
          f.read(1024)  # Triggers stargz fetch
  ```
  - Pros: Isolates pull/start performance, triggers lazy pull
  - Cons: Doesn't test full usage

- **B. Full Read** (entire files)
  - Pros: Tests realistic access
  - Cons: Very slow

- **C. Sequential Scan** (chunked reading)
- **D. Random Access** (seek and read)
- **E. No-op** (just list files)

**My Recommendation**: **Option A - Minimal Read (1KB)**
- Triggers stargz lazy pull (forces fetch)
- Fast completion (measures pull/start, not workload time)
- Isolates what we want to test (image format difference)

**Add progress logging**:
```python
for i, file in enumerate(files):
    with open(file, 'rb') as f:
        f.read(1024)
    if i % 10 == 0:
        print(f"Progress: {i}/{len(files)}", flush=True)
```

---

#### **5. Base Image Selection**

**Question**: What Docker base image?

**Options**:
- **`python:3.10-slim`** (~50MB) ⭐ **Recommended**
  - Pros: Python pre-installed, minimal size
  - Cons: 50MB baseline overhead
- **`alpine:latest`** (~5MB)
  - Pros: Tiny base
  - Cons: Need to install Python (~30MB)
- **`scratch`** (0MB)
  - Pros: No overhead
  - Cons: No Python, need static binary
- **`ubuntu:22.04`** (~70MB)
  - Pros: Full environment
  - Cons: Large overhead

**My Recommendation**: **`python:3.10-slim`**
- Python already available for workload
- 50MB overhead acceptable
- Easy to work with

---

#### **6. Image Naming Convention**

**Proposal**: `workload-{size}-{pattern}:{tag}`

**Examples**:
- `localhost:5000/workload-8mb-many:latest` (base OCI)
- `localhost:5000/workload-8mb-many:esgz` (eStargz)
- `localhost:5000/workload-1gb-few:latest`
- `localhost:5000/workload-1gb-few:esgz`

**Benefits**: Clear, systematic, easy to script

---

#### **7. eStargz Conversion Strategy**

**Question**: How to convert images to eStargz?

**Options**:
- **Separate script** (`convert_to_estargz.sh`) ⭐ More flexible
- **Integrated** (flag in `generate.py`)
- **Orchestration script** (full automation)

**Conversion command**:
```bash
sudo ctr-remote image pull localhost:5000/workload-1gb-many:latest
sudo ctr-remote image optimize --no-optimize --oci \
  localhost:5000/workload-1gb-many:latest \
  localhost:5000/workload-1gb-many:esgz
sudo ctr-remote images push --plain-http localhost:5000/workload-1gb-many:esgz
sudo ctr-remote image rm --sync localhost:5000/workload-1gb-many:latest
sudo ctr-remote image rm --sync localhost:5000/workload-1gb-many:esgz
```

---

#### **8. Docker Layer Structure**

**Question**: How to organize files in Docker layers?

**Options**:
- **Single layer** (all files in one RUN) ⭐ **Recommended**
  ```dockerfile
  RUN for i in $(seq 1 1024); do \
      dd if=/dev/urandom of=/workload/file_$i.dat bs=1M count=1; \
  done
  ```
  - Pros: Simple, one layer
  - Cons: Entire layer fetched at once

- **Multiple layers** (split files)
  - Pros: Tests layer-by-layer fetching
  - Cons: More complex

**My Recommendation**: **Single layer** for simplicity
- Easier to control size
- One variable to test (file pattern)
- Can add multi-layer as Phase 2

---

### Proposed Generator Script Interface

```bash
# Generate single image
python generate.py \
  --size 1GB \
  --pattern many-small \
  --output workload-1gb-many \
  --registry localhost:5000 \
  [--no-push]

# Batch generation
for size in 8MB 64MB 512MB 1GB 2GB 4GB 8GB; do
    python generate.py --size $size --pattern many-small --output workload-${size,,}-many
done
```

Or create wrapper: `generate_all.sh` for full automation?

---

## Summary of Decisions Needed

**Please decide on these 8 items**:

1. ⭐ **File size in "many-small"**: 1MB per file? *(Recommended)*
2. ⭐ **File count in "few-large"**: 8 files fixed? *(Recommended)*
3. ⭐ **File content**: Random data (`/dev/urandom`)? *(Recommended)*
4. ⭐ **Workload behavior**: Read 1KB per file? *(Recommended)*
5. ⭐ **Base image**: `python:3.10-slim`? *(Recommended)*
6. ⭐ **Naming convention**: `workload-{size}-{pattern}:{tag}`? *(Recommended)*
7. ⭐ **eStargz conversion**: Separate script or integrated?
8. ⭐ **Layer structure**: Single layer? *(Recommended)*

---

## What Happens Next

Once decisions are made:

1. **Create detailed task plan** (similar to containerd-bench task doc)
2. **Implement workload generator** (`generate.py`)
3. **Generate all test images** (14 base + 14 eStargz = 28 images)
4. **Implement benchmark runners** (Go programs)
5. **Implement analysis scripts** (Python)
6. **Run benchmarks and collect data**
7. **Generate comparison reports and graphs**

---

## Files Modified This Session

### Framework Fixes
```
M  containerd-bench/tests/integration/create_test.go
   - Added errdefs import
   - Fixed IsNotFound error checking
   - Updated to use pre-converted eStargz image
   - Implemented proper stargz availability detection

M  containerd-bench/pkg/benchmark/operations.go
   - Reordered container options (WithSnapshotter before WithNewSnapshot)
   - Ensures containerd knows which snapshotter to use for snapshot creation

M  containerd-bench/pkg/benchmark/client.go
   - Enhanced NewTrace() to accept optional namespace parameter
   - Enables custom namespace isolation for tests

M  containerd-bench/tests/integration/pull_test.go
M  containerd-bench/tests/integration/lifecycle_test.go
   - Updated all NewTrace() calls to pass testNamespace parameter
```

### Documentation
```
M  docs/work/2025-10-16-006-bug-mount-permission-container-operations.md
   - Added root cause analysis (client-side vs server-side mounting)
   - Documented sudo solution

M  containerd-bench/tests/INTEGRATION_TEST_SETUP.md
   - Added prominent sudo requirement warning
   - Added rootless containerd alternative

M  docs/work/2025-10-16-008-checkpoint-mount-investigation-complete.md
   - Investigation summary and findings
```

---

## Environment State

### Services Status
- containerd: ✅ Running
- stargz-snapshotter: ✅ Running (fixed corrupted state)
- Local registry: ✅ Running (localhost:5000)

### Test Status
- Integration tests: 14/14 passing ✅
- Framework: 100% complete ✅
- Stargz support: Fully functional ✅

### Available Images
```
localhost:5000/llama2-7b-cuda:base
localhost:5000/llama2-7b-cuda:esgz
localhost:5000/alpine:test
```

---

## Context for Next Session

**Where we left off**: Design discussion for workload generator

**Next immediate action**: Get user decisions on 8 design questions listed above

**Then**: Create comprehensive task plan document similar to:
- `docs/tasks/2025-10-15-001-feature-containerd-benchmark-framework.md`

**Task plan will include**:
- Phase 1: Workload Generator Implementation
- Phase 2: Benchmark Runner Implementation
- Phase 3: Analysis & Visualization
- Phase 4: Documentation

**Estimated scope**:
- ~3-4 new files for workload generator
- ~2 Go programs for benchmark runners
- ~3-4 Python scripts for analysis
- Full automation possible with orchestration script

---

## Key Technical Insights

### Stargz Snapshotter Behavior
- Uses **lazy pulling**: Downloads manifest only during pull
- Fetches layers **on-demand** during container start
- Expected pull: <1s (vs 180s for 7GB with overlayfs)
- Expected start: 2-3s (vs 1s for overlayfs) - fetch overhead

### Test Methodology
- **Controlled variables**: File size, file count, total size
- **Isolation**: Synthetic workloads remove unknown variables
- **Scaling**: 7 size points show performance curve
- **Patterns**: Two extremes (many-small vs few-large)
- **Statistics**: Multiple iterations for significance

### Framework Capabilities Ready to Use
- Namespace isolation ✅
- Snapshotter selection ✅
- Accurate timing ✅
- JSON Lines logging ✅
- Error handling ✅

---

## Questions to Ask User Next Session

**Priority 1** (blocking implementation):
1. Approve/modify the 8 design decisions above
2. Decide on automation level (full vs manual steps)
3. Confirm image size progression (8MB → 8GB)

**Priority 2** (nice to have):
4. Should we test with compressed vs uncompressed?
5. Want CPU/memory metrics too, or just timing?
6. How many benchmark iterations (suggested: 5)?

**Priority 3** (enhancements):
7. Should we include nested directory tests?
8. Want to test with different base images?
9. Should we benchmark container restart (warm start)?

---

## Estimated Effort

**Workload Generator**: ~2-3 hours
- `generate.py`: ~1 hour
- Testing and debugging: ~1 hour
- Documentation: ~30 mins

**Benchmark Runners**: ~2 hours
- Two similar Go programs: ~1 hour
- Testing: ~1 hour

**Analysis Scripts**: ~3-4 hours
- `compare.py`: ~1 hour
- `visualize.py`: ~1.5 hours
- Report generation: ~1 hour
- Testing: ~30 mins

**Running Benchmarks**: ~2-3 hours
- Image generation: ~30 mins
- eStargz conversion: ~30 mins
- Benchmark execution: ~1-2 hours (14 images × 2 snapshotters × 5 iterations)

**Total**: ~10-12 hours for complete implementation and first results

---

## Success Criteria

**Workload Generator**:
- Generates images of specified sizes ✓
- Creates both file patterns ✓
- Pushes to local registry ✓
- Converts to eStargz successfully ✓

**Benchmark Runner**:
- Runs pull/create/start lifecycle ✓
- Logs timing in JSON Lines ✓
- Handles errors gracefully ✓
- Works with both snapshotters ✓

**Analysis**:
- Compares overlayfs vs stargz ✓
- Generates scaling graphs ✓
- Produces markdown reports ✓
- Shows statistical significance ✓

**Results**:
- Demonstrates stargz advantage for pull ✓
- Shows scaling relationship ✓
- Identifies overhead trade-offs ✓
- Provides actionable insights ✓

---

## End of Checkpoint

**Status**: Ready to proceed with task plan creation once design decisions are finalized.

**Next Steps**:
1. User reviews design questions
2. User provides decisions
3. Create detailed task plan
4. Begin implementation

**Session can be resumed from**: Design discussion on workload generator (this document, "Summary of Decisions Needed" section)
