package benchmarks

import (
	"bufio"
	"fmt"
	"strings"
	"time"

	"common_bench/commands"
	"common_bench/reports"
	"common_bench/tracer"
)

const (
	mistralImgName = aws_ecr + "mistral"
)

func RunMistralBenchmark(tracer *tracer.Tracer, numIterations int) (*reports.TimingReport, error) {
	resp := new(reports.TimingReport)

	fmt.Printf("\n========================================\n")
	fmt.Printf("STARTING MISTRAL-7B-INSTRUCT BENCHMARK: %d iterations\n", numIterations)
	fmt.Printf("========================================\n\n")

	tracer.ResetSession()

	iteration := 0
	for range numIterations {
		iteration++
		tracer.NewSession()

		fmt.Printf("--- Iteration %d/%d ---\n", iteration, numIterations)

		fmt.Printf("[Stage 1/3] Running BASE configuration...\n")
		timing, err := runMistralBase(tracer)
		if err != nil {
			return nil, err
		}

		resp.BaseTiming = append(resp.BaseTiming, *timing)
		fmt.Printf("[Stage 1/3] BASE complete. Cleaning up...\n")
		if err := commands.Reset(); err != nil {
			return nil, err
		}

		time.Sleep(5 * time.Second)

		fmt.Printf("[Stage 2/3] Running ESGZ configuration...\n")
		timing, err = runMistralESGZ(tracer)
		if err != nil {
			return nil, err
		}

		resp.ESGZTiming = append(resp.ESGZTiming, *timing)
		fmt.Printf("[Stage 2/3] ESGZ Completed. Cleaning up...\n")
		if err := commands.Reset(); err != nil {
			return nil, err
		}

		time.Sleep(5 * time.Second)

		fmt.Printf("[Stage 3/3] Running ESGZ-OPT configuration...\n")
		timing, err = runMistralESGZOpt(tracer)
		if err != nil {
			return nil, err
		}

		resp.ESGZOptTiming = append(resp.ESGZOptTiming, *timing)
		fmt.Printf("[Stage 3/3] ESGZ-OPT complete. Cleaning up...\n")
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

func runMistralBase(tracer *tracer.Tracer) (*reports.Timing, error) {
	return runMistral(tracer, mistralRunOpts{
		Img:      mistralImgName + ":base",
		LazyPull: false,
	})
}

func runMistralESGZ(tracer *tracer.Tracer) (*reports.Timing, error) {
	return runMistral(tracer, mistralRunOpts{
		Img:      mistralImgName + ":esgz",
		LazyPull: true,
	})
}

func runMistralESGZOpt(tracer *tracer.Tracer) (*reports.Timing, error) {
	return runMistral(tracer, mistralRunOpts{
		Img:      mistralImgName + ":esgz-opt",
		LazyPull: true,
	})
}

type mistralRunOpts struct {
	Img      string
	LazyPull bool
}

func runMistral(tracer *tracer.Tracer, opts mistralRunOpts) (*reports.Timing, error) {
	lazyPullStr := ""
	if opts.LazyPull {
		lazyPullStr = " (lazy pull)"
	}

	fmt.Printf("  → Pulling image: %s%s\n", opts.Img, lazyPullStr)
	pullDur, err := commands.PullImage(tracer, opts.Img, opts.LazyPull)
	if err != nil {
		return nil, err
	}
	fmt.Printf("  ✓ Pull complete (%v)\n", pullDur)

	fmt.Printf("  → Creating container\n")
	cntId, createDur, err := commands.CreateContainer(tracer, commands.CreateContainerOpts{
		Image:    opts.Img,
		LazyPull: opts.LazyPull,
		Gpus:     false,
		Env:      []string{},
	})
	if err != nil {
		return nil, err
	}
	fmt.Printf("  ✓ Container created (%v)\n", createDur)

	fmt.Printf("  → Starting container and waiting for Uvicorn ready signal\n")
	runDur, err := commands.StartContainer(tracer, cntId, waitForMistralStart)
	if err != nil {
		return nil, err
	}
	fmt.Printf("  ✓ Container started and Uvicorn ready (%v)\n", runDur)

	// Get stargz stats for esgz images
	var stargzStats *commands.AggregateStats
	if opts.LazyPull {
		fmt.Printf("  → Fetching stargz statistics\n")
		stats, err := commands.GetStargzStats(cntId)
		if err != nil {
			fmt.Printf("  ⚠ Could not fetch stargz stats: %v\n", err)
		} else {
			stargzStats = stats
			commands.PrintStargzStats(stats)
		}
	}

	fmt.Printf("  → Removing container\n")
	rmDur, err := commands.RemoveContainer(tracer, cntId)
	if err != nil {
		return nil, err
	}
	fmt.Printf("  ✓ Container removed (%v)\n", rmDur)

	return &reports.Timing{
		Pull:        pullDur,
		Create:      createDur,
		Run:         runDur,
		Remove:      rmDur,
		StargzStats: stargzStats,
	}, nil
}

func waitForMistralStart(cntId string) error {
	logStream, close, err := commands.ContainerLogs(cntId)
	if err != nil {
		return err
	}
	defer close()

	fmt.Println("<<debug>> waiting for logs from container ", cntId)

	scanner := bufio.NewScanner(logStream)
	for scanner.Scan() {
		line := scanner.Text()
		fmt.Println("<<debug>> got line: ", line)

		if strings.Contains(line, "Uvicorn running") {
			break
		}
	}

	return nil
}
