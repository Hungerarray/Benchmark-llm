# Containerd Non-Root Access Configuration

This guide shows you how to configure containerd to allow non-root users to access it without sudo, using containerd's native configuration.

## Why Do This?

By default, containerd's socket is owned by `root:root`, requiring sudo for all operations. This is inconvenient for development and testing. We'll configure containerd to create the socket with a `containerd` group, just like Docker uses a `docker` group.

## How It Works

### The Problem
```bash
$ ls -l /run/containerd/containerd.sock
srw-rw---- 1 root root 0 ...    # Only root can access

$ ctr version
permission denied  # ❌ Doesn't work
```

### The Solution
```bash
$ ls -l /run/containerd/containerd.sock
srw-rw---- 1 root containerd 0 ...    # containerd group can access

$ ctr version
Client: Version: v1.7.28  # ✅ Works!
```

### How Containerd Configuration Works

Containerd has a built-in configuration option to set the socket group:

**In `/etc/containerd/config.toml`:**
```toml
[grpc]
  gid = 1001  # Group ID for containerd group
```

When containerd starts:
1. Reads the config file
2. Creates the socket at `/run/containerd/containerd.sock`
3. Sets socket ownership to `root:containerd` (based on gid)
4. Sets socket permissions to `0660` (rw-rw----)

**Benefits:**
- Native containerd feature (not a workaround)
- Clean and simple configuration
- No systemd socket activation needed
- Works the same way every time

## Implementation Steps

### Step 1: Create the containerd Group

```bash
sudo groupadd containerd
```

### Step 2: Add Your User to the Group

```bash
sudo usermod -aG containerd $USER
```

### Step 3: Find the containerd Group ID

```bash
getent group containerd | cut -d: -f3
```

**Example output:**
```
1001
```

Note this number - you'll use it in the next step.

### Step 4: Configure containerd

Edit `/etc/containerd/config.toml` and add the `[grpc]` section with your group ID:

```bash
sudo nano /etc/containerd/config.toml
```

Add this at the top, right after `version = 2`:

```toml
version = 2

[grpc]
  gid = 1001  # Replace with your containerd group ID from Step 3

[plugins]
  # ... rest of config ...
```

**Full example:**
```toml
version = 2

[grpc]
  gid = 1001

[plugins]
  [plugins."io.containerd.grpc.v1.cri"]
    [plugins."io.containerd.grpc.v1.cri".containerd]
      snapshotter = "overlayfs"
```

**Understanding the Configuration:**
- `[grpc]` - Configuration for containerd's gRPC server
- `gid = 1001` - Group ID that will own the socket file
- containerd will create the socket with `root:containerd` ownership

### Step 5: Restart containerd

```bash
sudo systemctl restart containerd
```

### Step 6: Verify Socket Permissions

```bash
ls -l /run/containerd/containerd.sock
```

**Expected output:**
```
srw-rw---- 1 root containerd 0 Oct 16 02:41 /run/containerd/containerd.sock
```

Check that:
- Owner is `root` ✓
- Group is `containerd` ✓
- Permissions are `srw-rw----` (0660) ✓

### Step 7: Activate Group Membership

Your user is now in the `containerd` group, but you need to log out and back in for it to take effect.

**Quick way (current shell only):**
```bash
newgrp containerd
```

**Permanent way (all shells):**
- Log out of your desktop session
- Log back in

### Step 8: Test It Works

```bash
# This should work WITHOUT sudo now
ctr version
```

**Expected output:**
```
Client:
  Version:  v1.7.28
  ...
Server:
  Version:  v1.7.28
  ...
```

Success! You can now use containerd without sudo.

## Why This Survives System Updates

Package updates only replace the containerd binary (`/usr/bin/containerd`), not your configuration file:

**Your configuration** (safe from updates):
```
/etc/containerd/config.toml    # Your custom config
```

**Package files** (updated by package manager):
```
/usr/bin/containerd            # Binary
/usr/lib/systemd/system/containerd.service    # Service file
```

Your configuration in `/etc/containerd/config.toml` is never touched by package updates, so your settings are permanent.

## Using with Integration Tests

After this setup, you can run the benchmark framework tests without sudo:

```bash
cd containerd-bench
go test ./tests/integration/... -v
```

## Troubleshooting

### "Permission denied" after configuration

**Check 1: Is the socket group correct?**
```bash
ls -l /run/containerd/containerd.sock
# Should show: srw-rw---- 1 root containerd ...
```

If it shows `root root`:
```bash
# Check config file has gid set
grep -A2 "\[grpc\]" /etc/containerd/config.toml

# Restart containerd
sudo systemctl restart containerd
```

**Check 2: Are you in the containerd group?**
```bash
groups $USER
# Should include: ... containerd ...
```

If not shown:
```bash
sudo usermod -aG containerd $USER
```

**Check 3: Is the group active in your current shell?**
```bash
groups  # Check current shell
# Should show: ... containerd ...
```

If `containerd` is not listed:
```bash
newgrp containerd
# Or log out and back in
```

### Wrong GID in config

If you used the wrong GID, the socket will have the wrong group:

```bash
# Check what GID you used
grep gid /etc/containerd/config.toml

# Check correct GID for containerd group
getent group containerd | cut -d: -f3

# If they don't match, fix the config and restart
sudo nano /etc/containerd/config.toml
sudo systemctl restart containerd
```

### Configuration not taking effect

**Verify config syntax:**
```bash
# Dump current config (shows what containerd is using)
containerd config dump | grep -A5 "\[grpc\]"
```

Should show:
```toml
[grpc]
  address = '/run/containerd/containerd.sock'
  ...
  uid = 0
  gid = 1001
```

If gid is still 0, your config wasn't loaded:
```bash
# Check for syntax errors
sudo systemctl status containerd

# Check containerd logs
journalctl -u containerd -n 50
```

## Security Note

⚠️ **Users in the `containerd` group have root-equivalent access** because they can:
- Run containers with host filesystem mounts
- Run privileged containers
- Access host resources

Only add trusted users to the `containerd` group. This is the same security model as Docker's `docker` group.

## Comparison with Docker

Docker uses a similar approach but with socket activation. Both achieve the same result:

**Docker:**
- Uses `docker.socket` systemd unit
- Socket unit sets `SocketGroup=docker`

**Containerd (our approach):**
- Uses native containerd config
- Config file sets `gid = <containerd-group-id>`

Both methods give group members access to the socket with the same security implications.

## Summary

```bash
# Quick setup (copy-paste all commands)

# Step 1 & 2: Create group and add user
sudo groupadd containerd
sudo usermod -aG containerd $USER

# Step 3: Get group ID
GID=$(getent group containerd | cut -d: -f3)
echo "Containerd group ID: $GID"

# Step 4: Add to containerd config
sudo tee -a /etc/containerd/config.toml > /dev/null <<EOF

[grpc]
  gid = $GID
EOF

# Step 5: Restart containerd
sudo systemctl restart containerd

# Step 7: Activate group
newgrp containerd  # Or log out and back in
```

Verify:
```bash
ls -l /run/containerd/containerd.sock  # Check permissions
groups                                  # Check group membership
ctr version                             # Test access
```

Done! 🎉

## Alternative: Manual Config Edit

If you prefer to edit manually instead of appending:

```bash
sudo nano /etc/containerd/config.toml
```

Add after `version = 2`:
```toml
[grpc]
  gid = 1001  # Use your actual GID from getent
```

Save and restart:
```bash
sudo systemctl restart containerd
```
