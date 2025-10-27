#!/usr/bin/env bash

set -euo pipefail

PREFIX=183017936378.dkr.ecr.ap-south-1.amazonaws.com/inferent-benchmark/


# creating mysql images

echo "=== Creating MySQL images ==="

IMG=${PREFIX}mysql-8

nerdctl build -t ${IMG}:base ./mysql
ctr-remote image optimize --oci --no-optimize ${IMG}:base ${IMG}:esgz
ctr-remote image optimize --oci --env MYSQL_RANDOM_ROOT_PASSWORD=1 ${IMG}:base ${IMG}:esgz-opt

echo 

# Creating wordpress images

echo "=== Creating wordpress images ==="

IMG=${PREFIX}wordpress-custom

nerdctl build -t ${IMG}:base ./wordpress
ctr-remote image optimize --oci --no-optimize ${IMG}:base ${IMG}:esgz
ctr-remote image optimize --oci ${IMG}:base ${IMG}:esgz-opt

echo

# llama2-7b-cuda

echo "=== Creating llama2-7b-cuda images ==="

IMG=${PREFIX}llama2-7b-cuda

nerdctl build -t ${IMG}:base ./llama2-7b-cuda
ctr-remote image optimize --oci --no-optimize ${IMG}:base ${IMG}:esgz
ctr-remote image optimize --oci --gpus 0 ${IMG}:base ${IMG}:esgz-opt

echo
