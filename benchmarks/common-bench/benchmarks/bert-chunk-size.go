package benchmarks

import (
	"common_bench/commands"
	"common_bench/reports"
	"common_bench/tracer"
	"fmt"
	"time"
)

// ChunkSizeConfig represents a chunk size configuration
type ChunkSizeConfig struct {
	Size  int64
	Label string
}

// RunBertChunkSizeBenchmark tests different chunk_size values for the bert ESGZ image
func RunBertChunkSizeBenchmark(tracer *tracer.Tracer, numIterations int) (*reports.ChunkSizeTimingReport, error) {
	// Define chunk sizes to test
	chunkSizes := []ChunkSizeConfig{
		{Size: 1024, Label: "1KB"},
		{Size: 10 * 1024, Label: "10KB"},
		{Size: 25 * 1024, Label: "25KB"},
		{Size: 50000, Label: "48.82KB default"},
		{Size: 1 * 1024 * 1024, Label: "1MB"},
		{Size: 10 * 1024 * 1024, Label: "10MB"},
		{Size: 25 * 1024 * 1024, Label: "25MB"},
		{Size: 50 * 1024 * 1024, Label: "50MB"},
		{Size: 75 * 1024 * 1024, Label: "75MB"},
		{Size: 100 * 1024 * 1024, Label: "100MB"},
	}

	resp := &reports.ChunkSizeTimingReport{
		ESGZTimings:    make([]reports.ChunkSizeTiming, 0),
		ESGZOptTimings: make([]reports.ChunkSizeTiming, 0),
	}

	fmt.Printf("\n========================================\n")
	fmt.Printf("BERT CHUNK SIZE BENCHMARK: %d iterations\n", numIterations)
	fmt.Printf("Testing %d different chunk sizes\n", len(chunkSizes))
	fmt.Printf("Testing both ESGZ and ESGZ-OPT images\n")
	fmt.Printf("========================================\n\n")

	tracer.ResetSession()

	for configIdx, chunkConfig := range chunkSizes {
		fmt.Printf("\n========================================\n")
		fmt.Printf("[Config %d/%d] Testing chunk_size: %s (%d bytes)\n", configIdx+1, len(chunkSizes), chunkConfig.Label, chunkConfig.Size)
		fmt.Printf("========================================\n\n")

		// Update config file
		fmt.Printf("  → Updating stargz config with chunk_size=%d\n", chunkConfig.Size)
		if err := commands.UpdateStargzConfig(chunkConfig.Size); err != nil {
			return nil, fmt.Errorf("failed to update config: %w", err)
		}

		// Restart stargz-snapshotter
		fmt.Printf("  → Restarting stargz-snapshotter service\n")
		if err := commands.RestartStargzSnapshotter(); err != nil {
			return nil, fmt.Errorf("failed to restart stargz-snapshotter: %w", err)
		}

		fmt.Printf("  ✓ Configuration applied\n\n")

		// Test ESGZ image
		fmt.Printf("[Stage 1/2] Testing ESGZ image with chunk_size=%s\n", chunkConfig.Label)
		esgzTiming, err := testChunkSizeForImage(tracer, chunkConfig, numIterations, runBertESGZ, "ESGZ")
		if err != nil {
			return nil, err
		}
		resp.ESGZTimings = append(resp.ESGZTimings, esgzTiming)

		time.Sleep(3 * time.Second)

		// Test ESGZ-OPT image
		fmt.Printf("[Stage 2/2] Testing ESGZ-OPT image with chunk_size=%s\n", chunkConfig.Label)
		esgzOptTiming, err := testChunkSizeForImage(tracer, chunkConfig, numIterations, runBertESGZOpt, "ESGZ-OPT")
		if err != nil {
			return nil, err
		}
		resp.ESGZOptTimings = append(resp.ESGZOptTimings, esgzOptTiming)

		fmt.Printf("\n✓ Completed testing chunk_size=%s for both images\n", chunkConfig.Label)
	}

	fmt.Printf("\n========================================\n")
	fmt.Printf("CHUNK SIZE BENCHMARK COMPLETE\n")
	fmt.Printf("========================================\n\n")

	return resp, nil
}

// testChunkSizeForImage runs benchmark iterations for a specific image type and chunk size
func testChunkSizeForImage(
	tracer *tracer.Tracer,
	chunkConfig ChunkSizeConfig,
	numIterations int,
	runFunc func(*tracer.Tracer) (*reports.Timing, error),
	imageType string,
) (reports.ChunkSizeTiming, error) {
	var avgTiming reports.ChunkSizeTiming
	avgTiming.ChunkSize = chunkConfig.Size
	avgTiming.Label = chunkConfig.Label
	avgTiming.Timing = reports.Timing{}

	for iteration := 1; iteration <= numIterations; iteration++ {
		tracer.NewSession()

		fmt.Printf("--- Iteration %d/%d (%s, chunk_size=%s) ---\n", iteration, numIterations, imageType, chunkConfig.Label)

		// Clean environment before each iteration
		fmt.Printf("  → Cleaning environment\n")
		if err := commands.Reset(); err != nil {
			return avgTiming, fmt.Errorf("failed to reset environment: %w", err)
		}
		time.Sleep(3 * time.Second)

		// Run benchmark
		fmt.Printf("  → Running BERT %s benchmark\n", imageType)
		timing, err := runFunc(tracer)
		if err != nil {
			return avgTiming, fmt.Errorf("benchmark failed at iteration %d with chunk_size=%s: %w", iteration, chunkConfig.Label, err)
		}

		// Accumulate timings for average
		avgTiming.Timing.Pull += timing.Pull
		avgTiming.Timing.Create += timing.Create
		avgTiming.Timing.Run += timing.Run
		avgTiming.Timing.Remove += timing.Remove

		// Keep the last iteration's stargz stats
		if timing.StargzStats != nil {
			avgTiming.Timing.StargzStats = timing.StargzStats
		}

		fmt.Printf("  ✓ Iteration %d/%d complete\n", iteration, numIterations)
		fmt.Printf("    - Pull: %v, Create: %v, Run: %v, Remove: %v\n",
			timing.Pull, timing.Create, timing.Run, timing.Remove)

		time.Sleep(2 * time.Second)
	}

	// Calculate averages
	avgTiming.Timing.Pull /= time.Duration(numIterations)
	avgTiming.Timing.Create /= time.Duration(numIterations)
	avgTiming.Timing.Run /= time.Duration(numIterations)
	avgTiming.Timing.Remove /= time.Duration(numIterations)

	fmt.Printf("\n✓ Completed testing %s with chunk_size=%s\n", imageType, chunkConfig.Label)
	fmt.Printf("  Average timings: Pull=%v, Create=%v, Run=%v, Remove=%v\n",
		avgTiming.Timing.Pull, avgTiming.Timing.Create, avgTiming.Timing.Run, avgTiming.Timing.Remove)

	return avgTiming, nil
}
