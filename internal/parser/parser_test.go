package parser

import (
	"os"
	"path/filepath"
	"testing"
)

func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return b
}

func TestParseJSONUpload(t *testing.T) {
	shot, err := Parse(load(t, "20211019T100744.json"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := shot.Clock.Unix(); got != 1634630864 {
		t.Errorf("clock = %d, want 1634630864", got)
	}
	if shot.ProfileTitle != "Easy blooming - active pressure decline" {
		t.Errorf("profile title = %q", shot.ProfileTitle)
	}
	if n := len(shot.Series.Elapsed); n != 109 {
		t.Errorf("elapsed samples = %d, want 109", n)
	}
	if len(shot.Series.Pressure) == 0 || len(shot.Series.Flow) == 0 {
		t.Error("missing pressure/flow series")
	}
	if len(shot.Series.TempBasket) == 0 {
		t.Error("missing basket temperature")
	}
	if shot.Profile == nil {
		t.Error("missing embedded profile JSON")
	}
	if shot.Meta.BeanBrand != "BeBerry" || shot.Meta.BeanType != "Shantawene" {
		t.Errorf("bean = %q/%q", shot.Meta.BeanBrand, shot.Meta.BeanType)
	}
	if shot.Meta.GrinderModel != "EK43 with SSP HU" || shot.Meta.GrinderSetting != "2.4" {
		t.Errorf("grinder = %q/%q", shot.Meta.GrinderModel, shot.Meta.GrinderSetting)
	}
	if shot.Meta.DrinkWeight != 42.6 {
		t.Errorf("drink weight = %v, want 42.6", shot.Meta.DrinkWeight)
	}
	if shot.Meta.Barista != "Example Barista" {
		t.Errorf("barista = %q", shot.Meta.Barista)
	}
}

func TestParseTclShot(t *testing.T) {
	shot, err := Parse(load(t, "20210921T085910.shot"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := shot.Clock.Unix(); got != 1632207550 {
		t.Errorf("clock = %d, want 1632207550", got)
	}
	if len(shot.Series.Elapsed) == 0 {
		t.Fatal("no elapsed samples")
	}
	if len(shot.Series.Pressure) != len(shot.Series.Elapsed) {
		t.Errorf("pressure %d samples vs elapsed %d",
			len(shot.Series.Pressure), len(shot.Series.Elapsed))
	}
	if shot.ProfileTitle == "" {
		t.Error("no profile title extracted")
	}
	if shot.Profile == nil {
		t.Error("embedded JSON profile not extracted")
	}
	if shot.Meta.GrinderModel == "" {
		t.Error("no grinder model from settings")
	}
}

func TestParseTclShotWithoutProfile(t *testing.T) {
	// 20240202 sample: newer file; must parse even if some blocks differ.
	shot, err := Parse(load(t, "20240202T063530.shot"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(shot.Series.Elapsed) == 0 {
		t.Fatal("no elapsed samples")
	}
	if shot.Duration() <= 0 {
		t.Error("duration not positive")
	}
}

func TestParseTclSecondSample(t *testing.T) {
	shot, err := Parse(load(t, "20211019T100744.shot"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	// Same shot as the JSON sample; clocks must agree.
	if got := shot.Clock.Unix(); got != 1634630864 {
		t.Errorf("clock = %d, want 1634630864", got)
	}
}

func TestParseGarbage(t *testing.T) {
	for _, payload := range []string{"", "hello world", `{"foo": 1}`, "<html></html>"} {
		if _, err := Parse([]byte(payload)); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", payload)
		}
	}
}

func TestComputeMetrics(t *testing.T) {
	shot, err := Parse(load(t, "20211019T100744.json"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	m := ComputeMetrics(shot)
	if m.DurationSec < 20 || m.DurationSec > 60 {
		t.Errorf("duration = %v, expected a normal shot length", m.DurationSec)
	}
	if m.PeakPressure <= 0 || m.PeakPressure > 12 {
		t.Errorf("peak pressure = %v", m.PeakPressure)
	}
	// This sample has no dose weight recorded, so no ratio.
	if m.Ratio != 0 {
		t.Errorf("ratio = %v, want 0 for shot without dose weight", m.Ratio)
	}
}

func TestRatio(t *testing.T) {
	s := &Shot{Meta: Meta{DoseWeight: 18, DrinkWeight: 36}}
	if got := ComputeMetrics(s).Ratio; got != 2 {
		t.Errorf("ratio = %v, want 2", got)
	}
}
