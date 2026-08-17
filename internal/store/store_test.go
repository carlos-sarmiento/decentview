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

	// Monthly grouping: shots at base and base+90d land three calendar
	// months apart; the empty months between are zero-filled so the
	// axis is continuous.
	a, err = st.Analytics(ctx, base, 0, 0, "month")
	if err != nil {
		t.Fatal(err)
	}
	if a.BucketSize != "month" {
		t.Errorf("bucket size = %q, want month", a.BucketSize)
	}
	if len(a.Weekly) < 3 {
		t.Fatalf("month buckets = %d, want >= 3 (gaps zero-filled)", len(a.Weekly))
	}
	var zeros, nonzeros int
	for i, b := range a.Weekly {
		if i > 0 && b.Week <= a.Weekly[i-1].Week {
			t.Errorf("buckets not strictly increasing at %d", i)
		}
		if b.Count == 0 {
			zeros++
		} else {
			nonzeros++
		}
	}
	if nonzeros != 2 || zeros < 1 {
		t.Errorf("buckets nonzero=%d zero=%d, want 2 nonzero with >=1 gap", nonzeros, zeros)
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

func TestDeleteMany(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	var ids []int64
	for i, profile := range []string{"First", "Second", "Third"} {
		id, err := st.Insert(ctx, testShot(int64(1700000000+i), profile), []byte(profile))
		if err != nil {
			t.Fatalf("insert %q: %v", profile, err)
		}
		ids = append(ids, id)
	}

	deleted, err := st.DeleteMany(ctx, []int64{ids[0], ids[1], ids[0], 99999})
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Fatalf("deleted = %d, want 2", deleted)
	}
	shots, total, err := st.List(ctx, ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(shots) != 1 || shots[0].ID != ids[2] {
		t.Fatalf("remaining shots = %+v (total %d), want only id %d", shots, total, ids[2])
	}

	deleted, err = st.DeleteMany(ctx, nil)
	if err != nil || deleted != 0 {
		t.Fatalf("empty delete = %d, %v; want 0, nil", deleted, err)
	}
}
