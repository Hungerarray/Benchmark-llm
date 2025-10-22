#!/usr/bin/env bash

set -euo pipefail

IMG="localhost:5000/workload-8192-many-small:base"
SNAP="overlayfs"

for i in $(seq 1 2); do
  echo "===== Run #$i ===="

  # time ctr-remote image rpull --plain-http "$IMG"
  # ctr image pull --plain-http "$IMG"
  ./startup-bench -image="$IMG" -snapshotter="$SNAP" -mode=cold

  ctr image rm --sync "$IMG"
  ctr content rm $(ctr content ls -q)

  ctr image ls
  ctr content ls
  ctr snapshot ls

  echo

  sleep 5
done

Mode host type time taken
overlayfs localhost many-small 52s
overlayfs localhost few-large 53.8s
overlayfs 172.17.0.2 many-small 45s
overlayfs 172.17.0.2 few-large 45s

stargz localhost many-small 1m 28s
stargz localhost few-large 1m 19s
stargz 172.17.0.2 many-small 1m 22s
stargz 172.17.0.2 few-large 1m 23s
