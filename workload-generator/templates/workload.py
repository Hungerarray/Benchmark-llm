#!/usr/bin/env python3
"""
Workload script that reads files to trigger lazy pulling in stargz.
This script is copied into container images during build.
"""
import os
import sys

def main():
    workload_dir = '/workload'

    # Find all .dat files
    files = sorted([f for f in os.listdir(workload_dir) if f.endswith('.dat')])

    if not files:
        print("ERROR: No .dat files found in /workload", flush=True)
        sys.exit(1)

    print(f"Found {len(files)} files", flush=True)

    # Read entire content of each file to fully trigger stargz fetching
    total_bytes_read = 0
    chunk_size = 1024 * 1024  # 1MB chunks

    for i, file_name in enumerate(files):
        path = os.path.join(workload_dir, file_name)
        try:
            file_size = os.path.getsize(path)
            bytes_read = 0

            with open(path, 'rb') as f:
                while True:
                    chunk = f.read(chunk_size)
                    if not chunk:
                        break
                    bytes_read += len(chunk)

            total_bytes_read += bytes_read

            # Progress logging every 10 files
            if (i + 1) % 10 == 0:
                print(f"Progress: {i+1}/{len(files)} ({total_bytes_read / (1024*1024):.1f} MB read)", flush=True)

        except Exception as e:
            print(f"ERROR reading {file_name}: {e}", flush=True)
            sys.exit(1)

    print(f"Workload complete: read {total_bytes_read / (1024*1024):.1f} MB from {len(files)} files", flush=True)
    print("READY", flush=True)  # Signal that container is ready to serve

if __name__ == "__main__":
    main()
