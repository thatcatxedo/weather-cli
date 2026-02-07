package cli

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/thatcatxedo/weather-cli/internal/analysis"
	"github.com/thatcatxedo/weather-cli/internal/storage"
)

// NewShowCmd creates the show command
func NewShowCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	var days int
	var date string
	var locationName string
	var showNormals bool
	var showSpark bool

	cmd := &cobra.Command{
		Use:   "show [forecast|history]",
		Short: "Display weather data",
		Long:  "Shows forecast or historical weather data from the database.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mode := "forecast"
			if len(args) > 0 {
				mode = args[0]
			}

			// If location specified by name, look it up
			if locationName != "" {
				db, err := storage.NewDB(*dbPath)
				if err != nil {
					return fmt.Errorf("failed to open database: %w", err)
				}
				loc, err := db.GetLocationByName(locationName)
				db.Close()
				if err != nil {
					return fmt.Errorf("failed to get location: %w", err)
				}
				if loc == nil {
					return fmt.Errorf("location not found: %s", locationName)
				}
				return runShow(loc.Latitude, loc.Longitude, loc.Name, *dbPath, *fahrenheit, mode, days, date, showNormals, showSpark)
			}

			return runShow(*lat, *lon, *name, *dbPath, *fahrenheit, mode, days, date, showNormals, showSpark)
		},
	}

	cmd.Flags().IntVarP(&days, "days", "d", 16, "Number of days to show")
	cmd.Flags().StringVar(&date, "date", "", "Specific date (YYYY-MM-DD)")
	cmd.Flags().StringVarP(&locationName, "location", "l", "", "Location name to show")
	cmd.Flags().BoolVar(&showNormals, "normals", false, "Show departure from climate normals")
	cmd.Flags().BoolVar(&showSpark, "spark", false, "Show sparkline trend summary")

	return cmd
}

func runShow(lat, lon float64, name, dbPath string, fahrenheit bool, mode string, days int, date string, showNormals bool, showSpark bool) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	// If specific date requested
	if date != "" {
		return showDate(db, loc, date, fahrenheit)
	}

	switch mode {
	case "forecast":
		return showForecast(db, loc, days, fahrenheit, showNormals, showSpark)
	case "history":
		return showHistory(db, loc, days, fahrenheit, showNormals, showSpark)
	default:
		return fmt.Errorf("unknown mode: %s (use 'forecast' or 'history')", mode)
	}
}

func showForecast(db *storage.DB, loc *storage.Location, days int, fahrenheit bool, showNormals bool, showSpark bool) error {
	records, err := db.GetForecast(loc.ID, days)
	if err != nil {
		return err
	}

	if len(records) == 0 {
		color.Yellow("No forecast data. Run 'weather fetch' first.")
		return nil
	}

	printHeader(loc, "FORECAST", fahrenheit)

	if showNormals {
		normals := loadNormalsForRecords(db, loc.ID, records)
		printWeatherTableWithNormals(records, normals, fahrenheit)
	} else {
		printWeatherTable(records, fahrenheit)
	}

	if showSpark {
		printSparklines(records, fahrenheit)
	}

	return nil
}

func showHistory(db *storage.DB, loc *storage.Location, days int, fahrenheit bool, showNormals bool, showSpark bool) error {
	records, err := db.GetHistory(loc.ID, days)
	if err != nil {
		return err
	}

	if len(records) == 0 {
		color.Yellow("No historical data. Run 'weather fetch' first.")
		return nil
	}

	printHeader(loc, "HISTORY", fahrenheit)

	if showNormals {
		normals := loadNormalsForRecords(db, loc.ID, records)
		printWeatherTableWithNormals(records, normals, fahrenheit)
	} else {
		printWeatherTable(records, fahrenheit)
	}

	if showSpark {
		printSparklines(records, fahrenheit)
	}

	return nil
}

func showDate(db *storage.DB, loc *storage.Location, date string, fahrenheit bool) error {
	records, err := db.GetForDate(loc.ID, date)
	if err != nil {
		return err
	}

	if len(records) == 0 {
		color.Yellow("No data for %s", date)
		return nil
	}

	printHeader(loc, fmt.Sprintf("DATA FOR %s", date), fahrenheit)

	// Group by data type
	forecasts := []storage.DailyWeatherRecord{}
	actuals := []storage.DailyWeatherRecord{}

	for _, r := range records {
		if r.DataType == "forecast" {
			forecasts = append(forecasts, r)
		} else {
			actuals = append(actuals, r)
		}
	}

	if len(actuals) > 0 {
		color.Cyan("Actual:")
		printWeatherTable(actuals, fahrenheit)
		fmt.Println()
	}

	if len(forecasts) > 0 {
		color.Cyan("Forecasts (by fetch time):")
		for _, f := range forecasts {
			unit := "°C"
			high, low := f.TempHigh, f.TempLow
			if fahrenheit {
				unit = "°F"
				high, low = toF(high), toF(low)
			}
			fmt.Printf("  %s %-15s %4.0f / %4.0f %s  (fetched %s)\n",
				f.DataType, f.Provider, high, low, unit, f.FetchedAt.Format("Jan 2 15:04"))
		}
	}

	return nil
}

func printHeader(loc *storage.Location, title string, fahrenheit bool) {
	unit := "Celsius"
	if fahrenheit {
		unit = "Fahrenheit"
	}

	line := strings.Repeat("═", 80)
	color.Cyan(line)
	color.Cyan("  %s - %s (%s)", loc.Name, title, unit)
	color.Cyan(line)
	fmt.Println()
}

func printWeatherTable(records []storage.DailyWeatherRecord, fahrenheit bool) {
	unit := "°C"
	if fahrenheit {
		unit = "°F"
	}

	// Header
	headerFmt := color.New(color.FgHiWhite).SprintfFunc()
	fmt.Println(headerFmt("%-12s %-15s %7s %7s %8s %8s %6s",
		"Date", "Provider", "High", "Low", "Rain", "Snow", "Prob"))
	fmt.Println(strings.Repeat("─", 65))

	// Group by date for display
	currentDate := ""
	for _, r := range records {
		date, _ := time.Parse("2006-01-02", r.Date)
		dateStr := date.Format("Mon Jan 2")

		// Only show date on first row for that date
		displayDate := dateStr
		if r.Date == currentDate {
			displayDate = ""
		}
		currentDate = r.Date

		high, low := r.TempHigh, r.TempLow
		if fahrenheit {
			high, low = toF(high), toF(low)
		}

		// Color code based on snow
		rowColor := color.New(color.FgWhite)
		if r.SnowCM > 0 {
			rowColor = color.New(color.FgHiCyan)
		}

		// Format precipitation
		rainStr := "—"
		if r.RainMM > 0 {
			rainStr = fmt.Sprintf("%.1fmm", r.RainMM)
		}

		snowStr := "—"
		if r.SnowCM > 0 {
			snowStr = fmt.Sprintf("%.1fcm", r.SnowCM)
		}

		probStr := "—"
		if r.PrecipProbability > 0 {
			probStr = fmt.Sprintf("%d%%", r.PrecipProbability)
		}

		rowColor.Printf("%-12s %-15s %6.0f%s %6.0f%s %8s %8s %6s\n",
			displayDate, r.Provider, high, unit, low, unit, rainStr, snowStr, probStr)
	}
}

func printWeatherTableWithNormals(records []storage.DailyWeatherRecord, normals map[int]*storage.ClimateNormal, fahrenheit bool) {
	unit := "°C"
	if fahrenheit {
		unit = "°F"
	}

	hasNormals := len(normals) > 0

	// Header
	headerFmt := color.New(color.FgHiWhite).SprintfFunc()
	if hasNormals {
		fmt.Println(headerFmt("%-12s %-13s %7s %7s %8s %8s %6s  %s",
			"Date", "Provider", "High", "Low", "Rain", "Snow", "Prob", "vs Normal"))
		fmt.Println(strings.Repeat("─", 80))
	} else {
		fmt.Println(headerFmt("%-12s %-15s %7s %7s %8s %8s %6s",
			"Date", "Provider", "High", "Low", "Rain", "Snow", "Prob"))
		fmt.Println(strings.Repeat("─", 65))
	}

	currentDate := ""
	for _, r := range records {
		date, _ := time.Parse("2006-01-02", r.Date)
		dateStr := date.Format("Mon Jan 2")

		displayDate := dateStr
		if r.Date == currentDate {
			displayDate = ""
		}
		currentDate = r.Date

		high, low := r.TempHigh, r.TempLow
		if fahrenheit {
			high, low = toF(high), toF(low)
		}

		rowColor := color.New(color.FgWhite)
		if r.SnowCM > 0 {
			rowColor = color.New(color.FgHiCyan)
		}

		rainStr := "—"
		if r.RainMM > 0 {
			rainStr = fmt.Sprintf("%.1fmm", r.RainMM)
		}

		snowStr := "—"
		if r.SnowCM > 0 {
			snowStr = fmt.Sprintf("%.1fcm", r.SnowCM)
		}

		probStr := "—"
		if r.PrecipProbability > 0 {
			probStr = fmt.Sprintf("%d%%", r.PrecipProbability)
		}

		// Base row
		rowColor.Printf("%-12s %-13s %6.0f%s %6.0f%s %8s %8s %6s",
			displayDate, r.Provider, high, unit, low, unit, rainStr, snowStr, probStr)

		// Normals departure
		if hasNormals {
			doy := date.YearDay()
			if n, ok := normals[doy]; ok {
				nHigh, nLow := n.AvgHigh, n.AvgLow
				if fahrenheit {
					nHigh, nLow = toF(nHigh), toF(nLow)
				}
				highDep := high - nHigh
				lowDep := low - nLow

				depColor := color.New(color.FgWhite)
				if highDep > 5 || lowDep > 5 {
					depColor = color.New(color.FgRed) // warm anomaly
				} else if highDep < -5 || lowDep < -5 {
					depColor = color.New(color.FgHiBlue) // cold anomaly
				} else if highDep > -2 && highDep < 2 && lowDep > -2 && lowDep < 2 {
					depColor = color.New(color.FgGreen) // near normal
				}

				depColor.Printf("  H%+.0f L%+.0f", highDep, lowDep)
			}
		}
		fmt.Println()
	}
}

// loadNormalsForRecords loads climate normals for the days covered by the records
func loadNormalsForRecords(db *storage.DB, locationID int64, records []storage.DailyWeatherRecord) map[int]*storage.ClimateNormal {
	if len(records) == 0 {
		return nil
	}

	// Find DOY range
	minDOY, maxDOY := 366, 1
	for _, r := range records {
		date, err := time.Parse("2006-01-02", r.Date)
		if err != nil {
			continue
		}
		doy := date.YearDay()
		if doy < minDOY {
			minDOY = doy
		}
		if doy > maxDOY {
			maxDOY = doy
		}
	}

	normals, err := db.GetNormalsRange(locationID, minDOY, maxDOY)
	if err != nil && err != sql.ErrNoRows {
		return nil
	}

	return normals
}

func printSparklines(records []storage.DailyWeatherRecord, fahrenheit bool) {
	sparks := analysis.ComputeSparklines(records, fahrenheit)
	if len(sparks) > 0 {
		fmt.Println()
		for _, s := range sparks {
			fmt.Println(s.Label)
		}
	}
}

func toF(c float64) float64 {
	return c*9/5 + 32
}
