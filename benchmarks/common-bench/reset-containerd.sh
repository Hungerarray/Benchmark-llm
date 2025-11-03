#!/usr/bin/env bash

systemctl stop stargz-snapshotter
systemctl stop containerd
rm -rf /var/lib/containerd/
rm -rf /var/lib/containerd-stargz-grpc/
systemctl start stargz-snapshotter
systemctl start containerd
