#!/bin/bash

# Script to get sizes of images in local Docker registry
# Uses Docker Registry HTTP API v2

REGISTRY="localhost:5000"

echo "Fetching image sizes from registry: $REGISTRY"
echo "================================================"
echo ""

# Get list of repositories
repos=$(curl -s http://${REGISTRY}/v2/_catalog | jq -r '.repositories[]')

if [ -z "$repos" ]; then
    echo "No repositories found or registry not accessible"
    exit 1
fi

# Function to convert bytes to human-readable format
human_size() {
    local size=$1
    if [ $size -lt 1024 ]; then
        echo "${size}B"
    elif [ $size -lt 1048576 ]; then
        echo "$(( size / 1024 ))KB"
    elif [ $size -lt 1073741824 ]; then
        echo "$(( size / 1048576 ))MB"
    else
        echo "$(( size / 1073741824 ))GB"
    fi
}

# Iterate through each repository
for repo in $repos; do
    echo "Repository: $repo"
    echo "----------------------------------------"

    # Get tags for this repository
    tags=$(curl -s http://${REGISTRY}/v2/${repo}/tags/list | jq -r '.tags[]?' 2>/dev/null)

    if [ -z "$tags" ]; then
        echo "  No tags found"
        echo ""
        continue
    fi

    # For each tag, get the manifest and calculate total size
    for tag in $tags; do
        # Try different manifest formats in order
        manifest=""

        # 1. Try OCI manifest directly
        manifest=$(curl -s -H "Accept: application/vnd.oci.image.manifest.v1+json" \
            http://${REGISTRY}/v2/${repo}/manifests/${tag})

        media_type=$(echo "$manifest" | jq -r '.mediaType // ""')

        # 2. If it's an OCI index, resolve to actual manifest
        if [ "$media_type" = "application/vnd.oci.image.index.v1+json" ]; then
            # Get the digest of the first manifest (amd64/linux platform)
            digest=$(echo "$manifest" | jq -r '.manifests[] | select(.platform.architecture == "amd64" and .platform.os == "linux") | .digest' | head -1)

            if [ -z "$digest" ] || [ "$digest" = "null" ]; then
                # Fallback to first manifest
                digest=$(echo "$manifest" | jq -r '.manifests[0].digest')
            fi

            # Fetch the actual manifest by digest
            manifest=$(curl -s -H "Accept: application/vnd.oci.image.manifest.v1+json" \
                http://${REGISTRY}/v2/${repo}/manifests/${digest})

        # 3. If not OCI, try Docker v2 manifest format
        elif [ "$media_type" != "application/vnd.oci.image.manifest.v1+json" ]; then
            manifest=$(curl -s -H "Accept: application/vnd.docker.distribution.manifest.v2+json" \
                http://${REGISTRY}/v2/${repo}/manifests/${tag})
        fi

        # Extract layer sizes and sum them
        total_size=0

        # Get config blob size
        config_size=$(echo "$manifest" | jq -r '.config.size // 0')
        total_size=$((total_size + config_size))

        # Get all layer sizes
        layer_sizes=$(echo "$manifest" | jq -r '.layers[]?.size // 0')

        for size in $layer_sizes; do
            total_size=$((total_size + size))
        done

        # Convert to human-readable
        human=$(human_size $total_size)

        # Print result
        printf "  %-20s %15s (%s bytes)\n" "${tag}:" "$human" "$total_size"
    done

    echo ""
done

echo "================================================"
echo "Done"
