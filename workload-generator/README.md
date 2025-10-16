# Workload Generator

Generate synthetic container images for benchmarking eStargz vs overlayfs performance.

## Overview

This tool creates Docker images with controlled file patterns to test lazy pulling behavior:

- **many-small**: Many small files (1MB each) - tests metadata overhead and many fetch requests
- **few-large**: Few large files (8 files) - tests streaming and large chunk handling

Each image is generated in two formats:
- **Base OCI** (`latest` tag) - standard Docker image format for overlayfs
- **eStargz** (`esgz` tag) - optimized for lazy pulling with stargz snapshotter

## Directory Structure

```
workload-generator/
├── generate.go              # Main generator (Go)
├── setup_buildkit.sh        # BuildKit setup script
├── generate_all.sh          # Batch generation script
├── templates/               # Template files
│   ├── Dockerfile.many-small.tmpl
│   ├── Dockerfile.few-large.tmpl
│   └── workload.py          # Container workload script
└── build/                   # Generated build contexts (gitignored)
```

## Prerequisites

### Required

1. **Docker** (v20.10+)
   ```bash
   docker --version
   ```

2. **Docker BuildX Plugin** ⚠️ **REQUIRED**
   ```bash
   # Check if installed
   docker buildx version

   # If not installed, install via:
   # Arch Linux:
   sudo pacman -S docker-buildx

   # Or manual installation:
   mkdir -p ~/.docker/cli-plugins/
   curl -Lo ~/.docker/cli-plugins/docker-buildx \
     https://github.com/docker/buildx/releases/download/v0.12.0/buildx-v0.12.0.linux-amd64
   chmod +x ~/.docker/cli-plugins/docker-buildx

   # Verify
   docker buildx version
   ```

3. **Go 1.21+**
   ```bash
   go version
   ```

4. **Local Docker Registry**
   ```bash
   # Start registry if not running
   docker run -d --name registry -p 5000:5000 registry:2

   # Verify
   curl -s http://localhost:5000/v2/_catalog
   ```

### Why BuildX is Required

BuildX provides native eStargz compression during image build, which is:
- **2x faster** than the two-step ctr-remote conversion method
- **Single-step** build and push (vs build → pull → optimize → push)
- **Less disk I/O** and cleaner workflow

Without BuildX, the generator will fail with:
```
docker: unknown command: docker buildx
```

## Quick Start

### 1. Setup BuildKit

```bash
./setup_buildkit.sh
```

This creates a BuildKit builder named `estargz-builder` with eStargz support.

### 2. Generate Single Image

```bash
# Build generator
go build -o generator generate.go

# Generate 1GB many-small pattern
./generator -size=1024 -pattern=many-small

# Generate 4GB few-large pattern
./generator -size=4096 -pattern=few-large
```

### 3. Generate All Test Images

```bash
./generate_all.sh
```

This generates all 28 images (7 sizes × 2 patterns × 2 formats):
- 8MB, 64MB, 512MB, 1GB, 2GB, 4GB, 8GB
- many-small, few-large
- Base OCI + eStargz

## Usage

### Generator Flags

```
./generator [options]

Options:
  -size int
      Size in MB (required, e.g., 1024 for 1GB)
  -pattern string
      File pattern: many-small or few-large (required)
  -registry string
      Registry to push to (default "localhost:5000")
  -skip-base
      Skip building base OCI image (only build eStargz)
  -skip-estargz
      Skip building eStargz image (only build base)
```

### Examples

```bash
# Generate both formats (base + eStargz)
./generator -size=1024 -pattern=many-small

# Generate only eStargz
./generator -size=2048 -pattern=few-large -skip-base

# Use custom registry
./generator -size=512 -pattern=many-small -registry=myregistry.com:5000
```

## File Patterns

### many-small

- **File count**: Equal to size in MB
- **File size**: 1MB per file
- **Example** (1GB image): 1024 files × 1MB each

### few-large

- **File count**: Fixed at 8 files
- **File size**: Total size / 8
- **Example** (1GB image): 8 files × 128MB each

## Image Naming Convention

```
{registry}/workload-{size}mb-{pattern}:{tag}
```

Examples:
- `localhost:5000/workload-1024mb-many:latest` (base OCI)
- `localhost:5000/workload-1024mb-many:esgz` (eStargz)
- `localhost:5000/workload-4096mb-few:latest`
- `localhost:5000/workload-4096mb-few:esgz`

## How It Works

### 1. Template Rendering

The generator reads Dockerfile templates and fills in:
- `{{.FileCount}}` - Number of files to generate
- `{{.FileSizeMB}}` - Size of each file in MB

### 2. Build Context Creation

Creates temporary directory with:
- Rendered Dockerfile
- `workload.py` script (copied from templates)

### 3. BuildKit Build

Uses `docker buildx` with:
- **Base**: Standard registry output
- **eStargz**: Registry output with `compression=estargz,force-compression=true`

### 4. Registry Push

Images automatically pushed to registry during build.

## Workload Script

The `workload.py` script inside containers:

1. Lists all `.dat` files in `/workload/`
2. Reads entire content of each file (1MB chunks)
3. Logs progress every 10 files
4. Reports total MB read

This triggers stargz lazy pulling when containers start.

## Verification

### Check generated images in registry

```bash
curl -s http://localhost:5000/v2/_catalog | jq
```

### List tags for specific image

```bash
curl -s http://localhost:5000/v2/workload-1024mb-many/tags/list | jq
```

### Inspect build artifacts

```bash
ls -lh build/workload-1024mb-many/
cat build/workload-1024mb-many/Dockerfile
```

## Troubleshooting

### BuildX not installed

**Error**: `docker: unknown command: docker buildx`

**Solution**: Install docker-buildx plugin (see Prerequisites section above)

### Builder not found

```bash
docker buildx ls
./setup_buildkit.sh
```

### Registry connection issues

Ensure local registry is running:
```bash
docker ps | grep registry
docker run -d --name registry -p 5000:5000 registry:2
```

### Build failures

Check BuildKit logs:
```bash
docker logs $(docker ps -q --filter "name=buildkit")
```

### Out of disk space

Large images consume significant space. Clean up:
```bash
# Remove build artifacts
rm -rf build/

# Clean Docker cache
docker builder prune

# Remove old images from registry
# (requires registry API calls or restart)
```

## Performance Notes

### Generation Time Estimates

- 8MB image: ~1-2 seconds
- 1GB image: ~2-3 minutes
- 8GB image: ~15-20 minutes
- **Total for all 28 images**: ~2-3 hours

### Disk Space Requirements

- Temporary build context: Minimal (<1GB)
- Docker layer cache: ~28GB (before push)
- Registry storage: ~28GB (persistent)

### Optimization Tips

1. **Parallel generation**: Run multiple `generator` instances
2. **Skip base images**: Use `-skip-base` if only testing stargz
3. **Incremental builds**: BuildKit caches base layers (python:3.10-slim)

## Next Steps

After generation, use the containerd-bench framework to benchmark these images:

```bash
cd ../containerd-bench
go run examples/simple_benchmark.go \
  -image=localhost:5000/workload-1024mb-many:esgz \
  -snapshotter=stargz
```

See `../benchmarks/` for complete benchmark runners.
