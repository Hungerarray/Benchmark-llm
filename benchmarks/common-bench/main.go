package main

import (
	"common_bench/benchmarks"
	"common_bench/reports"
	"common_bench/tracer"
	"log"
	"os"

	"github.com/google/uuid"
)

type Config struct {
}

func main() {
	t := tracer.NewTracer(uuid.NewString())

	f, err := os.Create("logs.jsonl")
	if err != nil {
		log.Fatal(err)
	}

	t.LogTo(f)

	report, err := benchmarks.RunMySqlBenchmark(t, 3)
	if err != nil {
		log.Fatal(err)
	}

	reports.PrintReports(report, "MYSQL BENCHMARK")

	t.CloseTracer()
}
