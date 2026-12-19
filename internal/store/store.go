// Package store persists shots in SQLite (pure-Go driver, no CGO).
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/carlos-sarmiento/decentview/internal/parser"
)

const schema = `
CREATE TABLE IF NOT EXISTS shots (
	id              INTEGER PRIMARY KEY,
	content_hash    TEXT NOT NULL UNIQUE,
	clock           INTEGER NOT NULL,            -- unix seconds, shot start
	profile_title   TEXT NOT NULL DEFAULT '',
	bean_brand      TEXT NOT NULL DEFAULT '',
	bean_type       TEXT NOT NULL DEFAULT '',
	roast_level     TEXT NOT NULL DEFAULT '',
	roast_date      TEXT NOT NULL DEFAULT '',
	grinder_model   TEXT NOT NULL DEFAULT '',
	grinder_setting TEXT NOT NULL DEFAULT '',
	dose_weight     REAL NOT NULL DEFAULT 0,
	drink_weight    REAL NOT NULL DEFAULT 0,
	drink_tds       REAL NOT NULL DEFAULT 0,
	drink_ey        REAL NOT NULL DEFAULT 0,
	enjoyment       INTEGER NOT NULL DEFAULT 0,
	notes           TEXT NOT NULL DEFAULT '',
	bean_notes      TEXT NOT NULL DEFAULT '',
	barista         TEXT NOT NULL DEFAULT '',
	app_version     TEXT NOT NULL DEFAULT '',
	duration_sec    REAL NOT NULL DEFAULT 0,
	peak_pressure   REAL NOT NULL DEFAULT 0,
	avg_pressure    REAL NOT NULL DEFAULT 0,
	peak_flow       REAL NOT NULL DEFAULT 0,
	avg_flow        REAL NOT NULL DEFAULT 0,
	max_temp_basket REAL NOT NULL DEFAULT 0,
	first_drips_sec REAL NOT NULL DEFAULT 0,
	ratio           REAL NOT NULL DEFAULT 0,
	series          TEXT NOT NULL,               -- JSON parser.Series
	profile         TEXT,                        -- raw profile JSON, may be NULL
	uploaded_at     INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_shots_clock   ON shots(clock DESC);
CREATE INDEX IF NOT EXISTS idx_shots_profile ON shots(profile_title);
CREATE INDEX IF NOT EXISTS idx_shots_bean    ON shots(bean_brand, bean_type);
`

// ErrDuplicate reports that an identical payload was already ingested.
var ErrDuplicate = errors.New("shot already exists")

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	// Single-writer app: one connection avoids SQLITE_BUSY entirely.
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema + uploadsSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("applying schema: %w", err)
	}
	// Best-effort migration for databases created before the payload
	// column existed; "duplicate column name" means already applied.
	if _, err := db.Exec(uploadsMigration); err != nil &&
		!strings.Contains(err.Error(), "duplicate column name") {
		db.Close()
		return nil, fmt.Errorf("migrating uploads table: %w", err)
	}
	if err := redactStoredPayloads(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("redacting stored upload payloads: %w", err)
	}
	st := &Store{db: db}
	if err := st.PruneUploads(context.Background(), time.Now()); err != nil {
		db.Close()
		return nil, err
	}
	return st, nil
}

func (s *Store) Close() error { return s.db.Close() }

// ShotSummary is the list-view projection of a shot: everything except
// the bulky series/profile blobs.
type ShotSummary struct {
	ID             int64   `json:"id"`
	Clock          int64   `json:"clock"`
	ProfileTitle   string  `json:"profile_title"`
	BeanBrand      string  `json:"bean_brand"`
	BeanType       string  `json:"bean_type"`
	RoastLevel     string  `json:"roast_level"`
	RoastDate      string  `json:"roast_date"`
	GrinderModel   string  `json:"grinder_model"`
	GrinderSetting string  `json:"grinder_setting"`
	DoseWeight     float64 `json:"dose_weight"`
	DrinkWeight    float64 `json:"drink_weight"`
	DrinkTDS       float64 `json:"drink_tds"`
	DrinkEY        float64 `json:"drink_ey"`
	Enjoyment      int     `json:"enjoyment"`
	Notes          string  `json:"notes"`
	DurationSec    float64 `json:"duration_sec"`
	PeakPressure   float64 `json:"peak_pressure"`
	AvgPressure    float64 `json:"avg_pressure"`
	PeakFlow       float64 `json:"peak_flow"`
	AvgFlow        float64 `json:"avg_flow"`
	FirstDripsSec  float64 `json:"first_drips_sec"`
	Ratio          float64 `json:"ratio"`
}

// ShotDetail adds the full series and profile to a summary.
type ShotDetail struct {
	ShotSummary
	BeanNotes  string          `json:"bean_notes"`
	Barista    string          `json:"barista"`
	AppVersion string          `json:"app_version"`
	Series     parser.Series   `json:"series"`
	Profile    json.RawMessage `json:"profile,omitempty"`
}

// Insert stores a parsed shot. raw is the original payload, used only
// for dedup hashing.
func (s *Store) Insert(ctx context.Context, shot *parser.Shot, raw []byte) (int64, error) {
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])

	series, err := json.Marshal(shot.Series)
	if err != nil {
		return 0, err
	}
	var profile any
	if shot.Profile != nil {
		profile = string(shot.Profile)
	}
	m := parser.ComputeMetrics(shot)

	clock := shot.Clock.Unix()
	if shot.Clock.IsZero() {
		clock = time.Now().Unix()
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO shots (
			content_hash, clock, profile_title,
			bean_brand, bean_type, roast_level, roast_date,
			grinder_model, grinder_setting,
			dose_weight, drink_weight, drink_tds, drink_ey,
			enjoyment, notes, bean_notes, barista, app_version,
			duration_sec, peak_pressure, avg_pressure, peak_flow, avg_flow,
			max_temp_basket, first_drips_sec, ratio,
			series, profile, uploaded_at
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		hash, clock, shot.ProfileTitle,
		shot.Meta.BeanBrand, shot.Meta.BeanType, shot.Meta.RoastLevel, shot.Meta.RoastDate,
		shot.Meta.GrinderModel, shot.Meta.GrinderSetting,
		shot.Meta.DoseWeight, shot.Meta.DrinkWeight, shot.Meta.DrinkTDS, shot.Meta.DrinkEY,
		shot.Meta.Enjoyment, shot.Meta.Notes, shot.Meta.BeanNotes, shot.Meta.Barista, shot.AppVersion,
		m.DurationSec, m.PeakPressure, m.AvgPressure, m.PeakFlow, m.AvgFlow,
		m.MaxTempBasket, m.FirstDripsSec, m.Ratio,
		string(series), profile, time.Now().Unix(),
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	return res.LastInsertId()
}

// ListFilter narrows and orders List results.
type ListFilter struct {
	Search       string // matches profile title, bean, grinder, notes
	ProfileTitle string
	Bean         string // matches brand or type
	Grinder      string
	From, To     int64 // unix seconds bounds on clock; 0 = unbounded
	MinEnjoyment int
	Sort         string // clock|duration_sec|ratio|enjoyment|peak_pressure
	Desc         bool
	Limit        int
	Offset       int
}

var sortColumns = map[string]string{
	"clock": "clock", "duration_sec": "duration_sec", "ratio": "ratio",
	"enjoyment": "enjoyment", "peak_pressure": "peak_pressure",
	"drink_weight": "drink_weight",
}

func (s *Store) List(ctx context.Context, f ListFilter) ([]ShotSummary, int, error) {
	var where []string
	var args []any
	add := func(cond string, a ...any) {
		where = append(where, cond)
		args = append(args, a...)
	}
	if f.Search != "" {
		like := "%" + f.Search + "%"
		add(`(profile_title LIKE ? OR bean_brand LIKE ? OR bean_type LIKE ?
		      OR grinder_model LIKE ? OR notes LIKE ? OR bean_notes LIKE ?)`,
			like, like, like, like, like, like)
	}
	if f.ProfileTitle != "" {
		add("profile_title = ?", f.ProfileTitle)
	}
	if f.Bean != "" {
		add("(bean_brand = ? OR bean_type = ?)", f.Bean, f.Bean)
	}
	if f.Grinder != "" {
		add("grinder_model = ?", f.Grinder)
	}
	if f.From > 0 {
		add("clock >= ?", f.From)
	}
	if f.To > 0 {
		add("clock <= ?", f.To)
	}
	if f.MinEnjoyment > 0 {
		add("enjoyment >= ?", f.MinEnjoyment)
	}

	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM shots"+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	col, ok := sortColumns[f.Sort]
	if !ok {
		col = "clock"
		f.Desc = true
	}
	dir := "ASC"
	if f.Desc {
		dir = "DESC"
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}

	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT id, clock, profile_title, bean_brand, bean_type, roast_level, roast_date,
		       grinder_model, grinder_setting, dose_weight, drink_weight, drink_tds, drink_ey,
		       enjoyment, notes, duration_sec, peak_pressure, avg_pressure, peak_flow, avg_flow,
		       first_drips_sec, ratio
		FROM shots %s ORDER BY %s %s, id %s LIMIT ? OFFSET ?`, clause, col, dir, dir),
		append(args, limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []ShotSummary{}
	for rows.Next() {
		var r ShotSummary
		if err := rows.Scan(&r.ID, &r.Clock, &r.ProfileTitle, &r.BeanBrand, &r.BeanType,
			&r.RoastLevel, &r.RoastDate, &r.GrinderModel, &r.GrinderSetting,
			&r.DoseWeight, &r.DrinkWeight, &r.DrinkTDS, &r.DrinkEY,
			&r.Enjoyment, &r.Notes, &r.DurationSec, &r.PeakPressure, &r.AvgPressure,
			&r.PeakFlow, &r.AvgFlow, &r.FirstDripsSec, &r.Ratio); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// Get returns one shot with full series and profile, or nil when absent.
func (s *Store) Get(ctx context.Context, id int64) (*ShotDetail, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, clock, profile_title, bean_brand, bean_type, roast_level, roast_date,
		       grinder_model, grinder_setting, dose_weight, drink_weight, drink_tds, drink_ey,
		       enjoyment, notes, duration_sec, peak_pressure, avg_pressure, peak_flow, avg_flow,
		       first_drips_sec, ratio, bean_notes, barista, app_version, series, profile
		FROM shots WHERE id = ?`, id)

	var d ShotDetail
	var series string
	var profile sql.NullString
	err := row.Scan(&d.ID, &d.Clock, &d.ProfileTitle, &d.BeanBrand, &d.BeanType,
		&d.RoastLevel, &d.RoastDate, &d.GrinderModel, &d.GrinderSetting,
		&d.DoseWeight, &d.DrinkWeight, &d.DrinkTDS, &d.DrinkEY,
		&d.Enjoyment, &d.Notes, &d.DurationSec, &d.PeakPressure, &d.AvgPressure,
		&d.PeakFlow, &d.AvgFlow, &d.FirstDripsSec, &d.Ratio,
		&d.BeanNotes, &d.Barista, &d.AppVersion, &series, &profile)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(series), &d.Series); err != nil {
		return nil, fmt.Errorf("corrupt series for shot %d: %w", id, err)
	}
	if profile.Valid {
		d.Profile = json.RawMessage(profile.String)
	}
	return &d, nil
}

// Delete removes a shot.
func (s *Store) Delete(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM shots WHERE id = ?", id)
	return err
}

// DeleteMany removes multiple shots in one atomic SQL statement and returns
// the number that existed and were deleted.
func (s *Store) DeleteMany(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	args := make([]any, len(ids))
	placeholders := make([]string, len(ids))
	for i, id := range ids {
		args[i] = id
		placeholders[i] = "?"
	}
	res, err := s.db.ExecContext(ctx,
		"DELETE FROM shots WHERE id IN ("+strings.Join(placeholders, ",")+")", args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// FilterOptions returns the distinct values used to populate filter
// dropdowns in the UI.
type FilterOptions struct {
	Profiles []string `json:"profiles"`
	Beans    []string `json:"beans"`
	Grinders []string `json:"grinders"`
}

func (s *Store) FilterOptions(ctx context.Context) (*FilterOptions, error) {
	distinct := func(query string) ([]string, error) {
		rows, err := s.db.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return nil, err
			}
			if v != "" {
				out = append(out, v)
			}
		}
		return out, rows.Err()
	}
	var fo FilterOptions
	var err error
	if fo.Profiles, err = distinct("SELECT DISTINCT profile_title FROM shots ORDER BY profile_title"); err != nil {
		return nil, err
	}
	// Bean identity: brand and type both act as filter values.
	if fo.Beans, err = distinct(`SELECT DISTINCT v FROM (
			SELECT bean_brand AS v FROM shots UNION SELECT bean_type FROM shots) ORDER BY v`); err != nil {
		return nil, err
	}
	if fo.Grinders, err = distinct("SELECT DISTINCT grinder_model FROM shots ORDER BY grinder_model"); err != nil {
		return nil, err
	}
	return &fo, nil
}
