package web

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/thatcatxedo/weather-cli/internal/analysis"
	"github.com/thatcatxedo/weather-cli/internal/storage"
)

// Temperature conversion
func toF(c float64) float64 {
	return c*9/5 + 32
}

// API response types
type LocationResponse struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lon"`
}

type ForecastRecord struct {
	Date           string  `json:"date"`
	Provider       string  `json:"provider"`
	TempHigh       float64 `json:"temp_high"`
	TempLow        float64 `json:"temp_low"`
	SnowCM         float64 `json:"snow_cm"`
	RainMM         float64 `json:"rain_mm"`
	PrecipProb     int     `json:"precip_prob"`
	Description    string  `json:"description"`
	WeatherCode    int     `json:"weather_code"`
	NormalHigh     float64 `json:"normal_high,omitempty"`
	NormalLow      float64 `json:"normal_low,omitempty"`
	DepartureHigh  float64 `json:"departure_high,omitempty"`
	DepartureLow   float64 `json:"departure_low,omitempty"`
}

type ForecastResponse struct {
	Location LocationResponse `json:"location"`
	Unit     string           `json:"unit"`
	Data     []ForecastRecord `json:"data"`
}

type SummaryResponse struct {
	Location     LocationResponse        `json:"location"`
	Unit         string                  `json:"unit"`
	Summary      analysis.SeasonSummary  `json:"summary"`
}

// handleAPILocations returns all locations as JSON
func (s *Server) handleAPILocations(w http.ResponseWriter, r *http.Request) {
	locations, err := s.db.GetAllLocations()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	response := make([]LocationResponse, len(locations))
	for i, loc := range locations {
		response[i] = LocationResponse{
			ID:        loc.ID,
			Name:      loc.Name,
			Latitude:  loc.Latitude,
			Longitude: loc.Longitude,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// handleAPILocationDetail handles /api/locations/{id}/...
func (s *Server) handleAPILocationDetail(w http.ResponseWriter, r *http.Request) {
	// Parse path: /api/locations/{id}/{action}
	path := strings.TrimPrefix(r.URL.Path, "/api/locations/")
	parts := strings.Split(path, "/")

	if len(parts) < 1 || parts[0] == "" {
		http.Error(w, "location ID required", http.StatusBadRequest)
		return
	}

	locationID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		http.Error(w, "invalid location ID", http.StatusBadRequest)
		return
	}

	action := "forecast"
	if len(parts) > 1 {
		action = parts[1]
	}

	switch action {
	case "forecast":
		s.handleAPIForecast(w, r, locationID)
	case "history":
		s.handleAPIHistory(w, r, locationID)
	case "summary":
		s.handleAPISummary(w, r, locationID)
	case "normals":
		s.handleAPINormals(w, r, locationID)
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
	}
}

// handleAPIForecast returns forecast data for a location
func (s *Server) handleAPIForecast(w http.ResponseWriter, r *http.Request, locationID int64) {
	days := 16
	if d := r.URL.Query().Get("days"); d != "" {
		if parsed, err := strconv.Atoi(d); err == nil {
			days = parsed
		}
	}

	// Get location info
	locations, err := s.db.GetAllLocations()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var location *storage.Location
	for _, loc := range locations {
		if loc.ID == locationID {
			location = &loc
			break
		}
	}

	if location == nil {
		http.Error(w, "location not found", http.StatusNotFound)
		return
	}

	// Get forecast
	records, err := s.db.GetForecast(locationID, days)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Get normals for departure calculation
	today := time.Now()
	startDOY := today.YearDay()
	endDOY := today.AddDate(0, 0, days).YearDay()
	normals, _ := s.db.GetNormalsRange(locationID, startDOY, endDOY)

	// Build response
	unit := "C"
	if s.fahrenheit {
		unit = "F"
	}

	data := make([]ForecastRecord, len(records))
	for i, rec := range records {
		high := rec.TempHigh
		low := rec.TempLow
		if s.fahrenheit {
			high = toF(high)
			low = toF(low)
		}

		fr := ForecastRecord{
			Date:        rec.Date,
			Provider:    rec.Provider,
			TempHigh:    high,
			TempLow:     low,
			SnowCM:      rec.SnowCM,
			RainMM:      rec.RainMM,
			PrecipProb:  rec.PrecipProbability,
			Description: rec.Description,
			WeatherCode: rec.WeatherCode,
		}

		// Add normal departure if available
		if date, err := time.Parse("2006-01-02", rec.Date); err == nil {
			if normal, ok := normals[date.YearDay()]; ok && normal != nil {
				nh := normal.AvgHigh
				nl := normal.AvgLow
				if s.fahrenheit {
					nh = toF(nh)
					nl = toF(nl)
				}
				fr.NormalHigh = nh
				fr.NormalLow = nl
				fr.DepartureHigh = high - nh
				fr.DepartureLow = low - nl
			}
		}

		data[i] = fr
	}

	response := ForecastResponse{
		Location: LocationResponse{
			ID:        location.ID,
			Name:      location.Name,
			Latitude:  location.Latitude,
			Longitude: location.Longitude,
		},
		Unit: unit,
		Data: data,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// handleAPIHistory returns historical data for a location
func (s *Server) handleAPIHistory(w http.ResponseWriter, r *http.Request, locationID int64) {
	days := 30
	if d := r.URL.Query().Get("days"); d != "" {
		if parsed, err := strconv.Atoi(d); err == nil {
			days = parsed
		}
	}

	// Check for date range
	startDate := r.URL.Query().Get("start")
	endDate := r.URL.Query().Get("end")

	var records []storage.DailyWeatherRecord
	var err error

	if startDate != "" && endDate != "" {
		records, err = s.db.GetHistoryRange(locationID, startDate, endDate)
	} else {
		records, err = s.db.GetHistory(locationID, days)
	}

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Get location info
	locations, _ := s.db.GetAllLocations()
	var location *storage.Location
	for _, loc := range locations {
		if loc.ID == locationID {
			location = &loc
			break
		}
	}

	if location == nil {
		http.Error(w, "location not found", http.StatusNotFound)
		return
	}

	unit := "C"
	if s.fahrenheit {
		unit = "F"
	}

	data := make([]ForecastRecord, len(records))
	for i, rec := range records {
		high := rec.TempHigh
		low := rec.TempLow
		if s.fahrenheit {
			high = toF(high)
			low = toF(low)
		}

		data[i] = ForecastRecord{
			Date:        rec.Date,
			Provider:    rec.Provider,
			TempHigh:    high,
			TempLow:     low,
			SnowCM:      rec.SnowCM,
			RainMM:      rec.RainMM,
			PrecipProb:  rec.PrecipProbability,
			Description: rec.Description,
			WeatherCode: rec.WeatherCode,
		}
	}

	response := ForecastResponse{
		Location: LocationResponse{
			ID:        location.ID,
			Name:      location.Name,
			Latitude:  location.Latitude,
			Longitude: location.Longitude,
		},
		Unit: unit,
		Data: data,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// handleAPISummary returns season summary for a location
func (s *Server) handleAPISummary(w http.ResponseWriter, r *http.Request, locationID int64) {
	// Default to current season (Oct 1 - May 31)
	now := time.Now()
	var startDate, endDate string

	if season := r.URL.Query().Get("season"); season != "" {
		// Parse season like "2024-2025"
		parts := strings.Split(season, "-")
		if len(parts) == 2 {
			startDate = parts[0] + "-10-01"
			endDate = parts[1] + "-05-31"
		}
	} else {
		// Default to current season
		year := now.Year()
		if now.Month() < 10 {
			year--
		}
		startDate = strconv.Itoa(year) + "-10-01"
		endDate = strconv.Itoa(year+1) + "-05-31"
	}

	records, err := s.db.GetHistoryRange(locationID, startDate, endDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	summary := analysis.ComputeSummary(records)

	// Get location info
	locations, _ := s.db.GetAllLocations()
	var location *storage.Location
	for _, loc := range locations {
		if loc.ID == locationID {
			location = &loc
			break
		}
	}

	if location == nil {
		http.Error(w, "location not found", http.StatusNotFound)
		return
	}

	// Convert temperatures if fahrenheit
	if s.fahrenheit {
		summary.AvgHigh = toF(summary.AvgHigh)
		summary.AvgLow = toF(summary.AvgLow)
		summary.SeasonHigh = toF(summary.SeasonHigh)
		summary.SeasonLow = toF(summary.SeasonLow)
	}

	unit := "C"
	if s.fahrenheit {
		unit = "F"
	}

	response := SummaryResponse{
		Location: LocationResponse{
			ID:        location.ID,
			Name:      location.Name,
			Latitude:  location.Latitude,
			Longitude: location.Longitude,
		},
		Unit:    unit,
		Summary: summary,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// Page data types
type PageData struct {
	Title      string
	Locations  []storage.Location
	Location   *storage.Location
	Fahrenheit bool
	Unit       string
}

// handleIndex renders the dashboard page
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	locations, _ := s.db.GetAllLocations()

	unit := "C"
	if s.fahrenheit {
		unit = "F"
	}

	data := PageData{
		Title:      "Weather Dashboard",
		Locations:  locations,
		Fahrenheit: s.fahrenheit,
		Unit:       unit,
	}

	s.templates.ExecuteTemplate(w, "index.html", data)
}

// handleForecastPage renders the forecast page
func (s *Server) handleForecastPage(w http.ResponseWriter, r *http.Request) {
	locations, _ := s.db.GetAllLocations()

	unit := "C"
	if s.fahrenheit {
		unit = "F"
	}

	data := PageData{
		Title:      "Extended Forecast",
		Locations:  locations,
		Fahrenheit: s.fahrenheit,
		Unit:       unit,
	}

	s.templates.ExecuteTemplate(w, "forecast.html", data)
}

// handleHistoryPage renders the history page
func (s *Server) handleHistoryPage(w http.ResponseWriter, r *http.Request) {
	locations, _ := s.db.GetAllLocations()

	unit := "C"
	if s.fahrenheit {
		unit = "F"
	}

	data := PageData{
		Title:      "Historical Data",
		Locations:  locations,
		Fahrenheit: s.fahrenheit,
		Unit:       unit,
	}

	s.templates.ExecuteTemplate(w, "history.html", data)
}

// handleSeasonPage renders the season summary page
func (s *Server) handleSeasonPage(w http.ResponseWriter, r *http.Request) {
	locations, _ := s.db.GetAllLocations()

	unit := "C"
	if s.fahrenheit {
		unit = "F"
	}

	data := PageData{
		Title:      "Season Summary",
		Locations:  locations,
		Fahrenheit: s.fahrenheit,
		Unit:       unit,
	}

	s.templates.ExecuteTemplate(w, "season.html", data)
}

// handleChartsPage renders the time series charts page
func (s *Server) handleChartsPage(w http.ResponseWriter, r *http.Request) {
	locations, _ := s.db.GetAllLocations()

	unit := "C"
	if s.fahrenheit {
		unit = "F"
	}

	data := PageData{
		Title:      "Time Series Analysis",
		Locations:  locations,
		Fahrenheit: s.fahrenheit,
		Unit:       unit,
	}

	s.templates.ExecuteTemplate(w, "charts.html", data)
}

// handleAPINormals returns climate normals for a location
func (s *Server) handleAPINormals(w http.ResponseWriter, r *http.Request, locationID int64) {
	// Default to full year
	startDOY := 1
	endDOY := 365

	if month := r.URL.Query().Get("month"); month != "" {
		if m, err := strconv.Atoi(month); err == nil && m >= 1 && m <= 12 {
			// Calculate DOY range for month
			year := time.Now().Year()
			start := time.Date(year, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
			end := start.AddDate(0, 1, -1)
			startDOY = start.YearDay()
			endDOY = end.YearDay()
		}
	}

	normals, err := s.db.GetNormalsRange(locationID, startDOY, endDOY)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Get location info
	locations, _ := s.db.GetAllLocations()
	var location *storage.Location
	for _, loc := range locations {
		if loc.ID == locationID {
			location = &loc
			break
		}
	}

	if location == nil {
		http.Error(w, "location not found", http.StatusNotFound)
		return
	}

	unit := "C"
	if s.fahrenheit {
		unit = "F"
	}

	// Convert to slice for JSON
	type NormalRecord struct {
		DayOfYear      int     `json:"day_of_year"`
		Date           string  `json:"date"`
		AvgHigh        float64 `json:"avg_high"`
		AvgLow         float64 `json:"avg_low"`
		AvgPrecipMM    float64 `json:"avg_precip_mm"`
		AvgSnowCM      float64 `json:"avg_snow_cm"`
		RecordHigh     float64 `json:"record_high"`
		RecordHighYear int     `json:"record_high_year"`
		RecordLow      float64 `json:"record_low"`
		RecordLowYear  int     `json:"record_low_year"`
		SampleYears    int     `json:"sample_years"`
	}

	data := []NormalRecord{}
	year := time.Now().Year()
	for doy := startDOY; doy <= endDOY; doy++ {
		if normal, ok := normals[doy]; ok && normal != nil {
			date := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, doy-1)

			avgHigh := normal.AvgHigh
			avgLow := normal.AvgLow
			recHigh := normal.RecordHigh
			recLow := normal.RecordLow

			if s.fahrenheit {
				avgHigh = toF(avgHigh)
				avgLow = toF(avgLow)
				recHigh = toF(recHigh)
				recLow = toF(recLow)
			}

			data = append(data, NormalRecord{
				DayOfYear:      doy,
				Date:           date.Format("Jan 2"),
				AvgHigh:        avgHigh,
				AvgLow:         avgLow,
				AvgPrecipMM:    normal.AvgPrecipMM,
				AvgSnowCM:      normal.AvgSnowCM,
				RecordHigh:     recHigh,
				RecordHighYear: normal.RecordHighYear,
				RecordLow:      recLow,
				RecordLowYear:  normal.RecordLowYear,
				SampleYears:    normal.SampleYears,
			})
		}
	}

	response := struct {
		Location LocationResponse `json:"location"`
		Unit     string           `json:"unit"`
		Data     []NormalRecord   `json:"data"`
	}{
		Location: LocationResponse{
			ID:        location.ID,
			Name:      location.Name,
			Latitude:  location.Latitude,
			Longitude: location.Longitude,
		},
		Unit: unit,
		Data: data,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
