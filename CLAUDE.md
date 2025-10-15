# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This repository is a benchmarking setup for LLM container images using eStargz (extended stargz) format with containerd. The project focuses on optimizing large LLM container images for faster pull and startup times by converting them to the eStargz format, which enables lazy pulling of container image layers.

## Architecture

### Core Components

1. **Local Docker Registry** (`localhost:5000`): Used as an intermediary registry to store both base and optimized images during benchmarking
2. **Stargz Snapshotter**: A containerd plugin that enables lazy pulling of eStargz-formatted images
3. **ctr-remote**: CLI tool for pulling, optimizing, and pushing images in eStargz format

### Image Optimization Workflow

The setup follows this pipeline:
1. Pull base LLM image from remote registry (e.g., `llamaedge/llama2-7b-cuda:latest`)
2. Push to local registry
3. Use `ctr-remote` to pull and optimize the image to eStargz format
4. Push optimized image back to local registry
5. Both versions (base and eStargz) are available for benchmarking comparisons

### Binary Components

The `stargz/` directory contains pre-compiled binaries from the stargz-snapshotter project (v0.17.0):
- `containerd-stargz-grpc`: The main snapshotter daemon
- `ctr-remote`: CLI tool for image operations with eStargz support
- `stargz-store`: Storage backend for eStargz layers
- `stargz-store-helper`: Helper utility for storage operations
- `stargz-fuse-manager`: FUSE filesystem manager for lazy mounting
- `stargz-snapshotter.service`: systemd service definition

## System Requirements

- containerd (with Nvidia runtime support for GPU-based LLMs)
- runc
- docker
- git
- Running local Docker registry on port 5000

## Common Commands

### Setup and Configuration

Start local Docker registry:
```bash
docker run -d --name registry -p 5000:5000 registry:2
```

Run full setup (downloads and optimizes LLM image):
```bash
./setup.sh
```

Check images in local registry:
```bash
curl -s http://localhost:5000/v2/_catalog
```

List tags for specific repository:
```bash
curl -s http://localhost:5000/v2/llama2-7b-cuda/tags/list
```

### Working with ctr-remote

Pull image with eStargz support:
```bash
sudo ctr-remote image pull localhost:5000/llama2-7b-cuda:base
```

Optimize image to eStargz format:
```bash
sudo ctr-remote image optimize --no-optimize --oci \
  localhost:5000/llama2-7b-cuda:base \
  localhost:5000/llama2-7b-cuda:esgz
```

Push eStargz image (with plain HTTP for local registry):
```bash
sudo ctr-remote images push --plain-http localhost:5000/llama2-7b-cuda:esgz
```

Remove images:
```bash
sudo ctr-remote image rm --sync localhost:5000/llama2-7b-cuda:base
```

### Stargz Snapshotter Management

The snapshotter runs as a systemd service and must be started before containerd:
```bash
sudo systemctl start stargz-snapshotter
sudo systemctl status stargz-snapshotter
```

## Configuration Notes

### Containerd Configuration

Containerd must be configured to:
1. Trust the local registry (`/etc/containerd/certs.d/` configuration)
2. Use Nvidia runtime for GPU support: `sudo nvidia-ctk runtime configure --runtime=containerd`
3. Integrate with stargz-snapshotter (configured in `/etc/containerd-stargz-grpc/config.toml`)

### Registry Configuration

Add to containerd registry configuration:
```toml
[host."http://localhost:5000"]
capabilities = ["pull", "resolve", "push"]
skip_verify = true
```

## Setup Script Configuration

The `setup.sh` script uses these key variables:
- `REGISTRY_HOST`: Local registry address (default: `localhost:5000`)
- `BASE_IMAGE`: Source LLM image to optimize (default: `llamaedge/llama2-7b-cuda:latest`)
- `LOCAL_BASE`: Tagged name for base image in local registry
- `LOCAL_ESGZ`: Tagged name for eStargz-optimized image
- `CTR_REMOTE_BIN`: Path to ctr-remote binary

Edit these variables in `setup.sh` to work with different LLM images or registry configurations.

## Important Notes

- All `ctr-remote` commands require `sudo` as they interact with containerd
- The `--plain-http` flag is required when pushing to the insecure local registry
- The `--no-optimize` flag in the optimize command disables content-based optimization (focuses on format conversion only)
- Images should be removed with `--sync` flag to ensure cleanup is synchronized with the snapshotter
- The stargz-snapshotter service must be running and healthy before performing image operations

## Systematic File Naming
Format: `YYYY-MM-DD-[001-999]-[category]-[four-word-summary].md`
Folder: `docs/work/`
Categories: `bug` | `feature` | `task` | `research` | `learnings`

Examples:
- `2025-07-18-001-feature-user-authentication-system.md`
- `2025-07-18-002-bug-database-connection-timeout.md`

## Communication Style
- **Concise**: No fluff, direct responses
- **Evidence-based**: Show, don't just tell
- **Contextual**: Reference past learnings from `docs/work/`

## Planning Protocol
1. **Context Gathering**: Check `docs/work/` for relevant past decisions
2. **Assumption Documentation**: Explicit assumptions in plan files
3. **Execution Gate**: Only proceed after planning is complete


When context drops below 30%: 

1. Document every decision made
2. List what failed (with code snippets)  
3. Note what worked brilliantly
4. Write handoff notes for next session

Use the `Systematic File Naming` given above.