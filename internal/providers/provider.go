package providers

import "time"

// DailyWeather represents weather data for a single day
type DailyWeather struct {
	Date              time.Time
	DataType          string  // "forecast" or "actual"
	Provider          string  // "openmeteo", "openweathermap"
	TempHigh          float64 // Celsius
	TempLow           float64 // Celsius
	TempMean          float64 // Celsius
	PrecipTotalMM     float64 // Total precipitation in mm
	RainMM            float64 // Rain amount in mm
	SnowCM            float64 // Snow amount in cm
	PrecipProbability int     // 0-100%
	WeatherCode       int     // WMO weather code
	Description       string  // Human-readable description
}

// Provider defines the interface for weather data providers
type Provider interface {
	// Name returns the provider identifier
	Name() string

	// FetchForecast fetches forecast data for the given coordinates
	FetchForecast(lat, lon float64, days int) ([]DailyWeather, error)

	// FetchHistorical fetches historical data for the given coordinates and date range
	FetchHistorical(lat, lon float64, start, end time.Time) ([]DailyWeather, error)

	// IsAvailable checks if the provider is currently available
	IsAvailable() bool
}

// WMOWeatherCodes maps WMO codes to descriptions
var WMOWeatherCodes = map[int]string{
	0:  "Clear sky",
	1:  "Mainly clear",
	2:  "Partly cloudy",
	3:  "Overcast",
	45: "Fog",
	48: "Depositing rime fog",
	51: "Light drizzle",
	53: "Moderate drizzle",
	55: "Dense drizzle",
	56: "Light freezing drizzle",
	57: "Dense freezing drizzle",
	61: "Slight rain",
	63: "Moderate rain",
	65: "Heavy rain",
	66: "Light freezing rain",
	67: "Heavy freezing rain",
	71: "Slight snow",
	73: "Moderate snow",
	75: "Heavy snow",
	77: "Snow grains",
	80: "Slight rain showers",
	81: "Moderate rain showers",
	82: "Violent rain showers",
	85: "Slight snow showers",
	86: "Heavy snow showers",
	95: "Thunderstorm",
	96: "Thunderstorm with slight hail",
	99: "Thunderstorm with heavy hail",
}

// GetWeatherDescription returns a human-readable description for a WMO code
func GetWeatherDescription(code int) string {
	if desc, ok := WMOWeatherCodes[code]; ok {
		return desc
	}
	return "Unknown"
}
