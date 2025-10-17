#!/usr/bin/env bash
# convert-to-estargz.sh - Convert existing workload images to true eStargz

SIZES="8 64 512 1024 2048 4096 8192"
PATTERN="few-large"

for size in $SIZES; do
  IMAGE="localhost:5000/workload-${size}mb-${PATTERN}"

  echo "Converting ${size}MB workload to eStargz..."

  # Pull the base image
  echo "  Pulling :latest..."
  sudo ctr-remote image pull ${IMAGE}:latest

  # Optimize to eStargz
  echo "  Optimizing to eStargz..."
  sudo ctr-remote image optimize --no-optimize --oci \
    ${IMAGE}:latest \
    ${IMAGE}:esgz

  # Push to registry
  echo "  Pushing :esgz..."
  sudo ctr-remote images push --plain-http ${IMAGE}:esgz

  # Cleanup local images
  echo "  Cleaning up..."
  sudo ctr-remote image rm ${IMAGE}:latest ${IMAGE}:esgz

  echo "✅ Done: ${IMAGE}:esgz"
  echo
done

echo "All images converted!"
