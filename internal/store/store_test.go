package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/carlos-sarmiento/decentview/internal/parser"
)

func testShot(clock int64, profile string) *parser.Shot {
	return &parser.Shot{
		Clock:        time.Unix(clock, 0),
		ProfileTitle: profile,
		Series: parser.Series{
			Elapsed:  []float64{0.5, 1.0, 25.0},
			Pressure: []float64{1, 6, 8},
		},
	}
}

func TestAnalyticsExcludesCleaningAndHonorsRange(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	base := int64(1700000000)
	for i, p := range []string{"Daily profile", "Cleaning flush", "cleaning rinse", "Turbo"} {
		clock := base + int64(i)*86400*30
		if _, err := st.Insert(ctx, testShot(clock, p), []byte(p)); err != nil {
			t.Fatalf("insert %q: %v", p, err)
		}
	}

	a, err := st.Analytics(ctx, base, 0, 0, "week")
	if err != nil {
		t.Fatal(err)
	}
	// Both "Cleaning flush" and "cleaning rinse" excluded, case-insensitively.
	if a.TotalShots != 2 {
		t.Errorf("total = %d, want 2 (cleaning shots excluded)", a.TotalShots)
	}
	for _, p := range a.PerProfile {
		if p.ProfileTitle == "Cleaning flush" || p.ProfileTitle == "cleaning rinse" {
			t.Errorf("cleaning profile %q leaked into per-profile stats", p.ProfileTitle)
		}
	}

	// Range bounds: only the first (non-cleaning) shot.
	a, err = st.Analytics(ctx, base, base-1, base+1, "")
	if err != nil {
		t.Fatal(err)
	}
	if a.TotalShots != 1 {
		t.Errorf("ranged total = %d, want 1", a.TotalShots)
	}
	if a.BucketSize != "week" {
		t.Errorf("bucket size = %q, want fallback to week", a.BucketSize)
	}

	// Monthly grouping: 4 shots spaced 30 days apart, 2 excluded as
	// cleaning; the survivors land in different months.
	a, err = st.Analytics(ctx, base, 0, 0, "month")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Weekly) != 2 {
		t.Errorf("month buckets = %d, want 2", len(a.Weekly))
	}
	if a.BucketSize != "month" {
		t.Errorf("bucket size = %q, want month", a.BucketSize)
	}

	// Cleaning shots still appear in the list view.
	shots, total, err := st.List(ctx, ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 4 || len(shots) != 4 {
		t.Errorf("list total = %d/%d, want 4 (cleaning visible in list)", total, len(shots))
	}
}
