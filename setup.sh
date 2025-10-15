#!/usr/bin/env bash
set -euo pipefail

# -----------------------------
# Configuration
# -----------------------------
REGISTRY_HOST="localhost:5000"
BASE_IMAGE="llamaedge/llama2-7b-cuda:latest"   # Change to your LLM image
LOCAL_BASE="$REGISTRY_HOST/llama2-7b-cuda:base"
LOCAL_ESGZ="$REGISTRY_HOST/llama2-7b-cuda:esgz"
CTR_REMOTE_BIN=$(command -v ctr-remote || echo "/usr/local/bin/ctr-remote")


# -----------------------------
# Pull base image & push to local registry
# -----------------------------
echo "Pulling and pushing: $BASE_IMAGE"
docker pull "$BASE_IMAGE"
docker tag "$BASE_IMAGE" "$LOCAL_BASE"
docker push "$LOCAL_BASE"

# -----------------------------
# Optimize to estargz format
# -----------------------------
echo "Creating estargz optimized image..."
sudo $CTR_REMOTE_BIN image pull "$LOCAL_BASE"
sudo $CTR_REMOTE_BIN image optimize \
  --no-optimize \
  --oci \
  "$LOCAL_BASE" \
  "$LOCAL_ESGZ" 

echo "Uploading estargz optimized image $LOCAL_ESGZ"
sudo $CTR_REMOTE_BIN images push --plain-http "$LOCAL_ESGZ"

sudo $CTR_REMOTE_BIN image rm --sync "$LOCAL_BASE"
sudo $CTR_REMOTE_BIN image rm --sync "$LOCAL_ESGZ"