#!/bin/bash

# run-all-benchmarks.sh
# Comprehensive benchmark script for testing all workload combinations
# Usage: ./run-all-benchmarks.sh [options]
#   -s, --sizes "8mb 512mb 2048mb"  Workload sizes to test (default: all available)
#   -m, --modes "cold warm both"     Benchmark modes (default: both)
#   -i, --iterations N               Number of iterations per test (default: 3)
#   -o, --output DIR                 Output directory (default: benchmark-results)
#   -h, --help                       Show this help message

set -e  # Exit on error

# Default configuration
WORKLOAD_SIZES="8mb 64mb 512mb 1024mb 2048mb 4096mb 8192mb"
MODES="both"
ITERATIONS=3
OUTPUT_DIR="benchmark-results"
STARTUP_BENCH="./startup-bench"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Parse command line arguments
while [[ $# -gt 0 ]]; do
  case $1 in
    -s|--sizes)
      WORKLOAD_SIZES="$2"
      shift 2
      ;;
    -m|--modes)
      MODES="$2"
      shift 2
      ;;
    -i|--iterations)
      ITERATIONS="$2"
      shift 2
      ;;
    -o|--output)
      OUTPUT_DIR="$2"
      shift 2
      ;;
    -h|--help)
      echo "Usage: $0 [options]"
      echo ""
      echo "Options:"
      echo "  -s, --sizes SIZES          Workload sizes to test (e.g., \"8mb 512mb 2048mb\")"
      echo "                             Default: all available sizes"
      echo "  -m, --modes MODES          Benchmark modes: cold, warm, or both"
      echo "                             Default: both"
      echo "  -i, --iterations N         Number of iterations per test"
      echo "                             Default: 3"
      echo "  -o, --output DIR           Output directory for results"
      echo "                             Default: benchmark-results"
      echo "  -h, --help                 Show this help message"
      echo ""
      echo "Examples:"
      echo "  $0                                    # Run all benchmarks"
      echo "  $0 -s \"8mb 512mb\" -m cold            # Test 8mb and 512mb, cold start only"
      echo "  $0 -s \"2048mb\" -i 5                  # Test 2GB with 5 iterations"
      exit 0
      ;;
    *)
      echo -e "${RED}Unknown option: $1${NC}"
      echo "Use -h or --help for usage information"
      exit 1
      ;;
  esac
done

# Check if startup-bench binary exists
if [ ! -f "$STARTUP_BENCH" ]; then
  echo -e "${RED}Error: startup-bench binary not found at $STARTUP_BENCH${NC}"
  echo "Please build it first: cd startup-bench && go build -o startup-bench"
  exit 1
fi

# Check if running as root (needed for containerd access)
if [ "$EUID" -ne 0 ]; then
  echo -e "${YELLOW}Warning: This script needs root access to interact with containerd${NC}"
  echo "Please run with sudo: sudo $0 $@"
  exit 1
fi

# Create output directory
mkdir -p "$OUTPUT_DIR"

# Log file for summary
SUMMARY_LOG="$OUTPUT_DIR/benchmark-summary.txt"
echo "Benchmark Run: $(date)" > "$SUMMARY_LOG"
echo "Configuration:" >> "$SUMMARY_LOG"
echo "  Workload Sizes: $WORKLOAD_SIZES" >> "$SUMMARY_LOG"
echo "  Modes: $MODES" >> "$SUMMARY_LOG"
echo "  Iterations: $ITERATIONS" >> "$SUMMARY_LOG"
echo "" >> "$SUMMARY_LOG"

# Track statistics
TOTAL_TESTS=0
SUCCESSFUL_TESTS=0
FAILED_TESTS=0

# Function to run a single benchmark
run_benchmark() {
  local size=$1
  local snapshotter=$2
  local mode=$3
  local image_tag=$4

  local test_name="${size}-${mode}-${snapshotter}"
  local log_file="${OUTPUT_DIR}/${test_name}.jsonl"
  local image="localhost:5000/workload-${size}-few-large:${image_tag}"

  echo -e "${BLUE}[$(date +%H:%M:%S)]${NC} Testing: ${test_name}"
  echo "  Image: $image"
  echo "  Snapshotter: $snapshotter"
  echo "  Mode: $mode"
  echo "  Iterations: $ITERATIONS"

  TOTAL_TESTS=$((TOTAL_TESTS + 1))

  # Run benchmark
  if $STARTUP_BENCH \
    -image="$image" \
    -snapshotter="$snapshotter" \
    -mode="$mode" \
    -iterations="$ITERATIONS" \
    -log="$log_file" 2>&1 | tee "${OUTPUT_DIR}/${test_name}.log"; then

    echo -e "${GREEN}✓ Success: ${test_name}${NC}"
    echo "  Results: $log_file"
    SUCCESSFUL_TESTS=$((SUCCESSFUL_TESTS + 1))

    # Log to summary
    echo "[SUCCESS] $test_name - Log: $log_file" >> "$SUMMARY_LOG"
  else
    echo -e "${RED}✗ Failed: ${test_name}${NC}"
    FAILED_TESTS=$((FAILED_TESTS + 1))

    # Log to summary
    echo "[FAILED] $test_name - Check: ${OUTPUT_DIR}/${test_name}.log" >> "$SUMMARY_LOG"
  fi

  echo ""
}

# Function to check if image exists in registry
check_image_exists() {
  local size=$1
  local tag=$2
  local image_name="workload-${size}-few-large"

  # Check if image exists in registry
  if curl -s http://localhost:5000/v2/${image_name}/tags/list | grep -q "\"${tag}\""; then
    return 0
  else
    return 1
  fi
}

# Main benchmark loop
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}  Starting Benchmark Suite${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo "Output directory: $OUTPUT_DIR"
echo ""

START_TIME=$(date +%s)

for size in $WORKLOAD_SIZES; do
  echo -e "${YELLOW}=== Workload Size: $size ===${NC}"

  # Check if images exist
  HAS_OVERLAYFS=false
  HAS_STARGZ=false

  if check_image_exists "$size" "latest"; then
    HAS_OVERLAYFS=true
  else
    echo -e "${RED}  Warning: overlayfs image not found for $size (localhost:5000/workload-${size}-few-large:latest)${NC}"
  fi

  if check_image_exists "$size" "esgz"; then
    HAS_STARGZ=true
  else
    echo -e "${RED}  Warning: stargz image not found for $size (localhost:5000/workload-${size}-few-large:esgz)${NC}"
  fi

  if [ "$HAS_OVERLAYFS" = false ] && [ "$HAS_STARGZ" = false ]; then
    echo -e "${RED}  Skipping $size - no images available${NC}"
    echo ""
    continue
  fi

  # Run tests for each mode
  for mode in $MODES; do
    # Test with stargz if available
    if [ "$HAS_STARGZ" = true ]; then
      run_benchmark "$size" "stargz" "$mode" "esgz"
    fi

    # Test with overlayfs if available
    if [ "$HAS_OVERLAYFS" = true ]; then
      run_benchmark "$size" "overlayfs" "$mode" "latest"
    fi
  done

  echo ""
done

END_TIME=$(date +%s)
DURATION=$((END_TIME - START_TIME))

# Print summary
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}  Benchmark Suite Complete${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo "Total Duration: ${DURATION}s"
echo "Total Tests: $TOTAL_TESTS"
echo -e "${GREEN}Successful: $SUCCESSFUL_TESTS${NC}"
echo -e "${RED}Failed: $FAILED_TESTS${NC}"
echo ""
echo "Results saved to: $OUTPUT_DIR"
echo "Summary log: $SUMMARY_LOG"
echo ""

# Append summary statistics
echo "" >> "$SUMMARY_LOG"
echo "========================================" >> "$SUMMARY_LOG"
echo "Summary Statistics" >> "$SUMMARY_LOG"
echo "========================================" >> "$SUMMARY_LOG"
echo "Total Duration: ${DURATION}s" >> "$SUMMARY_LOG"
echo "Total Tests: $TOTAL_TESTS" >> "$SUMMARY_LOG"
echo "Successful: $SUCCESSFUL_TESTS" >> "$SUMMARY_LOG"
echo "Failed: $FAILED_TESTS" >> "$SUMMARY_LOG"
echo "Completion Time: $(date)" >> "$SUMMARY_LOG"

# Exit with error if any tests failed
if [ $FAILED_TESTS -gt 0 ]; then
  echo -e "${RED}Some tests failed. Check logs in $OUTPUT_DIR${NC}"
  exit 1
else
  echo -e "${GREEN}All tests passed successfully!${NC}"
  exit 0
fi
