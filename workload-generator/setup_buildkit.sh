#!/bin/bash
# Setup BuildKit builder with eStargz support

set -e

BUILDER_NAME="estargz-builder"
BUILDKIT_VERSION="v0.13.0"

echo "🔧 Setting up BuildKit builder for eStargz..."
echo ""

# Check if builder already exists
if docker buildx inspect "$BUILDER_NAME" &>/dev/null; then
    echo "ℹ️  Builder '$BUILDER_NAME' already exists"
    echo ""
    docker buildx inspect "$BUILDER_NAME"
    echo ""
    read -p "Do you want to recreate it? (y/N): " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]]; then
        echo "Removing existing builder..."
        docker buildx rm "$BUILDER_NAME"
    else
        echo "Using existing builder."
        docker buildx use "$BUILDER_NAME"
        exit 0
    fi
fi

# Create new builder
echo "Creating BuildKit builder..."
docker buildx create --use --name "$BUILDER_NAME" \
  --driver docker-container \
  --driver-opt image=moby/buildkit:${BUILDKIT_VERSION} \
  --driver-opt network=host

echo ""
echo "Bootstrapping builder..."
docker buildx inspect --bootstrap "$BUILDER_NAME"

echo ""
echo "✅ BuildKit builder '$BUILDER_NAME' ready for eStargz image generation"
echo ""
echo "Builder info:"
docker buildx ls | grep -A1 "NAME"
