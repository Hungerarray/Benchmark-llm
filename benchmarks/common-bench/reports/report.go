package reports

import (
	"fmt"
	"os"
	"time"

	"github.com/olekukonko/tablewriter"
)

type Timing struct {
	Pull   time.Duration
	Create time.Duration
	Run    time.Duration
	Remove time.Duration
}

type TimingReport struct {
	BaseTiming    []Timing
	ESGZTiming    []Timing
	ESGZOptTiming []Timing
}

func PrintReports(t *TimingReport, title string) {

	fmt.Println()
	fmt.Println(title)
	fmt.Println("==============================================================================================================")

	fmt.Println("\nBase Timings:")
	generateAvgReport(t.BaseTiming)

	fmt.Println("\nESGZ Timings:")
	generateAvgReport(t.ESGZTiming)

	fmt.Println("\nESGZOpt Timings:")
	generateAvgReport(t.ESGZOptTiming)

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
