package cli

import (
	"fmt"
	"os"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/thatcatxedo/weather-cli/internal/providers"
	"github.com/thatcatxedo/weather-cli/internal/storage"
)

// NewFetchCmd creates the fetch command
func NewFetchCmd(lat, lon *float64, name, dbPath *string) *cobra.Command {
	var providerName string
	var forecastDays int
	var historyDays int
	var allLocations bool
	var locationName string
	var extended bool

	cmd := &cobra.Command{
		Use:   "fetch",
		Short: "Fetch weather data from providers",
		Long:  "Fetches forecast and historical weather data and stores it in the database.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if extended {
				forecastDays = 16
			}
			if allLocations {
				return runFetchAll(*dbPath, providerName, forecastDays, historyDays)
			}
			if locationName != "" {
				return runFetchByName(*dbPath, locationName, providerName, forecastDays, historyDays)
			}
			return runFetch(*lat, *lon, *name, *dbPath, providerName, forecastDays, historyDays)
		},
	}

	cmd.Flags().StringVarP(&providerName, "provider", "p", "", "Specific provider (openmeteo, openweathermap)")
	cmd.Flags().IntVar(&forecastDays, "forecast-days", 16, "Number of forecast days (max 16)")
	cmd.Flags().BoolVar(&extended, "extended", false, "Alias for --forecast-days 16")
	cmd.Flags().IntVar(&historyDays, "history-days", 7, "Number of history days")
	cmd.Flags().BoolVarP(&allLocations, "all", "a", false, "Fetch for all saved locations")
	cmd.Flags().StringVarP(&locationName, "location", "l", "", "Fetch for a specific saved location by name")

	return cmd
}

func runFetchAll(dbPath, providerName string, forecastDays, historyDays int) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	locations, err := db.GetAllLocations()
	if err != nil {
		return fmt.Errorf("failed to get locations: %w", err)
	}

	if len(locations) == 0 {
		color.Yellow("No locations configured. Add one with:")
		fmt.Println("  weather locations add \"City Name\" --lat 40.7128 --lon -74.0060")
		return nil
	}

	color.Cyan("Fetching weather data for %d locations...\n", len(locations))

	for _, loc := range locations {
		fmt.Println()
		if err := runFetch(loc.Latitude, loc.Longitude, loc.Name, dbPath, providerName, forecastDays, historyDays); err != nil {
			color.Red("Error fetching %s: %v", loc.Name, err)
		}
	}

	return nil
}

func runFetchByName(dbPath, locationName, providerName string, forecastDays, historyDays int) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetLocationByName(locationName)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}
	if loc == nil {
		return fmt.Errorf("location not found: %s", locationName)
	}

	return runFetch(loc.Latitude, loc.Longitude, loc.Name, dbPath, providerName, forecastDays, historyDays)
}

func runFetch(lat, lon float64, name, dbPath, providerName string, forecastDays, historyDays int) error {
	// Open database
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	// Get or create location
	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to get location: %w", err)
	}

	color.Cyan("Fetching weather data for %s (%.4f, %.4f)", name, lat, lon)
	fmt.Println()

	// Initialize providers
	var providerList []providers.Provider

	if providerName == "" || providerName == "openmeteo" {
		providerList = append(providerList, providers.NewOpenMeteoProvider())
	}

	if providerName == "" || providerName == "openweathermap" {
		apiKey := os.Getenv("WEATHER_API_KEY")
		if apiKey != "" {
			providerList = append(providerList, providers.NewOpenWeatherMapProvider(apiKey))
		} else if providerName == "openweathermap" {
			return fmt.Errorf("WEATHER_API_KEY environment variable required for OpenWeatherMap")
		}
	}

	if len(providerList) == 0 {
		return fmt.Errorf("no providers available")
	}

	var allRecords []storage.DailyWeatherRecord

	for _, p := range providerList {
		provColor := color.New(color.FgYellow)
		provColor.Printf("  %s:\n", p.Name())

		// Fetch forecast
		forecast, err := p.FetchForecast(lat, lon, forecastDays)
		if err != nil {
			color.Red("    Forecast: %v", err)
		} else {
			color.Green("    Forecast: %d days", len(forecast))
			for _, data := range forecast {
				allRecords = append(allRecords, storage.FromProviderData(loc.ID, data))
			}
		}

		// Fetch historical (only Open-Meteo supports this for free)
		if p.Name() == "openmeteo" {
			end := time.Now().AddDate(0, 0, -2)   // 2 day delay
			start := end.AddDate(0, 0, -historyDays)

			history, err := p.FetchHistorical(lat, lon, start, end)
			if err != nil {
				color.Red("    History: %v", err)
			} else {
				color.Green("    History: %d days", len(history))
				for _, data := range history {
					allRecords = append(allRecords, storage.FromProviderData(loc.ID, data))
				}
			}
		}
	}

	// Save to database
	if len(allRecords) > 0 {
		if err := db.SaveWeatherData(allRecords); err != nil {
			return fmt.Errorf("failed to save data: %w", err)
		}
		fmt.Println()
		color.Green("Saved %d records to database", len(allRecords))
	}

	return nil
}
