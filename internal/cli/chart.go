package cli

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/guptarohit/asciigraph"
	"github.com/spf13/cobra"
	"github.com/thatcatxedo/weather-cli/internal/storage"
)

// NewChartCmd creates the chart command
func NewChartCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "chart",
		Short: "Display weather data as terminal charts",
		Long:  "Render ASCII charts for temperature, snow, and precipitation data.",
	}

	cmd.AddCommand(newChartTempsCmd(lat, lon, name, dbPath, fahrenheit))
	cmd.AddCommand(newChartSnowCmd(lat, lon, name, dbPath, fahrenheit))
	cmd.AddCommand(newChartPrecipCmd(lat, lon, name, dbPath, fahrenheit))
	cmd.AddCommand(newChartTimelineCmd(lat, lon, name, dbPath, fahrenheit))

	return cmd
}

func newChartTempsCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	var days int
	var startDate, endDate, season, month string
	var source string

	cmd := &cobra.Command{
		Use:   "temps",
		Short: "Temperature line chart",
		Long: `Plot high and low temperatures as a line chart.

Examples:
  weather chart temps --days 14
  weather chart temps --month 2025-01
  weather chart temps --season 2024-2025
  weather chart temps --source forecast`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runChartTemps(*lat, *lon, *name, *dbPath, *fahrenheit, days, startDate, endDate, season, month, source)
		},
	}

	cmd.Flags().IntVarP(&days, "days", "d", 14, "Number of recent days (history mode)")
	cmd.Flags().StringVar(&startDate, "start", "", "Start date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&endDate, "end", "", "End date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&season, "season", "", "Winter season (e.g., 2024-2025)")
	cmd.Flags().StringVar(&month, "month", "", "Specific month (e.g., 2025-01)")
	cmd.Flags().StringVar(&source, "source", "history", "Data source: history or forecast")

	return cmd
}

func newChartSnowCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	var days int
	var startDate, endDate, season, month string

	cmd := &cobra.Command{
		Use:   "snow",
		Short: "Snowfall bar chart",
		Long: `Plot daily snowfall as a bar chart with cumulative total.

Examples:
  weather chart snow --days 30
  weather chart snow --season 2024-2025
  weather chart snow --month 2025-01`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runChartSnow(*lat, *lon, *name, *dbPath, days, startDate, endDate, season, month)
		},
	}

	cmd.Flags().IntVarP(&days, "days", "d", 30, "Number of recent days")
	cmd.Flags().StringVar(&startDate, "start", "", "Start date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&endDate, "end", "", "End date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&season, "season", "", "Winter season (e.g., 2024-2025)")
	cmd.Flags().StringVar(&month, "month", "", "Specific month (e.g., 2025-01)")

	return cmd
}

func newChartPrecipCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	var days int
	var startDate, endDate, season, month string

	cmd := &cobra.Command{
		Use:   "precip",
		Short: "Precipitation bar chart",
		Long: `Plot daily precipitation as a bar chart.

Examples:
  weather chart precip --days 30
  weather chart precip --month 2025-01`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runChartPrecip(*lat, *lon, *name, *dbPath, days, startDate, endDate, season, month)
		},
	}

	cmd.Flags().IntVarP(&days, "days", "d", 30, "Number of recent days")
	cmd.Flags().StringVar(&startDate, "start", "", "Start date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&endDate, "end", "", "End date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&season, "season", "", "Winter season (e.g., 2024-2025)")
	cmd.Flags().StringVar(&month, "month", "", "Specific month (e.g., 2025-01)")

	return cmd
}

// getChartRecords loads records based on the various date flags
func getChartRecords(db *storage.DB, loc *storage.Location, days int, startDate, endDate, season, month, source string) ([]storage.DailyWeatherRecord, error) {
	// Check if any range flag is set
	if season != "" || month != "" || (startDate != "" && endDate != "") || startDate != "" {
		start, end, err := resolveHistoryDates(startDate, endDate, season, month)
		if err != nil {
			return nil, err
		}
		return db.GetHistoryRange(loc.ID, start.Format("2006-01-02"), end.Format("2006-01-02"))
	}

	// Default: use recent days from the specified source
	if source == "forecast" {
		return db.GetForecast(loc.ID, days)
	}
	return db.GetHistory(loc.ID, days)
}

// deduplicateByDate takes the first record per unique date
func deduplicateByDate(records []storage.DailyWeatherRecord) []storage.DailyWeatherRecord {
	seen := make(map[string]bool)
	var result []storage.DailyWeatherRecord
	for _, r := range records {
		if !seen[r.Date] {
			seen[r.Date] = true
			result = append(result, r)
		}
	}
	return result
}

func runChartTemps(lat, lon float64, name, dbPath string, fahrenheit bool, days int, startDate, endDate, season, month, source string) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	records, err := getChartRecords(db, loc, days, startDate, endDate, season, month, source)
	if err != nil {
		return err
	}

	records = deduplicateByDate(records)

	if len(records) == 0 {
		color.Yellow("No data to chart. Run 'weather fetch' or 'weather history fetch' first.")
		return nil
	}

	unit := "°C"
	tempFn := func(c float64) float64 { return c }
	if fahrenheit {
		unit = "°F"
		tempFn = toF
	}

	var highs, lows []float64
	var labels []string
	for _, r := range records {
		highs = append(highs, tempFn(r.TempHigh))
		lows = append(lows, tempFn(r.TempLow))
		date, _ := time.Parse("2006-01-02", r.Date)
		labels = append(labels, date.Format("1/2"))
	}

	// Determine chart width
	width := len(records)
	if width < 20 {
		width = 20
	}
	if width > 100 {
		width = 100
	}

	fmt.Println()
	color.Cyan("  %s — Temperature (%s)", loc.Name, unit)
	fmt.Println()

	// Plot highs and lows as separate series
	graph := asciigraph.PlotMany(
		[][]float64{highs, lows},
		asciigraph.Height(15),
		asciigraph.Width(width),
		asciigraph.SeriesColors(asciigraph.Red, asciigraph.Blue),
		asciigraph.Caption(fmt.Sprintf("  Red=Highs  Blue=Lows  |  %s to %s",
			labels[0], labels[len(labels)-1])),
	)

	fmt.Println(graph)
	fmt.Println()

	return nil
}

func runChartSnow(lat, lon float64, name, dbPath string, days int, startDate, endDate, season, month string) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	records, err := getChartRecords(db, loc, days, startDate, endDate, season, month, "history")
	if err != nil {
		return err
	}

	records = deduplicateByDate(records)

	if len(records) == 0 {
		color.Yellow("No data to chart.")
		return nil
	}

	var snowVals []float64
	var cumulative []float64
	var labels []string
	var totalSnow float64
	hasSnow := false

	for _, r := range records {
		snowVals = append(snowVals, r.SnowCM)
		totalSnow += r.SnowCM
		cumulative = append(cumulative, totalSnow)
		if r.SnowCM > 0 {
			hasSnow = true
		}
		date, _ := time.Parse("2006-01-02", r.Date)
		labels = append(labels, date.Format("1/2"))
	}

	if !hasSnow {
		color.Yellow("No snow in the selected period.")
		return nil
	}

	width := len(records)
	if width < 20 {
		width = 20
	}
	if width > 100 {
		width = 100
	}

	fmt.Println()
	color.Cyan("  %s — Daily Snowfall (cm)", loc.Name)
	fmt.Println()

	graph := asciigraph.Plot(
		snowVals,
		asciigraph.Height(12),
		asciigraph.Width(width),
		asciigraph.SeriesColors(asciigraph.Cyan),
		asciigraph.Caption(fmt.Sprintf("  %s to %s  |  Total: %.1f cm (%.1f in)",
			labels[0], labels[len(labels)-1], totalSnow, totalSnow/2.54)),
	)

	fmt.Println(graph)
	fmt.Println()

	// Also show cumulative
	color.Cyan("  Cumulative Snowfall (cm)")
	fmt.Println()

	cumGraph := asciigraph.Plot(
		cumulative,
		asciigraph.Height(10),
		asciigraph.Width(width),
		asciigraph.SeriesColors(asciigraph.Blue),
		asciigraph.Caption(fmt.Sprintf("  Season total: %.1f cm (%.1f in)", totalSnow, totalSnow/2.54)),
	)

	fmt.Println(cumGraph)
	fmt.Println()

	return nil
}

func runChartPrecip(lat, lon float64, name, dbPath string, days int, startDate, endDate, season, month string) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	records, err := getChartRecords(db, loc, days, startDate, endDate, season, month, "history")
	if err != nil {
		return err
	}

	records = deduplicateByDate(records)

	if len(records) == 0 {
		color.Yellow("No data to chart.")
		return nil
	}

	var precipVals []float64
	var labels []string
	var totalPrecip float64
	hasPrecip := false

	for _, r := range records {
		precipVals = append(precipVals, r.PrecipTotalMM)
		totalPrecip += r.PrecipTotalMM
		if r.PrecipTotalMM > 0 {
			hasPrecip = true
		}
		date, _ := time.Parse("2006-01-02", r.Date)
		labels = append(labels, date.Format("1/2"))
	}

	if !hasPrecip {
		color.Yellow("No precipitation in the selected period.")
		return nil
	}

	width := len(records)
	if width < 20 {
		width = 20
	}
	if width > 100 {
		width = 100
	}

	fmt.Println()
	color.Cyan("  %s — Daily Precipitation (mm)", loc.Name)
	fmt.Println()

	graph := asciigraph.Plot(
		precipVals,
		asciigraph.Height(12),
		asciigraph.Width(width),
		asciigraph.SeriesColors(asciigraph.Blue),
		asciigraph.Caption(fmt.Sprintf("  %s to %s  |  Total: %.1f mm (%.2f in)",
			labels[0], labels[len(labels)-1], totalPrecip, totalPrecip/25.4)),
	)

	fmt.Println(graph)
	fmt.Println()

	// Show rain vs snow breakdown
	var totalRain, totalSnow float64
	for _, r := range records {
		totalRain += r.RainMM
		totalSnow += r.SnowCM
	}

	fmt.Printf("  Rain: %.1f mm (%.2f in)  |  Snow: %.1f cm (%.1f in)\n\n",
		totalRain, totalRain/25.4, totalSnow, totalSnow/2.54)

	return nil
}

func newChartTimelineCmd(lat, lon *float64, name, dbPath *string, fahrenheit *bool) *cobra.Command {
	var histDays, fcstDays int

	cmd := &cobra.Command{
		Use:   "timeline",
		Short: "Combined history + forecast temperature chart",
		Long: `Plot the last 15 days of actual temps alongside the next 7 days of
forecast, with a vertical separator marking today.

Examples:
  weather chart timeline
  weather chart timeline --history-days 30 --forecast-days 10`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runChartTimeline(*lat, *lon, *name, *dbPath, *fahrenheit, histDays, fcstDays)
		},
	}

	cmd.Flags().IntVar(&histDays, "history-days", 15, "Number of past days to show")
	cmd.Flags().IntVar(&fcstDays, "forecast-days", 7, "Number of forecast days to show")

	return cmd
}

func runChartTimeline(lat, lon float64, name, dbPath string, fahrenheit bool, histDays, fcstDays int) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	// Fetch history and forecast
	history, err := db.GetHistory(loc.ID, histDays)
	if err != nil {
		return err
	}
	forecast, err := db.GetForecast(loc.ID, fcstDays)
	if err != nil {
		return err
	}

	history = deduplicateByDate(history)
	forecast = deduplicateByDate(forecast)

	if len(history) == 0 && len(forecast) == 0 {
		color.Yellow("No data to chart. Run 'weather fetch' first.")
		return nil
	}

	unit := "°C"
	tempFn := func(c float64) float64 { return c }
	if fahrenheit {
		unit = "°F"
		tempFn = toF
	}

	// Sort history chronologically (it comes newest-first from GetHistory)
	for i, j := 0, len(history)-1; i < j; i, j = i+1, j-1 {
		history[i], history[j] = history[j], history[i]
	}

	// Build combined data: history first, then forecast
	// Remove any forecast dates that overlap with history
	histDates := make(map[string]bool)
	for _, r := range history {
		histDates[r.Date] = true
	}

	var filteredForecast []storage.DailyWeatherRecord
	for _, r := range forecast {
		if !histDates[r.Date] {
			filteredForecast = append(filteredForecast, r)
		}
	}

	totalPoints := len(history) + len(filteredForecast)
	if totalPoints == 0 {
		color.Yellow("No data to chart.")
		return nil
	}

	// Build 4 series: history highs/lows and forecast highs/lows
	// Each series covers the full timeline but uses NaN for the portion it doesn't own,
	// except at the boundary where they share one overlapping point for continuity.
	n := totalPoints
	histHighs := make([]float64, n)
	histLows := make([]float64, n)
	fcstHighs := make([]float64, n)
	fcstLows := make([]float64, n)
	var labels []string

	// Fill with NaN
	nan := math.NaN()
	for i := 0; i < n; i++ {
		histHighs[i] = nan
		histLows[i] = nan
		fcstHighs[i] = nan
		fcstLows[i] = nan
	}

	// Fill history portion
	for i, r := range history {
		histHighs[i] = tempFn(r.TempHigh)
		histLows[i] = tempFn(r.TempLow)
		date, _ := time.Parse("2006-01-02", r.Date)
		labels = append(labels, date.Format("1/2"))
	}

	boundaryIdx := len(history) - 1 // last history point

	// Fill forecast portion, overlapping at the boundary for a connected line
	for i, r := range filteredForecast {
		idx := len(history) + i
		fcstHighs[idx] = tempFn(r.TempHigh)
		fcstLows[idx] = tempFn(r.TempLow)
		date, _ := time.Parse("2006-01-02", r.Date)
		labels = append(labels, date.Format("1/2"))
	}

	// Connect the series at the boundary so lines aren't broken
	if boundaryIdx >= 0 && len(filteredForecast) > 0 {
		fcstHighs[boundaryIdx] = histHighs[boundaryIdx]
		fcstLows[boundaryIdx] = histLows[boundaryIdx]
	}

	// Chart width
	width := n * 3
	if width < 50 {
		width = 50
	}
	if width > 120 {
		width = 120
	}

	fmt.Println()
	color.Cyan("  %s — Temperature Timeline (%s)", loc.Name, unit)
	color.Cyan("  ◄ %d days history  │  %d days forecast ►", len(history), len(filteredForecast))
	fmt.Println()

	// Render with 4 series: history=red/blue, forecast=yellow/cyan
	graph := asciigraph.PlotMany(
		[][]float64{histHighs, histLows, fcstHighs, fcstLows},
		asciigraph.Height(15),
		asciigraph.Width(width),
		asciigraph.SeriesColors(
			asciigraph.Red,       // history highs
			asciigraph.Blue,      // history lows
			asciigraph.Yellow,    // forecast highs
			asciigraph.Cyan,      // forecast lows
		),
	)

	// Post-process: insert vertical separator at today boundary
	graph = insertVerticalSep(graph, boundaryIdx, n, width)

	fmt.Println(graph)
	fmt.Println()

	// Date labels line
	todayLabel := ""
	if boundaryIdx >= 0 && boundaryIdx < len(labels) {
		todayLabel = labels[boundaryIdx]
	}
	fmt.Printf("  %-8s", labels[0])
	pad := width/2 - 4
	if pad < 1 {
		pad = 1
	}
	fmt.Printf("%s▼ Today (%s)", strings.Repeat(" ", pad), todayLabel)
	pad2 := width/2 - 12
	if pad2 < 1 {
		pad2 = 1
	}
	fmt.Printf("%s%8s\n", strings.Repeat(" ", pad2), labels[len(labels)-1])

	fmt.Println()
	fmt.Printf("  Red=Actual Highs  Blue=Actual Lows  │  Yellow=Forecast Highs  Cyan=Forecast Lows\n\n")

	return nil
}

// insertVerticalSep draws a thin vertical line at the boundary between history and forecast.
func insertVerticalSep(graph string, boundaryIdx, dataLen, plotWidth int) string {
	lines := strings.Split(graph, "\n")
	if len(lines) == 0 || dataLen <= 1 {
		return graph
	}

	// Find y-axis width by locating ┤ or ┼
	yAxisWidth := 0
	for _, line := range lines {
		for _, ch := range line {
			yAxisWidth++
			if ch == '┤' || ch == '┼' {
				goto found
			}
		}
		yAxisWidth = 0
	}
found:
	if yAxisWidth == 0 {
		return graph
	}

	// Target visible column for the separator
	sepCol := yAxisWidth + int(float64(boundaryIdx)*float64(plotWidth)/float64(dataLen-1)+0.5)

	var result []string
	for _, line := range lines {
		// Walk runes, tracking visible column (skip ANSI escape sequences)
		runes := []rune(line)
		visCol := 0
		insertAt := -1
		inEscape := false

		for i, r := range runes {
			if r == '\033' {
				inEscape = true
				continue
			}
			if inEscape {
				if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
					inEscape = false
				}
				continue
			}
			if visCol == sepCol {
				insertAt = i
				break
			}
			visCol++
		}

		if insertAt >= 0 && insertAt < len(runes) {
			// Insert reset + gray │ + reset at the position
			before := string(runes[:insertAt])
			after := string(runes[insertAt+1:])
			result = append(result, before+"\033[0m\033[90m│\033[0m"+after)
		} else {
			result = append(result, line)
		}
	}

	return strings.Join(result, "\n")
}

// buildXLabels creates evenly-spaced x-axis labels for charts
func buildXLabels(labels []string, maxLabels int) string {
	if len(labels) == 0 {
		return ""
	}
	if len(labels) <= maxLabels {
		return strings.Join(labels, " ")
	}

	step := len(labels) / maxLabels
	var selected []string
	for i := 0; i < len(labels); i += step {
		selected = append(selected, labels[i])
	}
	return strings.Join(selected, "  ")
}
