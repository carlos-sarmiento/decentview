package store

import (
	"context"
	"time"
)

// Analytics is the whole-dataset aggregate for the dashboard, focused on
// trends over time.
type Analytics struct {
	TotalShots    int     `json:"total_shots"`
	ShotsThisWeek int     `json:"shots_this_week"`
	FirstShot     int64   `json:"first_shot,omitempty"` // unix seconds
	LastShot      int64   `json:"last_shot,omitempty"`
	AvgDuration   float64 `json:"avg_duration"`
	AvgRatio      float64 `json:"avg_ratio"` // over shots that have one
	AvgEnjoyment  float64 `json:"avg_enjoyment"`

	// Buckets are the time-grouped aggregates, oldest first. Bucket is
	// the unix time of the bucket start; size echoes the grouping used.
	BucketSize string       `json:"bucket_size"`
	Weekly     []WeekBucket `json:"buckets"`

	// PerProfile aggregates for the most-used profiles.
	PerProfile []ProfileAgg `json:"per_profile"`
}

type WeekBucket struct {
	Week         int64   `json:"bucket"`
	Count        int     `json:"count"`
	AvgDuration  float64 `json:"avg_duration"`
	AvgRatio     float64 `json:"avg_ratio"`
	AvgEnjoyment float64 `json:"avg_enjoyment"`
	MinDuration  float64 `json:"min_duration"`
	MaxDuration  float64 `json:"max_duration"`
}

type ProfileAgg struct {
	ProfileTitle string  `json:"profile_title"`
	Count        int     `json:"count"`
	AvgDuration  float64 `json:"avg_duration"`
	AvgRatio     float64 `json:"avg_ratio"`
	AvgEnjoyment float64 `json:"avg_enjoyment"`
	LastUsed     int64   `json:"last_used"`
}

// statsExclusion filters out non-espresso runs (rinse/cleaning cycles)
// from every aggregate. They remain visible in the shots list.
const statsExclusion = ` AND profile_title NOT LIKE '%cleaning%' COLLATE NOCASE`

// bucketExprs maps a grouping name to a SQL expression yielding the
// bucket start for a shot's clock.
//
// Hour buckets are plain integer math (hour boundaries coincide across
// timezones) and are rendered in local time by the client. Larger
// buckets truncate in the server's local timezone; the final %s treats
// the truncated local datetime as UTC, so the client must format these
// with timeZone UTC — that round-trip is what keeps "start of year"
// from drifting into the previous year when displayed.
// Week uses the '-6 days' + 'weekday 1' idiom to land on Monday.
var bucketExprs = map[string]string{
	"hour":  "(clock / 3600) * 3600",
	"day":   "CAST(strftime('%s', clock, 'unixepoch', 'localtime', 'start of day') AS INTEGER)",
	"week":  "CAST(strftime('%s', clock, 'unixepoch', 'localtime', 'start of day', '-6 days', 'weekday 1') AS INTEGER)",
	"month": "CAST(strftime('%s', clock, 'unixepoch', 'localtime', 'start of month') AS INTEGER)",
	"year":  "CAST(strftime('%s', clock, 'unixepoch', 'localtime', 'start of year') AS INTEGER)",
}

// fillBucketGaps inserts zero-count buckets for periods with no shots so
// chart axes are continuous. Bucket values for day and larger are local
// datetimes encoded as UTC (see bucketExprs), which makes stepping
// uniform: days/weeks are exact 86400/604800 increments in that encoding
// even across DST, and month/year step via UTC calendar math.
func fillBucketGaps(in []WeekBucket, bucket string) []WeekBucket {
	if len(in) < 2 {
		return in
	}
	next := func(t int64) int64 {
		switch bucket {
		case "hour":
			return t + 3600
		case "day":
			return t + 86400
		case "week":
			return t + 604800
		case "month":
			return time.Unix(t, 0).UTC().AddDate(0, 1, 0).Unix()
		default: // year
			return time.Unix(t, 0).UTC().AddDate(1, 0, 0).Unix()
		}
	}
	out := make([]WeekBucket, 0, len(in))
	out = append(out, in[0])
	for _, w := range in[1:] {
		for t := next(out[len(out)-1].Week); t < w.Week; t = next(t) {
			out = append(out, WeekBucket{Week: t})
		}
		out = append(out, w)
	}
	return out
}

// Analytics aggregates the dataset between from and to (unix seconds;
// 0 = unbounded), bucketed by the given grouping (defaults to week).
// ShotsThisWeek always refers to the 7 days before now.
func (s *Store) Analytics(ctx context.Context, now, from, to int64, bucket string) (*Analytics, error) {
	bucketExpr, ok := bucketExprs[bucket]
	if !ok {
		bucket = "week"
		bucketExpr = bucketExprs["week"]
	}
	a := &Analytics{BucketSize: bucket, Weekly: []WeekBucket{}, PerProfile: []ProfileAgg{}}

	if to == 0 {
		to = 1 << 60
	}
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COALESCE(MIN(clock), 0),
		       COALESCE(MAX(clock), 0),
		       COALESCE(AVG(duration_sec), 0),
		       COALESCE(AVG(CASE WHEN ratio > 0 THEN ratio END), 0),
		       COALESCE(AVG(CASE WHEN enjoyment > 0 THEN enjoyment END), 0),
		       COALESCE(SUM(CASE WHEN clock >= ? THEN 1 ELSE 0 END), 0)
		FROM shots WHERE clock >= ? AND clock <= ?`+statsExclusion, now-7*24*3600, from, to).
		Scan(&a.TotalShots, &a.FirstShot, &a.LastShot,
			&a.AvgDuration, &a.AvgRatio, &a.AvgEnjoyment, &a.ShotsThisWeek)
	if err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT `+bucketExpr+` AS bucket,
		       COUNT(*),
		       AVG(duration_sec),
		       COALESCE(AVG(CASE WHEN ratio > 0 THEN ratio END), 0),
		       COALESCE(AVG(CASE WHEN enjoyment > 0 THEN enjoyment END), 0),
		       MIN(duration_sec), MAX(duration_sec)
		FROM shots WHERE clock >= ? AND clock <= ?`+statsExclusion+`
		GROUP BY bucket ORDER BY bucket`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var w WeekBucket
		if err := rows.Scan(&w.Week, &w.Count, &w.AvgDuration, &w.AvgRatio,
			&w.AvgEnjoyment, &w.MinDuration, &w.MaxDuration); err != nil {
			return nil, err
		}
		a.Weekly = append(a.Weekly, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	a.Weekly = fillBucketGaps(a.Weekly, bucket)

	rows, err = s.db.QueryContext(ctx, `
		SELECT profile_title, COUNT(*),
		       AVG(duration_sec),
		       COALESCE(AVG(CASE WHEN ratio > 0 THEN ratio END), 0),
		       COALESCE(AVG(CASE WHEN enjoyment > 0 THEN enjoyment END), 0),
		       MAX(clock)
		FROM shots WHERE profile_title != '' AND clock >= ? AND clock <= ?`+statsExclusion+`
		GROUP BY profile_title ORDER BY COUNT(*) DESC LIMIT 15`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p ProfileAgg
		if err := rows.Scan(&p.ProfileTitle, &p.Count, &p.AvgDuration,
			&p.AvgRatio, &p.AvgEnjoyment, &p.LastUsed); err != nil {
			return nil, err
		}
		a.PerProfile = append(a.PerProfile, p)
	}
	return a, rows.Err()
}
