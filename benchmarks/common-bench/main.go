package main

import (
	"common_bench/benchmarks"
	"common_bench/reports"
	"common_bench/tracer"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/google/uuid"
)

// stringArrayFlag implements flag.Value interface for string array flags
type stringArrayFlag []string

func (s *stringArrayFlag) String() string {
	return fmt.Sprintf("%v", *s)
}

func (s *stringArrayFlag) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func main() {
	// Define command-line flags
	var benchmarkTypes stringArrayFlag
	flag.Var(&benchmarkTypes, "benchmark", "Benchmark type to run (can be specified multiple times): mysql, llama2, llama2-local, bert, bert-chunk, bert-opt-comparison, llama32, llama32-opt-comparison, mistral, qwen, readeck, or all")
	iterations := flag.Int("iterations", 1, "Number of iterations to run")
	flag.Parse()

	// Default to mysql if no benchmarks specified
	if len(benchmarkTypes) == 0 {
		benchmarkTypes = []string{"mysql"}
	}

	t := tracer.NewTracer(uuid.NewString())

	f, err := os.Create("logs.jsonl")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	go t.LogTo(f)

	// Expand "all" to all available benchmarks
	var expandedBenchmarks []string
	for _, benchmarkType := range benchmarkTypes {
		if benchmarkType == "all" {
			expandedBenchmarks = append(expandedBenchmarks, "mysql", "llama2", "bert", "bert-chunk", "bert-opt-comparison", "llama32", "llama32-opt-comparison", "mistral", "qwen", "readeck")
		} else {
			expandedBenchmarks = append(expandedBenchmarks, benchmarkType)
		}
	}

	// Run each benchmark
	for i, benchmarkType := range expandedBenchmarks {
		if i > 0 {
			fmt.Print("\n\n")
		}

		switch benchmarkType {
		case "mysql":
			runMySQLBenchmark(t, *iterations)
		case "llama2":
			runLlama2Benchmark(t, *iterations)
		case "llama2-local":
			runLlama2LocalBenchmark(t, *iterations)
		case "bert":
			runBertBenchmark(t, *iterations)
		case "bert-chunk":
			runBertChunkSizeBenchmark(t, *iterations)
		case "bert-opt-comparison":
			runBertOptComparisonBenchmark(t, *iterations)
		case "llama32":
			runLlama32Benchmark(t, *iterations)
		case "llama32-opt-comparison":
			runLlama32OptComparisonBenchmark(t, *iterations)
		case "mistral":
			runMistralBenchmark(t, *iterations)
		case "qwen":
			runQwenBenchmark(t, *iterations)
		case "readeck":
			runReadeckBenchmark(t, *iterations)
		default:
			fmt.Fprintf(os.Stderr, "Unknown benchmark type: %s\n", benchmarkType)
			fmt.Fprintf(os.Stderr, "Valid options: mysql, llama2, llama2-local, bert, bert-chunk, bert-opt-comparison, llama32, llama32-opt-comparison, mistral, qwen, readeck, all\n")
			os.Exit(1)
		}
	}

	t.CloseTracer()
}

func runMySQLBenchmark(t *tracer.Tracer, iterations int) {
	report, err := benchmarks.RunMySqlBenchmark(t, iterations)
	if err != nil {
		log.Fatal(err)
	}

	reports.PrintReports(report, "MYSQL BENCHMARK")
}

func runLlama2Benchmark(t *tracer.Tracer, iterations int) {
	report, err := benchmarks.RunLlama2Benchmark(t, iterations)
	if err != nil {
		log.Fatal(err)
	}

	reports.PrintReports(report, "LLAMA2-7B-CUDA BENCHMARK")
}

func runLlama2LocalBenchmark(t *tracer.Tracer, iterations int) {
	err := benchmarks.RunLlama2LocalBenchmark(t, iterations)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("\n✓ Llama2 local benchmark complete. Results logged to logs.jsonl\n")
}

func runBertBenchmark(t *tracer.Tracer, iterations int) {
	report, err := benchmarks.RunBertBenchmark(t, iterations)
	if err != nil {
		log.Fatal(err)
	}

	reports.PrintReports(report, "BERT BENCHMARK")
}

func runLlama32Benchmark(t *tracer.Tracer, iterations int) {
	report, err := benchmarks.RunLlama32Benchmark(t, iterations)
	if err != nil {
		log.Fatal(err)
	}

	reports.PrintReports(report, "LLAMA-3.2-1B BENCHMARK")
}

func runReadeckBenchmark(t *tracer.Tracer, iterations int) {
	report, err := benchmarks.RunReadeckBenchmark(t, iterations)
	if err != nil {
		log.Fatal(err)
	}

	reports.PrintReports(report, "READECK BENCHMARK")
}

func runBertChunkSizeBenchmark(t *tracer.Tracer, iterations int) {
	report, err := benchmarks.RunBertChunkSizeBenchmark(t, iterations)
	if err != nil {
		log.Fatal(err)
	}

	reports.PrintChunkSizeReports(report, "BERT CHUNK SIZE BENCHMARK")
}

func runBertOptComparisonBenchmark(t *tracer.Tracer, iterations int) {
	report, err := benchmarks.RunBertOptComparisonBenchmark(t, iterations)
	if err != nil {
		log.Fatal(err)
	}

	reports.PrintOptimizationComparisonReports(report, "BERT OPTIMIZATION COMPARISON BENCHMARK")
}

func runLlama32OptComparisonBenchmark(t *tracer.Tracer, iterations int) {
	report, err := benchmarks.RunLlama32OptComparisonBenchmark(t, iterations)
	if err != nil {
		log.Fatal(err)
	}

	reports.PrintOptimizationComparisonReports(report, "LLAMA-3.2-1B OPTIMIZATION COMPARISON BENCHMARK")
}

func runMistralBenchmark(t *tracer.Tracer, iterations int) {
	report, err := benchmarks.RunMistralBenchmark(t, iterations)
	if err != nil {
		log.Fatal(err)
	}

	reports.PrintReports(report, "MISTRAL-7B-INSTRUCT BENCHMARK")
}

func runQwenBenchmark(t *tracer.Tracer, iterations int) {
	report, err := benchmarks.RunQwenBenchmark(t, iterations)
	if err != nil {
		log.Fatal(err)
	}

	reports.PrintReports(report, "QWEN2.5-3B-INSTRUCT BENCHMARK")
}
