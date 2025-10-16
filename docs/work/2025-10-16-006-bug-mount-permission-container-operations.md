# Bug: Mount Permission Errors in Container Operations

**Date**: 2025-10-16
**Type**: Bug
**Status**: Investigating
**Severity**: High - Blocks container lifecycle tests

## Summary

After fixing the namespace issue, container creation operations now fail with "operation not permitted" errors when attempting to mount snapshots. The error occurs in `/run/user/1000/` which suggests a user permission or rootless containerd configuration issue.

## Problem Statement

### Symptoms

Container creation tests fail with mount permission errors:

```
=== RUN   TestCreateContainer_WithOptions
    create_test.go:64: Failed to create container: failed to unmount /run/user/1000/containerd-mount3357281279: operation not permitted: failed to mount /run/user/1000/containerd-mount3357281279: operation not permitted
--- FAIL: TestCreateContainer_WithOptions (0.17s)

=== RUN   TestContainerLifecycle_Complete
    lifecycle_test.go:51: Step 2: Creating container...
    lifecycle_test.go:58: Failed to create container: failed to unmount /run/user/1000/containerd-mount1093501385: operation not permitted: failed to mount /run/user/1000/containerd-mount1093501385: operation not permitted
--- FAIL: TestContainerLifecycle_Complete (0.06s)
```

### Affected Tests

**Container Creation Tests**: 5/6 FAIL ❌
- TestCreateContainer_WithOptions - FAIL (mount error)
- TestCreateContainer_WithStargz - SKIP (stargz not available)
- TestCreateContainer_WithGPU - FAIL (mount error)
- TestCreateContainer_MissingImage - FAIL (different issue - logging)
- TestCreateContainer_ImageNotPulled - PASS ✅

**Lifecycle Tests**: 3/4 FAIL ❌
- TestContainerLifecycle_Complete - FAIL (mount error)
- TestContainerLifecycle_WithTrace - PASS ✅ (no container creation)
- TestStopContainer_Timeout - FAIL (mount error)
- TestContainerLifecycle_MultipleIterations - FAIL (mount error)

**Pull Tests**: 4/4 PASS ✅
- All PullImage tests pass (no mounting required)

### Test Results Summary

```
PASS: 6 tests
FAIL: 8 tests
SKIP: 1 test
Total: 15 tests
```

## Root Cause Analysis

### Mount Path Issue

Containerd is attempting to create temporary mounts in `/run/user/1000/`:
```
/run/user/1000/containerd-mount3357281279
/run/user/1000/containerd-mount1435671561
/run/user/1000/containerd-mount1093501385
```

This path is suspicious because:
1. `/run/user/1000/` is the XDG runtime directory for UID 1000
2. Containerd is configured to use `/run/containerd/` as state directory
3. This suggests rootless or user-namespace mode

### Containerd Configuration

Checked containerd config:
```bash
$ containerd config dump | grep -i "root\|state"
root = '/var/lib/containerd'
state = '/run/containerd'
```

**Expected behavior**: Mounts should be in `/run/containerd/` or `/var/lib/containerd/`
**Actual behavior**: Mounts attempted in `/run/user/1000/`

### Permission Context

Current setup:
- User: `ranjan` (UID 1000)
- Group: `containerd` (GID 995)
- Socket: `/run/containerd/containerd.sock` (root:containerd, 0660)
- Non-root access: ✅ Working (via containerd group)

The user can communicate with containerd (PullImage works) but cannot create mounts.

## Hypothesis

### Theory 1: Rootless Containerd Mode
Containerd might be running in rootless mode where:
- Mounts are created in user's runtime directory
- User namespace remapping is active
- Additional permissions needed for mount operations

**Evidence**:
- Mount paths in `/run/user/1000/`
- "operation not permitted" on mount/unmount
- Pull operations work (no mounting needed)

### Theory 2: Insufficient Capabilities
User may lack required Linux capabilities:
- `CAP_SYS_ADMIN` - Required for mount operations
- `CAP_SYS_CHROOT` - Required for some container operations

**Evidence**:
- Non-root user
- Mount operations fail
- Read operations succeed

### Theory 3: Containerd Configuration Mismatch
Containerd might be configured for:
- Different user/group for mounts
- Rootless mode but not fully set up
- Security restrictions on mount operations

## Investigation Steps Taken

### 1. Verified Non-Root Access
```bash
$ groups
ranjan sys libvirt docker rfkill wheel containerd

$ ctr version
Client: v2.1.4
Server: v2.1.4
✅ Works without sudo
```

### 2. Verified Containerd State Directory
```bash
$ containerd config dump | grep state
state = '/run/containerd'
```

### 3. Verified PullImage Operations
```bash
$ go test ./tests/integration/... -v -run TestPullImage
PASS: TestPullImage (0.04s)
PASS: TestPullImage_AlreadyExists (0.08s)
PASS: TestPullImage_WithSnapshotter (0.04s)
PASS: TestPullImage_InvalidImage (0.01s)
✅ All pass - namespace fix successful
```

### 4. Identified Mount Error Pattern
All failures show same pattern:
```
failed to unmount /run/user/1000/containerd-mount<RANDOM>: operation not permitted
failed to mount /run/user/1000/containerd-mount<RANDOM>: operation not permitted
```

## Potential Solutions

### Option 1: Run Tests with Sudo
**Pros**: Quick fix, likely to work
**Cons**: Defeats purpose of non-root setup, not suitable for CI/CD

```bash
sudo -E go test ./tests/integration/... -v
```

### Option 2: Configure Containerd for User Namespaces
Enable user namespace remapping in containerd config:

```toml
# /etc/containerd/config.toml
[plugins."io.containerd.grpc.v1.cri"]
  enable_unprivileged_ports = true
  enable_unprivileged_icmp = true

[plugins."io.containerd.grpc.v1.cri".containerd.runtimes.runc.options]
  SystemdCgroup = true
```

### Option 3: Use fuse-overlayfs Snapshotter
Switch to fuse-overlayfs for rootless compatibility:

```toml
# /etc/containerd/config.toml
[plugins."io.containerd.snapshotter.v1.fuse-overlayfs"]
  root_path = "/home/ranjan/.local/share/containerd/snapshotter/fuse-overlayfs"
```

### Option 4: Modify Test to Use Sudo Internally
Update framework to detect permission issues and use sudo when needed:

```go
// Not ideal but pragmatic
if os.Geteuid() != 0 {
    // Warn or skip tests requiring mount
}
```

### Option 5: Configure tmpfs Mount Location
Override mount location in test environment:

```bash
export TMPDIR=/tmp
export XDG_RUNTIME_DIR=/tmp/runtime-ranjan
```

## Next Steps

### Immediate Investigation
1. Check if containerd is in rootless mode:
   ```bash
   systemctl status containerd
   ps aux | grep containerd
   ```

2. Check user capabilities:
   ```bash
   capsh --print
   ```

3. Check mount namespace:
   ```bash
   ls -la /proc/self/ns/
   cat /proc/self/mountinfo | grep containerd
   ```

4. Review containerd full config:
   ```bash
   containerd config dump > /tmp/containerd-full-config.toml
   # Analyze for rootless/user-namespace settings
   ```

### Testing Approaches

1. **Test with sudo** (verify it's a permission issue):
   ```bash
   sudo -E go test ./tests/integration/... -v -run TestCreateContainer_WithOptions
   ```

2. **Test with different runtime** (if available):
   ```bash
   # Try with different snapshotter
   ctr run --snapshotter native ...
   ```

3. **Create container manually** (isolate issue):
   ```bash
   ctr -n benchmark-test run --rm localhost:5000/alpine:test test-manual echo hello
   ```

## Workaround for Now

Until fixed, tests can be categorized:

**Working Tests** (no container creation):
- ✅ All PullImage tests
- ✅ TestContainerLifecycle_WithTrace (only logging)
- ✅ TestCreateContainer_ImageNotPulled (expected failure)

**Blocked Tests** (require container creation):
- ❌ TestCreateContainer_WithOptions
- ❌ TestCreateContainer_WithGPU
- ❌ TestContainerLifecycle_Complete
- ❌ TestStopContainer_Timeout
- ❌ TestContainerLifecycle_MultipleIterations

## Impact Assessment

### Framework Impact
- **PullImage**: ✅ Fully functional
- **CreateContainer**: ❌ Blocked by mount permissions
- **StartContainer**: ❌ Blocked (requires CreateContainer)
- **StopContainer**: ❌ Blocked (requires StartContainer)
- **RemoveContainer**: ❌ Blocked (requires CreateContainer)
- **RemoveImage**: ✅ Likely functional (no mounting)

### Test Coverage
- **Image operations**: 100% working
- **Container operations**: 0% working
- **Lifecycle operations**: 0% working

### Production Readiness
Framework is **50% functional**:
- ✅ Can benchmark image pull operations
- ❌ Cannot benchmark container lifecycle
- ❌ Cannot compare overlayfs vs stargz for startup time

## Related Documentation

- Containerd rootless mode: https://github.com/containerd/containerd/blob/main/docs/rootless.md
- User namespaces: https://man7.org/linux/man-pages/man7/user_namespaces.7.html
- fuse-overlayfs: https://github.com/containers/fuse-overlayfs

## Files to Check

1. `/etc/containerd/config.toml` - Main configuration
2. `/etc/subuid`, `/etc/subgid` - User namespace mapping
3. `/proc/self/uid_map` - Current UID mapping
4. `systemctl cat containerd` - Service configuration

## Questions to Answer

1. Is containerd running in rootless mode?
2. What user/permissions does containerd daemon run with?
3. Are user namespaces enabled in the kernel?
4. What snapshotter is being used (overlayfs, native, fuse)?
5. Why is XDG_RUNTIME_DIR being used for mounts?

## Root Cause Analysis - RESOLVED

### Investigation Results

After systematic investigation, the root cause is identified:

**The containerd Go client library performs CLIENT-SIDE snapshot mounting**, not server-side mounting like Docker.

### Why Docker Works Without Sudo

**Docker Architecture**:
```
Docker CLI (user) → dockerd (root) → containerd (root)
                    ↑ All mounts happen here (root process)
```

- Docker CLI sends requests to dockerd (running as root)
- dockerd prepares everything and calls containerd
- **All mount operations happen in root processes**

### Why Our Tests Fail

**Direct containerd Client Architecture**:
```
Go test (user) → containerd Go SDK → tries to mount
                 ↑ Client-side mount in /run/user/1000/
```

- Go client calls containerd API directly
- Containerd Go SDK does **client-side snapshot preparation**
- Attempts to mount overlayfs in client's temp dir (`XDG_RUNTIME_DIR=/run/user/1000/`)
- **Client process needs CAP_SYS_ADMIN for mounting!**

### Evidence

1. **Manual ctr test fails the same way**:
   ```
   $ ctr -n benchmark-test run --rm localhost:5000/alpine:test test
   ctr: failed to mount /run/user/1000/containerd-mount...: operation not permitted
   ```

2. **With sudo it works**:
   ```
   $ sudo ctr -n benchmark-test run --rm localhost:5000/alpine:test test
   Hello from container with sudo
   ```

3. **Known issue**: Found in buildkit and containerd repos:
   - https://github.com/moby/buildkit/issues/4265
   - https://github.com/containerd/containerd/issues/9493

### Why XDG_RUNTIME_DIR is Used

The containerd client library uses `XDG_RUNTIME_DIR` because:
- It's running as non-root user
- `/run/user/1000/` is the user's temporary runtime directory
- Can't reliably write to system `/tmp/` or `/run/containerd/`
- This is the "correct" place for user process temporary files

But then it tries to **mount overlayfs** there, which requires root privileges.

## Solution

### Current Solution: Run Tests with Sudo

Container operations require mounting, which requires root privileges:

```bash
sudo -E go test ./tests/integration/... -v
```

**Pros**:
- Works immediately
- Tests framework correctly
- Matches how containerd client SDK is designed

**Cons**:
- Requires sudo
- Not ideal for automated CI/CD

### Alternative (Future): Rootless Containerd Setup

For true rootless operation, set up a separate rootless containerd instance:

**Setup Script**: https://github.com/containerd/nerdctl/blob/main/extras/rootless/containerd-rootless-setuptool.sh

```bash
# Install rootless containerd
containerd-rootless-setuptool.sh install

# Use rootless socket
export CONTAINERD_SOCKET=$XDG_RUNTIME_DIR/containerd/containerd.sock
go test ./tests/integration/... -v
```

**Requirements**:
- RootlessKit installed
- User namespaces enabled
- cgroups v2 delegation configured
- fuse-overlayfs snapshotter (optional)

**Trade-offs**:
- Complex setup
- Separate daemon from system containerd
- Different architecture from production
- Additional dependencies

## Status

✅ **RESOLVED - DOCUMENTED AS LIMITATION**

**Current State**: Container operations require sudo due to client-side mounting in containerd Go SDK

**Workaround**: Run tests with `sudo -E go test ./tests/integration/... -v`

**Future Enhancement**: Set up rootless containerd for true non-root operation (will revisit later)
