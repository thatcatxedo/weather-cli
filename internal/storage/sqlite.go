package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// DB wraps the SQLite database connection
type DB struct {
	conn *sql.DB
}

// NewDB creates a new database connection and initializes schema
func NewDB(dbPath string) (*DB, error) {
	// Ensure directory exists
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create db directory: %w", err)
	}

	conn, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	db := &DB{conn: conn}
	if err := db.initSchema(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return db, nil
}

// Close closes the database connection
func (db *DB) Close() error {
	return db.conn.Close()
}

// initSchema creates the database tables if they don't exist
func (db *DB) initSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS locations (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		latitude REAL NOT NULL,
		longitude REAL NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS daily_weather (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		location_id INTEGER NOT NULL,
		date TEXT NOT NULL,
		data_type TEXT NOT NULL,
		provider TEXT NOT NULL,
		temp_high REAL,
		temp_low REAL,
		temp_mean REAL,
		precip_total_mm REAL,
		rain_mm REAL,
		snow_cm REAL,
		precip_probability INTEGER,
		weather_code INTEGER,
		description TEXT,
		fetched_at DATETIME NOT NULL,
		FOREIGN KEY (location_id) REFERENCES locations(id)
	);

	CREATE INDEX IF NOT EXISTS idx_daily_location_date ON daily_weather(location_id, date);
	CREATE INDEX IF NOT EXISTS idx_daily_type ON daily_weather(data_type);
	CREATE INDEX IF NOT EXISTS idx_daily_provider ON daily_weather(provider);

	CREATE TABLE IF NOT EXISTS climate_normals (
		location_id INTEGER NOT NULL,
		day_of_year INTEGER NOT NULL,
		avg_high REAL,
		avg_low REAL,
		avg_precip_mm REAL,
		avg_snow_cm REAL,
		record_high REAL,
		record_high_year INTEGER,
		record_low REAL,
		record_low_year INTEGER,
		sample_years INTEGER,
		computed_at DATETIME,
		PRIMARY KEY (location_id, day_of_year),
		FOREIGN KEY (location_id) REFERENCES locations(id)
	);
	`

	_, err := db.conn.Exec(schema)
	return err
}

// GetOrCreateLocation retrieves or creates a location
func (db *DB) GetOrCreateLocation(name string, lat, lon float64) (*Location, error) {
	// Try to get existing
	var loc Location
	err := db.conn.QueryRow(
		"SELECT id, name, latitude, longitude, created_at FROM locations WHERE name = ?",
		name,
	).Scan(&loc.ID, &loc.Name, &loc.Latitude, &loc.Longitude, &loc.CreatedAt)

	if err == nil {
		return &loc, nil
	}

	if err != sql.ErrNoRows {
		return nil, fmt.Errorf("query failed: %w", err)
	}

	// Create new location
	result, err := db.conn.Exec(
		"INSERT INTO locations (name, latitude, longitude) VALUES (?, ?, ?)",
		name, lat, lon,
	)
	if err != nil {
		return nil, fmt.Errorf("insert failed: %w", err)
	}

	id, _ := result.LastInsertId()
	return &Location{
		ID:        id,
		Name:      name,
		Latitude:  lat,
		Longitude: lon,
		CreatedAt: time.Now(),
	}, nil
}

// GetAllLocations returns all tracked locations
func (db *DB) GetAllLocations() ([]Location, error) {
	rows, err := db.conn.Query(
		"SELECT id, name, latitude, longitude, created_at FROM locations ORDER BY name",
	)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	var locations []Location
	for rows.Next() {
		var loc Location
		if err := rows.Scan(&loc.ID, &loc.Name, &loc.Latitude, &loc.Longitude, &loc.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan failed: %w", err)
		}
		locations = append(locations, loc)
	}

	return locations, nil
}

// GetLocationByName retrieves a location by name
func (db *DB) GetLocationByName(name string) (*Location, error) {
	var loc Location
	err := db.conn.QueryRow(
		"SELECT id, name, latitude, longitude, created_at FROM locations WHERE name = ?",
		name,
	).Scan(&loc.ID, &loc.Name, &loc.Latitude, &loc.Longitude, &loc.CreatedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}

	return &loc, nil
}

// RemoveLocation removes a location and its weather data
func (db *DB) RemoveLocation(name string) error {
	// First get the location ID
	var locID int64
	err := db.conn.QueryRow("SELECT id FROM locations WHERE name = ?", name).Scan(&locID)
	if err == sql.ErrNoRows {
		return fmt.Errorf("location not found: %s", name)
	}
	if err != nil {
		return fmt.Errorf("query failed: %w", err)
	}

	// Delete weather data first (foreign key)
	_, err = db.conn.Exec("DELETE FROM daily_weather WHERE location_id = ?", locID)
	if err != nil {
		return fmt.Errorf("failed to delete weather data: %w", err)
	}

	// Delete location
	_, err = db.conn.Exec("DELETE FROM locations WHERE id = ?", locID)
	if err != nil {
		return fmt.Errorf("failed to delete location: %w", err)
	}

	return nil
}

// SaveWeatherData saves weather data records
func (db *DB) SaveWeatherData(records []DailyWeatherRecord) error {
	tx, err := db.conn.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT INTO daily_weather (
			location_id, date, data_type, provider,
			temp_high, temp_low, temp_mean,
			precip_total_mm, rain_mm, snow_cm, precip_probability,
			weather_code, description, fetched_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare statement: %w", err)
	}
	defer stmt.Close()

	for _, rec := range records {
		_, err := stmt.Exec(
			rec.LocationID, rec.Date, rec.DataType, rec.Provider,
			rec.TempHigh, rec.TempLow, rec.TempMean,
			rec.PrecipTotalMM, rec.RainMM, rec.SnowCM, rec.PrecipProbability,
			rec.WeatherCode, rec.Description, rec.FetchedAt,
		)
		if err != nil {
			return fmt.Errorf("failed to insert record: %w", err)
		}
	}

	return tx.Commit()
}

// GetForecast retrieves the latest forecast data for a location
func (db *DB) GetForecast(locationID int64, days int) ([]DailyWeatherRecord, error) {
	today := time.Now().Format("2006-01-02")

	rows, err := db.conn.Query(`
		SELECT DISTINCT date, provider, temp_high, temp_low, temp_mean,
			   precip_total_mm, rain_mm, snow_cm, precip_probability,
			   weather_code, description, fetched_at
		FROM daily_weather
		WHERE location_id = ? AND data_type = 'forecast' AND date >= ?
		GROUP BY date, provider
		HAVING fetched_at = MAX(fetched_at)
		ORDER BY date, provider
		LIMIT ?
	`, locationID, today, days*2) // *2 for multiple providers

	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	return scanWeatherRecords(rows, locationID, "forecast")
}

// GetHistory retrieves historical/actual data for a location
func (db *DB) GetHistory(locationID int64, days int) ([]DailyWeatherRecord, error) {
	endDate := time.Now().AddDate(0, 0, -2) // 2 day delay for actual data
	startDate := endDate.AddDate(0, 0, -days)

	rows, err := db.conn.Query(`
		SELECT DISTINCT date, provider, temp_high, temp_low, temp_mean,
			   precip_total_mm, rain_mm, snow_cm, precip_probability,
			   weather_code, description, fetched_at
		FROM daily_weather
		WHERE location_id = ? AND data_type = 'actual'
		  AND date >= ? AND date <= ?
		GROUP BY date, provider
		HAVING fetched_at = MAX(fetched_at)
		ORDER BY date DESC, provider
	`, locationID, startDate.Format("2006-01-02"), endDate.Format("2006-01-02"))

	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	return scanWeatherRecords(rows, locationID, "actual")
}

// GetForDate retrieves all weather data for a specific date
func (db *DB) GetForDate(locationID int64, date string) ([]DailyWeatherRecord, error) {
	rows, err := db.conn.Query(`
		SELECT date, provider, temp_high, temp_low, temp_mean,
			   precip_total_mm, rain_mm, snow_cm, precip_probability,
			   weather_code, description, fetched_at, data_type
		FROM daily_weather
		WHERE location_id = ? AND date = ?
		ORDER BY fetched_at DESC, provider
	`, locationID, date)

	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	var records []DailyWeatherRecord
	for rows.Next() {
		var rec DailyWeatherRecord
		rec.LocationID = locationID
		if err := rows.Scan(
			&rec.Date, &rec.Provider, &rec.TempHigh, &rec.TempLow, &rec.TempMean,
			&rec.PrecipTotalMM, &rec.RainMM, &rec.SnowCM, &rec.PrecipProbability,
			&rec.WeatherCode, &rec.Description, &rec.FetchedAt, &rec.DataType,
		); err != nil {
			return nil, fmt.Errorf("scan failed: %w", err)
		}
		records = append(records, rec)
	}

	return records, nil
}

// GetComparisonData retrieves forecast vs actual data for comparison
func (db *DB) GetComparisonData(locationID int64, days int) (map[string]map[string][]DailyWeatherRecord, error) {
	endDate := time.Now().AddDate(0, 0, -2) // 2 day delay
	startDate := endDate.AddDate(0, 0, -days)

	rows, err := db.conn.Query(`
		SELECT date, data_type, provider, temp_high, temp_low, temp_mean,
			   precip_total_mm, rain_mm, snow_cm, precip_probability,
			   weather_code, description, fetched_at
		FROM daily_weather
		WHERE location_id = ? AND date >= ? AND date <= ?
		ORDER BY date, data_type, provider, fetched_at
	`, locationID, startDate.Format("2006-01-02"), endDate.Format("2006-01-02"))

	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	// Map: date -> data_type -> []records
	result := make(map[string]map[string][]DailyWeatherRecord)

	for rows.Next() {
		var rec DailyWeatherRecord
		rec.LocationID = locationID
		if err := rows.Scan(
			&rec.Date, &rec.DataType, &rec.Provider,
			&rec.TempHigh, &rec.TempLow, &rec.TempMean,
			&rec.PrecipTotalMM, &rec.RainMM, &rec.SnowCM, &rec.PrecipProbability,
			&rec.WeatherCode, &rec.Description, &rec.FetchedAt,
		); err != nil {
			return nil, fmt.Errorf("scan failed: %w", err)
		}

		if result[rec.Date] == nil {
			result[rec.Date] = make(map[string][]DailyWeatherRecord)
		}
		result[rec.Date][rec.DataType] = append(result[rec.Date][rec.DataType], rec)
	}

	return result, nil
}

// GetHistoryRange retrieves historical/actual data for a location within a date range
func (db *DB) GetHistoryRange(locationID int64, startDate, endDate string) ([]DailyWeatherRecord, error) {
	rows, err := db.conn.Query(`
		SELECT DISTINCT date, provider, temp_high, temp_low, temp_mean,
			   precip_total_mm, rain_mm, snow_cm, precip_probability,
			   weather_code, description, fetched_at
		FROM daily_weather
		WHERE location_id = ? AND data_type = 'actual'
		  AND date >= ? AND date <= ?
		GROUP BY date, provider
		HAVING fetched_at = MAX(fetched_at)
		ORDER BY date, provider
	`, locationID, startDate, endDate)

	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	return scanWeatherRecords(rows, locationID, "actual")
}

// HasHistoryData checks if any historical data exists for a location in a date range
func (db *DB) HasHistoryData(locationID int64, startDate, endDate string) (int, error) {
	var count int
	err := db.conn.QueryRow(`
		SELECT COUNT(DISTINCT date) FROM daily_weather
		WHERE location_id = ? AND data_type = 'actual'
		  AND date >= ? AND date <= ?
	`, locationID, startDate, endDate).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("query failed: %w", err)
	}
	return count, nil
}

// SaveNormals saves or updates climate normals for a location
func (db *DB) SaveNormals(normals []ClimateNormal) error {
	tx, err := db.conn.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT OR REPLACE INTO climate_normals (
			location_id, day_of_year, avg_high, avg_low,
			avg_precip_mm, avg_snow_cm,
			record_high, record_high_year, record_low, record_low_year,
			sample_years, computed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare statement: %w", err)
	}
	defer stmt.Close()

	for _, n := range normals {
		_, err := stmt.Exec(
			n.LocationID, n.DayOfYear, n.AvgHigh, n.AvgLow,
			n.AvgPrecipMM, n.AvgSnowCM,
			n.RecordHigh, n.RecordHighYear, n.RecordLow, n.RecordLowYear,
			n.SampleYears, n.ComputedAt,
		)
		if err != nil {
			return fmt.Errorf("failed to insert normal: %w", err)
		}
	}

	return tx.Commit()
}

// GetNormal retrieves the climate normal for a specific day of year
func (db *DB) GetNormal(locationID int64, dayOfYear int) (*ClimateNormal, error) {
	var n ClimateNormal
	err := db.conn.QueryRow(`
		SELECT location_id, day_of_year, avg_high, avg_low,
			   avg_precip_mm, avg_snow_cm,
			   record_high, record_high_year, record_low, record_low_year,
			   sample_years, computed_at
		FROM climate_normals
		WHERE location_id = ? AND day_of_year = ?
	`, locationID, dayOfYear).Scan(
		&n.LocationID, &n.DayOfYear, &n.AvgHigh, &n.AvgLow,
		&n.AvgPrecipMM, &n.AvgSnowCM,
		&n.RecordHigh, &n.RecordHighYear, &n.RecordLow, &n.RecordLowYear,
		&n.SampleYears, &n.ComputedAt,
	)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// GetNormalsRange retrieves climate normals for a range of days-of-year
func (db *DB) GetNormalsRange(locationID int64, startDOY, endDOY int) (map[int]*ClimateNormal, error) {
	var rows *sql.Rows
	var err error

	if startDOY <= endDOY {
		rows, err = db.conn.Query(`
			SELECT location_id, day_of_year, avg_high, avg_low,
				   avg_precip_mm, avg_snow_cm,
				   record_high, record_high_year, record_low, record_low_year,
				   sample_years, computed_at
			FROM climate_normals
			WHERE location_id = ? AND day_of_year >= ? AND day_of_year <= ?
		`, locationID, startDOY, endDOY)
	} else {
		// Wraps around year boundary (e.g., Oct-May: DOY 274 to DOY 151)
		rows, err = db.conn.Query(`
			SELECT location_id, day_of_year, avg_high, avg_low,
				   avg_precip_mm, avg_snow_cm,
				   record_high, record_high_year, record_low, record_low_year,
				   sample_years, computed_at
			FROM climate_normals
			WHERE location_id = ? AND (day_of_year >= ? OR day_of_year <= ?)
		`, locationID, startDOY, endDOY)
	}

	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	result := make(map[int]*ClimateNormal)
	for rows.Next() {
		var n ClimateNormal
		if err := rows.Scan(
			&n.LocationID, &n.DayOfYear, &n.AvgHigh, &n.AvgLow,
			&n.AvgPrecipMM, &n.AvgSnowCM,
			&n.RecordHigh, &n.RecordHighYear, &n.RecordLow, &n.RecordLowYear,
			&n.SampleYears, &n.ComputedAt,
		); err != nil {
			return nil, fmt.Errorf("scan failed: %w", err)
		}
		result[n.DayOfYear] = &n
	}

	return result, nil
}

// GetAllHistoryForNormals retrieves all actual data for a location, grouped for normals computation
func (db *DB) GetAllHistoryForNormals(locationID int64) ([]DailyWeatherRecord, error) {
	rows, err := db.conn.Query(`
		SELECT date, provider, temp_high, temp_low, temp_mean,
			   precip_total_mm, rain_mm, snow_cm, precip_probability,
			   weather_code, description, fetched_at
		FROM daily_weather
		WHERE location_id = ? AND data_type = 'actual'
		GROUP BY date, provider
		HAVING fetched_at = MAX(fetched_at)
		ORDER BY date
	`, locationID)

	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	return scanWeatherRecords(rows, locationID, "actual")
}

// scanWeatherRecords is a helper to scan weather records from rows
func scanWeatherRecords(rows *sql.Rows, locationID int64, dataType string) ([]DailyWeatherRecord, error) {
	var records []DailyWeatherRecord
	for rows.Next() {
		var rec DailyWeatherRecord
		rec.LocationID = locationID
		rec.DataType = dataType
		if err := rows.Scan(
			&rec.Date, &rec.Provider, &rec.TempHigh, &rec.TempLow, &rec.TempMean,
			&rec.PrecipTotalMM, &rec.RainMM, &rec.SnowCM, &rec.PrecipProbability,
			&rec.WeatherCode, &rec.Description, &rec.FetchedAt,
		); err != nil {
			return nil, fmt.Errorf("scan failed: %w", err)
		}
		records = append(records, rec)
	}
	return records, nil
}
