package cli

import (
	"fmt"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/thatcatxedo/weather-cli/internal/storage"
)

// NewLocationsCmd creates the locations command
func NewLocationsCmd(dbPath *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "locations",
		Short: "Manage tracked locations",
		Long:  "List, add, or remove locations to track weather for.",
	}

	cmd.AddCommand(newLocationsListCmd(dbPath))
	cmd.AddCommand(newLocationsAddCmd(dbPath))
	cmd.AddCommand(newLocationsRemoveCmd(dbPath))

	return cmd
}

func newLocationsListCmd(dbPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all tracked locations",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLocationsList(*dbPath)
		},
	}
}

func newLocationsAddCmd(dbPath *string) *cobra.Command {
	var lat, lon float64

	cmd := &cobra.Command{
		Use:   "add [name]",
		Short: "Add a new location",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLocationsAdd(*dbPath, args[0], lat, lon)
		},
	}

	cmd.Flags().Float64Var(&lat, "lat", 0, "Latitude (required)")
	cmd.Flags().Float64Var(&lon, "lon", 0, "Longitude (required)")
	cmd.MarkFlagRequired("lat")
	cmd.MarkFlagRequired("lon")

	return cmd
}

func newLocationsRemoveCmd(dbPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "remove [name]",
		Short: "Remove a location",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLocationsRemove(*dbPath, args[0])
		},
	}
}

func runLocationsList(dbPath string) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	locations, err := db.GetAllLocations()
	if err != nil {
		return err
	}

	if len(locations) == 0 {
		color.Yellow("No locations configured. Add one with:")
		fmt.Println("  weather locations add \"City Name\" --lat 40.7128 --lon -74.0060")
		return nil
	}

	line := strings.Repeat("═", 60)
	color.Cyan(line)
	color.Cyan("  Tracked Locations")
	color.Cyan(line)
	fmt.Println()

	headerFmt := color.New(color.FgHiWhite).SprintfFunc()
	fmt.Println(headerFmt("  %-25s %12s %12s", "Name", "Latitude", "Longitude"))
	fmt.Println(strings.Repeat("─", 60))

	for _, loc := range locations {
		fmt.Printf("  %-25s %12.4f %12.4f\n", loc.Name, loc.Latitude, loc.Longitude)
	}

	fmt.Println()
	return nil
}

func runLocationsAdd(dbPath, name string, lat, lon float64) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	loc, err := db.GetOrCreateLocation(name, lat, lon)
	if err != nil {
		return fmt.Errorf("failed to add location: %w", err)
	}

	color.Green("Added location: %s (%.4f, %.4f)", loc.Name, loc.Latitude, loc.Longitude)
	return nil
}

func runLocationsRemove(dbPath, name string) error {
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	if err := db.RemoveLocation(name); err != nil {
		return fmt.Errorf("failed to remove location: %w", err)
	}

	color.Green("Removed location: %s", name)
	return nil
}
