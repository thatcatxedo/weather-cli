package cli

import (
	"github.com/spf13/cobra"
	"github.com/thatcatxedo/weather-cli/internal/web"
)

// NewServeCmd creates the serve command
func NewServeCmd(dbPath *string, fahrenheit *bool) *cobra.Command {
	var port int
	var open bool

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start web dashboard server",
		Long: `Starts a local HTTP server that serves a web dashboard for viewing
weather data. The dashboard provides:

- Location overview with current conditions
- 16-day extended forecast with charts
- Historical data exploration
- Season summaries and statistics

The server runs alongside the CLI - you can still use other commands
while the server is running.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return web.StartServer(*dbPath, port, *fahrenheit, open)
		},
	}

	cmd.Flags().IntVarP(&port, "port", "p", 8080, "Port to listen on")
	cmd.Flags().BoolVar(&open, "open", false, "Open browser automatically")

	return cmd
}
