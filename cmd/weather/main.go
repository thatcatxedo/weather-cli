package main

import (
	"os"
	"path/filepath"

	"github.com/fatih/color"
	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
	"github.com/thatcatxedo/weather-cli/internal/cli"
)

var (
	// Default location: Ophir CO
	defaultLat  = 37.8569
	defaultLon  = -107.8326
	defaultName = "Ophir CO"

	// Global flags
	latitude   float64
	longitude  float64
	locName    string
	dbPath     string
	fahrenheit bool
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "weather",
		Short: "Weather CLI - fetch and track weather data",
		Long: `A CLI tool for fetching weather data from multiple providers,
storing it in SQLite, and comparing forecast accuracy.

Focused on temperature and precipitation (especially snow) for
mountain locations like Ophir, CO.`,
	}

	// Global flags
	rootCmd.PersistentFlags().Float64Var(&latitude, "lat", defaultLat, "Latitude")
	rootCmd.PersistentFlags().Float64Var(&longitude, "lon", defaultLon, "Longitude")
	rootCmd.PersistentFlags().StringVar(&locName, "name", defaultName, "Location name")
	rootCmd.PersistentFlags().StringVar(&dbPath, "db", getDefaultDBPath(), "Database path")
	rootCmd.PersistentFlags().BoolVarP(&fahrenheit, "fahrenheit", "f", true, "Display in Fahrenheit (default true)")

	// Add commands
	rootCmd.AddCommand(cli.NewFetchCmd(&latitude, &longitude, &locName, &dbPath))
	rootCmd.AddCommand(cli.NewShowCmd(&latitude, &longitude, &locName, &dbPath, &fahrenheit))
	rootCmd.AddCommand(cli.NewCompareCmd(&latitude, &longitude, &locName, &dbPath, &fahrenheit))
	rootCmd.AddCommand(cli.NewProvidersCmd())
	rootCmd.AddCommand(cli.NewLocationsCmd(&dbPath))
	rootCmd.AddCommand(cli.NewHistoryCmd(&latitude, &longitude, &locName, &dbPath, &fahrenheit))
	rootCmd.AddCommand(cli.NewNormalsCmd(&latitude, &longitude, &locName, &dbPath, &fahrenheit))
	rootCmd.AddCommand(cli.NewChartCmd(&latitude, &longitude, &locName, &dbPath, &fahrenheit))
	rootCmd.AddCommand(cli.NewServeCmd(&dbPath, &fahrenheit))

	if err := rootCmd.Execute(); err != nil {
		color.Red("Error: %v", err)
		os.Exit(1)
	}
}

func getDefaultDBPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "weather.db"
	}
	return filepath.Join(home, ".weather-cli", "weather.db")
}

func init() {
	// Load .env file from multiple locations
	// 1. Current directory
	// 2. User's home directory
	// 3. ~/.weather-cli/
	godotenv.Load() // Current directory .env

	if home, err := os.UserHomeDir(); err == nil {
		godotenv.Load(filepath.Join(home, ".env"))
		godotenv.Load(filepath.Join(home, ".weather-cli", ".env"))
	}
}
