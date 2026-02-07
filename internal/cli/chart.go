package cli

import (
	"fmt"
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

	var combined []storage.DailyWeatherRecord
	combined = append(combined, history...)
	for _, r := range forecast {
		if !histDates[r.Date] {
			combined = append(combined, r)
		}
	}

	if len(combined) == 0 {
		color.Yellow("No data to chart.")
		return nil
	}

	// Build series and find today's position
	today := time.Now().Format("2006-01-02")
	var highs, lows []float64
	var labels []string
	todayIdx := -1 // index of the last history point (separator goes after this)

	for i, r := range combined {
		highs = append(highs, tempFn(r.TempHigh))
		lows = append(lows, tempFn(r.TempLow))
		date, _ := time.Parse("2006-01-02", r.Date)
		labels = append(labels, date.Format("1/2"))

		if r.Date <= today {
			todayIdx = i
		}
	}

	// Chart width: at least 40, scale with data
	width := len(combined) * 2
	if width < 40 {
		width = 40
	}
	if width > 120 {
		width = 120
	}

	fmt.Println()
	color.Cyan("  %s — Temperature Timeline (%s)", loc.Name, unit)
	color.Cyan("  %d days history + %d days forecast", len(history), len(combined)-len(history))
	fmt.Println()

	// Render the graph
	graph := asciigraph.PlotMany(
		[][]float64{highs, lows},
		asciigraph.Height(15),
		asciigraph.Width(width),
		asciigraph.SeriesColors(asciigraph.Red, asciigraph.Blue),
	)

	// Insert a vertical separator at "today"
	if todayIdx >= 0 && todayIdx < len(combined)-1 {
		graph = insertSeparator(graph, todayIdx, len(combined), width)
	}

	fmt.Println(graph)

	// Build caption manually with today marker
	fmt.Println()
	if len(labels) > 0 {
		captionLine := buildTimelineCaption(labels, todayIdx, width)
		fmt.Println(captionLine)
	}
	fmt.Println()
	fmt.Printf("  Red=Highs  Blue=Lows  │  ◄ History │ Today │ Forecast ►\n\n")

	return nil
}

// insertSeparator draws a vertical line at the "today" boundary in the rendered graph.
// todayIdx is the data index of the last historical point.
// dataLen is the total number of data points. plotWidth is the asciigraph Width parameter.
func insertSeparator(graph string, todayIdx, dataLen, plotWidth int) string {
	lines := strings.Split(graph, "\n")
	if len(lines) == 0 || dataLen <= 1 {
		return graph
	}

	// Figure out the y-axis label width by finding where the plot area starts.
	// asciigraph format: "  label ┤..." or "  label ┼..."
	yAxisWidth := 0
	for _, line := range lines {
		for i, ch := range line {
			if ch == '┤' || ch == '┼' || ch == '┐' {
				yAxisWidth = i + 1
				break
			}
		}
		if yAxisWidth > 0 {
			break
		}
	}

	if yAxisWidth == 0 {
		return graph
	}

	// The plot area starts at yAxisWidth. Each data point maps to:
	// column = yAxisWidth + round(index * plotWidth / (dataLen - 1))
	// We want the separator between todayIdx and todayIdx+1.
	sepFloat := float64(yAxisWidth) + (float64(todayIdx)+0.5)*float64(plotWidth)/float64(dataLen-1)
	sepCol := int(sepFloat + 0.5)

	var result []string
	for _, line := range lines {
		runes := []rune(line)

		// Strip ANSI codes to find the true column, then insert in the raw string.
		// Instead, we'll work with raw bytes and be careful about ANSI sequences.
		visCol := 0     // visible column (ignoring ANSI escapes)
		insertAt := -1  // byte position to insert the separator
		inEscape := false

		for i, r := range runes {
			if r == '\033' {
				inEscape = true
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
			// Replace the character at the separator position with │
			newRunes := make([]rune, len(runes))
			copy(newRunes, runes)
			// Reset any color before the separator, draw it, then restore
			newRunes[insertAt] = '│'
			result = append(result, string(newRunes))
		} else {
			result = append(result, line)
		}
	}

	return strings.Join(result, "\n")
}

// buildTimelineCaption builds a date label line with a "Today" marker aligned to the separator
func buildTimelineCaption(labels []string, todayIdx, plotWidth int) string {
	if len(labels) == 0 {
		return ""
	}

	// Show first date, today, and last date
	firstLabel := labels[0]
	lastLabel := labels[len(labels)-1]
	todayLabel := "Today"

	// Rough alignment: distribute across the width
	// The plot area is roughly plotWidth characters wide, plus ~8 for y-axis
	totalWidth := plotWidth + 8

	// Position of today marker proportionally
	todayPos := 8 + (todayIdx * plotWidth / (len(labels) - 1))
	if todayPos < len(firstLabel)+10 {
		todayPos = len(firstLabel) + 10
	}

	// Build the line
	line := "  " + firstLabel
	padding := todayPos - len(line)
	if padding < 1 {
		padding = 1
	}
	line += strings.Repeat(" ", padding) + "▼" + todayLabel

	padding2 := totalWidth - len(line) - len(lastLabel)
	if padding2 < 1 {
		padding2 = 1
	}
	line += strings.Repeat(" ", padding2) + lastLabel

	return line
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
