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

## Implementation Priority

| Order | Item | Effort | Value | Notes |
|-------|------|--------|-------|-------|
| 1 | 3.1 Extended forecast (16-day) | Small | Quick win | One-line default change + flag |
| 2 | 1.1 `history fetch` command | Medium | High | Foundation for everything else |
| 3 | 1.2 Seasonal summaries | Medium | High | Immediate payoff once data exists |
| 4 | 2.1 Compute normals | Medium | High | Requires Phase 1 data |
| 5 | 2.2 Departure-from-normal display | Small | High | Integrates into existing output |
| 6 | 4.3 Sparklines in `show` | Small | Medium | No new dependency, quick add |
| 7 | 4.1 ASCII temperature charts | Medium | Medium | New dependency (asciigraph) |
| 8 | 4.2 Snow/precip bar charts | Medium | Medium | Builds on 4.1 |
| 9 | 1.3 Year-over-year comparison | Medium | Medium | Needs multiple seasons of data |
| 10 | 3.2 Ensemble / confidence | Large | Medium | New API + new table + display |
| 11 | 3.3 Storm tracking | Medium | Medium | Nice-to-have, builds on 3.2 |
| 12 | 4.4 Data export (CSV/JSON) | Small | Medium | Zero deps, enables external analysis |
| 13 | 2.3 `normals show` command | Small | Low | Display-only, quick once 2.1 exists |

---

## New Dependencies to Evaluate

| Package | Purpose | Size |
|---------|---------|------|
| `github.com/guptarohit/asciigraph` | Line charts in terminal | Tiny, no transitive deps |
| `github.com/schollz/progressbar/v3` | Progress bars for large fetches | Small |

Both are optional — sparklines (4.3) can be done with zero dependencies using
raw Unicode characters.

---

## Files That Will Be Added or Modified

**New files:**
- `internal/cli/history.go` — history command (fetch ranges, show, compare years)
- `internal/cli/chart.go` — chart commands (temps, snow, precip)
- `internal/cli/export.go` — data export (CSV, JSON)
- `internal/analysis/summary.go` — seasonal/monthly aggregation logic
- `internal/analysis/normals.go` — climate normal computation

**Modified files:**
- `internal/storage/sqlite.go` — new table (`climate_normals`), new query
  methods (`GetHistoryRange`, `GetNormals`, `SaveNormals`)
- `internal/storage/models.go` — new model structs (`ClimateNormal`,
  `SeasonSummary`)
- `internal/providers/openmeteo.go` — ensemble API method (Phase 3.2)
- `internal/providers/provider.go` — ensemble data struct (Phase 3.2)
- `internal/cli/show.go` — normals overlay, sparklines
- `internal/cli/fetch.go` — bump default forecast days, add `--extended`
- `cmd/weather/main.go` — register new commands (`history`, `chart`, `normals`, `export`)
- `go.mod` / `go.sum` — new dependencies if charting library added
