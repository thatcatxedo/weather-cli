package providers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

const (
	openMeteoForecastURL   = "https://api.open-meteo.com/v1/forecast"
	openMeteoHistoricalURL = "https://archive-api.open-meteo.com/v1/archive"
)

// OpenMeteoProvider implements the Provider interface for Open-Meteo API
type OpenMeteoProvider struct{}

// NewOpenMeteoProvider creates a new Open-Meteo provider
func NewOpenMeteoProvider() *OpenMeteoProvider {
	return &OpenMeteoProvider{}
}

// Name returns the provider identifier
func (p *OpenMeteoProvider) Name() string {
	return "openmeteo"
}

// IsAvailable checks if the provider is available (always true for Open-Meteo)
func (p *OpenMeteoProvider) IsAvailable() bool {
	return true
}

// openMeteoResponse represents the API response structure
type openMeteoResponse struct {
	Daily struct {
		Time                     []string  `json:"time"`
		Temperature2mMax         []float64 `json:"temperature_2m_max"`
		Temperature2mMin         []float64 `json:"temperature_2m_min"`
		Temperature2mMean        []float64 `json:"temperature_2m_mean"`
		PrecipitationSum         []float64 `json:"precipitation_sum"`
		PrecipitationProbability []int     `json:"precipitation_probability_max"`
		RainSum                  []float64 `json:"rain_sum"`
		SnowfallSum              []float64 `json:"snowfall_sum"`
		WeatherCode              []int     `json:"weather_code"`
	} `json:"daily"`
}

// FetchForecast fetches forecast data from Open-Meteo
func (p *OpenMeteoProvider) FetchForecast(lat, lon float64, days int) ([]DailyWeather, error) {
	params := url.Values{}
	params.Set("latitude", fmt.Sprintf("%f", lat))
	params.Set("longitude", fmt.Sprintf("%f", lon))
	params.Set("daily", "temperature_2m_max,temperature_2m_min,temperature_2m_mean,precipitation_sum,precipitation_probability_max,rain_sum,snowfall_sum,weather_code")
	params.Set("forecast_days", fmt.Sprintf("%d", days))
	params.Set("temperature_unit", "celsius")
	params.Set("precipitation_unit", "mm")
	params.Set("timezone", "auto")

	reqURL := fmt.Sprintf("%s?%s", openMeteoForecastURL, params.Encode())

	resp, err := http.Get(reqURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch forecast: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("forecast API returned status %d", resp.StatusCode)
	}

	var data openMeteoResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return p.parseResponse(data, "forecast"), nil
}

// FetchHistorical fetches historical data from Open-Meteo Archive API
func (p *OpenMeteoProvider) FetchHistorical(lat, lon float64, start, end time.Time) ([]DailyWeather, error) {
	params := url.Values{}
	params.Set("latitude", fmt.Sprintf("%f", lat))
	params.Set("longitude", fmt.Sprintf("%f", lon))
	params.Set("start_date", start.Format("2006-01-02"))
	params.Set("end_date", end.Format("2006-01-02"))
	params.Set("daily", "temperature_2m_max,temperature_2m_min,temperature_2m_mean,precipitation_sum,rain_sum,snowfall_sum,weather_code")
	params.Set("temperature_unit", "celsius")
	params.Set("precipitation_unit", "mm")
	params.Set("timezone", "auto")

	reqURL := fmt.Sprintf("%s?%s", openMeteoHistoricalURL, params.Encode())

	resp, err := http.Get(reqURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch historical: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("historical API returned status %d", resp.StatusCode)
	}

	var data openMeteoResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return p.parseResponse(data, "actual"), nil
}

// parseResponse converts the API response to our internal format
func (p *OpenMeteoProvider) parseResponse(data openMeteoResponse, dataType string) []DailyWeather {
	var results []DailyWeather

	for i, dateStr := range data.Daily.Time {
		date, _ := time.Parse("2006-01-02", dateStr)

		weather := DailyWeather{
			Date:          date,
			DataType:      dataType,
			Provider:      p.Name(),
			TempHigh:      safeIndex(data.Daily.Temperature2mMax, i),
			TempLow:       safeIndex(data.Daily.Temperature2mMin, i),
			TempMean:      safeIndex(data.Daily.Temperature2mMean, i),
			PrecipTotalMM: safeIndex(data.Daily.PrecipitationSum, i),
			RainMM:        safeIndex(data.Daily.RainSum, i),
			SnowCM:        safeIndex(data.Daily.SnowfallSum, i),
			WeatherCode:   safeIndexInt(data.Daily.WeatherCode, i),
		}

		if len(data.Daily.PrecipitationProbability) > i {
			weather.PrecipProbability = data.Daily.PrecipitationProbability[i]
		}

		weather.Description = GetWeatherDescription(weather.WeatherCode)
		results = append(results, weather)
	}

	return results
}

// Helper functions to safely access slice indexes
func safeIndex(slice []float64, i int) float64 {
	if i < len(slice) {
		return slice[i]
	}
	return 0
}

func safeIndexInt(slice []int, i int) int {
	if i < len(slice) {
		return slice[i]
	}
	return 0
}
