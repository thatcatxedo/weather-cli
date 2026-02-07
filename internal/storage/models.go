package storage

import (
	"time"

	"github.com/thatcatxedo/weather-cli/internal/providers"
)

// Location represents a tracked location
type Location struct {
	ID        int64
	Name      string
	Latitude  float64
	Longitude float64
	CreatedAt time.Time
}

// DailyWeatherRecord represents a stored weather record
type DailyWeatherRecord struct {
	ID                int64
	LocationID        int64
	Date              string // YYYY-MM-DD
	DataType          string // "forecast" or "actual"
	Provider          string
	TempHigh          float64
	TempLow           float64
	TempMean          float64
	PrecipTotalMM     float64
	RainMM            float64
	SnowCM            float64
	PrecipProbability int
	WeatherCode       int
	Description       string
	FetchedAt         time.Time
}

// ClimateNormal represents the average weather for a specific day of year
type ClimateNormal struct {
	LocationID      int64
	DayOfYear       int // 1-366
	AvgHigh         float64
	AvgLow          float64
	AvgPrecipMM     float64
	AvgSnowCM       float64
	RecordHigh      float64
	RecordHighYear  int
	RecordLow       float64
	RecordLowYear   int
	SampleYears     int
	ComputedAt      time.Time
}

// FromProviderData converts provider data to a storage record
func FromProviderData(locationID int64, data providers.DailyWeather) DailyWeatherRecord {
	return DailyWeatherRecord{
		LocationID:        locationID,
		Date:              data.Date.Format("2006-01-02"),
		DataType:          data.DataType,
		Provider:          data.Provider,
		TempHigh:          data.TempHigh,
		TempLow:           data.TempLow,
		TempMean:          data.TempMean,
		PrecipTotalMM:     data.PrecipTotalMM,
		RainMM:            data.RainMM,
		SnowCM:            data.SnowCM,
		PrecipProbability: data.PrecipProbability,
		WeatherCode:       data.WeatherCode,
		Description:       data.Description,
		FetchedAt:         time.Now(),
	}
}
