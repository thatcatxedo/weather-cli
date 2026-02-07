package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/thatcatxedo/weather-cli/internal/analysis"
	"github.com/thatcatxedo/weather-cli/internal/providers"
	"github.com/thatcatxedo/weather-cli/internal/storage"
)

// NewHistoryCmd creates the history command
func NewHistoryCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "history",
		Short: "Fetch and view historical weather data",
		Long:  "Fetch large historical date ranges from Open-Meteo archive and view stored history.",
	}

	cmd.AddCommand(newHistoryFetchCmd(lat, lon, name, dbPath))
	cmd.AddCommand(newHistoryShowCmd(lat, lon, name, dbPath, fahrenheit))
	cmd.AddCommand(newHistorySummaryCmd(lat, lon, name, dbPath, fahrenheit))

	return cmd
}

func newHistoryFetchCmd(lat, lon *float64, name, dbPath *string) *cobra.Command {
	var startDate, endDate, season, month string

	cmd := &cobra.Command{
		Use:   "fetch",
		Short: "Fetch historical data from archive",
		Long: `Fetch historical weather data from Open-Meteo archive (data back to 1940).

Examples:
  weather history fetch --start 2020-10-01 --end 2021-05-31
  weather history fetch --season 2023-2024
  weather history fetch --month 2024-12`,
		RunE: func(cmd *cobra.Command, args []string) error {
			start, end, err := resolveHistoryDates(startDate, endDate, season, month)
			if err != nil {
				return err
			}
			return runHistoryFetch(*lat, *lon, *name, *dbPath, start, end)
		},
	}

	cmd.Flags().StringVar(&startDate, "start", "", "Start date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&endDate, "end", "", "End date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&season, "season", "", "Winter season (e.g., 2023-2024 = Oct 1 to May 31)")
	cmd.Flags().StringVar(&month, "month", "", "Specific month (e.g., 2024-12)")

	return cmd
}

func newHistoryShowCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	var startDate, endDate, season, month string

	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show stored historical data",
		Long: `Display historical weather data from the database.

Examples:
  weather history show --start 2024-01-01 --end 2024-01-31
  weather history show --season 2023-2024
  weather history show --month 2024-12`,
		RunE: func(cmd *cobra.Command, args []string) error {
			start, end, err := resolveHistoryDates(startDate, endDate, season, month)
			if err != nil {
				return err
			}
			return runHistoryShow(*lat, *lon, *name, *dbPath, *fahrenheit, start, end)
		},
	}

	cmd.Flags().StringVar(&startDate, "start", "", "Start date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&endDate, "end", "", "End date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&season, "season", "", "Winter season (e.g., 2023-2024 = Oct 1 to May 31)")
	cmd.Flags().StringVar(&month, "month", "", "Specific month (e.g., 2024-12)")

	return cmd
}

// resolveHistoryDates converts the various date flags into a start/end pair
func resolveHistoryDates(startDate, endDate, season, month string) (time.Time, time.Time, error) {
	if season != "" {
		return parseSeasonDates(season)
	}

	if month != "" {
		return parseMonthDates(month)
	}

	if startDate != "" && endDate != "" {
		start, err := time.Parse("2006-01-02", startDate)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("invalid start date (use YYYY-MM-DD): %w", err)
		}
		end, err := time.Parse("2006-01-02", endDate)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("invalid end date (use YYYY-MM-DD): %w", err)
		}
		if end.Before(start) {
			return time.Time{}, time.Time{}, fmt.Errorf("end date must be after start date")
		}
		return start, end, nil
	}

	if startDate != "" {
		start, err := time.Parse("2006-01-02", startDate)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("invalid start date (use YYYY-MM-DD): %w", err)
		}
		// Default end to 2 days ago (latest available archive data)
		end := time.Now().AddDate(0, 0, -2)
		return start, end, nil
	}

	return time.Time{}, time.Time{}, fmt.Errorf("specify --start/--end, --season, or --month")
}

// parseSeasonDates converts "2023-2024" to Oct 1 2023 - May 31 2024
func parseSeasonDates(season string) (time.Time, time.Time, error) {
	parts := strings.Split(season, "-")
	if len(parts) != 2 {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid season format (use YYYY-YYYY, e.g., 2023-2024)")
	}

	var startYear, endYear int
	_, err := fmt.Sscanf(parts[0], "%d", &startYear)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid start year: %s", parts[0])
	}
	_, err = fmt.Sscanf(parts[1], "%d", &endYear)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid end year: %s", parts[1])
	}

	if endYear != startYear+1 {
		return time.Time{}, time.Time{}, fmt.Errorf("season must span consecutive years (e.g., 2023-2024)")
	}

	start := time.Date(startYear, time.October, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(endYear, time.May, 31, 0, 0, 0, 0, time.UTC)

	// Cap end date to 2 days ago if season is current/future
	maxEnd := time.Now().AddDate(0, 0, -2)
	if end.After(maxEnd) {
		end = maxEnd
	}

	return start, end, nil
}

// parseMonthDates converts "2024-12" to Dec 1 - Dec 31 2024
func parseMonthDates(month string) (time.Time, time.Time, error) {
	start, err := time.Parse("2006-01", month)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid month format (use YYYY-MM, e.g., 2024-12): %w", err)
	}

	// End is last day of the month
	end := start.AddDate(0, 1, -1)

	// Cap end date to 2 days ago if month is current/future
	maxEnd := time.Now().AddDate(0, 0, -2)
	if end.After(maxEnd) {
		end = maxEnd
	}

	if end.Before(start) {
		return time.Time{}, time.Time{}, fmt.Errorf("month %s has no available archive data yet", month)
	}

	return start, end, nil
}

func runHistoryFetch(lat, lon float64, name, dbPath string, start, end time.Time) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	totalDays := int(end.Sub(start).Hours()/24) + 1

	color.Cyan("Fetching historical data for %s", name)
	fmt.Printf("  Range: %s to %s (%d days)\n", start.Format("2006-01-02"), end.Format("2006-01-02"), totalDays)

	// Check how much data we already have
	existingDays, err := db.HasHistoryData(loc.ID, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err == nil && existingDays > 0 {
		fmt.Printf("  Existing: %d days already in database (will add/update)\n", existingDays)
	}
	fmt.Println()

	provider := providers.NewOpenMeteoProvider()

	// Chunk into 365-day blocks to avoid API timeouts
	var allRecords []storage.DailyWeatherRecord
	chunkStart := start
	chunkNum := 0
	totalChunks := (totalDays + 364) / 365

	for chunkStart.Before(end) {
		chunkEnd := chunkStart.AddDate(1, 0, -1) // ~365 days
		if chunkEnd.After(end) {
			chunkEnd = end
		}
		chunkNum++

		chunkDays := int(chunkEnd.Sub(chunkStart).Hours()/24) + 1
		if totalChunks > 1 {
			fmt.Printf("  [%d/%d] Fetching %s to %s (%d days)...\n",
				chunkNum, totalChunks,
				chunkStart.Format("2006-01-02"), chunkEnd.Format("2006-01-02"), chunkDays)
		} else {
			fmt.Printf("  Fetching %s to %s (%d days)...\n",
				chunkStart.Format("2006-01-02"), chunkEnd.Format("2006-01-02"), chunkDays)
		}

		history, err := provider.FetchHistorical(lat, lon, chunkStart, chunkEnd)
		if err != nil {
			color.Red("  Error: %v", err)
			// Continue with next chunk
			chunkStart = chunkEnd.AddDate(0, 0, 1)
			continue
		}

		for _, data := range history {
			allRecords = append(allRecords, storage.FromProviderData(loc.ID, data))
		}

		color.Green("  Got %d days", len(history))
		chunkStart = chunkEnd.AddDate(0, 0, 1)
	}

	// Save to database
	if len(allRecords) > 0 {
		if err := db.SaveWeatherData(allRecords); err != nil {
			return fmt.Errorf("failed to save data: %w", err)
		}
		fmt.Println()
		color.Green("Saved %d records to database", len(allRecords))
	} else {
		color.Yellow("No data fetched")
	}

	return nil
}

func newHistorySummaryCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	var startDate, endDate, season, month, year string

	cmd := &cobra.Command{
		Use:   "summary",
		Short: "Show summary statistics for a date range",
		Long: `Display aggregate statistics (temps, snow totals, records) for historical data.

Examples:
  weather history summary --season 2024-2025
  weather history summary --year 2024
  weather history summary --month 2025-01
  weather history summary --start 2020-01-01 --end 2024-12-31`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if year != "" {
				var y int
				if _, err := fmt.Sscanf(year, "%d", &y); err != nil {
					return fmt.Errorf("invalid year: %s", year)
				}
				start := time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC)
				end := time.Date(y, time.December, 31, 0, 0, 0, 0, time.UTC)
				maxEnd := time.Now().AddDate(0, 0, -2)
				if end.After(maxEnd) {
					end = maxEnd
				}
				return runHistorySummary(*lat, *lon, *name, *dbPath, *fahrenheit, start, end)
			}
			start, end, err := resolveHistoryDates(startDate, endDate, season, month)
			if err != nil {
				return err
			}
			return runHistorySummary(*lat, *lon, *name, *dbPath, *fahrenheit, start, end)
		},
	}

	cmd.Flags().StringVar(&startDate, "start", "", "Start date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&endDate, "end", "", "End date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&season, "season", "", "Winter season (e.g., 2023-2024)")
	cmd.Flags().StringVar(&month, "month", "", "Specific month (e.g., 2024-12)")
	cmd.Flags().StringVar(&year, "year", "", "Full year (e.g., 2024)")

	return cmd
}

func runHistorySummary(lat, lon float64, name, dbPath string, fahrenheit bool, start, end time.Time) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	records, err := db.GetHistoryRange(loc.ID, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		return err
	}

	if len(records) == 0 {
		color.Yellow("No historical data for %s to %s.", start.Format("2006-01-02"), end.Format("2006-01-02"))
		color.Yellow("Run 'weather history fetch' to get data first.")
		return nil
	}

	s := analysis.ComputeSummary(records)
	unit := "°C"
	tempFn := func(c float64) float64 { return c }
	if fahrenheit {
		unit = "°F"
		tempFn = toF
	}

	line := strings.Repeat("═", 55)
	color.Cyan(line)
	color.Cyan("  %s — Summary", loc.Name)
	color.Cyan("  %s to %s (%d days)",
		start.Format("Jan 2 2006"), end.Format("Jan 2 2006"), s.TotalDays)
	color.Cyan(line)
	fmt.Println()

	// Temperature
	color.Yellow("  Temperature")
	fmt.Println(strings.Repeat("─", 55))
	fmt.Printf("  Average High:    %6.0f%s\n", tempFn(s.AvgHigh), unit)
	fmt.Printf("  Average Low:     %6.0f%s\n", tempFn(s.AvgLow), unit)
	fmt.Printf("  Season High:     %6.0f%s  (%s)\n", tempFn(s.SeasonHigh), unit, s.SeasonHighDate)
	fmt.Printf("  Season Low:      %6.0f%s  (%s)\n", tempFn(s.SeasonLow), unit, s.SeasonLowDate)
	fmt.Printf("  Days below 32F:  %6d\n", s.DaysBelow32F)
	fmt.Printf("  Days below 0F:   %6d\n", s.DaysBelow0F)
	fmt.Println()

	// Precipitation
	color.Yellow("  Precipitation")
	fmt.Println(strings.Repeat("─", 55))
	fmt.Printf("  Total Precip:    %6.1f mm  (%.1f in)\n", s.TotalPrecipMM, s.TotalPrecipMM/25.4)
	fmt.Printf("  Total Snow:      %6.1f cm  (%.1f in)\n", s.TotalSnowCM, s.TotalSnowCM/2.54)
	fmt.Printf("  Snow Days:       %6d\n", s.SnowDays)
	if s.MaxSnowCM > 0 {
		fmt.Printf("  Biggest Snow Day:%6.1f cm  (%.1f in, %s)\n", s.MaxSnowCM, s.MaxSnowCM/2.54, s.MaxSnowDate)
	}
	fmt.Println()

	return nil
}

func runHistoryShow(lat, lon float64, name, dbPath string, fahrenheit bool, start, end time.Time) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	records, err := db.GetHistoryRange(loc.ID, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		return err
	}

	if len(records) == 0 {
		color.Yellow("No historical data for %s to %s.", start.Format("2006-01-02"), end.Format("2006-01-02"))
		color.Yellow("Run 'weather history fetch --start %s --end %s' first.", start.Format("2006-01-02"), end.Format("2006-01-02"))
		return nil
	}

	title := fmt.Sprintf("HISTORY %s to %s (%d days)", start.Format("Jan 2 2006"), end.Format("Jan 2 2006"), len(records))
	printHeader(loc, title, fahrenheit)
	printWeatherTable(records, fahrenheit)

	return nil
}
