#!/bin/bash
# diagnose-estargz-issue.sh
# Deep dive into why eStargz images don't have correct media types

set -e

IMAGE="localhost:5000/workload-2048mb-few-large"
TAG="esgz"

echo "🔍 Diagnosing eStargz format issue for ${IMAGE}:${TAG}"
echo "================================================================"
echo ""

# Step 1: Check what ctr-remote sees locally (if image still exists)
echo "1. Checking local containerd image (via ctr-remote)..."
echo "---"
if sudo ctr-remote images ls | grep -q "${IMAGE}:${TAG}"; then
    sudo ctr-remote images ls | grep "${IMAGE}:${TAG}" || true
    echo ""
    echo "Getting manifest from local containerd:"
    sudo ctr-remote image manifest ${IMAGE}:${TAG} 2>/dev/null | jq -r '.layers[].mediaType' | head -3 || echo "Image not found locally"
else
    echo "Image not present in local containerd (cleaned up)"
fi
echo ""

# Step 2: Check what's in the registry
echo "2. Checking registry manifest..."
echo "---"

# Get the image index
INDEX=$(curl -s http://localhost:5000/v2/workload-2048mb-few-large/manifests/${TAG} \
    -H "Accept: application/vnd.oci.image.index.v1+json")

echo "Image index mediaType:"
echo "$INDEX" | jq -r '.mediaType'
echo ""

# Get platform manifest digest
DIGEST=$(echo "$INDEX" | jq -r '.manifests[0].digest')
echo "Platform manifest digest: $DIGEST"
echo ""

# Get the actual manifest
MANIFEST=$(curl -s http://localhost:5000/v2/workload-2048mb-few-large/manifests/$DIGEST \
    -H "Accept: application/vnd.oci.image.manifest.v1+json")

echo "Platform manifest mediaType:"
echo "$MANIFEST" | jq -r '.mediaType'
echo ""

echo "Layer media types:"
echo "$MANIFEST" | jq -r '.layers[].mediaType' | nl
echo ""

# Step 3: Check a specific layer blob to see if it has eStargz TOC
echo "3. Checking if layers actually contain eStargz TOC..."
echo "---"

FIRST_LAYER_DIGEST=$(echo "$MANIFEST" | jq -r '.layers[0].digest')
FIRST_LAYER_SIZE=$(echo "$MANIFEST" | jq -r '.layers[0].size')

echo "First layer: $FIRST_LAYER_DIGEST"
echo "Size: $FIRST_LAYER_SIZE bytes"
echo ""

# Download last 1KB of the layer to check for eStargz footer
echo "Checking last 1KB for eStargz footer magic..."
RANGE_START=$((FIRST_LAYER_SIZE - 1024))
RANGE_END=$((FIRST_LAYER_SIZE - 1))

curl -s -H "Range: bytes=${RANGE_START}-${RANGE_END}" \
    "http://localhost:5000/v2/workload-2048mb-few-large/blobs/${FIRST_LAYER_DIGEST}" \
    > /tmp/layer_footer.bin

# Check for eStargz magic footer (should contain specific bytes)
# eStargz has a 47-byte footer ending with specific marker
if xxd /tmp/layer_footer.bin | tail -5 | grep -q "stargz.index.json"; then
    echo "✅ eStargz TOC footer FOUND - layer IS in eStargz format!"
else
    echo "❌ eStargz TOC footer NOT FOUND - layer is regular gzip"
fi
echo ""

# Step 4: Try pulling with ctr-remote and check what it reports
echo "4. Testing pull with ctr-remote (to see what it reports)..."
echo "---"
sudo ctr-remote image rm ${IMAGE}:${TAG} 2>/dev/null || true
echo "Pulling ${IMAGE}:${TAG}..."
sudo ctr-remote image pull ${IMAGE}:${TAG} 2>&1 | head -10
echo ""

echo "What ctr-remote sees after pull:"
sudo ctr-remote images ls | grep "${IMAGE}:${TAG}" || echo "Not found"
echo ""

# Step 5: Conclusion
echo "================================================================"
echo "DIAGNOSIS SUMMARY"
echo "================================================================"
echo ""
echo "If layer footer shows 'NOT FOUND', the ctr-remote optimize command"
echo "is not actually creating eStargz format, possibly because:"
echo ""
echo "  1. The --no-optimize flag prevents TOC generation"
echo "  2. The source image format is incompatible"
echo "  3. There's a bug in ctr-remote optimize with --oci flag"
echo ""
echo "If layer footer shows 'FOUND' but registry has wrong mediaType,"
echo "then the registry is stripping/changing the media type during push."
echo ""
echo "Next step: Try optimize WITHOUT --no-optimize flag, or check"
echo "if the registry (localhost:5000) has configuration issues."
