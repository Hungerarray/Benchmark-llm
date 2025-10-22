package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"containerd-bench/pkg/benchmark"
)

// Config holds benchmark configuration
type Config struct {
	Socket       string
	LogFile      string
	Image        string
	Snapshotter  string
	Mode         string
	ReadySignal  string
	ReadyTimeout int
	Iterations   int
	Namespace    string
	PlainHttp    bool
	SkipPull     bool
}

func main() {
	cfg := parseFlags()

	if err := validateConfig(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		flag.Usage()
		os.Exit(1)
	}

	if err := runBenchmark(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Benchmark failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\nBenchmark completed successfully!")
	fmt.Printf("Results logged to: %s\n", cfg.LogFile)
}

func parseFlags() *Config {
	cfg := &Config{}

	flag.StringVar(&cfg.Socket, "socket", "/run/containerd/containerd.sock", "containerd socket path")
	flag.StringVar(&cfg.LogFile, "log", "startup-bench.jsonl", "output JSON Lines log file")
	flag.StringVar(&cfg.Image, "image", "", "image reference to benchmark (required)")
	flag.StringVar(&cfg.Snapshotter, "snapshotter", "", "snapshotter to use: overlayfs, stargz (required)")
	flag.StringVar(&cfg.Mode, "mode", "both", "benchmark mode: cold, warm, both")
	flag.StringVar(&cfg.ReadySignal, "ready-signal", "READY", "signal to wait for in container output")
	flag.IntVar(&cfg.ReadyTimeout, "ready-timeout", 300, "timeout in seconds to wait for ready signal")
	flag.IntVar(&cfg.Iterations, "iterations", 1, "number of iterations per benchmark")
	flag.StringVar(&cfg.Namespace, "namespace", "default", "containerd namespace")
	flag.BoolVar(&cfg.PlainHttp, "plain-http", false, "use plain HTTP for registry communication")
	flag.BoolVar(&cfg.SkipPull, "skip-pull", false, "skip pulling image")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Benchmark container cold and warm startup times.\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  # Cold start with stargz\n")
		fmt.Fprintf(os.Stderr, "  %s -image=localhost:5000/workload-512mb:esgz -snapshotter=stargz -mode=cold\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  # Warm start with overlayfs\n")
		fmt.Fprintf(os.Stderr, "  %s -image=localhost:5000/workload-512mb:latest -snapshotter=overlayfs -mode=warm\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  # Both modes with 3 iterations\n")
		fmt.Fprintf(os.Stderr, "  %s -image=localhost:5000/workload-512mb:esgz -snapshotter=stargz -mode=both -iterations=3\n", os.Args[0])
	}

	flag.Parse()
	return cfg
}

func validateConfig(cfg *Config) error {
	if cfg.Image == "" {
		return fmt.Errorf("image is required")
	}

	if cfg.Snapshotter == "" {
		return fmt.Errorf("snapshotter is required")
	}

	if cfg.Mode != "cold" && cfg.Mode != "warm" && cfg.Mode != "both" {
		return fmt.Errorf("mode must be 'cold', 'warm', or 'both'")
	}

	if cfg.Iterations < 1 {
		return fmt.Errorf("iterations must be at least 1")
	}

	if cfg.ReadyTimeout < 1 {
		return fmt.Errorf("ready-timeout must be at least 1 second")
	}

	return nil
}

func runBenchmark(cfg *Config) error {
	// Create benchmark client
	client, err := benchmark.NewClient(cfg.Socket, cfg.LogFile)
	if err != nil {
		return fmt.Errorf("failed to create benchmark client: %w", err)
	}
	defer client.Close()

	fmt.Printf("Starting benchmark:\n")
	fmt.Printf("  Image: %s\n", cfg.Image)
	fmt.Printf("  Snapshotter: %s\n", cfg.Snapshotter)
	fmt.Printf("  Mode: %s\n", cfg.Mode)
	fmt.Printf("  Iterations: %d\n", cfg.Iterations)
	fmt.Printf("  Ready Signal: %s\n", cfg.ReadySignal)
	fmt.Printf("  Ready Timeout: %ds\n", cfg.ReadyTimeout)
	fmt.Println()

	// Run benchmarks based on mode
	switch cfg.Mode {
	case "cold":
		return runColdStartBenchmark(client, cfg)
	case "warm":
		return runWarmStartBenchmark(client, cfg)
	case "both":
		if err := runColdStartBenchmark(client, cfg); err != nil {
			return fmt.Errorf("cold start benchmark failed: %w", err)
		}
		fmt.Println()
		if err := runWarmStartBenchmark(client, cfg); err != nil {
			return fmt.Errorf("warm start benchmark failed: %w", err)
		}
		return nil
	default:
		return fmt.Errorf("invalid mode: %s", cfg.Mode)
	}
}

func runColdStartBenchmark(client *benchmark.BenchmarkClient, cfg *Config) error {
	fmt.Println("=== Cold Start Benchmark ===")
	fmt.Println("Measures: Image Pull + Container Creation + Startup to Ready")
	fmt.Println("Strategy: Synchronous image deletion between iterations (triggers GC)")
	fmt.Println()

	ctx := context.Background()
	readyTimeout := time.Duration(cfg.ReadyTimeout) * time.Second

	for i := 0; i < cfg.Iterations; i++ {
		fmt.Printf("Iteration %d/%d\n", i+1, cfg.Iterations)

		// Create unique trace ID for this iteration
		traceID := fmt.Sprintf("cold-%s-%s-iter%d", cfg.Snapshotter, timestamp(), i+1)
		trace := client.NewTrace(traceID, cfg.Namespace)

		// Step 1: Remove image with synchronous GC (ensure true cold start)

		var startTime time.Time
		var err error

		if cfg.SkipPull {
			fmt.Print("Skipping pulling image")
		} else {
			startTime := time.Now()
			err := trace.RemoveImage(ctx, cfg.Image, true) // true = synchronous delete + GC
			if err != nil {
				fmt.Printf("(not found or already removed)\n")
			} else {
				fmt.Printf("done (%v)\n", time.Since(startTime))
			}
			fmt.Print("  Removing image with sync GC... ")
		}

		// Step 2: Pull image
		// Auto-detect eStargz images and use RPullImage for lazy pulling
		var pullTime time.Duration
		if !cfg.SkipPull {
			if strings.HasSuffix(cfg.Image, ":esgz") {
				fmt.Print("  Lazy pulling image (RPullImage)... ")
				startTime = time.Now()
				err = trace.RPullImage(ctx, cfg.Image, cfg.PlainHttp)
				if err != nil {
					return fmt.Errorf("failed to rpull image: %w", err)
				}
				pullTime = time.Since(startTime)
				fmt.Printf("done (%v)\n", pullTime)
			} else {
				fmt.Print("  Pulling image... ")
				startTime = time.Now()
				err = trace.PullImage(ctx, cfg.Image, cfg.Snapshotter, cfg.PlainHttp)
				if err != nil {
					return fmt.Errorf("failed to pull image: %w", err)
				}
				pullTime = time.Since(startTime)
				fmt.Printf("done (%v)\n", pullTime)
			}

		}
		// Step 3: Create container
		fmt.Print("  Creating container... ")
		startTime = time.Now()
		containerID, err := trace.CreateContainer(ctx,
			benchmark.WithImage(cfg.Image),
			benchmark.WithSnapshotter(cfg.Snapshotter),
			benchmark.WithNamespace(cfg.Namespace),
		)
		if err != nil {
			return fmt.Errorf("failed to create container: %w", err)
		}
		createTime := time.Since(startTime)
		fmt.Printf("done (%v)\n", createTime)

		// Step 4: Start and wait for ready
		fmt.Printf("  Starting container and waiting for '%s'... ", cfg.ReadySignal)
		startTime = time.Now()
		err = trace.StartContainerAndWaitForReady(ctx, containerID, cfg.ReadySignal, readyTimeout)
		if err != nil {
			// Cleanup before returning error
			trace.StopContainer(ctx, containerID, 10*time.Second)
			trace.RemoveContainer(ctx, containerID)
			return fmt.Errorf("failed to start/wait for ready: %w", err)
		}
		readyTime := time.Since(startTime)
		fmt.Printf("done (%v)\n", readyTime)

		totalTime := pullTime + createTime + readyTime
		fmt.Printf("  Total cold start time: %v\n", totalTime)

		// Step 5: Cleanup container
		fmt.Print("  Removing container... ")
		startTime = time.Now()
		err = trace.RemoveContainer(ctx, containerID)
		if err != nil {
			return fmt.Errorf("failed to remove container: %w", err)
		}
		fmt.Printf("done (%v)\n", time.Since(startTime))

		fmt.Println()
	}

	return nil
}

func runWarmStartBenchmark(client *benchmark.BenchmarkClient, cfg *Config) error {
	fmt.Println("=== Warm Start Benchmark ===")
	fmt.Println("Measures: Container Creation + Startup to Ready (image cached)")
	fmt.Println()

	ctx := context.Background()
	readyTimeout := time.Duration(cfg.ReadyTimeout) * time.Second

	// Pull image once before iterations
	// Auto-detect eStargz images and use RPullImage for lazy pulling
	traceID := fmt.Sprintf("warm-%s-prepull-%s", cfg.Snapshotter, timestamp())
	trace := client.NewTrace(traceID, cfg.Namespace)
	startTime := time.Now()

	var err error
	if strings.HasSuffix(cfg.Image, ":esgz") {
		fmt.Print("Pre-pulling image with lazy pulling (one-time)... ")
		err = trace.RPullImage(ctx, cfg.Image, cfg.PlainHttp)
	} else {
		fmt.Print("Pre-pulling image (one-time)... ")
		err = trace.PullImage(ctx, cfg.Image, cfg.Snapshotter, cfg.PlainHttp)
	}

	if err != nil {
		return fmt.Errorf("failed to pull image: %w", err)
	}
	fmt.Printf("done (%v)\n", time.Since(startTime))
	fmt.Println()

	for i := 0; i < cfg.Iterations; i++ {
		fmt.Printf("Iteration %d/%d\n", i+1, cfg.Iterations)

		// Create unique trace ID for this iteration
		traceID := fmt.Sprintf("warm-%s-%s-iter%d", cfg.Snapshotter, timestamp(), i+1)
		trace := client.NewTrace(traceID, cfg.Namespace)

		// Step 1: Create container
		fmt.Print("  Creating container... ")
		startTime := time.Now()
		containerID, err := trace.CreateContainer(ctx,
			benchmark.WithImage(cfg.Image),
			benchmark.WithSnapshotter(cfg.Snapshotter),
			benchmark.WithNamespace(cfg.Namespace),
		)
		if err != nil {
			return fmt.Errorf("failed to create container: %w", err)
		}
		createTime := time.Since(startTime)
		fmt.Printf("done (%v)\n", createTime)

		// Step 2: Start and wait for ready
		fmt.Printf("  Starting container and waiting for '%s'... ", cfg.ReadySignal)
		startTime = time.Now()
		err = trace.StartContainerAndWaitForReady(ctx, containerID, cfg.ReadySignal, readyTimeout)
		if err != nil {
			// Cleanup before returning error
			trace.StopContainer(ctx, containerID, 10*time.Second)
			trace.RemoveContainer(ctx, containerID)
			return fmt.Errorf("failed to start/wait for ready: %w", err)
		}
		readyTime := time.Since(startTime)
		fmt.Printf("done (%v)\n", readyTime)

		totalTime := createTime + readyTime
		fmt.Printf("  Total warm start time: %v\n", totalTime)

		// Step 3: Cleanup (no need to stop - container exits after READY)
		fmt.Print("  Removing container... ")
		startTime = time.Now()
		err = trace.RemoveContainer(ctx, containerID)
		if err != nil {
			return fmt.Errorf("failed to remove container: %w", err)
		}
		fmt.Printf("done (%v)\n", time.Since(startTime))

		fmt.Println()
	}

	return nil
}

// timestamp returns a timestamp string for unique IDs
func timestamp() string {
	return time.Now().Format("20060102-150405")
}
