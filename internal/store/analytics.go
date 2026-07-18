package store

import (
	"context"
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

	// Weekly buckets, oldest first. Week is the unix time of the Monday.
	Weekly []WeekBucket `json:"weekly"`

	// PerProfile aggregates for the most-used profiles.
	PerProfile []ProfileAgg `json:"per_profile"`
}

type WeekBucket struct {
	Week         int64   `json:"week"`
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

// Analytics aggregates the dataset between from and to (unix seconds;
// 0 = unbounded). ShotsThisWeek always refers to the 7 days before now.
func (s *Store) Analytics(ctx context.Context, now, from, to int64) (*Analytics, error) {
	a := &Analytics{Weekly: []WeekBucket{}, PerProfile: []ProfileAgg{}}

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

	// Weekly buckets. 345600 = 4 days: unix epoch was a Thursday, so
	// shifting by 4 days makes integer weeks start on Monday.
	rows, err := s.db.QueryContext(ctx, `
		SELECT ((clock - 345600) / 604800) * 604800 + 345600 AS week,
		       COUNT(*),
		       AVG(duration_sec),
		       COALESCE(AVG(CASE WHEN ratio > 0 THEN ratio END), 0),
		       COALESCE(AVG(CASE WHEN enjoyment > 0 THEN enjoyment END), 0),
		       MIN(duration_sec), MAX(duration_sec)
		FROM shots WHERE clock >= ? AND clock <= ?`+statsExclusion+`
		GROUP BY week ORDER BY week`, from, to)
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
