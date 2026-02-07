package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/thatcatxedo/weather-cli/internal/analysis"
	"github.com/thatcatxedo/weather-cli/internal/storage"
)

// NewNormalsCmd creates the normals command
func NewNormalsCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "normals",
		Short: "Compute and view climate normals",
		Long:  "Compute daily climate normals from archived historical data, and view them.",
	}

	cmd.AddCommand(newNormalsComputeCmd(lat, lon, name, dbPath))
	cmd.AddCommand(newNormalsShowCmd(lat, lon, name, dbPath, fahrenheit))

	return cmd
}

func newNormalsComputeCmd(lat, lon *float64, name, dbPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "compute",
		Short: "Compute normals from stored historical data",
		Long: `Process all archived historical data to compute daily climate normals.
Uses a centered 15-day rolling window (±7 days) per day-of-year.

Run 'weather history fetch' to build up historical data first.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runNormalsCompute(*lat, *lon, *name, *dbPath)
		},
	}
}

func newNormalsShowCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	var month, date string

	cmd := &cobra.Command{
		Use:   "show",
		Short: "Display climate normals",
		Long: `Show climate normals for a specific date or month.

Examples:
  weather normals show --date 2024-12-25
  weather normals show --month march
  weather normals show --month 3`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runNormalsShow(*lat, *lon, *name, *dbPath, *fahrenheit, date, month)
		},
	}

	cmd.Flags().StringVar(&date, "date", "", "Specific date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&month, "month", "", "Month name (e.g., january) or number (e.g., 1)")

	return cmd
}

func runNormalsCompute(lat, lon float64, name, dbPath string) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	color.Cyan("Computing climate normals for %s...", name)

	records, err := db.GetAllHistoryForNormals(loc.ID)
	if err != nil {
		return fmt.Errorf("failed to get historical data: %w", err)
	}

	if len(records) == 0 {
		color.Yellow("No historical data found. Run 'weather history fetch' first.")
		return nil
	}

	// Figure out the date range
	firstDate := records[0].Date
	lastDate := records[len(records)-1].Date
	fmt.Printf("  Data range: %s to %s (%d records)\n", firstDate, lastDate, len(records))

	normals := analysis.ComputeNormals(loc.ID, records)

	if err := db.SaveNormals(normals); err != nil {
		return fmt.Errorf("failed to save normals: %w", err)
	}

	fmt.Println()
	color.Green("Computed and saved %d daily normals", len(normals))

	// Show sample years info
	if len(normals) > 0 {
		fmt.Printf("  Based on %d year(s) of data\n", normals[0].SampleYears)
	}

	return nil
}

func runNormalsShow(lat, lon float64, name, dbPath string, fahrenheit bool, date, month string) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	if date != "" {
		return showNormalsForDate(db, loc, date, fahrenheit)
	}

	if month != "" {
		return showNormalsForMonth(db, loc, month, fahrenheit)
	}

	// Default: show current month
	return showNormalsForMonth(db, loc, time.Now().Format("1"), fahrenheit)
}

func showNormalsForDate(db *storage.DB, loc *storage.Location, dateStr string, fahrenheit bool) error {
	date, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return fmt.Errorf("invalid date (use YYYY-MM-DD): %w", err)
	}

	doy := date.YearDay()
	normal, err := db.GetNormal(loc.ID, doy)
	if err != nil {
		color.Yellow("No normals computed. Run 'weather normals compute' first.")
		return nil
	}

	unit := "°C"
	tempFn := func(c float64) float64 { return c }
	if fahrenheit {
		unit = "°F"
		tempFn = toF
	}

	line := strings.Repeat("═", 55)
	color.Cyan(line)
	color.Cyan("  %s — Climate Normal for %s", loc.Name, date.Format("Jan 2"))
	color.Cyan("  Based on %d year(s) of data", normal.SampleYears)
	color.Cyan(line)
	fmt.Println()

	fmt.Printf("  Normal High:     %6.0f%s\n", tempFn(normal.AvgHigh), unit)
	fmt.Printf("  Normal Low:      %6.0f%s\n", tempFn(normal.AvgLow), unit)
	fmt.Printf("  Avg Precip:      %6.1f mm\n", normal.AvgPrecipMM)
	fmt.Printf("  Avg Snow:        %6.1f cm\n", normal.AvgSnowCM)
	fmt.Println()
	fmt.Printf("  Record High:     %6.0f%s  (%d)\n", tempFn(normal.RecordHigh), unit, normal.RecordHighYear)
	fmt.Printf("  Record Low:      %6.0f%s  (%d)\n", tempFn(normal.RecordLow), unit, normal.RecordLowYear)
	fmt.Println()

	return nil
}

func showNormalsForMonth(db *storage.DB, loc *storage.Location, monthStr string, fahrenheit bool) error {
	m := parseMonth(monthStr)
	if m == 0 {
		return fmt.Errorf("invalid month: %s (use name like 'january' or number like '1')", monthStr)
	}

	// Get day-of-year range for the month
	year := time.Now().Year()
	firstDay := time.Date(year, m, 1, 0, 0, 0, 0, time.UTC)
	lastDay := firstDay.AddDate(0, 1, -1)
	startDOY := firstDay.YearDay()
	endDOY := lastDay.YearDay()

	normals, err := db.GetNormalsRange(loc.ID, startDOY, endDOY)
	if err != nil {
		return fmt.Errorf("failed to get normals: %w", err)
	}

	if len(normals) == 0 {
		color.Yellow("No normals computed. Run 'weather normals compute' first.")
		return nil
	}

	unit := "°C"
	tempFn := func(c float64) float64 { return c }
	if fahrenheit {
		unit = "°F"
		tempFn = toF
	}

	line := strings.Repeat("═", 70)
	color.Cyan(line)
	color.Cyan("  %s — Climate Normals for %s", loc.Name, m.String())
	color.Cyan(line)
	fmt.Println()

	headerFmt := color.New(color.FgHiWhite).SprintfFunc()
	fmt.Println(headerFmt("  %-8s %8s %8s %8s %8s %8s %8s",
		"Date", "NrmHigh", "NrmLow", "AvgSnow", "RecHigh", "RecLow", "Years"))
	fmt.Println("  " + strings.Repeat("─", 66))

	// Iterate through each day of the month
	for d := firstDay; !d.After(lastDay); d = d.AddDate(0, 0, 1) {
		doy := d.YearDay()
		n, ok := normals[doy]
		if !ok {
			continue
		}

		snowStr := "—"
		if n.AvgSnowCM > 0.05 {
			snowStr = fmt.Sprintf("%.1fcm", n.AvgSnowCM)
		}

		fmt.Printf("  %-8s %7.0f%s %7.0f%s %8s %7.0f%s %7.0f%s %5d\n",
			d.Format("Jan 2"),
			tempFn(n.AvgHigh), unit,
			tempFn(n.AvgLow), unit,
			snowStr,
			tempFn(n.RecordHigh), unit,
			tempFn(n.RecordLow), unit,
			n.SampleYears,
		)
	}
	fmt.Println()

	return nil
}

// parseMonth converts month name or number to time.Month
func parseMonth(s string) time.Month {
	// Try as number first
	var num int
	if _, err := fmt.Sscanf(s, "%d", &num); err == nil && num >= 1 && num <= 12 {
		return time.Month(num)
	}

	// Try as name
	months := map[string]time.Month{
		"january": time.January, "jan": time.January,
		"february": time.February, "feb": time.February,
		"march": time.March, "mar": time.March,
		"april": time.April, "apr": time.April,
		"may": time.May,
		"june": time.June, "jun": time.June,
		"july": time.July, "jul": time.July,
		"august": time.August, "aug": time.August,
		"september": time.September, "sep": time.September,
		"october": time.October, "oct": time.October,
		"november": time.November, "nov": time.November,
		"december": time.December, "dec": time.December,
	}

	if m, ok := months[strings.ToLower(s)]; ok {
		return m
	}
	return 0
}
