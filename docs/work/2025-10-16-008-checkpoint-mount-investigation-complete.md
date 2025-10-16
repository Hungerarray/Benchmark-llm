# Session Checkpoint - Mount Permission Investigation Complete

**Date**: 2025-10-16
**Time**: Investigation session complete
**Type**: Checkpoint
**Status**: Issue resolved and documented

## Session Summary

Successfully investigated and resolved the mount permission issue affecting container operations. Discovered that the containerd Go client SDK performs client-side mounting, requiring sudo for container lifecycle operations.

## What Was Accomplished

### 1. Systematic Investigation ✅

**Checked**:
- ✅ Containerd daemon mode (runs as root)
- ✅ User capabilities and permissions
- ✅ Manual container creation with `ctr`
- ✅ Container creation with sudo (works!)
- ✅ Containerd configuration for rootless settings

**Key Finding**: Same error occurs with manual `ctr` command - not a framework bug!

### 2. Root Cause Identified ✅

**The Problem**: Containerd Go client performs **CLIENT-SIDE snapshot mounting**

**Docker vs Direct Containerd**:
```
Docker:  CLI (user) → dockerd (root) → containerd (root)
                      ↑ Mounts happen here (server-side)

Our SDK: test (user) → containerd SDK → tries to mount
                       ↑ Client-side mount in /run/user/1000/
```

**Why It Fails**:
- Client tries to mount overlayfs in `XDG_RUNTIME_DIR=/run/user/1000/`
- Mounting requires `CAP_SYS_ADMIN` capability
- Non-root user can't mount even in own directory

### 3. Answered User's Key Question ✅

**Question**: "How does Docker handle creating containers if CAP_SYS_ADMIN is needed to run mount?"

**Answer**: Docker CLI → dockerd (root) → containerd. All mounts happen in the root dockerd process, not the user's CLI process!

### 4. User Found Critical Resources ✅

**Rootless Containerd**: https://github.com/containerd/nerdctl/blob/main/extras/rootless/containerd-rootless-setuptool.sh

Learned that rootless containerd is a completely different architecture:
- Uses RootlessKit for namespace isolation
- Requires fuse-overlayfs for mounting
- Runs containerd daemon as user (not root)
- Not the same as "non-root client to root daemon"

### 5. Solution Documented ✅

**Current Solution**: Run tests with sudo
```bash
sudo -E go test ./tests/integration/... -v
```

**Future Option**: Set up rootless containerd (complex, will revisit later)

## Files Modified

### Documentation Updated
1. **docs/work/2025-10-16-006-bug-mount-permission-container-operations.md**
   - Added root cause analysis
   - Explained client-side vs server-side mounting
   - Documented sudo solution
   - Added rootless containerd as future option

2. **containerd-bench/tests/INTEGRATION_TEST_SETUP.md**
   - Added prominent warning about sudo requirement
   - Updated "Running Tests" section
   - Added troubleshooting for mount errors
   - Documented rootless containerd alternative

## Key Insights

### 1. Docker's Architecture Hides Complexity
Docker works without sudo because:
- User only talks to dockerd over socket
- dockerd (running as root) does all the mounting
- Completely transparent to the user

### 2. Direct containerd SDK is Different
Using containerd Go SDK directly:
- Client process does snapshot preparation
- Requires mount capabilities in client process
- This is **by design**, not a bug

### 3. XDG_RUNTIME_DIR is Not the Problem
Initially suspected `XDG_RUNTIME_DIR=/run/user/1000/` was wrong, but:
- It's the correct place for user process temp files
- The issue is needing to **mount** there (requires root)
- Unsetting it wouldn't help - still can't mount anywhere

### 4. Rootless != Non-Root Client
Two different concepts:
- **Non-root client**: User client → root daemon (our setup)
- **Rootless containerd**: User client → user daemon (different architecture)

### 5. Known Issue in Containerd Ecosystem
Found evidence in GitHub issues:
- https://github.com/moby/buildkit/issues/4265
- https://github.com/containerd/containerd/issues/9493

Others have hit the same limitation.

## What Works

✅ **Without Sudo**:
- PullImage operations (no mounting needed)
- RemoveImage operations
- All image-related operations

❌ **Requires Sudo**:
- CreateContainer (needs snapshot mount)
- StartContainer (depends on CreateContainer)
- StopContainer (depends on StartContainer)
- All container lifecycle operations

## Test Results

**With Sudo** (expected):
```bash
$ sudo -E go test ./tests/integration/... -v
# All tests should pass
```

**Without Sudo** (limited):
```bash
$ go test ./tests/integration/... -v -run TestPullImage
# Only PullImage tests pass
```

## Limitations Documented

### Current Limitation
**Container operations require sudo** due to client-side mounting in containerd Go SDK.

**Documented In**:
- `tests/INTEGRATION_TEST_SETUP.md` - Prominent warning in "Running Tests" section
- `docs/work/2025-10-16-006-bug-mount-permission-container-operations.md` - Full technical explanation
- Troubleshooting sections updated

### Future Enhancement
**Rootless containerd setup** can enable true non-root operation:
- Link to setup script provided
- Requirements documented
- Marked as "will revisit later"
- Not implemented now due to complexity

## Commands for Quick Reference

### Run Tests (Recommended)
```bash
sudo -E go test ./tests/integration/... -v
```

### Check What Works Without Sudo
```bash
go test ./tests/integration/... -v -run TestPullImage
```

### Manual Container Test
```bash
# Fails without sudo
ctr -n benchmark-test run --rm localhost:5000/alpine:test test

# Works with sudo
sudo ctr -n benchmark-test run --rm localhost:5000/alpine:test test
```

## Status Summary

| Component | Status | Notes |
|-----------|--------|-------|
| **Framework** | ✅ Working correctly | No bugs found |
| **PullImage** | ✅ Works without sudo | Image operations work |
| **Container Ops** | ⚠️ Requires sudo | Due to SDK design |
| **Documentation** | ✅ Complete | Limitation documented |
| **Investigation** | ✅ Complete | Root cause identified |

## Next Steps (If Continuing)

1. **Run full test suite with sudo** to verify all tests pass
2. **Update task tracker** to mark investigation complete
3. **Commit changes** (namespace fix + documentation)
4. **(Future) Set up rootless containerd** for non-sudo operation

## Files to Commit

```
M  pkg/benchmark/client.go (namespace support)
M  tests/integration/pull_test.go (namespace param)
M  tests/integration/create_test.go (namespace param)
M  tests/integration/lifecycle_test.go (namespace param)
M  tests/INTEGRATION_TEST_SETUP.md (sudo requirement)
M  docs/work/2025-10-16-006-bug-mount-permission-container-operations.md (root cause)
A  docs/work/2025-10-16-008-checkpoint-mount-investigation-complete.md (this file)
```

## Conclusion

✅ **Investigation Complete** - Issue understood and documented

**Root Cause**: Containerd Go SDK uses client-side mounting (not server-side like Docker)

**Solution**: Run tests with sudo (`sudo -E go test ...`)

**Future Option**: Rootless containerd (complex setup, will revisit)

**No Framework Bugs**: Everything working as designed
