package benchmarks

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"

	"common_bench/commands"
	"common_bench/reports"
	"common_bench/tracer"
)

const (
	stargzConfigPath = "/etc/containerd-stargz-grpc/config.toml"
)

// ReadAheadConfig represents different max_read_ahead values to test
type ReadAheadConfig struct {
	Bytes int
	Label string
}

// GetReadAheadIncrements returns discrete increments from 128KB to 1MB
func GetReadAheadIncrements() []ReadAheadConfig {
	return []ReadAheadConfig{
		{Bytes: 128 * 1024, Label: "128KB"},
		{Bytes: 256 * 1024, Label: "256KB"},
		{Bytes: 512 * 1024, Label: "512KB"},
		{Bytes: 1024 * 1024, Label: "1MB"},
		{Bytes: 32 * 1024 * 1024, Label: "32MB"},
	}
}

// updateMaxReadAhead updates the max_read_ahead value in the stargz config file
func updateMaxReadAhead(newValue int) error {
	// Read the config file
	file, err := os.Open(stargzConfigPath)
	if err != nil {
		return fmt.Errorf("failed to open config file: %w", err)
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)
	found := false

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Check if this is the max_read_ahead line
		if strings.HasPrefix(trimmed, "max_read_ahead") {
			lines = append(lines, fmt.Sprintf("max_read_ahead = %d", newValue))
			found = true
		} else {
			lines = append(lines, line)
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading config file: %w", err)
	}

	if !found {
		return fmt.Errorf("max_read_ahead field not found in config file")
	}

	// Write the updated config back
	output := strings.Join(lines, "\n")
	if err := os.WriteFile(stargzConfigPath, []byte(output), 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// getCurrentMaxReadAhead reads the current max_read_ahead value from config
func getCurrentMaxReadAhead() (int, error) {
	file, err := os.Open(stargzConfigPath)
	if err != nil {
		return 0, fmt.Errorf("failed to open config file: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "max_read_ahead") {
			parts := strings.Split(trimmed, "=")
			if len(parts) != 2 {
				return 0, fmt.Errorf("invalid max_read_ahead line format: %s", trimmed)
			}

			valueStr := strings.TrimSpace(parts[1])
			value, err := strconv.Atoi(valueStr)
			if err != nil {
				return 0, fmt.Errorf("failed to parse max_read_ahead value: %w", err)
			}

			return value, nil
		}
	}

	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("error reading config file: %w", err)
	}

	return 0, fmt.Errorf("max_read_ahead field not found in config file")
}

// RunLlama2LocalBenchmark runs the local benchmark varying max_read_ahead values
func RunLlama2LocalBenchmark(tracer *tracer.Tracer, numIterations int) error {
	fmt.Printf("\n========================================\n")
	fmt.Printf("STARTING LLAMA2 LOCAL BENCHMARK\n")
	fmt.Printf("Testing max_read_ahead optimization with %d iterations per configuration\n", numIterations)
	fmt.Printf("========================================\n\n")

	// Get the original max_read_ahead value to restore later
	originalValue, err := getCurrentMaxReadAhead()
	if err != nil {
		return fmt.Errorf("failed to read original max_read_ahead: %w", err)
	}
	fmt.Printf("Original max_read_ahead value: %d bytes\n", originalValue)

	// Ensure we restore the original value on exit
	defer func() {
		fmt.Printf("\nRestoring original max_read_ahead value: %d bytes\n", originalValue)
		if err := updateMaxReadAhead(originalValue); err != nil {
			fmt.Printf("WARNING: Failed to restore original max_read_ahead: %v\n", err)
		}
		if err := commands.Reset(); err != nil {
			fmt.Printf("WARNING: Failed to reset after restoring config: %v\n", err)
		}
	}()

	// Get all read-ahead configurations to test
	configs := GetReadAheadIncrements()

	logfile, err := os.Create("llama2-local.jsonl")
	if err != nil {
		return err
	}
	defer logfile.Close()

	// Run benchmark for each max_read_ahead value
	for _, config := range configs {
		fmt.Printf("\n========================================\n")
		fmt.Printf("Testing max_read_ahead = %s (%d bytes)\n", config.Label, config.Bytes)
		fmt.Printf("========================================\n\n")

		// Update the config file
		fmt.Printf("Updating config file...\n")
		if err := updateMaxReadAhead(config.Bytes); err != nil {
			return fmt.Errorf("failed to update max_read_ahead to %d: %w", config.Bytes, err)
		}

		// Reset to apply new config
		fmt.Printf("Resetting containerd to apply new config...\n")
		if err := commands.Reset(); err != nil {
			return fmt.Errorf("failed to reset after config update: %w", err)
		}

		// Verify the config was updated
		currentValue, err := getCurrentMaxReadAhead()
		if err != nil {
			return fmt.Errorf("failed to verify config update: %w", err)
		}
		fmt.Printf("Verified max_read_ahead = %d bytes\n\n", currentValue)

		// Run iterations for this configuration
		for iteration := 1; iteration <= numIterations; iteration++ {
			tracer.NewSession()

			fmt.Printf("--- Configuration: %s, Iteration %d/%d ---\n", config.Label, iteration, numIterations)

			// Run esgz-opt benchmark
			fmt.Printf("[1/1] Running ESGZ-OPT configuration...\n")
			timing, err := runLlama2ESGZOptLocal(tracer, config)
			if err != nil {
				return fmt.Errorf("benchmark failed for %s iteration %d: %w", config.Label, iteration, err)
			}

			fmt.Printf("[1/1] ESGZ-OPT complete: Pull=%v, Create=%v, Run=%v, Remove=%v\n",
				timing.Pull, timing.Create, timing.Run, timing.Remove)

			// Log the complete iteration timing to JSONL
			logIterationTiming(logfile, config, iteration, timing)

			fmt.Printf("[1/1] Cleaning up...\n")

			// Reset after each iteration
			if err := commands.Reset(); err != nil {
				return fmt.Errorf("failed to reset after iteration: %w", err)
			}

			fmt.Printf("--- Configuration: %s, Iteration %d/%d complete ---\n\n", config.Label, iteration, numIterations)
		}
	}

	fmt.Printf("========================================\n")
	fmt.Printf("LLAMA2 LOCAL BENCHMARK COMPLETE\n")
	fmt.Printf("========================================\n\n")

	return nil
}

// logIterationTiming logs the complete timing results for an iteration to JSONL
func logIterationTiming(write io.Writer, config ReadAheadConfig, iteration int, timing *reports.Timing) {
	attrs := map[string]string{
		"max_read_ahead":                  fmt.Sprintf("%d", config.Bytes),
		"max_read_ahead_label":            config.Label,
		"iteration":                       fmt.Sprintf("%d", iteration),
		"pull_s":                          fmt.Sprintf("%.2f", timing.Pull.Seconds()),
		"create_s":                        fmt.Sprintf("%.2f", timing.Create.Seconds()),
		"run_s":                           fmt.Sprintf("%.2f", timing.Run.Seconds()),
		"remove_s":                        fmt.Sprintf("%.2f", timing.Remove.Seconds()),
		"total_excluding_remove_s":        fmt.Sprintf("%.2f", (timing.Pull + timing.Create + timing.Run).Seconds()),
		"total_s":                         fmt.Sprintf("%.2f", (timing.Pull + timing.Create + timing.Run + timing.Remove).Seconds()),
		"pull_duration":                   timing.Pull.String(),
		"create_duration":                 timing.Create.String(),
		"run_duration":                    timing.Run.String(),
		"remove_duration":                 timing.Remove.String(),
		"total_duration_excluding_remove": (timing.Pull + timing.Create + timing.Run).String(),
		"total_duration":                  (timing.Pull + timing.Create + timing.Run + timing.Remove).String(),
	}

	b, err := json.Marshal(attrs)
	if err != nil {
		log.Fatal("failed to marshal iteration measurement")
	}
	b = append(b, byte('\n'))

	if _, err := write.Write(b); err != nil {
		log.Fatal("failed to write iteration measurement")
	}

}

// runLlama2ESGZOptLocal runs the esgz-opt benchmark with max_read_ahead tracking
func runLlama2ESGZOptLocal(tracer *tracer.Tracer, config ReadAheadConfig) (*reports.Timing, error) {
	return runLlama2WithReadAhead(tracer, llama2RunOptsLocal{
		Img:            llama2ImgName + ":esgz-opt",
		LazyPull:       true,
		Gpus:           true,
		MaxReadAhead:   config.Bytes,
		MaxReadAheadKB: config.Label,
	})
}

type llama2RunOptsLocal struct {
	Img            string
	LazyPull       bool
	Gpus           bool
	MaxReadAhead   int
	MaxReadAheadKB string
}

func runLlama2WithReadAhead(tracer *tracer.Tracer, opts llama2RunOptsLocal) (*reports.Timing, error) {
	lazyPullStr := ""
	if opts.LazyPull {
		lazyPullStr = " (lazy pull)"
	}

	// Pull Image
	fmt.Printf("  → Pulling image: %s%s\n", opts.Img, lazyPullStr)

	// Start trace with max_read_ahead in attributes
	pullAttrs := map[string]string{
		commands.CommandTypeAttr: "PullImage",
		"image":                  opts.Img,
		"lazyPull":               fmt.Sprint(opts.LazyPull),
		"max_read_ahead":         fmt.Sprintf("%d", opts.MaxReadAhead),
		"max_read_ahead_label":   opts.MaxReadAheadKB,
	}
	t := tracer.StartTrace(pullAttrs)
	t.ResetTrace()

	pullDur, err := commands.PullImage(tracer, opts.Img, opts.LazyPull)
	if err != nil {
		return nil, err
	}

	t.StopTrace()
	t.EndTrace(true)

	fmt.Printf("  ✓ Pull complete (%v)\n", pullDur)

	// Create Container
	fmt.Printf("  → Creating container with GPU\n")

	createAttrs := map[string]string{
		commands.CommandTypeAttr: "CreateContainer",
		"gpus":                   fmt.Sprint(opts.Gpus),
		"image":                  opts.Img,
		"max_read_ahead":         fmt.Sprintf("%d", opts.MaxReadAhead),
		"max_read_ahead_label":   opts.MaxReadAheadKB,
	}
	t = tracer.StartTrace(createAttrs)
	t.ResetTrace()

	cntId, createDur, err := commands.CreateContainer(tracer, commands.CreateContainerOpts{
		Image:    opts.Img,
		LazyPull: opts.LazyPull,
		Gpus:     opts.Gpus,
		Env:      []string{},
	})
	if err != nil {
		return nil, err
	}

	t.StopTrace()
	t.EndTrace(true)

	fmt.Printf("  ✓ Container created (%v)\n", createDur)

	// Start Container
	fmt.Printf("  → Starting container and waiting for LlamaEdge API server ready signal\n")

	runAttrs := map[string]string{
		commands.CommandTypeAttr: "StartContainer",
		"container_id":           cntId,
		"max_read_ahead":         fmt.Sprintf("%d", opts.MaxReadAhead),
		"max_read_ahead_label":   opts.MaxReadAheadKB,
	}
	t = tracer.StartTrace(runAttrs)
	t.ResetTrace()

	runDur, err := commands.StartContainer(tracer, cntId, waitForLlama2Start)
	if err != nil {
		return nil, err
	}

	t.StopTrace()
	t.EndTrace(true)

	fmt.Printf("  ✓ Container started and LlamaEdge API ready (%v)\n", runDur)

	// Remove Container
	fmt.Printf("  → Removing container\n")

	rmAttrs := map[string]string{
		commands.CommandTypeAttr: "RemoveContainer",
		"container_id":           cntId,
		"max_read_ahead":         fmt.Sprintf("%d", opts.MaxReadAhead),
		"max_read_ahead_label":   opts.MaxReadAheadKB,
	}
	t = tracer.StartTrace(rmAttrs)
	t.ResetTrace()

	rmDur, err := commands.RemoveContainer(tracer, cntId)
	if err != nil {
		return nil, err
	}

	t.StopTrace()
	t.EndTrace(true)

	fmt.Printf("  ✓ Container removed (%v)\n", rmDur)

	return &reports.Timing{
		Pull:   pullDur,
		Create: createDur,
		Run:    runDur,
		Remove: rmDur,
	}, nil
}
