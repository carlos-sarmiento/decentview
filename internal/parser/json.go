package parser

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

// jsonShot mirrors the v2 JSON document the visualizer_upload extension
// sends. Nearly every scalar is encoded as a string, so we decode through
// flexible types.
type jsonShot struct {
	Version   flexString   `json:"version"`
	Clock     flexFloat    `json:"clock"`
	Timestamp flexFloat    `json:"timestamp"`
	Elapsed   []flexFloat  `json:"elapsed"`
	Pressure  jsonChannel  `json:"pressure"`
	Flow      jsonChannel  `json:"flow"`
	Temp      jsonTemp     `json:"temperature"`
	Totals    jsonTotals   `json:"totals"`
	State     []flexFloat  `json:"state_change"`
	Profile   jsonProfile  `json:"profile"`
	MetaBlock jsonMeta     `json:"meta"`
	App       jsonApp      `json:"app"`
}

type jsonChannel struct {
	Pressure    []flexFloat `json:"pressure"`
	Flow        []flexFloat `json:"flow"`
	ByWeight    []flexFloat `json:"by_weight"`
	ByWeightRaw []flexFloat `json:"by_weight_raw"`
	Goal        []flexFloat `json:"goal"`
}

type jsonTemp struct {
	Basket []flexFloat `json:"basket"`
	Mix    []flexFloat `json:"mix"`
	Goal   []flexFloat `json:"goal"`
}

type jsonTotals struct {
	Weight         []flexFloat `json:"weight"`
	WaterDispensed []flexFloat `json:"water_dispensed"`
}

type jsonProfile struct {
	Title flexString `json:"title"`
}

type jsonMeta struct {
	Bean struct {
		Brand      flexString `json:"brand"`
		Type       flexString `json:"type"`
		Notes      flexString `json:"notes"`
		RoastLevel flexString `json:"roast_level"`
		RoastDate  flexString `json:"roast_date"`
	} `json:"bean"`
	Shot struct {
		Enjoyment flexFloat  `json:"enjoyment"`
		Notes     flexString `json:"notes"`
		TDS       flexFloat  `json:"tds"`
		EY        flexFloat  `json:"ey"`
	} `json:"shot"`
	Grinder struct {
		Model   flexString `json:"model"`
		Setting flexString `json:"setting"`
	} `json:"grinder"`
	In  flexFloat `json:"in"`
	Out flexFloat `json:"out"`
}

type jsonApp struct {
	AppName    flexString `json:"app_name"`
	AppVersion flexString `json:"app_version"`
	Data       struct {
		Settings map[string]any `json:"settings"`
	} `json:"data"`
}

// flexFloat decodes numbers that may arrive as JSON numbers or strings.
type flexFloat float64

func (f *flexFloat) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		if s == "" {
			*f = 0
			return nil
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			*f = 0
			return nil // tolerate junk scalars; missing beats failing
		}
		*f = flexFloat(v)
		return nil
	}
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*f = flexFloat(v)
	return nil
}

// flexString decodes strings that may arrive as numbers.
type flexString string

func (s *flexString) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = flexString(v)
		return nil
	}
	*s = flexString(string(b))
	return nil
}

func floats(in []flexFloat) []float64 {
	if len(in) == 0 {
		return nil
	}
	out := make([]float64, len(in))
	for i, v := range in {
		out[i] = float64(v)
	}
	return out
}

// ParseJSON parses the JSON upload format.
func ParseJSON(raw []byte) (*Shot, error) {
	var js jsonShot
	if err := json.Unmarshal(raw, &js); err != nil {
		return nil, fmt.Errorf("%w: invalid JSON: %v", ErrNotAShot, err)
	}
	if len(js.Elapsed) == 0 {
		return nil, fmt.Errorf("%w: JSON document has no elapsed samples", ErrNotAShot)
	}

	clock := float64(js.Clock)
	if clock == 0 {
		clock = float64(js.Timestamp)
	}

	shot := &Shot{
		ProfileTitle: string(js.Profile.Title),
		AppVersion:   string(js.App.AppVersion),
		Series: Series{
			Elapsed:        floats(js.Elapsed),
			Pressure:       floats(js.Pressure.Pressure),
			PressureGoal:   floats(js.Pressure.Goal),
			Flow:           floats(js.Flow.Flow),
			FlowGoal:       floats(js.Flow.Goal),
			FlowWeight:     floats(js.Flow.ByWeight),
			FlowWeightRaw:  floats(js.Flow.ByWeightRaw),
			Weight:         floats(js.Totals.Weight),
			WaterDispensed: floats(js.Totals.WaterDispensed),
			TempBasket:     floats(js.Temp.Basket),
			TempMix:        floats(js.Temp.Mix),
			TempGoal:       floats(js.Temp.Goal),
			StateChange:    floats(js.State),
		},
	}
	if clock > 0 {
		shot.Clock = time.Unix(int64(clock), 0).UTC()
	}

	// Keep the embedded profile object verbatim.
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err == nil {
		if p, ok := top["profile"]; ok && string(p) != "{}" && string(p) != "null" {
			shot.Profile = p
		}
	}

	m := js.MetaBlock
	shot.Meta = Meta{
		BeanBrand:      string(m.Bean.Brand),
		BeanType:       string(m.Bean.Type),
		BeanNotes:      string(m.Bean.Notes),
		RoastLevel:     string(m.Bean.RoastLevel),
		RoastDate:      string(m.Bean.RoastDate),
		GrinderModel:   string(m.Grinder.Model),
		GrinderSetting: string(m.Grinder.Setting),
		DoseWeight:     float64(m.In),
		DrinkWeight:    float64(m.Out),
		DrinkTDS:       float64(m.Shot.TDS),
		DrinkEY:        float64(m.Shot.EY),
		Enjoyment:      int(m.Shot.Enjoyment),
		Notes:          string(m.Shot.Notes),
	}

	// Fall back to app settings for fields the meta block lacks.
	settings := js.App.Data.Settings
	getS := func(key string) string {
		if v, ok := settings[key]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
		return ""
	}
	getF := func(key string) float64 {
		v, ok := settings[key]
		if !ok {
			return 0
		}
		switch t := v.(type) {
		case float64:
			return t
		case string:
			f, err := strconv.ParseFloat(t, 64)
			if err != nil {
				return 0
			}
			return f
		}
		return 0
	}
	if shot.Meta.DoseWeight == 0 {
		shot.Meta.DoseWeight = getF("grinder_dose_weight")
	}
	if shot.Meta.DoseWeight == 0 {
		shot.Meta.DoseWeight = getF("DSx_bean_weight")
	}
	if shot.Meta.DoseWeight == 0 {
		shot.Meta.DoseWeight = getF("bean_weight")
	}
	if shot.Meta.DrinkWeight == 0 {
		shot.Meta.DrinkWeight = getF("drink_weight")
	}
	if shot.Meta.Barista == "" {
		shot.Meta.Barista = getS("my_name")
	}
	if shot.ProfileTitle == "" {
		shot.ProfileTitle = getS("profile_title")
	}
	return shot, nil
}
