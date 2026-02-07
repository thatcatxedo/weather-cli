package cli

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/thatcatxedo/weather-cli/internal/storage"
)

// NewCompareCmd creates the compare command
func NewCompareCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	var days int
	var detail bool

	cmd := &cobra.Command{
		Use:   "compare",
		Short: "Compare forecast vs actual weather",
		Long:  "Compares forecasted weather against actual observations to measure accuracy.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCompare(*lat, *lon, *name, *dbPath, *fahrenheit, days, detail)
		},
	}

	cmd.Flags().IntVarP(&days, "days", "d", 7, "Number of days to compare")
	cmd.Flags().BoolVar(&detail, "detail", false, "Show detailed comparison")

	return cmd
}

func runCompare(lat, lon float64, name, dbPath string, fahrenheit bool, days int, detail bool) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	data, err := db.GetComparisonData(loc.ID, days)
	if err != nil {
		return err
	}

	if len(data) == 0 {
		color.Yellow("No comparison data available. Run 'weather fetch' to collect data over time.")
		return nil
	}

	unit := "°C"
	if fahrenheit {
		unit = "°F"
	}

	// Print header
	line := strings.Repeat("═", 70)
	color.Cyan(line)
	color.Cyan("  Forecast vs Actual Comparison - %s", loc.Name)
	color.Cyan(line)
	fmt.Println()

	// Sort dates
	dates := make([]string, 0, len(data))
	for date := range data {
		dates = append(dates, date)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))

	// Temperature comparison
	color.Yellow("Temperature Accuracy (High)")
	fmt.Println(strings.Repeat("─", 70))
	headerFmt := color.New(color.FgHiWhite).SprintfFunc()
	fmt.Println(headerFmt("%-12s %-15s %10s %10s %10s",
		"Date", "Provider", "Forecast", "Actual", "Diff"))
	fmt.Println(strings.Repeat("─", 70))

	var tempDiffs []float64

	for _, date := range dates {
		dayData := data[date]
		actuals := dayData["actual"]
		forecasts := dayData["forecast"]

		if len(actuals) == 0 {
			continue
		}

		// Get the actual value (prefer openmeteo for ground truth)
		var actual *storage.DailyWeatherRecord
		for i := range actuals {
			if actuals[i].Provider == "openmeteo" {
				actual = &actuals[i]
				break
			}
		}
		if actual == nil && len(actuals) > 0 {
			actual = &actuals[0]
		}

		dateObj, _ := time.Parse("2006-01-02", date)
		dateStr := dateObj.Format("Mon Jan 2")

		// Compare each provider's forecast
		for _, forecast := range forecasts {
			forecastHigh := forecast.TempHigh
			actualHigh := actual.TempHigh
			diff := forecastHigh - actualHigh

			if fahrenheit {
				forecastHigh = toF(forecastHigh)
				actualHigh = toF(actualHigh)
				diff = toF(forecast.TempHigh) - toF(actual.TempHigh)
			}

			tempDiffs = append(tempDiffs, diff)

			// Color code the diff
			diffColor := color.New(color.FgWhite)
			diffStr := fmt.Sprintf("%+.0f%s", diff, unit)
			if diff > 3 || diff < -3 {
				diffColor = color.New(color.FgRed)
			} else if diff > -2 && diff < 2 {
				diffColor = color.New(color.FgGreen)
			}

			fmt.Printf("%-12s %-15s %9.0f%s %9.0f%s ",
				dateStr, forecast.Provider, forecastHigh, unit, actualHigh, unit)
			diffColor.Printf("%10s\n", diffStr)

			dateStr = "" // Only show date on first row
		}
	}

	// Snow comparison
	fmt.Println()
	color.Yellow("Snow Accuracy")
	fmt.Println(strings.Repeat("─", 70))
	fmt.Println(headerFmt("%-12s %-15s %10s %10s %10s",
		"Date", "Provider", "Forecast", "Actual", "Diff"))
	fmt.Println(strings.Repeat("─", 70))

	hasSnowData := false
	for _, date := range dates {
		dayData := data[date]
		actuals := dayData["actual"]
		forecasts := dayData["forecast"]

		if len(actuals) == 0 {
			continue
		}

		var actual *storage.DailyWeatherRecord
		for i := range actuals {
			if actuals[i].Provider == "openmeteo" {
				actual = &actuals[i]
				break
			}
		}
		if actual == nil && len(actuals) > 0 {
			actual = &actuals[0]
		}

		// Skip if no snow
		if actual.SnowCM == 0 {
			hasSnowForecasts := false
			for _, f := range forecasts {
				if f.SnowCM > 0 {
					hasSnowForecasts = true
					break
				}
			}
			if !hasSnowForecasts {
				continue
			}
		}

		hasSnowData = true
		dateObj, _ := time.Parse("2006-01-02", date)
		dateStr := dateObj.Format("Mon Jan 2")

		for _, forecast := range forecasts {
			diff := forecast.SnowCM - actual.SnowCM

			diffColor := color.New(color.FgWhite)
			diffStr := fmt.Sprintf("%+.1fcm", diff)
			if diff > 2 || diff < -2 {
				diffColor = color.New(color.FgRed)
			} else if diff > -1 && diff < 1 {
				diffColor = color.New(color.FgGreen)
			}

			fmt.Printf("%-12s %-15s %9.1fcm %9.1fcm ",
				dateStr, forecast.Provider, forecast.SnowCM, actual.SnowCM)
			diffColor.Printf("%10s\n", diffStr)

			dateStr = ""
		}
	}

	if !hasSnowData {
		color.HiBlack("  No snow data in comparison period")
	}

	// Summary stats
	fmt.Println()
	fmt.Println(strings.Repeat("═", 70))
	color.Cyan("  Summary")
	fmt.Println(strings.Repeat("═", 70))

	if len(tempDiffs) > 0 {
		var sumAbs, sum float64
		for _, d := range tempDiffs {
			if d < 0 {
				sumAbs += -d
			} else {
				sumAbs += d
			}
			sum += d
		}
		mae := sumAbs / float64(len(tempDiffs))
		bias := sum / float64(len(tempDiffs))

		fmt.Printf("  Temperature MAE:  %.1f%s (mean absolute error)\n", mae, unit)
		fmt.Printf("  Temperature Bias: %+.1f%s (positive = forecast too high)\n", bias, unit)
	}

	return nil
}
