# Integration Test Setup

This document describes how to set up your environment for running integration tests for the containerd-bench framework.

## Prerequisites

### Required Software

1. **containerd** (v1.7+)
   ```bash
   # Check if installed
   containerd --version

   # Install if needed (Ubuntu/Debian)
   sudo apt-get update
   sudo apt-get install containerd
   ```

2. **runc** (v1.1+)
   ```bash
   # Check if installed
   runc --version

   # Usually installed with containerd
   ```

3. **Go** (1.21+)
   ```bash
   go version
   ```

4. **Docker** (for local registry)
   ```bash
   docker --version
   ```

5. **jq** (for analyzing results)
   ```bash
   sudo apt-get install jq
   ```

### Required Permissions

Tests need to interact with containerd, which requires elevated permissions:

**Option 1: Add user to containerd group** (recommended)
```bash
sudo usermod -aG containerd $USER
newgrp containerd
```

**Option 2: Run tests with sudo**
```bash
sudo go test ./tests/integration/... -v
```

## Environment Setup

### 1. Start Local Registry

Integration tests expect a local registry on port 5000:

```bash
# Start registry
docker run -d --name registry -p 5000:5000 registry:2

# Verify it's running
curl -s http://localhost:5000/v2/_catalog
```

### 2. Configure containerd for Local Registry

Create registry configuration:

```bash
sudo mkdir -p /etc/containerd/certs.d/localhost:5000
```

Create `/etc/containerd/certs.d/localhost:5000/hosts.toml`:
```toml
server = "http://localhost:5000"

[host."http://localhost:5000"]
capabilities = ["pull", "resolve", "push"]
skip_verify = true
```

Restart containerd:
```bash
sudo systemctl restart containerd
sudo systemctl status containerd
```

### 3. Start containerd

```bash
# Start containerd if not running
sudo systemctl start containerd

# Enable on boot
sudo systemctl enable containerd

# Verify status
sudo systemctl status containerd

# Check socket exists
ls -l /run/containerd/containerd.sock
```

### 4. (Optional) Setup Stargz Snapshotter

For testing stargz snapshotter:

```bash
# Navigate to stargz binaries
cd /path/to/stargz/

# Install stargz-snapshotter service
sudo cp stargz-snapshotter.service /etc/systemd/system/
sudo systemctl daemon-reload

# Configure stargz-snapshotter
sudo mkdir -p /etc/containerd-stargz-grpc
# Copy config if needed

# Start service
sudo systemctl start stargz-snapshotter
sudo systemctl status stargz-snapshotter

# Enable on boot
sudo systemctl enable stargz-snapshotter
```

**Configure containerd to use stargz**:

Add to `/etc/containerd/config.toml`:
```toml
[proxy_plugins]
  [proxy_plugins.stargz]
    type = "snapshot"
    address = "/run/containerd-stargz-grpc/containerd-stargz-grpc.sock"
```

Restart containerd:
```bash
sudo systemctl restart containerd
```

### 5. (Optional) GPU Support

For GPU-enabled tests:

```bash
# Install nvidia-container-toolkit
distribution=$(. /etc/os-release;echo $ID$VERSION_ID)
curl -s -L https://nvidia.github.io/nvidia-docker/gpgkey | sudo apt-key add -
curl -s -L https://nvidia.github.io/nvidia-docker/$distribution/nvidia-docker.list | \
  sudo tee /etc/apt/sources.list.d/nvidia-docker.list

sudo apt-get update
sudo apt-get install -y nvidia-container-toolkit

# Configure containerd for nvidia
sudo nvidia-ctk runtime configure --runtime=containerd
sudo systemctl restart containerd
```

## Preparing Test Images

### Push Test Image to Local Registry

```bash
# Pull a small test image
docker pull alpine:latest

# Tag for local registry
docker tag alpine:latest localhost:5000/alpine:test

# Push to local registry
docker push localhost:5000/alpine:test

# Verify
curl -s http://localhost:5000/v2/alpine/tags/list
```

### (Optional) Create eStargz Test Image

If testing stargz snapshotter:

```bash
# Pull image to containerd
sudo ctr-remote image pull docker.io/library/alpine:latest

# Convert to eStargz format
sudo ctr-remote image optimize --oci \
  docker.io/library/alpine:latest \
  localhost:5000/alpine:esgz

# Push to local registry
sudo ctr-remote images push --plain-http localhost:5000/alpine:esgz

# Verify
curl -s http://localhost:5000/v2/alpine/tags/list
```

## Running Tests

### ⚠️ Important: Container Operations Require Sudo

**Container lifecycle tests require root privileges** due to how the containerd Go client SDK works:

- **PullImage operations**: ✅ Work without sudo
- **Container operations** (create, start, stop): ❌ Require sudo

**Why?** The containerd Go client library performs **client-side snapshot mounting** (not server-side like Docker). Mount operations require `CAP_SYS_ADMIN` capability.

See [Mount Permission Issue](../docs/work/2025-10-16-006-bug-mount-permission-container-operations.md) for full technical explanation.

### Run Tests with Sudo (Recommended)

```bash
cd containerd-bench

# Run all integration tests
sudo -E go test ./tests/integration/... -v

# Run with timeout
sudo -E go test ./tests/integration/... -v -timeout 10m

# Run specific test
sudo -E go test ./tests/integration/... -v -run TestPullImage
```

**Note**: The `-E` flag preserves environment variables (PATH, GOPATH, etc.)

### Without Sudo (Limited - Pull Operations Only)

Pull operations work without sudo:

```bash
# Only PullImage tests will pass
go test ./tests/integration/... -v -run TestPullImage
```

### Set Environment Variables (if needed)

```bash
export CONTAINERD_SOCKET="/run/containerd/containerd.sock"
export TEST_REGISTRY="localhost:5000"
export TEST_IMAGE="localhost:5000/alpine:test"
```

### Expected Test Duration

- **PullImage tests**: 10-30 seconds (depending on image size and network)
- **Container lifecycle tests**: 5-15 seconds (with sudo)
- **Full test suite**: 1-3 minutes (with sudo)

### Alternative: Rootless Containerd (Future)

For true non-root operation, set up rootless containerd:

**Setup**: https://github.com/containerd/nerdctl/blob/main/extras/rootless/containerd-rootless-setuptool.sh

```bash
# Install rootless containerd
containerd-rootless-setuptool.sh install

# Run tests using rootless socket
export CONTAINERD_SOCKET=$XDG_RUNTIME_DIR/containerd/containerd.sock
go test ./tests/integration/... -v
```

**Note**: Rootless setup is complex and requires additional configuration (RootlessKit, cgroups v2, etc.)

## Troubleshooting

### Test fails with "permission denied" or "operation not permitted"

**Problem 1**: User doesn't have permission to access containerd socket

**Solution**:
```bash
# Add user to containerd group
sudo usermod -aG containerd $USER
newgrp containerd
```

**Problem 2**: Container creation fails with "failed to mount /run/user/1000/... operation not permitted"

**This is expected!** Container operations require mounting, which needs root privileges.

**Solution**: Run tests with sudo:
```bash
sudo -E go test ./tests/integration/... -v
```

See [technical explanation](../docs/work/2025-10-16-006-bug-mount-permission-container-operations.md) for why this is required.

### Test fails with "connection refused"

**Problem**: containerd not running

**Solution**:
```bash
# Start containerd
sudo systemctl start containerd
sudo systemctl status containerd

# Check socket exists
ls -l /run/containerd/containerd.sock
```

### Test fails with "unknown snapshotter: stargz"

**Problem**: stargz-snapshotter not running or not configured

**Solution**:
```bash
# Check stargz-snapshotter status
sudo systemctl status stargz-snapshotter

# Verify containerd config
sudo grep -A5 "proxy_plugins" /etc/containerd/config.toml

# Restart services
sudo systemctl restart stargz-snapshotter
sudo systemctl restart containerd
```

### Test fails with "manifest unknown"

**Problem**: Image not available in local registry

**Solution**:
```bash
# Check registry contents
curl -s http://localhost:5000/v2/_catalog
curl -s http://localhost:5000/v2/alpine/tags/list

# Push test image
docker pull alpine:latest
docker tag alpine:latest localhost:5000/alpine:test
docker push localhost:5000/alpine:test
```

### Test hangs or times out

**Problem**: Image pull taking too long

**Solution**:
```bash
# Use smaller test image
export TEST_IMAGE="localhost:5000/alpine:test"

# Increase timeout
go test ./tests/integration/... -v -timeout 15m

# Pre-pull image manually
sudo ctr -n default images pull localhost:5000/alpine:test
```

### Tests leave containers/images behind

**Problem**: Tests interrupted or cleanup failed

**Solution**:
```bash
# Clean up test containers
sudo ctr -n default containers ls | grep bench- | awk '{print $1}' | xargs -r sudo ctr -n default containers rm

# Clean up test images
sudo ctr -n default images ls | grep test | awk '{print $1}' | xargs -r sudo ctr -n default images rm

# Or delete entire namespace (if dedicated test namespace)
sudo ctr -n test containers rm $(sudo ctr -n test containers ls -q)
sudo ctr -n test images rm $(sudo ctr -n test images ls -q)
```

## Cleanup After Tests

### Stop Services

```bash
# Stop test registry
docker stop registry
docker rm registry

# (Optional) Stop stargz-snapshotter if not needed
sudo systemctl stop stargz-snapshotter
```

### Clean containerd

```bash
# Remove test images
sudo ctr -n default images ls | grep localhost:5000 | awk '{print $1}' | xargs -r sudo ctr -n default images rm

# Remove test containers
sudo ctr -n default containers ls | grep bench- | awk '{print $1}' | xargs -r sudo ctr -n default containers rm
```

## Continuous Integration Setup

For CI/CD environments:

```bash
#!/bin/bash
# ci-setup.sh

set -e

# Start containerd
sudo systemctl start containerd

# Start local registry
docker run -d -p 5000:5000 --name registry registry:2

# Configure containerd for local registry
sudo mkdir -p /etc/containerd/certs.d/localhost:5000
cat <<EOF | sudo tee /etc/containerd/certs.d/localhost:5000/hosts.toml
server = "http://localhost:5000"

[host."http://localhost:5000"]
capabilities = ["pull", "resolve", "push"]
skip_verify = true
EOF

# Restart containerd
sudo systemctl restart containerd

# Wait for services
sleep 5

# Push test image
docker pull alpine:latest
docker tag alpine:latest localhost:5000/alpine:test
docker push localhost:5000/alpine:test

# Run tests
cd containerd-bench
go test ./tests/integration/... -v -timeout 10m

# Cleanup
docker stop registry && docker rm registry
```

## Test Development Tips

1. **Use unique container IDs**: Tests should generate unique IDs to avoid conflicts
2. **Always cleanup**: Use defer or explicit cleanup in tests
3. **Check service status first**: Verify containerd is running before tests
4. **Use small images**: Alpine (~5MB) is perfect for fast tests
5. **Mock when possible**: Only use integration tests for actual containerd interaction
6. **Isolate namespaces**: Use separate namespace for tests if possible

## References

- [containerd Getting Started](https://github.com/containerd/containerd/blob/main/docs/getting-started.md)
- [stargz-snapshotter Setup](https://github.com/containerd/stargz-snapshotter#quick-start)
- [containerd Configuration](https://github.com/containerd/containerd/blob/main/docs/man/containerd-config.toml.5.md)
