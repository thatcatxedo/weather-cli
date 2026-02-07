package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/thatcatxedo/weather-cli/internal/providers"
)

// NewProvidersCmd creates the providers command
func NewProvidersCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "providers",
		Short: "Show weather provider status",
		Long:  "Displays the status of configured weather data providers.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProviders()
		},
	}
}

func runProviders() error {
	line := strings.Repeat("═", 50)
	color.Cyan(line)
	color.Cyan("  Weather Provider Status")
	color.Cyan(line)
	fmt.Println()

	// Open-Meteo
	om := providers.NewOpenMeteoProvider()
	color.Green("  ✓ %s", om.Name())
	fmt.Println("    Available (no API key required)")
	fmt.Println("    Features:")
	fmt.Println("      • 16-day forecast (native daily)")
	fmt.Println("      • Historical data back to 1940")
	fmt.Println("      • Free, no rate limits for reasonable use")
	fmt.Println()

	// OpenWeatherMap
	apiKey := os.Getenv("WEATHER_API_KEY")
	if apiKey != "" {
		owm := providers.NewOpenWeatherMapProvider(apiKey)

		// Test if One Call is available by trying a minimal request
		color.Green("  ✓ %s", owm.Name())
		fmt.Println("    API key configured")

		// Try to determine which tier
		_, err := owm.FetchForecast(37.8569, -107.8326, 1)
		if err == nil {
			if owm.GetAPIMode() == "One Call 3.0" {
				color.Green("    Mode: One Call 3.0 (full features)")
				fmt.Println("    Features:")
				fmt.Println("      • 8-day forecast (native daily)")
				fmt.Println("      • Historical data available")
			} else {
				color.Yellow("    Mode: Free tier (5-day/3-hour)")
				fmt.Println("    Features:")
				fmt.Println("      • 5-day forecast (aggregated from 3-hour)")
				fmt.Println("      • No historical data")
				fmt.Println("    Note: One Call 3.0 requires separate activation")
			}
		} else {
			color.Yellow("    Status: Error testing API")
			fmt.Printf("    Error: %v\n", err)
		}
	} else {
		color.Red("  ✗ openweathermap")
		fmt.Println("    No API key configured")
		fmt.Println("    Set WEATHER_API_KEY environment variable")
	}

	fmt.Println()
	fmt.Println(strings.Repeat("─", 50))
	fmt.Println("  Environment Variables:")
	fmt.Println("    WEATHER_API_KEY - OpenWeatherMap API key")
	fmt.Println()

	return nil
}
