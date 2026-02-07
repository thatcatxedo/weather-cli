package providers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"
)

const (
	owmOneCallURL  = "https://api.openweathermap.org/data/3.0/onecall"
	owmForecastURL = "https://api.openweathermap.org/data/2.5/forecast"
)

// OpenWeatherMapProvider implements the Provider interface for OpenWeatherMap API
type OpenWeatherMapProvider struct {
	apiKey       string
	useOneCall   bool // Track if One Call API is available
	oneCallTried bool
}

// NewOpenWeatherMapProvider creates a new OpenWeatherMap provider
func NewOpenWeatherMapProvider(apiKey string) *OpenWeatherMapProvider {
	return &OpenWeatherMapProvider{
		apiKey:       apiKey,
		useOneCall:   true, // Optimistically try One Call first
		oneCallTried: false,
	}
}

// Name returns the provider identifier
func (p *OpenWeatherMapProvider) Name() string {
	return "openweathermap"
}

// IsAvailable checks if the provider has a valid API key
func (p *OpenWeatherMapProvider) IsAvailable() bool {
	return p.apiKey != ""
}

// GetAPIMode returns which API mode is being used
func (p *OpenWeatherMapProvider) GetAPIMode() string {
	if p.useOneCall {
		return "One Call 3.0"
	}
	return "Free tier (5-day/3-hour)"
}

// One Call API response structures
type owmOneCallResponse struct {
	Daily []struct {
		Dt   int64 `json:"dt"`
		Temp struct {
			Min float64 `json:"min"`
			Max float64 `json:"max"`
			Day float64 `json:"day"`
		} `json:"temp"`
		Weather []struct {
			Description string `json:"description"`
		} `json:"weather"`
		Pop   float64 `json:"pop"` // Probability of precipitation
		Rain  float64 `json:"rain"`
		Snow  float64 `json:"snow"`
	} `json:"daily"`
}

// Free tier forecast response
type owmForecastResponse struct {
	List []struct {
		Dt   int64 `json:"dt"`
		Main struct {
			Temp float64 `json:"temp"`
		} `json:"main"`
		Weather []struct {
			Description string `json:"description"`
		} `json:"weather"`
		Pop  float64 `json:"pop"`
		Rain struct {
			ThreeH float64 `json:"3h"`
		} `json:"rain"`
		Snow struct {
			ThreeH float64 `json:"3h"`
		} `json:"snow"`
		DtTxt string `json:"dt_txt"`
	} `json:"list"`
}

// FetchForecast fetches forecast data, trying One Call first, then falling back
func (p *OpenWeatherMapProvider) FetchForecast(lat, lon float64, days int) ([]DailyWeather, error) {
	if !p.IsAvailable() {
		return nil, fmt.Errorf("no API key configured")
	}

	// Try One Call 3.0 first (if not already failed)
	if p.useOneCall {
		data, err := p.tryOneCall(lat, lon, days)
		if err == nil {
			return data, nil
		}

		// One Call failed, mark as unavailable and log
		if !p.oneCallTried {
			log.Printf("OpenWeatherMap One Call 3.0 unavailable: %v", err)
			log.Printf("Falling back to free tier (5-day/3-hour forecast)")
			p.oneCallTried = true
		}
		p.useOneCall = false
	}

	// Fallback to free tier
	return p.tryFreeTier(lat, lon)
}

// tryOneCall attempts to use the One Call 3.0 API
func (p *OpenWeatherMapProvider) tryOneCall(lat, lon float64, days int) ([]DailyWeather, error) {
	params := url.Values{}
	params.Set("lat", fmt.Sprintf("%f", lat))
	params.Set("lon", fmt.Sprintf("%f", lon))
	params.Set("appid", p.apiKey)
	params.Set("units", "metric")
	params.Set("exclude", "minutely,hourly,alerts")

	reqURL := fmt.Sprintf("%s?%s", owmOneCallURL, params.Encode())

	resp, err := http.Get(reqURL)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	var data owmOneCallResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("decode failed: %w", err)
	}

	var results []DailyWeather
	for i, day := range data.Daily {
		if i >= days {
			break
		}

		date := time.Unix(day.Dt, 0)
		description := ""
		if len(day.Weather) > 0 {
			description = day.Weather[0].Description
		}

		results = append(results, DailyWeather{
			Date:              date,
			DataType:          "forecast",
			Provider:          p.Name(),
			TempHigh:          day.Temp.Max,
			TempLow:           day.Temp.Min,
			TempMean:          day.Temp.Day,
			PrecipProbability: int(day.Pop * 100),
			RainMM:            day.Rain,
			SnowCM:            day.Snow / 10, // API returns mm, convert to cm
			PrecipTotalMM:     day.Rain + day.Snow,
			Description:       description,
		})
	}

	return results, nil
}

// tryFreeTier uses the free 5-day/3-hour forecast API and aggregates to daily
func (p *OpenWeatherMapProvider) tryFreeTier(lat, lon float64) ([]DailyWeather, error) {
	params := url.Values{}
	params.Set("lat", fmt.Sprintf("%f", lat))
	params.Set("lon", fmt.Sprintf("%f", lon))
	params.Set("appid", p.apiKey)
	params.Set("units", "metric")

	reqURL := fmt.Sprintf("%s?%s", owmForecastURL, params.Encode())

	resp, err := http.Get(reqURL)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	var data owmForecastResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("decode failed: %w", err)
	}

	// Aggregate 3-hour intervals into daily data
	dailyData := make(map[string]*dailyAggregator)

	for _, item := range data.List {
		dateStr := item.DtTxt[:10] // "2024-02-06"

		if _, exists := dailyData[dateStr]; !exists {
			dailyData[dateStr] = &dailyAggregator{
				temps:       []float64{},
				rainMM:      0,
				snowMM:      0,
				pop:         0,
				description: "",
			}
		}

		agg := dailyData[dateStr]
		agg.temps = append(agg.temps, item.Main.Temp)
		agg.rainMM += item.Rain.ThreeH
		agg.snowMM += item.Snow.ThreeH
		if item.Pop > agg.pop {
			agg.pop = item.Pop
		}
		if len(item.Weather) > 0 && agg.description == "" {
			agg.description = item.Weather[0].Description
		}
	}

	// Convert to DailyWeather slice
	var results []DailyWeather
	for dateStr, agg := range dailyData {
		date, _ := time.Parse("2006-01-02", dateStr)

		var tempHigh, tempLow, tempMean float64
		if len(agg.temps) > 0 {
			tempHigh = agg.temps[0]
			tempLow = agg.temps[0]
			sum := 0.0
			for _, t := range agg.temps {
				if t > tempHigh {
					tempHigh = t
				}
				if t < tempLow {
					tempLow = t
				}
				sum += t
			}
			tempMean = sum / float64(len(agg.temps))
		}

		results = append(results, DailyWeather{
			Date:              date,
			DataType:          "forecast",
			Provider:          p.Name(),
			TempHigh:          tempHigh,
			TempLow:           tempLow,
			TempMean:          tempMean,
			PrecipProbability: int(agg.pop * 100),
			RainMM:            agg.rainMM,
			SnowCM:            agg.snowMM / 10, // Convert mm to cm
			PrecipTotalMM:     agg.rainMM + agg.snowMM,
			Description:       agg.description,
		})
	}

	return results, nil
}

// FetchHistorical is not available on free tier
func (p *OpenWeatherMapProvider) FetchHistorical(lat, lon float64, start, end time.Time) ([]DailyWeather, error) {
	if !p.useOneCall {
		return nil, fmt.Errorf("historical data requires One Call API subscription")
	}
	// One Call timemachine would go here if implemented
	return nil, fmt.Errorf("historical data not yet implemented for OpenWeatherMap")
}

// dailyAggregator helps aggregate 3-hour data into daily
type dailyAggregator struct {
	temps       []float64
	rainMM      float64
	snowMM      float64
	pop         float64
	description string
}
