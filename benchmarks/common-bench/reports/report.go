package reports

import (
	"common_bench/commands"
	"fmt"
	"os"
	"time"

	"github.com/olekukonko/tablewriter"
)

type Timing struct {
	Pull        time.Duration
	Create      time.Duration
	Run         time.Duration
	Remove      time.Duration
	StargzStats *commands.AggregateStats // nil for base images, populated for esgz images
}

type TimingReport struct {
	BaseTiming    []Timing
	ESGZTiming    []Timing
	ESGZOptTiming []Timing
}

type ChunkSizeTiming struct {
	ChunkSize   int64
	Label       string
	Timing      Timing
}

type ChunkSizeTimingReport struct {
	ESGZTimings    []ChunkSizeTiming
	ESGZOptTimings []ChunkSizeTiming
}

type OptimizationComparisonReport struct {
	ESGZOptTiming    []Timing
	ESGZOptExtTiming []Timing
}

func PrintReports(t *TimingReport, title string) {

	fmt.Println()
	fmt.Println(title)
	fmt.Println("==============================================================================================================")

	fmt.Println("\nBase Timings:")
	generateAvgReport(t.BaseTiming)

	fmt.Println("\nESGZ Timings:")
	generateAvgReport(t.ESGZTiming)
	generateStargzReport(t.ESGZTiming)

	fmt.Println("\nESGZOpt Timings:")
	generateAvgReport(t.ESGZOptTiming)
	generateStargzReport(t.ESGZOptTiming)

	fmt.Println("==============================================================================================================")

}

func generateAvgReport(timings []Timing) {
	if len(timings) == 0 {
		fmt.Println("No data available.")
		return
	}

	var total Timing
	for _, timing := range timings {
		total.Pull += timing.Pull
		total.Create += timing.Create
		total.Run += timing.Run
		total.Remove += timing.Remove
	}

	count := time.Duration(len(timings))
	avg := Timing{
		Pull:   total.Pull / count,
		Create: total.Create / count,
		Run:    total.Run / count,
		Remove: total.Remove / count,
	}

	table := tablewriter.NewWriter(os.Stdout)
	table.Header("Index", "Pull", "Create", "Run", "Remove")

	// Add data rows
	for i, timing := range timings {
		table.Append(
			fmt.Sprintf("%d", i+1),
			timing.Pull.String(),
			timing.Create.String(),
			timing.Run.String(),
			timing.Remove.String(),
		)
	}

	// Add average row with visual separation
	table.Append("", "", "", "", "")
	table.Append(
		"Average",
		avg.Pull.String(),
		avg.Create.String(),
		avg.Run.String(),
		avg.Remove.String(),
	)

	table.Render()
}

func generateStargzReport(timings []Timing) {
	if len(timings) == 0 {
		return
	}

	// Check if any timing has stargz stats
	hasStats := false
	for _, t := range timings {
		if t.StargzStats != nil && t.StargzStats.LayerCount > 0 {
			hasStats = true
			break
		}
	}

	if !hasStats {
		fmt.Println("\nStargz Statistics: Not available")
		return
	}

	fmt.Println("\nStargz Statistics:")
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("Index", "Layers", "Total Size (MB)", "Fetched Size (MB)", "Fetched %", "Savings (MB)")

	var totalSize, totalFetched int64
	var avgPercent float64

	for i, timing := range timings {
		if timing.StargzStats != nil && timing.StargzStats.LayerCount > 0 {
			stats := timing.StargzStats
			totalSize += stats.TotalSize
			totalFetched += stats.TotalFetchedSize
			avgPercent += stats.TotalFetchedPercent

			table.Append(
				fmt.Sprintf("%d", i+1),
				fmt.Sprintf("%d", stats.LayerCount),
				fmt.Sprintf("%.2f", float64(stats.TotalSize)/1024/1024),
				fmt.Sprintf("%.2f", float64(stats.TotalFetchedSize)/1024/1024),
				fmt.Sprintf("%.2f", stats.TotalFetchedPercent),
				fmt.Sprintf("%.2f", float64(stats.TotalSize-stats.TotalFetchedSize)/1024/1024),
			)
		}
	}

	// Add average row
	count := len(timings)
	if count > 0 {
		table.Append("", "", "", "", "", "")
		table.Append(
			"Average",
			"-",
			fmt.Sprintf("%.2f", float64(totalSize)/float64(count)/1024/1024),
			fmt.Sprintf("%.2f", float64(totalFetched)/float64(count)/1024/1024),
			fmt.Sprintf("%.2f", avgPercent/float64(count)),
			fmt.Sprintf("%.2f", float64(totalSize-totalFetched)/float64(count)/1024/1024),
		)
	}

	table.Render()
}

func PrintChunkSizeReports(report *ChunkSizeTimingReport, title string) {
	if report == nil || (len(report.ESGZTimings) == 0 && len(report.ESGZOptTimings) == 0) {
		fmt.Println("No benchmark data available.")
		return
	}

	fmt.Println()
	fmt.Println(title)
	fmt.Println("==============================================================================================================")

	// Print ESGZ results
	if len(report.ESGZTimings) > 0 {
		fmt.Println("\nESGZ Timing Comparison Across Chunk Sizes:")
		printChunkSizeTimingTable(report.ESGZTimings)

		fmt.Println("\nESGZ Stargz Statistics Across Chunk Sizes:")
		printChunkSizeStargzTable(report.ESGZTimings)
	}

	// Print ESGZOpt results
	if len(report.ESGZOptTimings) > 0 {
		fmt.Println("\nESGZ-OPT Timing Comparison Across Chunk Sizes:")
		printChunkSizeTimingTable(report.ESGZOptTimings)

		fmt.Println("\nESGZ-OPT Stargz Statistics Across Chunk Sizes:")
		printChunkSizeStargzTable(report.ESGZOptTimings)
	}

	// Find and display best performing configurations
	if len(report.ESGZTimings) > 0 {
		bestIdx := 0
		bestTotal := report.ESGZTimings[0].Timing.Pull + report.ESGZTimings[0].Timing.Create + report.ESGZTimings[0].Timing.Run

		for i, chunkTiming := range report.ESGZTimings {
			total := chunkTiming.Timing.Pull + chunkTiming.Timing.Create + chunkTiming.Timing.Run
			if total < bestTotal {
				bestTotal = total
				bestIdx = i
			}
		}

		fmt.Printf("\nBest ESGZ chunk_size: %s (Total time: %s)\n",
			report.ESGZTimings[bestIdx].Label, bestTotal.String())
	}

	if len(report.ESGZOptTimings) > 0 {
		bestIdx := 0
		bestTotal := report.ESGZOptTimings[0].Timing.Pull + report.ESGZOptTimings[0].Timing.Create + report.ESGZOptTimings[0].Timing.Run

		for i, chunkTiming := range report.ESGZOptTimings {
			total := chunkTiming.Timing.Pull + chunkTiming.Timing.Create + chunkTiming.Timing.Run
			if total < bestTotal {
				bestTotal = total
				bestIdx = i
			}
		}

		fmt.Printf("Best ESGZ-OPT chunk_size: %s (Total time: %s)\n",
			report.ESGZOptTimings[bestIdx].Label, bestTotal.String())
	}

	fmt.Println("==============================================================================================================")
}

func printChunkSizeTimingTable(timings []ChunkSizeTiming) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("Chunk Size", "Pull", "Create", "Run", "Remove", "Total")

	for _, chunkTiming := range timings {
		total := chunkTiming.Timing.Pull + chunkTiming.Timing.Create + chunkTiming.Timing.Run
		table.Append(
			chunkTiming.Label,
			chunkTiming.Timing.Pull.String(),
			chunkTiming.Timing.Create.String(),
			chunkTiming.Timing.Run.String(),
			chunkTiming.Timing.Remove.String(),
			total.String(),
		)
	}

	table.Render()
}

func printChunkSizeStargzTable(timings []ChunkSizeTiming) {
	table := tablewriter.NewWriter(os.Stdout)
	table.Header("Chunk Size", "Layers", "Total Size (MB)", "Fetched Size (MB)", "Fetched %", "Savings (MB)")

	for _, chunkTiming := range timings {
		if chunkTiming.Timing.StargzStats != nil && chunkTiming.Timing.StargzStats.LayerCount > 0 {
			stats := chunkTiming.Timing.StargzStats
			table.Append(
				chunkTiming.Label,
				fmt.Sprintf("%d", stats.LayerCount),
				fmt.Sprintf("%.2f", float64(stats.TotalSize)/1024/1024),
				fmt.Sprintf("%.2f", float64(stats.TotalFetchedSize)/1024/1024),
				fmt.Sprintf("%.2f%%", stats.TotalFetchedPercent),
				fmt.Sprintf("%.2f", float64(stats.TotalSize-stats.TotalFetchedSize)/1024/1024),
			)
		} else {
			table.Append(chunkTiming.Label, "N/A", "N/A", "N/A", "N/A", "N/A")
		}
	}

	table.Render()
}

func PrintOptimizationComparisonReports(report *OptimizationComparisonReport, title string) {
	if report == nil {
		fmt.Println("No benchmark data available.")
		return
	}

	fmt.Println()
	fmt.Println(title)
	fmt.Println("==============================================================================================================")

	// Print ESGZ-OPT results
	if len(report.ESGZOptTiming) > 0 {
		fmt.Println("\nESGZ-OPT Timings:")
		generateAvgReport(report.ESGZOptTiming)
		generateStargzReport(report.ESGZOptTiming)
	}

	// Print ESGZ-OPT-EXT results
	if len(report.ESGZOptExtTiming) > 0 {
		fmt.Println("\nESGZ-OPT-EXT Timings:")
		generateAvgReport(report.ESGZOptExtTiming)
		generateStargzReport(report.ESGZOptExtTiming)
	}

	// Print comparison summary
	if len(report.ESGZOptTiming) > 0 && len(report.ESGZOptExtTiming) > 0 {
		fmt.Println("\n========================================")
		fmt.Println("COMPARISON SUMMARY (ESGZ-OPT vs ESGZ-OPT-EXT)")
		fmt.Println("========================================")

		// Calculate averages
		var optTotal, optExtTotal Timing
		for _, t := range report.ESGZOptTiming {
			optTotal.Pull += t.Pull
			optTotal.Create += t.Create
			optTotal.Run += t.Run
			optTotal.Remove += t.Remove
		}
		for _, t := range report.ESGZOptExtTiming {
			optExtTotal.Pull += t.Pull
			optExtTotal.Create += t.Create
			optExtTotal.Run += t.Run
			optExtTotal.Remove += t.Remove
		}

		optCount := time.Duration(len(report.ESGZOptTiming))
		optExtCount := time.Duration(len(report.ESGZOptExtTiming))

		optAvg := Timing{
			Pull:   optTotal.Pull / optCount,
			Create: optTotal.Create / optCount,
			Run:    optTotal.Run / optCount,
			Remove: optTotal.Remove / optCount,
		}
		optExtAvg := Timing{
			Pull:   optExtTotal.Pull / optExtCount,
			Create: optExtTotal.Create / optExtCount,
			Run:    optExtTotal.Run / optExtCount,
			Remove: optExtTotal.Remove / optExtCount,
		}

		// Calculate improvements
		pullImprovement := float64(optAvg.Pull-optExtAvg.Pull) / float64(optAvg.Pull) * 100
		createImprovement := float64(optAvg.Create-optExtAvg.Create) / float64(optAvg.Create) * 100
		runImprovement := float64(optAvg.Run-optExtAvg.Run) / float64(optAvg.Run) * 100
		totalOptTime := optAvg.Pull + optAvg.Create + optAvg.Run
		totalOptExtTime := optExtAvg.Pull + optExtAvg.Create + optExtAvg.Run
		totalImprovement := float64(totalOptTime-totalOptExtTime) / float64(totalOptTime) * 100

		table := tablewriter.NewWriter(os.Stdout)
		table.Header("Metric", "ESGZ-OPT", "ESGZ-OPT-EXT", "Improvement")

		table.Append("Pull", optAvg.Pull.String(), optExtAvg.Pull.String(), fmt.Sprintf("%.2f%%", pullImprovement))
		table.Append("Create", optAvg.Create.String(), optExtAvg.Create.String(), fmt.Sprintf("%.2f%%", createImprovement))
		table.Append("Run", optAvg.Run.String(), optExtAvg.Run.String(), fmt.Sprintf("%.2f%%", runImprovement))
		table.Append("Total (Pull+Create+Run)", totalOptTime.String(), totalOptExtTime.String(), fmt.Sprintf("%.2f%%", totalImprovement))

		table.Render()

		// Bytes fetched comparison
		if len(report.ESGZOptTiming) > 0 && len(report.ESGZOptExtTiming) > 0 {
			var optFetched, optExtFetched int64
			var optTotal, optExtTotal int64
			optCount := 0
			optExtCount := 0

			for _, t := range report.ESGZOptTiming {
				if t.StargzStats != nil {
					optFetched += t.StargzStats.TotalFetchedSize
					optTotal += t.StargzStats.TotalSize
					optCount++
				}
			}

			for _, t := range report.ESGZOptExtTiming {
				if t.StargzStats != nil {
					optExtFetched += t.StargzStats.TotalFetchedSize
					optExtTotal += t.StargzStats.TotalSize
					optExtCount++
				}
			}

			if optCount > 0 && optExtCount > 0 {
				optAvgFetched := float64(optFetched) / float64(optCount) / 1024 / 1024
				optExtAvgFetched := float64(optExtFetched) / float64(optExtCount) / 1024 / 1024
				optAvgTotal := float64(optTotal) / float64(optCount) / 1024 / 1024
				optExtAvgTotal := float64(optExtTotal) / float64(optExtCount) / 1024 / 1024
				bytesImprovement := (optAvgFetched - optExtAvgFetched) / optAvgFetched * 100

				fmt.Println("\nBytes Fetched Comparison:")
				bytesTable := tablewriter.NewWriter(os.Stdout)
				bytesTable.Header("Metric", "ESGZ-OPT", "ESGZ-OPT-EXT", "Improvement")
				bytesTable.Append("Total Size (MB)", fmt.Sprintf("%.2f", optAvgTotal), fmt.Sprintf("%.2f", optExtAvgTotal), "-")
				bytesTable.Append("Fetched (MB)", fmt.Sprintf("%.2f", optAvgFetched), fmt.Sprintf("%.2f", optExtAvgFetched), fmt.Sprintf("%.2f%%", bytesImprovement))
				bytesTable.Append("Fetched %%", fmt.Sprintf("%.2f%%", optAvgFetched/optAvgTotal*100), fmt.Sprintf("%.2f%%", optExtAvgFetched/optExtAvgTotal*100), "-")
				bytesTable.Render()
			}
		}
	}

	fmt.Println("==============================================================================================================")
}
