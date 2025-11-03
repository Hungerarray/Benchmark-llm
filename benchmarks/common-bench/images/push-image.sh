#!/usr/bin/env bash

retry_until_success() {
  local cmd="$*"
  until $cmd; do
    echo "Command failed, retrying in 3 seconds..."
    sleep 3
  done
}

imgs=({mysql-8,llama2-7b-cuda}{:base,:esgz,:esgz-opt})

for i in "${imgs[@]}"; do
  img="localhost:5000/${i}"
  echo "=== Pushing image: ${img} ==="

  retry_until_success nerdctl push ${img}

  echo
done
