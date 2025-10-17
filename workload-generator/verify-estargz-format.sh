#!/bin/bash
# verify-estargz-format.sh
# Verify that eStargz images have the correct media type format

set -e

SIZES=(8 64 512 1024 2048 4096 8192)
PATTERN="few-large"
REGISTRY="localhost:5000"

echo "🔍 Verifying eStargz image format"
echo "=================================="
echo ""

# Check if registry is accessible
if ! curl -s http://$REGISTRY/v2/_catalog > /dev/null 2>&1; then
    echo "❌ Error: Cannot connect to registry at $REGISTRY"
    exit 1
fi

total=${#SIZES[@]}
success=0
failed=0
not_found=0

for size in "${SIZES[@]}"; do
    IMAGE_NAME="workload-${size}mb-$PATTERN"

    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo "Checking: $IMAGE_NAME"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

    # Check :esgz tag
    for tag in "esgz"; do
        echo ""
        echo "  Tag: :$tag"

        # Check if tag exists
        TAGS_RESPONSE=$(curl -s http://$REGISTRY/v2/$IMAGE_NAME/tags/list)
        if ! echo "$TAGS_RESPONSE" | jq -e ".tags[]" 2>/dev/null | grep -q "\"$tag\""; then
            echo "  ⚠️  Tag not found in registry"
            not_found=$((not_found + 1))
            continue
        fi

        # Get manifest reference
        MANIFEST_REF=$(curl -s http://$REGISTRY/v2/$IMAGE_NAME/manifests/$tag \
            -H "Accept: application/vnd.oci.image.index.v1+json,application/vnd.oci.image.manifest.v1+json")

        # Check if it's an index (multi-platform) or direct manifest
        MANIFEST_TYPE=$(echo "$MANIFEST_REF" | jq -r '.mediaType // .schemaVersion' 2>/dev/null)

        if echo "$MANIFEST_REF" | jq -e '.manifests' > /dev/null 2>&1; then
            # It's an image index, get the first manifest digest
            DIGEST=$(echo "$MANIFEST_REF" | jq -r '.manifests[0].digest')
            PLATFORM=$(echo "$MANIFEST_REF" | jq -r '.manifests[0].platform // "unknown"')
            echo "  📦 Image index detected (platform: $PLATFORM)"

            # Fetch the actual manifest
            MANIFEST=$(curl -s http://$REGISTRY/v2/$IMAGE_NAME/manifests/$DIGEST \
                -H "Accept: application/vnd.oci.image.manifest.v1+json")
        else
            # Direct manifest
            MANIFEST="$MANIFEST_REF"
        fi

        # Extract layer media types
        MEDIA_TYPES=$(echo "$MANIFEST" | jq -r '.layers[].mediaType' 2>/dev/null)

        if [ -z "$MEDIA_TYPES" ]; then
            echo "  ❌ Could not extract media types"
            failed=$((failed + 1))
            continue
        fi

        # Check actual layer blobs for eStargz footer
        echo ""
        echo "  Checking layer blobs for eStargz STARGZ footer marker..."

        LAYER_DIGESTS=$(echo "$MANIFEST" | jq -r '.layers[].digest')
        ESTARGZ_COUNT=0
        REGULAR_COUNT=0
        TOTAL_LAYERS=0

        while IFS= read -r digest; do
            TOTAL_LAYERS=$((TOTAL_LAYERS + 1))
            DIGEST_SHORT=$(echo "$digest" | cut -d: -f2)
            BLOB_PATH="/var/lib/containerd/io.containerd.content.v1.content/blobs/sha256/${DIGEST_SHORT}"

            # Check if blob exists in local containerd store
            if [ ! -f "$BLOB_PATH" ]; then
                # Pull the image to get the blobs locally
                echo "     Pulling image to check blobs..."
                sudo ctr-remote image pull ${IMAGE_NAME}:${tag} >/dev/null 2>&1
                break
            fi

            # Check last 100 bytes for STARGZ marker
            if sudo tail -c 100 "$BLOB_PATH" 2>/dev/null | strings 2>/dev/null | grep -q "STARGZ"; then
                ESTARGZ_COUNT=$((ESTARGZ_COUNT + 1))
            else
                REGULAR_COUNT=$((REGULAR_COUNT + 1))
            fi
        done <<< "$LAYER_DIGESTS"

        echo "     Total layers: $TOTAL_LAYERS"
        echo "     eStargz layers (with STARGZ footer): $ESTARGZ_COUNT"
        echo "     Regular gzip layers: $REGULAR_COUNT"
        echo ""

        if [ $ESTARGZ_COUNT -gt 0 ] && [ $REGULAR_COUNT -eq 0 ]; then
            echo "  ✅ VALID: All layers are in eStargz format"
            echo "     (STARGZ footer marker found in all layers)"
            success=$((success + 1))
        elif [ $ESTARGZ_COUNT -gt 0 ]; then
            echo "  ⚠️  PARTIAL: Some layers are eStargz, some are regular"
            echo "     ($ESTARGZ_COUNT eStargz, $REGULAR_COUNT regular)"
            failed=$((failed + 1))
        else
            echo "  ❌ INVALID: No eStargz layers found"
            echo "     (No STARGZ footer markers detected)"
            failed=$((failed + 1))
        fi
    done

    echo ""
done

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Summary"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  ✅ Valid eStargz images: $success"
echo "  ❌ Invalid (regular gzip): $failed"
echo "  ⚠️  Not found: $not_found"
echo ""

if [ $failed -gt 0 ]; then
    echo "⚠️  Some images are not in eStargz format!"
    echo "   Run convert-existing-to-estargz.sh to fix them"
    exit 1
elif [ $success -eq 0 ]; then
    echo "❌ No valid eStargz images found"
    exit 1
else
    echo "✅ All checked images are in valid eStargz format!"
fi
