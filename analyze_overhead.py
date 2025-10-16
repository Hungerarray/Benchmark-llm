#!/usr/bin/env python3

import requests
import json

REGISTRY = "localhost:5000"

def get_manifest_size(repo, tag):
    """Get total size of an image manifest"""
    # First try OCI index format
    headers = {"Accept": "application/vnd.oci.image.index.v1+json,application/vnd.oci.image.manifest.v1+json"}
    url = f"http://{REGISTRY}/v2/{repo}/manifests/{tag}"

    response = requests.get(url, headers=headers)
    if response.status_code != 200:
        return 0

    data = response.json()
    media_type = data.get("mediaType", "")

    # If it's an OCI index, resolve to actual manifest
    if media_type == "application/vnd.oci.image.index.v1+json":
        # Find amd64/linux manifest
        manifests = data.get("manifests", [])
        for m in manifests:
            platform = m.get("platform", {})
            if platform.get("architecture") == "amd64" and platform.get("os") == "linux":
                digest = m.get("digest")
                break
        else:
            # Fallback to first manifest
            digest = manifests[0].get("digest") if manifests else None

        if not digest:
            return 0

        # Fetch actual manifest by digest
        url = f"http://{REGISTRY}/v2/{repo}/manifests/{digest}"
        response = requests.get(url, headers=headers)
        if response.status_code != 200:
            return 0
        data = response.json()

    # Calculate total size
    total = data.get("config", {}).get("size", 0)
    for layer in data.get("layers", []):
        total += layer.get("size", 0)

    return total

def format_size(bytes_size):
    """Format bytes to human readable"""
    if bytes_size >= 1073741824:  # 1GB
        return f"{bytes_size/1073741824:.2f} GB"
    else:
        return f"{bytes_size/1048576:.0f} MB"

def main():
    # Get repositories
    response = requests.get(f"http://{REGISTRY}/v2/_catalog")
    repos = sorted(response.json().get("repositories", []))

    print("| Image | Regular (gzip) | eStargz | Overhead (MB) | Overhead (%) |")
    print("|-------|----------------|---------|---------------|--------------|")

    for repo in repos:
        # Get tags
        response = requests.get(f"http://{REGISTRY}/v2/{repo}/tags/list")
        if response.status_code != 200:
            continue

        tags = response.json().get("tags", [])
        if not tags:
            continue

        regular_size = 0
        esgz_size = 0

        for tag in tags:
            size = get_manifest_size(repo, tag)
            if size > 0:  # Only use valid sizes
                if tag in ["latest", "base"]:
                    regular_size = size
                elif tag == "esgz":
                    esgz_size = size

        # Only print if we have both sizes
        if regular_size > 0 and esgz_size > 0:
            overhead_bytes = esgz_size - regular_size
            overhead_mb = overhead_bytes / 1048576
            overhead_pct = (overhead_bytes / regular_size) * 100

            print(f"| {repo:30s} | {format_size(regular_size):>14s} | {format_size(esgz_size):>14s} | {overhead_mb:13.2f} | {overhead_pct:11.2f}% |")

if __name__ == "__main__":
    main()
