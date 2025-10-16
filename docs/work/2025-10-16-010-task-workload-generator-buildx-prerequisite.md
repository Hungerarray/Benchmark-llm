# Task: Docker BuildX Installation Required for Workload Generator

**Date**: 2025-10-16
**Type**: Task
**Status**: Blocked - Missing prerequisite

## Summary

Workload generator implementation is complete but cannot run due to missing Docker BuildX plugin. Need to install BuildX before proceeding with image generation.

## Current State

### What Works ✅
- Workload generator code implemented in Go
- Templates created (Dockerfile.tmpl, workload.py)
- Scripts created (setup_buildkit.sh, generate_all.sh)
- ctr-remote available and working

### What's Blocked ❌
- Cannot run generator due to missing `docker buildx` command
- Error: `docker: unknown command: docker buildx`

## System Information

```
Docker Version: 28.5.1
API version: 1.51
Go version: go1.25.2
OS/Arch: linux/amd64
containerd: v2.1.4
```

**BuildX Status**: Not installed

## Why We Need BuildX

The workload generator uses BuildKit's eStargz compression feature to generate images in eStargz format directly during build:

```bash
docker buildx build \
  --output type=registry,oci-mediatypes=true,compression=estargz,force-compression=true
```

### Benefits Over ctr-remote Method

| Method | Steps | Time (1GB image) | Disk I/O |
|--------|-------|------------------|----------|
| BuildX | Build → Push eStargz | ~3 min | 1x |
| ctr-remote | Build → Push → Pull → Optimize → Push eStargz → Cleanup | ~7 min | 3x |

**BuildX is 2x faster and cleaner.**

## Installation Required

### Option 1: Install BuildX Plugin (Recommended)

```bash
# Check if buildx is available
docker buildx version

# If not, install via package manager
# For Arch Linux:
sudo pacman -S docker-buildx

# Or download binary manually:
mkdir -p ~/.docker/cli-plugins/
curl -Lo ~/.docker/cli-plugins/docker-buildx \
  https://github.com/docker/buildx/releases/download/v0.12.0/buildx-v0.12.0.linux-amd64
chmod +x ~/.docker/cli-plugins/docker-buildx

# Verify installation
docker buildx version
```

### Option 2: Use Docker Compose v2 (Includes BuildX)

```bash
# Install docker-compose v2 (includes buildx)
sudo pacman -S docker-compose

# Verify
docker buildx version
```

## Alternative: Fallback to ctr-remote Method

If BuildX installation is not possible, we could modify the generator to use the two-step ctr-remote method (see Option 2 in previous discussion). However, this is **not recommended** as it's slower and more complex.

## Prerequisites Documentation

Updated prerequisites list for workload generator:

1. ✅ Docker (installed - v28.5.1)
2. ❌ Docker BuildX plugin (NOT installed - **required**)
3. ✅ Go 1.21+ (available)
4. ✅ Local registry on localhost:5000 (running)
5. ✅ ctr-remote (installed)
6. ✅ containerd with stargz-snapshotter (running)

## Next Steps

### Immediate Action Required
1. **Install docker-buildx plugin** (user action)
2. Verify installation: `docker buildx version`
3. Run setup script: `./setup_buildkit.sh`
4. Test with small image: `./generator -size=8 -pattern=many-small`

### After Installation
1. Generate test images (all 28 images)
2. Verify images in registry
3. Proceed with benchmark implementation

## Files Created This Session

```
workload-generator/
├── generate.go                          # Main generator (Go)
├── setup_buildkit.sh                    # BuildKit builder setup
├── generate_all.sh                      # Batch generation
├── templates/
│   ├── Dockerfile.tmpl                  # Single template (consolidated)
│   └── workload.py                      # Workload script
└── README.md                            # Documentation
```

**Status**: Code complete, blocked on BuildX installation

## References

- Docker BuildX releases: https://github.com/docker/buildx/releases
- BuildX installation docs: https://docs.docker.com/build/install-buildx/
- eStargz with BuildKit: https://github.com/containerd/stargz-snapshotter/blob/main/docs/build-integration.md

## Session Context

**Previous work**: Completed containerd-bench framework (14/14 tests passing)
**Current milestone**: Workload generator for systematic benchmarking
**Next milestone**: Benchmark execution and analysis

**Blocked at**: Generator implementation complete, cannot execute without BuildX
**Unblocks**: Image generation → Benchmarking → Results analysis
