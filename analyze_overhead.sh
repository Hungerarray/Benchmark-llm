#!/bin/bash

# Script to analyze overhead between regular and eStargz images

REGISTRY="localhost:5000"

echo "| Image | Regular (gzip) | eStargz | Overhead (MB) | Overhead (%) |"
echo "|-------|----------------|---------|---------------|--------------|"

# Get list of repositories
repos=$(curl -s http://${REGISTRY}/v2/_catalog | jq -r '.repositories[]' | sort)

for repo in $repos; do
    # Get tags
    tags=$(curl -s http://${REGISTRY}/v2/${repo}/tags/list | jq -r '.tags[]?' 2>/dev/null)

    if [ -z "$tags" ]; then
        continue
    fi

    regular_size=0
    esgz_size=0

    # Get sizes for each tag
    for tag in $tags; do
        # Try OCI manifest directly
        manifest=$(curl -s -H "Accept: application/vnd.oci.image.manifest.v1+json" \
            http://${REGISTRY}/v2/${repo}/manifests/${tag})

        media_type=$(echo "$manifest" | jq -r '.mediaType // ""')

        # If it's an OCI index, resolve to actual manifest
        if [ "$media_type" = "application/vnd.oci.image.index.v1+json" ]; then
            digest=$(echo "$manifest" | jq -r '.manifests[] | select(.platform.architecture == "amd64" and .platform.os == "linux") | .digest' | head -1)

            if [ -z "$digest" ] || [ "$digest" = "null" ]; then
                digest=$(echo "$manifest" | jq -r '.manifests[0].digest')
            fi

            manifest=$(curl -s -H "Accept: application/vnd.oci.image.manifest.v1+json" \
                http://${REGISTRY}/v2/${repo}/manifests/${digest})
        fi

        # Calculate total size
        total_size=$(echo "$manifest" | jq '[.config.size, (.layers[]?.size // 0)] | add')

        if [ "$tag" = "latest" ] || [ "$tag" = "base" ]; then
            regular_size=$total_size
        elif [ "$tag" = "esgz" ]; then
            esgz_size=$total_size
        fi
    done

    # Only print if we have both sizes
    if [ $regular_size -gt 0 ] && [ $esgz_size -gt 0 ]; then
        overhead_bytes=$((esgz_size - regular_size))
        overhead_mb=$(echo "scale=2; $overhead_bytes / 1048576" | bc)
        overhead_pct=$(echo "scale=2; ($overhead_bytes / $regular_size) * 100" | bc)

        # Format sizes
        if [ $regular_size -ge 1073741824 ]; then
            regular_str=$(echo "scale=2; $regular_size / 1073741824" | bc)
            esgz_str=$(echo "scale=2; $esgz_size / 1073741824" | bc)
            regular_display="${regular_str} GB"
            esgz_display="${esgz_str} GB"
        else
            regular_str=$(echo "scale=0; $regular_size / 1048576" | bc)
            esgz_str=$(echo "scale=0; $esgz_size / 1048576" | bc)
            regular_display="${regular_str} MB"
            esgz_display="${esgz_str} MB"
        fi

        printf "| %-30s | %14s | %14s | %13s | %12s%% |\n" \
            "$repo" "$regular_display" "$esgz_display" "$overhead_mb" "$overhead_pct"
    fi
done
