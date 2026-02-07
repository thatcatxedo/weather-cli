package web

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/thatcatxedo/weather-cli/internal/storage"
)

//go:embed templates/* static/*
var content embed.FS

// Server holds the HTTP server state
type Server struct {
	db         *storage.DB
	fahrenheit bool
	templates  *template.Template
	mux        *http.ServeMux
}

// NewServer creates a new web server instance
func NewServer(db *storage.DB, fahrenheit bool) (*Server, error) {
	s := &Server{
		db:         db,
		fahrenheit: fahrenheit,
		mux:        http.NewServeMux(),
	}

	// Parse templates
	tmpl, err := template.ParseFS(content, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("failed to parse templates: %w", err)
	}
	s.templates = tmpl

	// Register routes
	s.registerRoutes()

	return s, nil
}

// registerRoutes sets up all HTTP routes
func (s *Server) registerRoutes() {
	// Static files
	s.mux.Handle("/static/", http.FileServer(http.FS(content)))

	// HTML pages
	s.mux.HandleFunc("/", s.handleIndex)
	s.mux.HandleFunc("/forecast", s.handleForecastPage)
	s.mux.HandleFunc("/history", s.handleHistoryPage)
	s.mux.HandleFunc("/season", s.handleSeasonPage)
	s.mux.HandleFunc("/charts", s.handleChartsPage)

	// API endpoints
	s.mux.HandleFunc("/api/locations", s.handleAPILocations)
	s.mux.HandleFunc("/api/locations/", s.handleAPILocationDetail)
}

// ServeHTTP implements http.Handler
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Add CORS headers for local development
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	s.mux.ServeHTTP(w, r)
}

// StartServer starts the HTTP server with graceful shutdown
func StartServer(dbPath string, port int, fahrenheit bool, openBrowser bool) error {
	// Open database
	db, err := storage.NewDB(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	// Create server
	server, err := NewServer(db, fahrenheit)
	if err != nil {
		return fmt.Errorf("failed to create server: %w", err)
	}

	// Create HTTP server
	addr := fmt.Sprintf(":%d", port)
	httpServer := &http.Server{
		Addr:         addr,
		Handler:      server,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Channel for shutdown signals
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	// Start server in goroutine
	go func() {
		url := fmt.Sprintf("http://localhost:%d", port)
		log.Printf("Starting weather dashboard at %s", url)
		log.Printf("Press Ctrl+C to stop")

		if openBrowser {
			openURL(url)
		}

		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// Wait for shutdown signal
	<-stop
	log.Println("\nShutting down server...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(ctx); err != nil {
		return fmt.Errorf("server shutdown failed: %w", err)
	}

	log.Println("Server stopped")
	return nil
}

// openURL opens a URL in the default browser
func openURL(url string) {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	default:
		return
	}

	cmd.Start()
}
