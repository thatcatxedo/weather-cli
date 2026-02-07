package analysis

import (
	"fmt"
	"math"
	"strings"

	"github.com/thatcatxedo/weather-cli/internal/storage"
)

var sparkChars = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// Sparkline generates a sparkline string from a slice of values
func Sparkline(values []float64) string {
	if len(values) == 0 {
		return ""
	}

	min, max := values[0], values[0]
	for _, v := range values {
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}

	span := max - min
	if span == 0 {
		// All values are the same
		var sb strings.Builder
		for range values {
			sb.WriteRune(sparkChars[3])
		}
		return sb.String()
	}

	var sb strings.Builder
	for _, v := range values {
		idx := int(math.Round((v - min) / span * float64(len(sparkChars)-1)))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sparkChars) {
			idx = len(sparkChars) - 1
		}
		sb.WriteRune(sparkChars[idx])
	}

	return sb.String()
}

// SparklineSummary holds the sparkline and its range for display
type SparklineSummary struct {
	Label string
	Line  string
	Min   float64
	Max   float64
}

// ComputeSparklines generates sparkline summaries from weather records.
// Deduplicates by date (takes first record per date, which is typically openmeteo).
func ComputeSparklines(records []storage.DailyWeatherRecord, fahrenheit bool) []SparklineSummary {
	if len(records) == 0 {
		return nil
	}

	// Deduplicate by date (take first per date)
	seen := make(map[string]bool)
	var highs, lows, snows []float64
	for _, r := range records {
		if seen[r.Date] {
			continue
		}
		seen[r.Date] = true

		h, l := r.TempHigh, r.TempLow
		if fahrenheit {
			h = h*9/5 + 32
			l = l*9/5 + 32
		}
		highs = append(highs, h)
		lows = append(lows, l)
		snows = append(snows, r.SnowCM)
	}

	unit := "°C"
	if fahrenheit {
		unit = "°F"
	}

	var results []SparklineSummary

	if len(highs) > 0 {
		results = append(results, SparklineSummary{
			Label: "Highs",
			Line:  Sparkline(highs),
			Min:   minVal(highs),
			Max:   maxVal(highs),
		})
		results = append(results, SparklineSummary{
			Label: "Lows",
			Line:  Sparkline(lows),
			Min:   minVal(lows),
			Max:   maxVal(lows),
		})
	}

	// Only show snow sparkline if there's any snow
	hasSnow := false
	for _, s := range snows {
		if s > 0 {
			hasSnow = true
			break
		}
	}
	if hasSnow {
		results = append(results, SparklineSummary{
			Label: "Snow",
			Line:  Sparkline(snows),
			Min:   minVal(snows),
			Max:   maxVal(snows),
		})
	}

	// Format ranges
	for i := range results {
		s := &results[i]
		if s.Label == "Snow" {
			s.Label = fmt.Sprintf("  %5s: %s  (%.0f — %.1fcm)", s.Label, s.Line, s.Min, s.Max)
		} else {
			s.Label = fmt.Sprintf("  %5s: %s  (%.0f%s — %.0f%s)", s.Label, s.Line, s.Min, unit, s.Max, unit)
		}
	}

	return results
}

func minVal(vals []float64) float64 {
	m := vals[0]
	for _, v := range vals {
		if v < m {
			m = v
		}
	}
	return m
}

func maxVal(vals []float64) float64 {
	m := vals[0]
	for _, v := range vals {
		if v > m {
			m = v
		}
	}
	return m
}
