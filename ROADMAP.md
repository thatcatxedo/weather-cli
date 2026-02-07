# Weather CLI Enhancement Roadmap

Enhancements focused on tracking historical and future high/low temperatures,
precipitation, and snowfall for Ophir, CO.

---

## Phase 1: Longer Historical Range

Unlock the full depth of Open-Meteo's archive (data back to 1940) to build a
rich local dataset for Ophir.

### 1.1 — `weather history` command

Add a dedicated `history` command separate from `fetch --history-days`. This
command is purpose-built for pulling large historical ranges and querying them.

```
weather history fetch --start 2020-10-01 --end 2021-05-31
weather history fetch --season 2023-2024
weather history show --start 2024-01-01 --end 2024-01-31
```

**What to build:**
- New `internal/cli/history.go` with `fetch` and `show` subcommands
- `--start` / `--end` date flags (YYYY-MM-DD)
- `--season` shorthand that expands to Oct 1 - May 31 for a given winter
  (e.g., `--season 2023-2024`)
- `--month` shorthand (e.g., `--month 2024-12`)
- Progress indicator for large fetches (Open-Meteo may need chunked requests
  for ranges > 1 year)

**Storage changes:**
- Add a `data_source` column or tag (`"archive"`) to distinguish bulk
  historical imports from daily fetches, so queries can differentiate
- Add an index on `(location_id, date, data_type)` for faster range queries

**API considerations:**
- Open-Meteo archive API has no hard rate limit but requests for very large
  date ranges (5+ years) should be chunked into 1-year blocks to avoid
  timeouts
- Consider a simple retry with backoff for transient errors

### 1.2 — Seasonal summaries

Once historical data is stored, compute summaries over it.

```
weather history summary --season 2023-2024
weather history summary --year 2024
```

**Output:**
- Date range covered
- Temperature: season high, season low, average high, average low
- Total precipitation (mm/in)
- Total snowfall (cm/in), count of snow days
- Biggest single-day snowfall, date it occurred
- Number of days below 0F, below 32F

**What to build:**
- New `internal/analysis/summary.go` with aggregation logic
- New DB query methods: `GetHistoryRange(locationID, start, end)` in
  `storage/sqlite.go`
- Formatting helpers for the summary table

### 1.3 — Year-over-year comparison

Compare the same period across multiple years.

```
weather history compare --month december --years 2020,2021,2022,2023,2024
weather history compare --season --years 2022-2023,2023-2024,2024-2025
```

**Output:**
- Side-by-side table: avg high, avg low, total snow, total precip per year
- Delta from the multi-year average
- Warmest/coldest/snowiest year highlighted

---

## Phase 2: Climate Normals / Baselines

Establish 30-year baseline averages so current conditions can be shown in
context ("today's high was 8F above normal").

### 2.1 — Compute normals from archived data

Use data fetched in Phase 1 to compute daily climate normals.

**What to build:**
- New `internal/analysis/normals.go`
- `weather normals compute` — processes all archived data and writes normals to
  a new `climate_normals` table
- Normals calculated per day-of-year (1-366) using a centered 15-day rolling
  window to smooth out noise

**New DB table — `climate_normals`:**
```sql
CREATE TABLE climate_normals (
    location_id INTEGER NOT NULL,
    day_of_year INTEGER NOT NULL,  -- 1-366
    avg_high       REAL,
    avg_low        REAL,
    avg_precip_mm  REAL,
    avg_snow_cm    REAL,
    record_high    REAL,
    record_high_year INTEGER,
    record_low     REAL,
    record_low_year  INTEGER,
    sample_years   INTEGER,        -- how many years of data
    computed_at    DATETIME,
    PRIMARY KEY (location_id, day_of_year)
);
```

**Computation approach:**
- For each day-of-year, gather all data within a +/-7 day window across all
  available years
- Compute mean high, mean low, mean precip, mean snow
- Track record high/low and the year they occurred
- Store `sample_years` so users know data depth (e.g., "based on 5 years" vs
  "based on 30 years")
- A 30-year window (1991-2020 or 1994-2023) is ideal but any data helps — the
  tool should work with whatever's been fetched

### 2.2 — Departure-from-normal display

Integrate normals into existing `show` and `fetch` output.

```
weather show forecast --normals
```

**Output changes:**
- Add columns or annotation lines showing the normal high/low for each date
- Show departure: `+8F above normal` / `-3F below normal`
- Color-code: warm anomalies in red/orange, cold anomalies in blue
- Show record high/low if today's forecast or observation is close to or
  exceeds a record

**Example output:**
```
Date         Provider        High    Low    Normal H/L    Departure
Mon Feb 10   openmeteo       38F     12F    32F / 8F      +6F / +4F
Tue Feb 11   openmeteo       25F      1F    32F / 8F      -7F / -7F  ← cold
```

### 2.3 — `weather normals show` command

Display normals on their own for planning purposes.

```
weather normals show --month march
weather normals show --date 2024-12-25
```

**Output:**
- Daily or monthly normal high, low, precip, snow
- Record high/low with year
- Average first/last freeze dates (stretch goal)

---

## Phase 3: Extended Forecast View

Open-Meteo supports 16-day forecasts. Make better use of this range and add
confidence context.

### 3.1 — Extend default forecast range

**Changes:**
- Bump default `--forecast-days` from 7 to 16 in `fetch.go`
- Add `--extended` flag as an alias for `--forecast-days 16` for convenience
- Update `show forecast` to display the full 16-day range by default

### 3.2 — Forecast confidence / ensemble data

Open-Meteo provides ensemble forecast models (51 members) that give a spread
of possible outcomes.

**New API call:**
- Endpoint: `https://ensemble-api.open-meteo.com/v1/ensemble`
- Parameters: `temperature_2m_max`, `temperature_2m_min`, `precipitation_sum`,
  `snowfall_sum`
- Returns 51 ensemble member values per day

**What to build:**
- New method `FetchEnsemble(lat, lon, days)` on `OpenMeteoProvider`
- Compute from ensemble members:
  - P10 / P50 / P90 for temp high, temp low, snow, precip
  - Spread (P90 - P10) as a confidence indicator
- New `ensemble_forecasts` table or additional columns on `daily_weather`

**Display:**
```
Date         High (P10/P50/P90)    Low (P10/P50/P90)    Snow (P10/P50/P90)
Mon Feb 10   34 / 38 / 42 F        10 / 14 / 18 F       0 / 0.5 / 2.0 cm
Tue Feb 11   28 / 32 / 38 F         5 / 10 / 15 F       1 / 4.0 / 8.5 cm  ← wide spread
```

- Flag days with high uncertainty (wide spread)
- Especially useful for snow forecasts beyond day 5 where spread is often large

### 3.3 — Multi-day storm tracking

When consecutive days show snow, aggregate them into storm totals.

```
weather show forecast --storms
```

**Output:**
- Identify runs of consecutive snow days
- Show storm total (cumulative snow over the event)
- Show storm duration and peak day
- Example: "Feb 11-13: Storm total 12-24cm (P10/P90), peak day Feb 12"

---

## Phase 4: Trend / Chart Output

Add visual representations of weather data directly in the terminal.

### 4.1 — ASCII temperature charts

```
weather chart temps --days 14
weather chart temps --month january
weather chart temps --season 2024-2025
```

**What to build:**
- New `internal/cli/chart.go`
- New dependency: a Go terminal charting library
  - Option A: `github.com/guptarohit/asciigraph` — simple line graphs, minimal
    dependency
  - Option B: `github.com/mum4k/termdash` — full dashboard widgets, heavier
  - **Recommendation: start with `asciigraph`** for simplicity, upgrade later
    if needed
- Plot high and low temps as two line series on the same chart
- X-axis: dates, Y-axis: temperature (F)
- Overlay the normal high/low as reference lines if normals are computed
  (Phase 2)
- Use color: red for highs, blue for lows, gray dashed for normals

**Example:**
```
Ophir CO — Temperature (F) — Past 14 Days
 45┤
 40┤          ╭─╮
 35┤    ╭─╮  ╭╯  ╰╮     ╭╮
 30┤╭──╯  ╰─╯    ╰─╮  ╭╯╰╮    High
 25┤                 ╰──╯   ╰╮
 20┤                         ╰─  ── Normal High (32F)
 15┤  ╭╮
 10┤╭╯ ╰─╮  ╭╮     ╭╮            Low
  5┤      ╰─╯ ╰───╯ ╰──╮
  0┤                     ╰─╮  ── Normal Low (8F)
 -5┤                       ╰──
   └──────────────────────────
    2/1  2/3  2/5  2/7  2/9  2/11
```

### 4.2 — Precipitation / snow bar charts

```
weather chart snow --season 2024-2025
weather chart precip --days 30
```

**What to build:**
- Vertical bar chart showing daily snowfall amounts
- Cumulative snowfall line overlaid on the bars
- Monthly precipitation totals as horizontal bars for longer ranges
- Color: cyan for snow, blue for rain

**Example:**
```
Ophir CO — Daily Snowfall (cm) — Season 2024-2025

 15┤        █
 12┤        █    █
  9┤   █    █    █         █
  6┤   █  █ █    █    █    █  █
  3┤ █ █  █ █  █ █  █ █  █ █  █
  0┤─█─█──█─█──█─█──█─█──█─█──█──
    Oct    Nov    Dec    Jan    Feb

  Season total: 187 cm (74 in)
  Normal:       210 cm (83 in)  — 89% of normal
```

### 4.3 — Sparkline summary in `show` output

Add compact inline sparklines to the existing `show` output for quick visual
scanning.

```
weather show forecast --spark
```

**Output:**
- After the table, show a one-line sparkline for high temps, low temps, and
  snow using Unicode block characters (▁▂▃▄▅▆▇█)
- Gives an instant visual sense of the trend without a full chart

**Example:**
```
  Highs: ▅▆▇▆▅▃▂▃▄▅▅▆▇▆▅▃  (25F — 42F)
   Lows: ▃▄▅▄▃▂▁▁▂▃▃▄▅▄▃▂  ( 5F — 20F)
   Snow: ▁▁▁▅▇▃▁▁▁▁▂▆█▃▁▁  ( 0  — 15cm)
```

### 4.4 — Data export

Export weather data to CSV or JSON for analysis in external tools (Excel,
R, Python, etc.).

```
weather export --format csv --start 2024-01-01 --end 2024-12-31 > ophir-2024.csv
weather export --format json --season 2024-2025 --location "Ophir CO"
weather export --format csv --forecast --days 16
```

**What to build:**
- New `internal/cli/export.go`
- Support formats: `csv`, `json`
- Same date range flags as `history`: `--start`, `--end`, `--season`, `--month`
- `--forecast` flag to export forecast data instead of historical
- `--include-normals` flag to add normal columns for comparison
- Output to stdout by default (pipe to file), or `--output` flag for direct file write

**CSV columns:**
```
date,location,provider,data_type,temp_high,temp_low,temp_mean,precip_mm,rain_mm,snow_cm,precip_prob,normal_high,normal_low
2024-01-15,Ophir CO,openmeteo,actual,28,5,16.5,2.3,0,1.8,0,32,8
```

**JSON structure:**
```json
{
  "location": "Ophir CO",
  "exported_at": "2025-02-06T10:30:00Z",
  "date_range": {"start": "2024-01-01", "end": "2024-12-31"},
  "records": [
    {"date": "2024-01-15", "provider": "openmeteo", "data_type": "actual", ...}
  ]
}
```

**Use cases:**
- Import into spreadsheet for custom charts
- Feed into Python/R for statistical analysis
- Backup local database to portable format
- Share data with others

---

## Phase 5: Web UI

Add a browser-based dashboard via `weather serve` subcommand. The web server
runs alongside the CLI — both share the same SQLite database and internal
packages.

### 5.1 — `weather serve` command

Start a local HTTP server that serves a web dashboard.

```
weather serve
weather serve --port 3000
weather serve --port 8080 --open   # opens browser automatically
```

**What to build:**
- New `internal/cli/serve.go` — Cobra command that starts the web server
- New `internal/web/` package — HTTP handlers, templates, static assets
- `--port` flag (default: 8080)
- `--open` flag to auto-launch browser
- Graceful shutdown on SIGINT/SIGTERM

**Architecture:**
```
cmd/weather/main.go
    └── cli.NewServeCmd()
            └── web.StartServer(dbPath, port)
                    ├── internal/storage (shared with CLI)
                    ├── internal/analysis (shared with CLI)
                    └── internal/web/
                            ├── server.go      # HTTP server setup
                            ├── handlers.go    # route handlers
                            ├── templates/     # HTML templates
                            └── static/        # CSS, JS, images
```

SQLite handles concurrent readers, so CLI commands (fetch, show) work while
the server runs.

### 5.2 — REST API endpoints

JSON API for the frontend to consume. Reuses existing storage query methods.

**Endpoints:**

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/locations` | List all tracked locations |
| GET | `/api/locations/:id` | Single location details |
| GET | `/api/locations/:id/forecast` | 16-day forecast |
| GET | `/api/locations/:id/history?days=30` | Historical data |
| GET | `/api/locations/:id/comparison?days=14` | Forecast vs actual |
| GET | `/api/locations/:id/normals?month=2` | Climate normals for month |
| GET | `/api/locations/:id/summary?season=2024-2025` | Season summary stats |

**Response format:**
```json
{
  "location": {"id": 1, "name": "Ophir CO", "lat": 37.8569, "lon": -107.8326},
  "forecast": [
    {
      "date": "2025-02-07",
      "provider": "openmeteo",
      "temp_high_f": 38,
      "temp_low_f": 12,
      "snow_cm": 2.5,
      "precip_prob": 60,
      "description": "Light snow",
      "normal_high_f": 32,
      "normal_low_f": 8,
      "departure_high": 6,
      "departure_low": 4
    }
  ]
}
```

**What to build:**
- `internal/web/handlers.go` — handler functions for each endpoint
- JSON marshaling with temperature conversion (C→F configurable)
- Query parameter parsing for date ranges, seasons, etc.
- Error responses with appropriate HTTP status codes

### 5.3 — Dashboard views

Server-rendered HTML pages with interactive charts.

**Pages:**

1. **Home / Dashboard** (`/`)
   - Location selector dropdown
   - Current conditions summary
   - 7-day forecast cards with icons
   - Sparkline trends for temp and snow
   - Departure from normal indicators

2. **Forecast Detail** (`/forecast`)
   - 16-day forecast table (like CLI `show forecast --normals`)
   - Temperature chart (high/low lines with normal bands)
   - Precipitation bar chart
   - Provider comparison toggle

3. **History** (`/history`)
   - Date range picker
   - Historical data table
   - Temperature trend chart
   - Cumulative snow/precip chart

4. **Season Summary** (`/season`)
   - Season selector (e.g., 2024-2025)
   - Stats cards: avg temps, total snow, extremes
   - Monthly breakdown
   - Comparison to normals

5. **Forecast Accuracy** (`/accuracy`)
   - Forecast vs actual comparison table
   - Provider accuracy metrics (MAE, bias)
   - Charts showing forecast error over time

**What to build:**
- HTML templates using Go `html/template`
- CSS (minimal, maybe Pico CSS or similar classless framework)
- Chart.js for interactive graphs
- htmx or Alpine.js for dynamic updates without full page reloads

### 5.4 — Frontend technology choices

Keep it simple — no build step required.

**Recommended stack:**
- **Templates:** Go `html/template` (built-in, no deps)
- **CSS:** [Pico CSS](https://picocss.com/) — classless, minimal, dark mode
- **Charts:** [Chart.js](https://www.chartjs.org/) via CDN
- **Interactivity:** [htmx](https://htmx.org/) — partial page updates, no JS framework
- **Icons:** Weather icons via CDN or embedded SVG

**Alternatives considered:**
- Alpine.js — more JS-heavy, overkill for this
- React/Vue — requires build tooling, too complex
- Tailwind — requires build step

**Static assets:**
- Embed in binary using Go 1.16+ `embed` directive
- Single binary deployment, no external files needed

```go
//go:embed static/* templates/*
var content embed.FS
```

### 5.5 — Weather icons and theming

Map WMO weather codes to visual icons.

**Icon mapping:**
| WMO Code | Condition | Icon |
|----------|-----------|------|
| 0 | Clear sky | ☀️ / 🌙 |
| 1-3 | Partly cloudy | ⛅ |
| 45, 48 | Fog | 🌫️ |
| 51-55 | Drizzle | 🌧️ |
| 61-65 | Rain | 🌧️ |
| 71-75 | Snow | 🌨️ |
| 80-82 | Rain showers | 🌦️ |
| 85-86 | Snow showers | 🌨️ |
| 95-99 | Thunderstorm | ⛈️ |

**Theming:**
- Light/dark mode toggle (respects system preference)
- Snow days highlighted in blue/cyan
- Temperature color scale: blue (cold) → white (freezing) → orange (warm)
- Departure from normal: red (above), blue (below)

---

## Implementation Priority

| Order | Item | Status | Notes |
|-------|------|--------|-------|
| 1 | 3.1 Extended forecast (16-day) | DONE | Default bumped to 16, `--extended` flag added |
| 2 | 1.1 `weather history` command | DONE | `history fetch/show` with `--start/--end/--season/--month`, chunked fetches |
| 3 | 1.2 Seasonal summaries | DONE | `history summary` with avg/record temps, total snow/precip, snow days |
| 4 | 2.1 Compute normals | DONE | `normals compute` — 15-day rolling window, records, sample years |
| 5 | 2.2 Departure-from-normal display | DONE | `show --normals` — color-coded H/L departure per row |
| 6 | 4.3 Sparklines in `show` | DONE | `show --spark` — Unicode sparklines for highs, lows, snow |
| 7 | 4.1 ASCII temperature charts | DONE | `chart temps` — dual-series high/low line chart via asciigraph |
| 8 | 4.2 Snow/precip bar charts | DONE | `chart snow` (daily + cumulative), `chart precip` (daily + breakdown) |
| 9 | 1.3 Year-over-year comparison | TODO | Needs multiple seasons of data |
| 10 | 3.2 Ensemble / confidence | TODO | New API + new table + display |
| 11 | 3.3 Storm tracking | TODO | Nice-to-have, builds on 3.2 |
| 12 | 4.4 Data export (CSV/JSON) | TODO | Zero deps, enables external analysis |
| 13 | 2.3 `normals show` command | DONE | `normals show --month/--date` (built alongside 2.1) |
| 14 | 5.1 `weather serve` command | TODO | HTTP server setup, Cobra command |
| 15 | 5.2 REST API endpoints | TODO | JSON API for locations, forecast, history, normals |
| 16 | 5.3 Dashboard views | TODO | HTML templates, Chart.js graphs |
| 17 | 5.4 Static assets + embed | TODO | Pico CSS, htmx, embedded in binary |
| 18 | 5.5 Weather icons + theming | TODO | WMO code icons, dark mode |

---

## Dependencies Added

| Package | Purpose | Size |
|---------|---------|------|
| `github.com/guptarohit/asciigraph` v0.7.3 | Line charts in terminal (chart command) | Tiny, no transitive deps |

Sparklines (4.3) use zero dependencies — raw Unicode block characters.

**Planned for web UI (Phase 5):**
| Package | Purpose | Size |
|---------|---------|------|
| `github.com/go-chi/chi/v5` | Lightweight HTTP router | Small, no deps |
| (none - stdlib) | Go `net/http` + `html/template` | Built-in |

External CDN (no Go deps):
- Pico CSS — classless styling
- Chart.js — interactive charts
- htmx — dynamic updates

---

## Files Added or Modified

**New files (added):**
- `internal/cli/history.go` — history fetch/show/summary commands
- `internal/cli/chart.go` — chart temps/snow/precip commands
- `internal/cli/normals.go` — normals compute/show commands
- `internal/analysis/summary.go` — seasonal aggregation logic
- `internal/analysis/normals.go` — climate normal computation (15-day rolling window)
- `internal/analysis/sparkline.go` — Unicode sparkline renderer

**Modified files:**
- `internal/storage/sqlite.go` — `climate_normals` table, `GetHistoryRange`,
  `HasHistoryData`, `GetNormal`, `GetNormalsRange`, `SaveNormals`,
  `GetAllHistoryForNormals`
- `internal/storage/models.go` — `ClimateNormal` struct
- `internal/cli/show.go` — `--normals` and `--spark` flags, normals-aware table
- `internal/cli/fetch.go` — default forecast days bumped to 16, `--extended` flag
- `cmd/weather/main.go` — registered `history`, `normals`, `chart` commands
- `go.mod` / `go.sum` — added `github.com/guptarohit/asciigraph` v0.7.3

**Remaining (for future items):**
- `internal/cli/export.go` — data export (CSV, JSON) — item 4.4
- `internal/cli/serve.go` — web server command — item 5.1
- `internal/web/server.go` — HTTP server setup, router — item 5.1
- `internal/web/handlers.go` — REST API handlers — item 5.2
- `internal/web/templates/*.html` — dashboard HTML templates — item 5.3
- `internal/web/static/` — CSS, JS, icons (embedded) — item 5.4
- `internal/providers/openmeteo.go` — ensemble API method — item 3.2
- `internal/providers/provider.go` — ensemble data struct — item 3.2
