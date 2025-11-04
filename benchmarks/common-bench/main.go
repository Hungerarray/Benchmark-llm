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

func main() {
	// Define command-line flags
	benchmarkType := flag.String("benchmark", "mysql", "Benchmark type to run: mysql, llama2, llama2-local, bert, llama32, or all")
	iterations := flag.Int("iterations", 1, "Number of iterations to run (for llama2-local, iterations per config)")
	flag.Parse()

	t := tracer.NewTracer(uuid.NewString())

	f, err := os.Create("logs.jsonl")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	go t.LogTo(f)

	switch *benchmarkType {
	case "mysql":
		runMySQLBenchmark(t, *iterations)
	case "llama2":
		runLlama2Benchmark(t, *iterations)
	case "llama2-local":
		runLlama2LocalBenchmark(t, *iterations)
	case "bert":
		runBertBenchmark(t, *iterations)
	case "llama32":
		runLlama32Benchmark(t, *iterations)
	case "all":
		runMySQLBenchmark(t, *iterations)
		fmt.Print("\n\n")
		runLlama2Benchmark(t, *iterations)
		fmt.Print("\n\n")
		runBertBenchmark(t, *iterations)
		fmt.Print("\n\n")
		runLlama32Benchmark(t, *iterations)
	default:
		fmt.Fprintf(os.Stderr, "Unknown benchmark type: %s\n", *benchmarkType)
		fmt.Fprintf(os.Stderr, "Valid options: mysql, llama2, llama2-local, bert, llama32, all\n")
		os.Exit(1)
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
