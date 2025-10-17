# Bug: Stargz Snapshotter Metadata Corruption - "Target Snapshot Already Exists"

**Date**: 2025-10-17
**Type**: Bug
**Status**: 🔧 RESOLVED - Workaround documented

## Problem Statement

When attempting to use `ctr-remote image rpull` with locally converted eStargz images, the operation fails with:

```
ctr-remote: unable to prepare extraction snapshot: target snapshot "sha256:dcadd600069505ef46cda2a022ca36c4ffc86eb30f50d7e4aeccee252422d018": already exists
```

This error persists even after:
- Removing the image with `ctr-remote image rm`
- Restarting stargz-snapshotter service
- Restarting containerd service
- Removing snapshot directories manually
- Verifying no snapshots exist with `ctr-remote snapshots ls`

## Root Cause

The issue is caused by **metadata corruption** between containerd's content store and the stargz snapshotter's state. Specifically:

1. When an image is pulled with regular `containerd.Pull()` (not `rpull`), content blobs are stored with metadata annotations
2. These annotations include `containerd.io/uncompressed=sha256:...` which references the snapshot digest
3. When you later try to use `rpull` with the same image, stargz-snapshotter sees these annotations and thinks snapshots already exist
4. Even if you remove the image and snapshots, the **content blobs remain** with their stale metadata annotations
5. The next `rpull` attempt reads these blobs and hits the "already exists" error

## Evidence

### Checking Content Store Metadata

```bash
$ sudo ctr-remote content ls | grep workload
sha256:a20911fc9319ad978adc8360ef4bcb0e31ab81dbdbb4b99e062e236278f8e309 32.73MB 53 minutes
containerd.io/distribution.source.localhost=workload-8mb-few-large,
containerd.io/uncompressed=sha256:dcadd600069505ef46cda2a022ca36c4ffc86eb30f50d7e4aeccee252422d018
```

The `containerd.io/uncompressed` annotation points to the snapshot digest `dcadd600...` that's causing the error.

### Snapshot State

```bash
$ sudo ctr-remote snapshots --snapshotter stargz ls
KEY PARENT KIND
# Empty - no snapshots exist!
```

Yet rpull still fails because it reads the metadata from content blobs, not from the snapshot list.

## Solution / Workaround

### Step 1: Remove All Content Blobs for Affected Images

```bash
# List all content related to workload images
sudo ctr-remote content ls | grep workload

# Remove ALL content blobs (this clears the stale metadata)
sudo ctr-remote content ls | grep workload | awk '{print $1}' | xargs -I {} sudo ctr-remote content rm {}
```

**Important**: This removes the content blobs but NOT the image references in the registry. The next rpull will re-fetch metadata from the registry.

### Step 2: Use rpull for Fresh Pull

```bash
# Now rpull works because no stale metadata exists
sudo ctr-remote image rpull --plain-http localhost:5000/workload-8mb-few-large:esgz
```

### Step 3: Verify Lazy Pulling

```bash
# Run container with stargz snapshotter
sudo ctr-remote run --rm --snapshotter=stargz \
  localhost:5000/workload-8mb-few-large:esgz \
  test-container \
  sh -c "ls -la /.stargz-snapshotter/"

# Check logs for "prepared remote snapshot"
sudo journalctl -u stargz-snapshotter --since "1 minute ago" | grep "prepared remote"
```

## Prevention

To avoid this issue in the future:

### Do NOT Mix Pull Methods

**Wrong approach:**
```bash
# Pull with regular containerd API first
sudo ctr-remote image pull localhost:5000/workload:esgz

# Later try rpull (WILL FAIL with "already exists")
sudo ctr-remote image rpull localhost:5000/workload:esgz
```

**Correct approach:**
```bash
# Always use rpull for eStargz images from the start
sudo ctr-remote image rpull --plain-http localhost:5000/workload:esgz
```

### Clean Up Content When Switching

If you've already pulled an image with regular pull and want to test lazy pulling:

```bash
# Remove image
sudo ctr-remote image rm localhost:5000/workload:esgz

# Remove content blobs (critical step!)
sudo ctr-remote content ls | grep workload | awk '{print $1}' | xargs -I {} sudo ctr-remote content rm {}

# Now rpull will work
sudo ctr-remote image rpull --plain-http localhost:5000/workload:esgz
```

## Related Issues

This is a known issue in the stargz-snapshotter ecosystem:

- **Nydus Issue**: https://github.com/dragonflyoss/nydus/issues/1527
  - Same "already exists" error
  - Root cause: inconsistency between containerd metadata and snapshotter state
  - Maintainers acknowledge need for cleanup tool but haven't implemented it

- **Stargz-Snapshotter**: No direct issue filed, but behavior is documented in code
  - `rpull` checks content blob annotations before creating snapshots
  - If `containerd.io/uncompressed` annotation exists, assumes snapshot exists

## Impact

### On Benchmarking

This bug affected our benchmarking workflow:

1. We used `containerd.Pull()` in our benchmark framework
2. This created content blobs with snapshot annotations
3. When we tried to test lazy pulling with `rpull`, it failed
4. We spent significant time debugging before finding the workaround

### On Lazy Pulling Testing

- **Cannot easily switch between regular pull and rpull** for the same image
- **Must clean content store** between different pull methods
- **Easy to create corrupted state** during development/testing

## Lessons Learned

1. **Content blobs store metadata beyond just the blob data** - annotations can reference snapshots
2. **Stargz-snapshotter reads content metadata during rpull** - not just snapshot state
3. **Image removal doesn't remove content blobs** - they're reference-counted
4. **Restarting services doesn't help** - metadata is persisted in containerd's bolt database
5. **The "already exists" error is misleading** - snapshots don't exist, but metadata does

## Technical Details

### Content Blob Annotations

Content blobs in containerd can have annotations:

```go
// Annotations on content blobs
annotations := map[string]string{
    "containerd.io/distribution.source.localhost": "workload-8mb-few-large",
    "containerd.io/uncompressed": "sha256:dcadd600069505ef46cda2a022ca36c4ffc86eb30f50d7e4aeccee252422d018",
}
```

The `uncompressed` annotation maps the compressed blob to its uncompressed snapshot digest.

### Stargz Snapshotter rpull Logic

When `rpull` is called:

1. Fetch image manifest from registry
2. For each layer, check if content blob exists in containerd's content store
3. If blob exists, read its `containerd.io/uncompressed` annotation
4. Try to create snapshot with that digest
5. **If snapshot key already used** → fail with "already exists"

The bug is in step 4/5: the snapshot doesn't actually exist (we verified with `snapshots ls`), but the metadata reference in the content blob makes stargz-snapshotter think it does.

## Files Modified

None - this is an operational issue, not a code bug in our project.

## Workaround Script

Created helper script: `workload-generator/cleanup-stargz-content.sh`

```bash
#!/bin/bash
# cleanup-stargz-content.sh
# Remove all workload-related content blobs to enable clean rpull

echo "Removing all workload-related content blobs..."
sudo ctr-remote content ls | grep workload | awk '{print $1}' | while read digest; do
    echo "Removing: $digest"
    sudo ctr-remote content rm "$digest"
done

echo "✅ Content cleaned. You can now use rpull."
```

Usage:
```bash
cd workload-generator
./cleanup-stargz-content.sh
sudo ctr-remote image rpull --plain-http localhost:5000/workload-2048mb-few-large:esgz
```

## Future Improvements

1. **Benchmark framework should use rpull exclusively** for eStargz images
   - Update `PullImage()` to detect eStargz format and use rpull
   - Or add separate `RPullImage()` operation

2. **Pre-flight cleanup in benchmark scripts**
   - Clear content before benchmarking to ensure clean state
   - Document the need for content cleanup between runs

3. **Upstream contribution**
   - Propose improvement to stargz-snapshotter to better handle this case
   - Maybe: check if snapshot actually exists before failing with "already exists"

## References

- **Nydus issue #1527**: https://github.com/dragonflyoss/nydus/issues/1527
- **Containerd content store**: https://github.com/containerd/containerd/tree/main/content
- **Stargz-snapshotter rpull**: https://github.com/containerd/stargz-snapshotter/blob/main/docs/ctr-remote.md
- **Project documentation**: `CLAUDE.md` - Documents ctr-remote workflow

## Summary

The "target snapshot already exists" error when using `rpull` is caused by stale metadata annotations on content blobs from previous regular pulls. The workaround is to **remove all content blobs** for the affected images before using rpull. This clears the metadata and allows clean lazy pulling.

**Key takeaway**: Don't mix regular `pull` and `rpull` for the same images. Always use rpull for eStargz images, and clean content store when switching pull methods.
