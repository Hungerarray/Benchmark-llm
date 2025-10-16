#!/bin/bash
# Generate all test images for benchmarking

set -e

SIZES=(8 64 512 1024 2048 4096 8192)  # MB
PATTERNS=("many-small" "few-large")
REGISTRY="localhost:5000"

echo "🚀 Starting workload image generation..."
echo ""

# Setup BuildKit builder if not exists
if ! docker buildx inspect estargz-builder &>/dev/null; then
    echo "BuildKit builder not found. Running setup..."
    ./setup_buildkit.sh
    echo ""
fi

# Build the generator if not exists
if [ ! -f "./generator" ]; then
    echo "Building generator..."
    go build -o generator generate.go
    echo "✅ Generator built"
    echo ""
fi

total=$((${#SIZES[@]} * ${#PATTERNS[@]}))
current=0

start_time=$(date +%s)

for size in "${SIZES[@]}"; do
    for pattern in "${PATTERNS[@]}"; do
        current=$((current + 1))
        echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
        echo "[$current/$total] Generating ${size}MB ${pattern}"
        echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

        ./generator -size "$size" -pattern "$pattern" -registry "$REGISTRY"

        echo ""
    done
done

end_time=$(date +%s)
duration=$((end_time - start_time))

echo ""
echo "✅ All images generated in ${duration}s!"
echo ""
echo "📋 Images in registry:"
curl -s http://$REGISTRY/v2/_catalog | jq -r '.repositories[]' | grep workload | sort
echo ""
echo "📊 Total images: $(curl -s http://$REGISTRY/v2/_catalog | jq -r '.repositories[]' | grep workload | wc -l)"
echo ""
echo "To verify an image:"
echo "  curl -s http://$REGISTRY/v2/workload-1024mb-many/tags/list | jq"
echo ""
echo "Ready for benchmarking!"
