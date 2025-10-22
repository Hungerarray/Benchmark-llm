# New Tests

## 1) What's the ideal network throughput between a container running locally and the host system.

-> Container is the server, and host is the client
    => 3.5-4 GBytes/sec

-> Host is the server, and the container is the client
    => 3-3.5 GBytes/sec

### 1.1) What's the network throughput between 2 different containers running locally.

-> Container A is server, Container B is client
    => 3.7 GBytes/sec

-> Container B is server, Container A is client
    => 3.7 GBytes/sec

#### 1.1.1) Is there a difference if the network hops through host, or has direct connection

-> using `socat`
    => 0.6 GBytes/sec

-> using `iptables` routing
    => 2.8 GBytes/sec

---

# Is there a difference between using localhost:5000, and 172.17.0.2:5000

## overlayfs


```
➜  startup-bench git:(main) ✗ sudo ./startup-bench -image=localhost:5000/workload-8192-many-small:base -snapshotter=overlayfs -mode=cold
Starting benchmark:
  Image: localhost:5000/workload-8192-many-small:base
  Snapshotter: overlayfs
  Mode: cold
  Iterations: 1
  Ready Signal: READY
  Ready Timeout: 300s

=== Cold Start Benchmark ===
Measures: Image Pull + Container Creation + Startup to Ready
Strategy: Synchronous image deletion between iterations (triggers GC)

Iteration 1/1
  Removing image with sync GC... (not found or already removed)
  Pulling image... done (57.99166114s)
  Creating container... done (24.087023ms)
  Starting container and waiting for 'READY'... done (3.572090304s)
  Total cold start time: 1m1.587838467s
  Removing container... done (1.188913915s)


Benchmark completed successfully!
Results logged to: startup-bench.jsonl
```

```
➜  startup-bench git:(main) ✗ sudo ./startup-bench -image=172.17.0.2:5000/workload-8192-many-small:base -snapshotter=overlayfs -mode=cold -plain-http

[sudo] password for ranjan:
Starting benchmark:
  Image: 172.17.0.2:5000/workload-8192-many-small:base
  Snapshotter: overlayfs
  Mode: cold
  Iterations: 1
  Ready Signal: READY
  Ready Timeout: 300s

=== Cold Start Benchmark ===
Measures: Image Pull + Container Creation + Startup to Ready
Strategy: Synchronous image deletion between iterations (triggers GC)

Iteration 1/1
  Removing image with sync GC... (not found or already removed)
  Pulling image... done (49.024978273s)
  Creating container... done (43.564877ms)
  Starting container and waiting for 'READY'... done (4.575838995s)
  Total cold start time: 53.644382145s
  Removing container... done (1.429048787s)


Benchmark completed successfully!
Results logged to: startup-bench.jsonl
```
---

## stargz

```
➜  startup-bench git:(main) ✗ sudo ./startup-bench -image=localhost:5000/workload-8192-many-small:esgz -snapshotter=stargz -mode=cold
Starting benchmark:
  Image: localhost:5000/workload-8192-many-small:esgz
  Snapshotter: stargz
  Mode: cold
  Iterations: 1
  Ready Signal: READY
  Ready Timeout: 300s

=== Cold Start Benchmark ===
Measures: Image Pull + Container Creation + Startup to Ready
Strategy: Synchronous image deletion between iterations (triggers GC)

Iteration 1/1
  Removing image with sync GC... done (1.197574213s)
  Lazy pulling image (RPullImage)... done (180.966719ms)
  Creating container... done (28.386175ms)
  Starting container and waiting for 'READY'... done (1m28.532146029s)
  Total cold start time: 1m28.741498923s
  Removing container... done (324.434501ms)


Benchmark completed successfully!
Results logged to: startup-bench.jsonl
```

```
➜  startup-bench git:(main) ✗ time sudo ctr-remote image rpull --plain-http 172.17.0.2:5000/workload-8192-many-small:esgz
fetching sha256:91aef3d8... application/vnd.oci.image.manifest.v1+json
fetching sha256:327bec28... application/vnd.oci.image.config.v1+json
sudo ctr-remote image rpull --plain-http   0.01s user 0.01s system 6% cpu 0.245 total
➜  startup-bench git:(main) ✗ sudo ./startup-bench -image=172.17.0.2:5000/workload-8192-many-small:esgz -snapshotter=stargz -mode=cold -skip-pull
Starting benchmark:
  Image: 172.17.0.2:5000/workload-8192-many-small:esgz
  Snapshotter: stargz
  Mode: cold
  Iterations: 1
  Ready Signal: READY
  Ready Timeout: 300s

=== Cold Start Benchmark ===
Measures: Image Pull + Container Creation + Startup to Ready
Strategy: Synchronous image deletion between iterations (triggers GC)

Iteration 1/1
  Removing image with sync GC...   Creating container... done (1.163052264s)
  Starting container and waiting for 'READY'... done (36.302039628s)
  Total cold start time: 37.465091892s
  Removing container... done (818.890788ms)


Benchmark completed successfully!
Results logged to: startup-bench.jsonl
```

# Is there a difference in between when we have lots of small files and few large files

## overlayfs

```
Starting benchmark:
  Image: localhost:5000/workload-8192-few-large:base
  Snapshotter: overlayfs
  Mode: cold
  Iterations: 1
  Ready Signal: READY
  Ready Timeout: 300s

=== Cold Start Benchmark ===
Measures: Image Pull + Container Creation + Startup to Ready
Strategy: Synchronous image deletion between iterations (triggers GC)

Iteration 1/1
  Removing image with sync GC... (not found or already removed)
  Pulling image... done (52.492521515s)
  Creating container... done (20.483849ms)
  Starting container and waiting for 'READY'... done (676.912706ms)
  Total cold start time: 53.846346927s
  Removing container... done (3.793826734s)


Benchmark completed successfully!
Results logged to: startup-bench.jsonl
```

```
➜  startup-bench git:(main) ✗ sudo ./startup-bench -image=172.17.0.2:5000/workload-8192-few-large:base -snapshotter=overlayfs -mode=cold -plain-http
Starting benchmark:
  Image: 172.17.0.2:5000/workload-8192-few-large:base
  Snapshotter: overlayfs
  Mode: cold
  Iterations: 1
  Ready Signal: READY
  Ready Timeout: 300s

=== Cold Start Benchmark ===
Measures: Image Pull + Container Creation + Startup to Ready
Strategy: Synchronous image deletion between iterations (triggers GC)

Iteration 1/1
  Removing image with sync GC... (not found or already removed)
  Pulling image... done (52.994341501s)
  Creating container... done (393.436393ms)
  Starting container and waiting for 'READY'... done (1.372521213s)
  Total cold start time: 54.760299107s
  Removing container... done (14.961902621s)


Benchmark completed successfully!
Results logged to: startup-bench.jsonl
```

## stargz

```
Starting benchmark:
  Image: localhost:5000/workload-8192-few-large:esgz
  Snapshotter: stargz
  Mode: cold
  Iterations: 1
  Ready Signal: READY
  Ready Timeout: 300s

=== Cold Start Benchmark ===
Measures: Image Pull + Container Creation + Startup to Ready
Strategy: Synchronous image deletion between iterations (triggers GC)

Iteration 1/1
  Removing image with sync GC... (not found or already removed)
  Lazy pulling image (RPullImage)... done (331.437259ms)
  Creating container... done (50.482531ms)
  Starting container and waiting for 'READY'... done (1m19.876295109s)
  Total cold start time: 1m19.92677764s
  Removing container... done (744.747398ms)


Benchmark completed successfully!
Results logged to: startup-bench.jsonl
```

```
➜  startup-bench git:(main) ✗ time sudo ctr-remote image rpull --plain-http 172.17.0.2:5000/workload-8192-few-large:esgz
fetching sha256:aabd84dc... application/vnd.oci.image.manifest.v1+json
fetching sha256:5e1f5ecb... application/vnd.oci.image.config.v1+json
sudo ctr-remote image rpull --plain-http   0.01s user 0.01s system 4% cpu 0.468 total

Starting benchmark:
  Image: 172.17.0.2:5000/workload-8192-few-large:esgz
  Snapshotter: stargz
  Mode: cold
  Iterations: 1
  Ready Signal: READY
  Ready Timeout: 300s

=== Cold Start Benchmark ===
Measures: Image Pull + Container Creation + Startup to Ready
Strategy: Synchronous image deletion between iterations (triggers GC)

Iteration 1/1
  Creating container... done (93.58686ms)
  Starting container and waiting for 'READY'... done (1m31.432022626s)
  Total cold start time: 1m31.525609486s
  Removing container... done (4.201084589s)


Benchmark completed successfully!
Results logged to: startup-bench.jsonl

```

> Note: When using stargz, the content blobs are downloaded separately, which means even if we remove with --sync, option, the content is not removed. 
> Hypothesis, since the content blobs are downloaded separately, they aren't tagged in image metadata, so it doesn't get deleted.