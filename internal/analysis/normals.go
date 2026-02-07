package analysis

import (
	"time"

	"github.com/thatcatxedo/weather-cli/internal/storage"
)

const windowSize = 7 // +/- 7 days centered window

// dayData collects observations for a single day-of-year
type dayData struct {
	highs   []float64
	lows    []float64
	precips []float64
	snows   []float64
	years   map[int]bool
	// For records
	recordHigh     float64
	recordHighYear int
	recordLow      float64
	recordLowYear  int
	hasData        bool
}

// ComputeNormals calculates climate normals from historical records.
// Uses a centered 15-day rolling window (±7 days) per day-of-year.
func ComputeNormals(locationID int64, records []storage.DailyWeatherRecord) []storage.ClimateNormal {
	if len(records) == 0 {
		return nil
	}

	// Index records by day-of-year
	byDOY := make(map[int]*dayData)
	for doy := 1; doy <= 366; doy++ {
		byDOY[doy] = &dayData{years: make(map[int]bool)}
	}

	for _, r := range records {
		date, err := time.Parse("2006-01-02", r.Date)
		if err != nil {
			continue
		}
		doy := date.YearDay()
		year := date.Year()

		d := byDOY[doy]
		d.highs = append(d.highs, r.TempHigh)
		d.lows = append(d.lows, r.TempLow)
		d.precips = append(d.precips, r.PrecipTotalMM)
		d.snows = append(d.snows, r.SnowCM)
		d.years[year] = true

		if !d.hasData || r.TempHigh > d.recordHigh {
			d.recordHigh = r.TempHigh
			d.recordHighYear = year
		}
		if !d.hasData || r.TempLow < d.recordLow {
			d.recordLow = r.TempLow
			d.recordLowYear = year
		}
		d.hasData = true
	}

	// Compute normals using a rolling window
	now := time.Now()
	var normals []storage.ClimateNormal

	for doy := 1; doy <= 366; doy++ {
		var allHighs, allLows, allPrecips, allSnows []float64
		years := make(map[int]bool)
		recordHigh := -999.0
		recordHighYear := 0
		recordLow := 999.0
		recordLowYear := 0

		// Gather data from the window
		for offset := -windowSize; offset <= windowSize; offset++ {
			targetDOY := doy + offset
			// Wrap around year boundaries
			if targetDOY < 1 {
				targetDOY += 366
			} else if targetDOY > 366 {
				targetDOY -= 366
			}

			d := byDOY[targetDOY]
			allHighs = append(allHighs, d.highs...)
			allLows = append(allLows, d.lows...)
			allPrecips = append(allPrecips, d.precips...)
			allSnows = append(allSnows, d.snows...)
			for y := range d.years {
				years[y] = true
			}
		}

		// Use exact-day records for record high/low (not the window)
		d := byDOY[doy]
		if d.hasData {
			recordHigh = d.recordHigh
			recordHighYear = d.recordHighYear
			recordLow = d.recordLow
			recordLowYear = d.recordLowYear
		}

		if len(allHighs) == 0 {
			continue
		}

		normals = append(normals, storage.ClimateNormal{
			LocationID:     locationID,
			DayOfYear:      doy,
			AvgHigh:        mean(allHighs),
			AvgLow:         mean(allLows),
			AvgPrecipMM:    mean(allPrecips),
			AvgSnowCM:      mean(allSnows),
			RecordHigh:     recordHigh,
			RecordHighYear: recordHighYear,
			RecordLow:      recordLow,
			RecordLowYear:  recordLowYear,
			SampleYears:    len(years),
			ComputedAt:     now,
		})
	}

	return normals
}

func mean(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}
