package benchmarks

import (
	"fmt"
	"time"

	"common_bench/commands"
	"common_bench/reports"
	"common_bench/tracer"
)

func RunLlama32OptComparisonBenchmark(tracer *tracer.Tracer, numIterations int) (*reports.OptimizationComparisonReport, error) {
	resp := new(reports.OptimizationComparisonReport)

	fmt.Printf("\n========================================\n")
	fmt.Printf("LLAMA-3.2-1B OPTIMIZATION COMPARISON BENCHMARK: %d iterations\n", numIterations)
	fmt.Printf("Comparing: esgz-opt vs esgz-opt-ext\n")
	fmt.Printf("========================================\n\n")

	tracer.ResetSession()

	iteration := 0
	for range numIterations {
		iteration++
		tracer.NewSession()

		fmt.Printf("--- Iteration %d/%d ---\n", iteration, numIterations)

		fmt.Printf("[Stage 1/2] Running ESGZ-OPT configuration...\n")
		timing, err := runLlama32ESGZOptForComparison(tracer)
		if err != nil {
			return nil, err
		}

		resp.ESGZOptTiming = append(resp.ESGZOptTiming, *timing)
		fmt.Printf("[Stage 1/2] ESGZ-OPT complete. Cleaning up...\n")
		if err := commands.Reset(); err != nil {
			return nil, err
		}

		time.Sleep(5 * time.Second)

		fmt.Printf("[Stage 2/2] Running ESGZ-OPT-EXT configuration...\n")
		timing, err = runLlama32ESGZOptExt(tracer)
		if err != nil {
			return nil, err
		}

		resp.ESGZOptExtTiming = append(resp.ESGZOptExtTiming, *timing)
		fmt.Printf("[Stage 2/2] ESGZ-OPT-EXT complete. Cleaning up...\n")
		if err := commands.Reset(); err != nil {
			return nil, err
		}

		time.Sleep(5 * time.Second)
		fmt.Printf("--- Iteration %d/%d complete ---\n\n", iteration, numIterations)
	}

	fmt.Printf("========================================\n")
	fmt.Printf("BENCHMARK COMPLETE\n")
	fmt.Printf("========================================\n\n")

	return resp, nil
}

func runLlama32ESGZOptForComparison(tracer *tracer.Tracer) (*reports.Timing, error) {
	return runLlama32(tracer, llama32RunOpts{
		Img:      llama32ImgName + ":esgz-opt",
		LazyPull: true,
	})
}

func runLlama32ESGZOptExt(tracer *tracer.Tracer) (*reports.Timing, error) {
	return runLlama32(tracer, llama32RunOpts{
		Img:      llama32ImgName + ":esgz-opt-ext",
		LazyPull: true,
	})
}
