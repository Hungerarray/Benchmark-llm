# Bug: eStargz Images Not Actually eStargz Format

**Date**: 2025-10-17
**Type**: Bug
**Status**: 🔍 IDENTIFIED - Fix needed

## Problem Statement

Workload images tagged as `:esgz` are taking 13-48 seconds to pull (full layer downloads), when they should take ~500ms-1s (metadata only). Investigation revealed that these images are **not actually in eStargz format** - they're regular gzip-compressed OCI images.

## Evidence

### Image Layer Analysis

Checking the 2GB workload manifest:
```bash
curl -s http://localhost:5000/v2/workload-2048mb-few-large/manifests/sha256:00da... \
  -H "Accept: application/vnd.oci.image.manifest.v1+json" | jq '.layers[] | {mediaType, size}'
```

**Result:**
```json
{
  "mediaType": "application/vnd.oci.image.layer.v1.tar+gzip",
  "size": 2148178826
}
```

**Expected for eStargz:**
```json
{
  "mediaType": "application/vnd.oci.image.layer.v1.tar+gzip+estargz",
  "size": 2148178826
}
```

The missing `+estargz` suffix indicates these are regular gzip layers, not eStargz.

### Pull Time Analysis

From benchmark results (`benchmark-results/`):

| Workload | Media Type | Iter 1 Pull Time | Expected (eStargz) |
|----------|-----------|------------------|---------------------|
| 2GB      | tar+gzip  | 13,298ms (13s)  | ~500-1000ms        |
| 4GB      | tar+gzip  | 24,713ms (24s)  | ~500-1000ms        |
| 8GB      | tar+gzip  | 48,503ms (48s)  | ~500-1000ms        |

The pull times scale linearly with image size, proving that **all layers are being downloaded**, not lazily pulled.

### Expected vs Actual Behavior

**eStargz (expected):**
- Pull: Download manifest + table of contents (~500ms)
- Start: Lazy-load required files on-demand
- Total cold start: ~3-5s for any size

**Regular gzip (actual):**
- Pull: Download ALL layers (13-48s for 2-8GB)
- Start: All data already present (~1s)
- Total cold start: 13-48s depending on size

## Root Cause

### Initial Hypothesis: Docker Buildx Can't Create eStargz

Initially suspected Docker buildx couldn't create eStargz at all, but the [stargz-snapshotter documentation](https://github.com/containerd/stargz-snapshotter?tab=readme-ov-file#building-estargz-images-using-buildkit) confirms it **can** - with proper configuration.

### Actual Root Cause: Wrong Snapshotter in Buildkit Builder

Inspecting the `estargz-builder`:
```bash
docker buildx inspect estargz-builder | grep snapshotter
```

**Result:**
```
org.mobyproject.buildkit.worker.snapshotter: overlayfs
```

**Problem:** The builder is using `overlayfs` snapshotter, NOT `stargz` snapshotter!

### Why This Matters

From the workload generator (`workload-generator/generate.go:189`):
```go
if estargz {
    args = append(args, "--output",
        "type=registry,oci-mediatypes=true,compression=estargz,force-compression=true")
}
```

The `compression=estargz` flag is passed to buildx, but because the underlying buildkit worker uses `overlayfs` snapshotter instead of `stargz` snapshotter, it:
1. Doesn't understand the `compression=estargz` directive
2. Falls back to default gzip compression
3. Creates regular OCI layers with `tar+gzip` media type

## Solution

### Create Buildkit Builder with Stargz Snapshotter

**Step 1: Create buildkitd configuration**

```bash
cat > /tmp/buildkitd.toml <<EOF
[worker.oci]
  enabled = false

[worker.containerd]
  enabled = true
  namespace = "buildkit"
  snapshotter = "stargz"

[[worker.containerd.gcpolicy]]
  keepBytes = 512000000
  keepDuration = 172800
  filters = [ "type==source.local", "type==exec.cachemount", "type==source.git.checkout"]

[[worker.containerd.gcpolicy]]
  all = true
  keepBytes = 1024000000
EOF
```

**Key configuration:**
- `worker.oci.enabled = false` - Disable OCI worker
- `worker.containerd.enabled = true` - Enable containerd worker
- `snapshotter = "stargz"` - **Use stargz snapshotter**

**Step 2: Remove old builder and create new one**

```bash
# Remove old builder
docker buildx rm estargz-builder

# Create new builder with stargz snapshotter
docker buildx create --use --name estargz-builder \
  --driver docker-container \
  --driver-opt network=host \
  --driver-opt image=moby/buildkit:v0.13.0 \
  --buildkitd-flags '--oci-worker=false --containerd-worker=true --containerd-worker-snapshotter=stargz' \
  --config /tmp/buildkitd.toml
```

**Step 3: Bootstrap and verify**

```bash
# Bootstrap the builder
docker buildx inspect --bootstrap estargz-builder

# Verify snapshotter
docker buildx inspect estargz-builder | grep snapshotter
```

**Expected output:**
```
org.mobyproject.buildkit.worker.snapshotter: stargz
```

### Rebuild Workload Images

Once the builder is correctly configured, rebuild all workload images:

```bash
cd workload-generator

# Rebuild all sizes (example with 2GB)
go run generate.go -size=2048 -pattern=few-large
```

### Verify eStargz Format

After rebuilding, verify the images are actually eStargz:

```bash
# Check manifest
curl -s http://localhost:5000/v2/workload-2048mb-few-large/manifests/sha256:... \
  -H "Accept: application/vnd.oci.image.manifest.v1+json" | \
  jq '.layers[].mediaType'
```

**Should see:**
```
"application/vnd.oci.image.layer.v1.tar+gzip+estargz"
```

**Test pull time:**
```bash
sudo ./startup-bench -image=localhost:5000/workload-2048mb-few-large:esgz \
                     -snapshotter=stargz -mode=cold -iterations=1
```

**Should see:** Pull time ~500-1000ms (not 13 seconds!)

## Alternative Solution: Use ctr-remote

If buildkit configuration proves difficult, can use the documented `ctr-remote` workflow:

```bash
# Build base image with regular Docker (no eStargz)
docker buildx build --builder default -t localhost:5000/workload-2048mb:latest --push .

# Convert to eStargz using ctr-remote
sudo ctr-remote image pull localhost:5000/workload-2048mb:latest
sudo ctr-remote image optimize --no-optimize --oci \
  localhost:5000/workload-2048mb:latest \
  localhost:5000/workload-2048mb:esgz
sudo ctr-remote images push --plain-http localhost:5000/workload-2048mb:esgz
```

This is the approach documented in `CLAUDE.md` and guaranteed to work.

## Impact

### Current State (Incorrect)
- `:esgz` images are actually regular gzip
- Pull times: 13-48s (downloading full layers)
- No lazy pulling benefits
- "stargz" snapshotter behaves like overlayfs
- Benchmark results comparing overlayfs vs stargz are **invalid**

### After Fix
- `:esgz` images will be true eStargz format
- Pull times: ~500-1000ms (metadata only)
- True lazy pulling on container start
- Accurate benchmark comparisons
- Expected performance: **60x faster cold starts** for large images

## Related Issues

### Previous Bug: Content Blob Caching
- **File**: `docs/work/2025-10-17-001-bug-cold-start-content-blob-caching.md`
- **Status**: ✅ Fixed with synchronous delete

That bug was about content blobs not being removed between benchmark iterations. This is a **separate issue** - the images themselves are in the wrong format.

### Tasks Affected
- **File**: `docs/tasks/2025-10-16-002-feature-cold-warm-startup-benchmark.md`
- **Status**: Need to re-run benchmarks with correct eStargz images
- All existing benchmark results in `benchmark-results/` are **invalid** for stargz comparisons

## Next Steps

1. ✅ **Identify root cause** - DONE (wrong snapshotter in buildkit)
2. ⏳ **Fix buildkit builder** - Create with stargz snapshotter
3. ⏳ **Rebuild all workload images** - 8MB through 8GB
4. ⏳ **Verify eStargz format** - Check media types
5. ⏳ **Re-run benchmarks** - Get accurate overlayfs vs stargz comparison
6. ⏳ **Update documentation** - Document buildkit setup in CLAUDE.md

## Lessons Learned

1. **Verify assumptions with evidence**: Just because an image is tagged `:esgz` doesn't mean it's actually eStargz - check the manifest!

2. **Performance metrics reveal truth**: The 13-48s pull times were the clue that led to discovering the media type issue

3. **Infrastructure matters**: The buildkit builder configuration is critical - `compression=estargz` only works if the worker uses `stargz` snapshotter

4. **Read the docs carefully**: The stargz-snapshotter README does explain the buildkit setup, but it's easy to miss the snapshotter requirement

5. **Linear scaling = wrong approach**: Pull times scaling with image size (2GB→13s, 4GB→24s, 8GB→48s) immediately suggested full downloads, not lazy pulling

## References

- [stargz-snapshotter BuildKit documentation](https://github.com/containerd/stargz-snapshotter?tab=readme-ov-file#building-estargz-images-using-buildkit)
- [BuildKit containerd worker configuration](https://github.com/moby/buildkit/blob/master/docs/buildkitd.toml.md)
- [OCI Image Spec - Media Types](https://github.com/opencontainers/image-spec/blob/main/media-types.md)
- Project file: `CLAUDE.md` - Documents ctr-remote workflow
- Project file: `workload-generator/generate.go` - Image generation code

## Code Changes Needed

### Option 1: Fix Buildkit Builder (Recommended)

**New file**: `setup-buildkit-estargz.sh`
```bash
#!/bin/bash
# Setup buildkit builder with stargz snapshotter for eStargz image creation

# Create buildkitd config
cat > /tmp/buildkitd.toml <<EOF
[worker.oci]
  enabled = false

[worker.containerd]
  enabled = true
  namespace = "buildkit"
  snapshotter = "stargz"
EOF

# Remove old builder if exists
docker buildx rm estargz-builder 2>/dev/null || true

# Create new builder
docker buildx create --use --name estargz-builder \
  --driver docker-container \
  --driver-opt network=host \
  --driver-opt image=moby/buildkit:v0.13.0 \
  --buildkitd-flags '--oci-worker=false --containerd-worker=true --containerd-worker-snapshotter=stargz' \
  --config /tmp/buildkitd.toml

# Bootstrap
docker buildx inspect --bootstrap estargz-builder

# Verify
echo "Verifying snapshotter configuration..."
docker buildx inspect estargz-builder | grep snapshotter
```

### Option 2: Use ctr-remote Workflow

**Update**: `workload-generator/generate.go`

Replace buildx eStargz build with ctr-remote optimization:
```go
// Instead of:
if err := buildxBuild(buildDir, esgzRef, true); err != nil

// Do:
// 1. Build base with regular buildx
// 2. Use ctr-remote to convert
```

This requires more changes but is guaranteed to work.

## Current Status

- ✅ **Root cause identified**: Wrong snapshotter in buildkit builder
- ✅ **Solution documented**: Buildkit configuration with stargz snapshotter
- ⏳ **Fix pending**: Need to rebuild builder and regenerate images
- ⏳ **Benchmarks invalid**: Current results don't test true eStargz

**Blocker**: All benchmark results comparing overlayfs vs "stargz" are comparing overlayfs vs overlayfs (both downloading full layers). Need to fix and re-run.
