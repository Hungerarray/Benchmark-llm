#!/usr/bin/env bash

PREFIX=183017936378.dkr.ecr.ap-south-1.amazonaws.com/inferent-benchmark/

retry_until_success() {
  local cmd="$*"
  until $cmd; do
    echo "Command failed, retrying in 3 seconds..."
    sleep 3
  done
}

imgs=({llama-3-2-1b,bert}{:base,:esgz,:esgz-opt})

for i in "${imgs[@]}"; do
  img="${PREFIX}${i}"
  echo "=== Pushing image: ${img} ==="

  retry_until_success nerdctl push ${img}

  echo
done
