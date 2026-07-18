// Package parser parses Decent Espresso shot files in both formats the
// DE1 app produces: the classic Tcl ".shot" history files and the JSON
// document sent by the "Upload to Visualizer" extension.
package parser

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Series holds the per-sample time series of a shot. All slices are the
// same length as Elapsed except where the source file omitted a channel,
// in which case the slice is nil.
type Series struct {
	Elapsed        []float64 `json:"elapsed"`
	Pressure       []float64 `json:"pressure,omitempty"`
	PressureGoal   []float64 `json:"pressure_goal,omitempty"`
	Flow           []float64 `json:"flow,omitempty"`
	FlowGoal       []float64 `json:"flow_goal,omitempty"`
	FlowWeight     []float64 `json:"flow_weight,omitempty"`
	FlowWeightRaw  []float64 `json:"flow_weight_raw,omitempty"`
	Weight         []float64 `json:"weight,omitempty"`
	WaterDispensed []float64 `json:"water_dispensed,omitempty"`
	TempBasket     []float64 `json:"temp_basket,omitempty"`
	TempMix        []float64 `json:"temp_mix,omitempty"`
	TempGoal       []float64 `json:"temp_goal,omitempty"`
	StateChange    []float64 `json:"state_change,omitempty"`
}

// Meta holds the descriptive metadata a shot may carry (mostly from the
// "Describe Your Espresso" workflow). Zero values mean "not recorded".
type Meta struct {
	BeanBrand      string  `json:"bean_brand,omitempty"`
	BeanType       string  `json:"bean_type,omitempty"`
	BeanNotes      string  `json:"bean_notes,omitempty"`
	RoastLevel     string  `json:"roast_level,omitempty"`
	RoastDate      string  `json:"roast_date,omitempty"`
	GrinderModel   string  `json:"grinder_model,omitempty"`
	GrinderSetting string  `json:"grinder_setting,omitempty"`
	DoseWeight     float64 `json:"dose_weight,omitempty"`
	DrinkWeight    float64 `json:"drink_weight,omitempty"`
	DrinkTDS       float64 `json:"drink_tds,omitempty"`
	DrinkEY        float64 `json:"drink_ey,omitempty"`
	Enjoyment      int     `json:"enjoyment,omitempty"`
	Notes          string  `json:"notes,omitempty"`
	Barista        string  `json:"barista,omitempty"`
}

// Shot is a fully parsed shot file.
type Shot struct {
	Clock        time.Time
	ProfileTitle string
	// Profile is the profile definition as JSON. For JSON uploads it is
	// the embedded "profile" object verbatim; for Tcl files it is a
	// reconstruction from the settings block, and may be nil for old
	// files that carried no profile.
	Profile json.RawMessage
	Series  Series
	Meta    Meta
	// AppVersion is the de1app version that recorded the shot, if known.
	AppVersion string
}

// ErrNotAShot is returned when the payload is recognizably not a Decent
// shot file in either supported format.
var ErrNotAShot = errors.New("payload is not a recognizable Decent shot file")

// Parse detects the format of raw and parses it.
func Parse(raw []byte) (*Shot, error) {
	trimmed := strings.TrimLeftFunc(string(raw), func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\uFEFF'
	})
	var (
		shot *Shot
		err  error
	)
	if strings.HasPrefix(trimmed, "{") {
		shot, err = ParseJSON([]byte(trimmed))
	} else {
		shot, err = ParseTcl(trimmed)
	}
	if err != nil {
		return nil, err
	}
	shot.Series.normalize()
	return shot, nil
}

// normalize truncates every channel to the length of Elapsed. The de1app
// sometimes records one extra sample in value arrays relative to the
// elapsed array; charts index by elapsed, so the tail sample is dropped.
func (s *Series) normalize() {
	n := len(s.Elapsed)
	trim := func(v []float64) []float64 {
		if len(v) > n {
			return v[:n]
		}
		return v
	}
	s.Pressure = trim(s.Pressure)
	s.PressureGoal = trim(s.PressureGoal)
	s.Flow = trim(s.Flow)
	s.FlowGoal = trim(s.FlowGoal)
	s.FlowWeight = trim(s.FlowWeight)
	s.FlowWeightRaw = trim(s.FlowWeightRaw)
	s.Weight = trim(s.Weight)
	s.WaterDispensed = trim(s.WaterDispensed)
	s.TempBasket = trim(s.TempBasket)
	s.TempMix = trim(s.TempMix)
	s.TempGoal = trim(s.TempGoal)
	s.StateChange = trim(s.StateChange)
}

// Duration returns the elapsed time of the last sample, i.e. the shot
// length in seconds.
func (s *Shot) Duration() float64 {
	if len(s.Series.Elapsed) == 0 {
		return 0
	}
	return s.Series.Elapsed[len(s.Series.Elapsed)-1]
}
