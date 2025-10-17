#!/bin/bash

# cleanup-workload-images.sh
# Removes all workload images from local registry and containerd
# Usage: ./cleanup-workload-images.sh [options]
#   -r, --registry-only    Only remove from registry, not containerd
#   -c, --containerd-only  Only remove from containerd, not registry
#   -y, --yes             Skip confirmation prompt
#   -h, --help            Show this help message

set -e

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# Default options
REGISTRY_ONLY=false
CONTAINERD_ONLY=false
AUTO_YES=false
REGISTRY_HOST="localhost:5000"

# Parse arguments
while [[ $# -gt 0 ]]; do
  case $1 in
    -r|--registry-only)
      REGISTRY_ONLY=true
      shift
      ;;
    -c|--containerd-only)
      CONTAINERD_ONLY=true
      shift
      ;;
    -y|--yes)
      AUTO_YES=true
      shift
      ;;
    -h|--help)
      echo "Usage: $0 [options]"
      echo ""
      echo "Options:"
      echo "  -r, --registry-only    Only remove from registry, not containerd"
      echo "  -c, --containerd-only  Only remove from containerd, not registry"
      echo "  -y, --yes             Skip confirmation prompt"
      echo "  -h, --help            Show this help message"
      echo ""
      echo "Examples:"
      echo "  $0                    # Remove from both registry and containerd"
      echo "  $0 -r -y              # Remove from registry only, no prompt"
      echo "  $0 -c                 # Remove from containerd only"
      exit 0
      ;;
    *)
      echo -e "${RED}Unknown option: $1${NC}"
      exit 1
      ;;
  esac
done

# Check if running as root for containerd operations
if [ "$REGISTRY_ONLY" = false ] && [ "$EUID" -ne 0 ]; then
  echo -e "${RED}Error: Root access required to remove images from containerd${NC}"
  echo "Please run with sudo: sudo $0 $@"
  exit 1
fi

# Get list of workload images from registry
echo -e "${BLUE}Discovering workload images in registry...${NC}"
WORKLOAD_REPOS=$(curl -s http://${REGISTRY_HOST}/v2/_catalog | jq -r '.repositories[]' | grep '^workload-' || true)

if [ -z "$WORKLOAD_REPOS" ]; then
  echo -e "${YELLOW}No workload images found in registry${NC}"
  exit 0
fi

# Count images
IMAGE_COUNT=0
for repo in $WORKLOAD_REPOS; do
  TAGS=$(curl -s http://${REGISTRY_HOST}/v2/${repo}/tags/list | jq -r '.tags[]' 2>/dev/null || true)
  for tag in $TAGS; do
    IMAGE_COUNT=$((IMAGE_COUNT + 1))
  done
done

echo -e "${GREEN}Found $IMAGE_COUNT workload images:${NC}"
for repo in $WORKLOAD_REPOS; do
  TAGS=$(curl -s http://${REGISTRY_HOST}/v2/${repo}/tags/list | jq -r '.tags[]' 2>/dev/null || true)
  for tag in $TAGS; do
    echo "  - ${REGISTRY_HOST}/${repo}:${tag}"
  done
done
echo ""

# Confirmation prompt
if [ "$AUTO_YES" = false ]; then
  echo -e "${YELLOW}WARNING: This will permanently delete all workload images!${NC}"
  if [ "$REGISTRY_ONLY" = false ] && [ "$CONTAINERD_ONLY" = false ]; then
    echo "  - From registry: ${REGISTRY_HOST}"
    echo "  - From containerd (all namespaces)"
  elif [ "$REGISTRY_ONLY" = true ]; then
    echo "  - From registry: ${REGISTRY_HOST}"
  elif [ "$CONTAINERD_ONLY" = true ]; then
    echo "  - From containerd (all namespaces)"
  fi
  echo ""
  read -p "Are you sure you want to continue? (yes/no): " -r
  echo ""
  if [[ ! $REPLY =~ ^[Yy][Ee][Ss]$ ]]; then
    echo "Cancelled."
    exit 0
  fi
fi

REMOVED_COUNT=0
FAILED_COUNT=0

# Remove from containerd
if [ "$REGISTRY_ONLY" = false ]; then
  echo -e "${BLUE}Removing images from containerd...${NC}"

  for repo in $WORKLOAD_REPOS; do
    TAGS=$(curl -s http://${REGISTRY_HOST}/v2/${repo}/tags/list | jq -r '.tags[]' 2>/dev/null || true)
    for tag in $TAGS; do
      IMAGE_REF="${REGISTRY_HOST}/${repo}:${tag}"
      echo -n "  Removing ${IMAGE_REF} from containerd... "

      # Try to remove from default namespace
      if ctr-remote image rm --sync "$IMAGE_REF" 2>/dev/null; then
        echo -e "${GREEN}✓${NC}"
        REMOVED_COUNT=$((REMOVED_COUNT + 1))
      else
        echo -e "${YELLOW}(not found or already removed)${NC}"
      fi
    done
  done
  echo ""
fi

# Remove from registry
if [ "$CONTAINERD_ONLY" = false ]; then
  echo -e "${BLUE}Removing images from registry...${NC}"
  echo -e "${YELLOW}Note: Registry v2 API doesn't support deletion by default.${NC}"
  echo -e "${YELLOW}To fully delete, you need to:${NC}"
  echo "  1. Stop the registry container"
  echo "  2. Delete the registry data volume/directory"
  echo "  3. Restart the registry"
  echo ""
  echo "Command to clean registry:"
  echo "  docker stop registry && docker rm registry"
  echo "  docker volume rm registry-data  # if using named volume"
  echo "  # OR: rm -rf /var/lib/registry  # if using bind mount"
  echo "  docker run -d --name registry -p 5000:5000 registry:2"
  echo ""
fi

# Summary
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}Cleanup Complete${NC}"
echo -e "${GREEN}========================================${NC}"
echo "Removed from containerd: $REMOVED_COUNT images"
if [ $FAILED_COUNT -gt 0 ]; then
  echo -e "${YELLOW}Failed/Not found: $FAILED_COUNT images${NC}"
fi
echo ""

if [ "$CONTAINERD_ONLY" = false ]; then
  echo -e "${YELLOW}Note: To fully clear registry storage, follow the instructions above.${NC}"
fi
