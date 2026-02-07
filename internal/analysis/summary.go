package analysis

import (
	"github.com/thatcatxedo/weather-cli/internal/storage"
)

// SeasonSummary holds aggregated stats for a date range
type SeasonSummary struct {
	StartDate     string
	EndDate       string
	TotalDays     int
	AvgHigh       float64
	AvgLow        float64
	SeasonHigh    float64
	SeasonHighDate string
	SeasonLow     float64
	SeasonLowDate  string
	TotalPrecipMM float64
	TotalSnowCM   float64
	SnowDays      int
	MaxSnowCM     float64
	MaxSnowDate   string
	DaysBelow32F  int // days where low < 0C
	DaysBelow0F   int // days where low < -17.78C
}

// ComputeSummary calculates aggregate statistics from a slice of weather records
func ComputeSummary(records []storage.DailyWeatherRecord) SeasonSummary {
	if len(records) == 0 {
		return SeasonSummary{}
	}

	s := SeasonSummary{
		StartDate:  records[0].Date,
		EndDate:    records[len(records)-1].Date,
		TotalDays:  len(records),
		SeasonHigh: records[0].TempHigh,
		SeasonLow:  records[0].TempLow,
	}

	var sumHigh, sumLow float64

	for _, r := range records {
		sumHigh += r.TempHigh
		sumLow += r.TempLow

		if r.TempHigh > s.SeasonHigh {
			s.SeasonHigh = r.TempHigh
			s.SeasonHighDate = r.Date
		}
		if r.TempLow < s.SeasonLow {
			s.SeasonLow = r.TempLow
			s.SeasonLowDate = r.Date
		}

		s.TotalPrecipMM += r.PrecipTotalMM
		s.TotalSnowCM += r.SnowCM

		if r.SnowCM > 0 {
			s.SnowDays++
		}
		if r.SnowCM > s.MaxSnowCM {
			s.MaxSnowCM = r.SnowCM
			s.MaxSnowDate = r.Date
		}

		// 0C = 32F
		if r.TempLow < 0 {
			s.DaysBelow32F++
		}
		// -17.78C = 0F
		if r.TempLow < -17.78 {
			s.DaysBelow0F++
		}
	}

	s.AvgHigh = sumHigh / float64(len(records))
	s.AvgLow = sumLow / float64(len(records))

	return s
}
