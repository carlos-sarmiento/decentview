package parser

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The Tcl .shot file is a sequence of "key value" lines where value is
// either a scalar, a {brace-wrapped list}, or a multi-line brace block
// (settings/machine). We only need three shapes:
//
//   clock 1632207550
//   espresso_pressure {0.0 0.1 ...}
//   settings {
//       key value-or-{braced}
//       ...
//   }
//   profile {          <- JSON body inside braces in newer files
//     "title": ...
//   }

// tclSeriesKeys maps .shot array names to Series fields.
var tclSeriesKeys = map[string]func(*Series, []float64){
	"espresso_elapsed":            func(s *Series, v []float64) { s.Elapsed = v },
	"espresso_pressure":           func(s *Series, v []float64) { s.Pressure = v },
	"espresso_pressure_goal":      func(s *Series, v []float64) { s.PressureGoal = v },
	"espresso_flow":               func(s *Series, v []float64) { s.Flow = v },
	"espresso_flow_goal":          func(s *Series, v []float64) { s.FlowGoal = v },
	"espresso_flow_weight":        func(s *Series, v []float64) { s.FlowWeight = v },
	"espresso_flow_weight_raw":    func(s *Series, v []float64) { s.FlowWeightRaw = v },
	"espresso_weight":             func(s *Series, v []float64) { s.Weight = v },
	"espresso_water_dispensed":    func(s *Series, v []float64) { s.WaterDispensed = v },
	"espresso_temperature_basket": func(s *Series, v []float64) { s.TempBasket = v },
	"espresso_temperature_mix":    func(s *Series, v []float64) { s.TempMix = v },
	"espresso_temperature_goal":   func(s *Series, v []float64) { s.TempGoal = v },
	"espresso_state_change":       func(s *Series, v []float64) { s.StateChange = v },
}

// ParseTcl parses the classic .shot history file format.
func ParseTcl(content string) (*Shot, error) {
	shot := &Shot{}
	var settings map[string]string

	lines := strings.Split(content, "\n")
	i := 0
	sawSeries := false
	for i < len(lines) {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			i++
			continue
		}
		key, rest, _ := strings.Cut(line, " ")
		rest = strings.TrimSpace(rest)

		switch {
		case key == "clock":
			if v, err := strconv.ParseInt(rest, 10, 64); err == nil {
				shot.Clock = time.Unix(v, 0).UTC()
			}
			i++
		case key == "app_version":
			shot.AppVersion = strings.Trim(rest, "{}")
			i++
		case key == "profile" && rest == "{":
			body, next := collectBlock(lines, i)
			i = next
			// Newer files embed the profile as JSON inside the braces.
			body = strings.TrimSpace(body)
			if strings.HasPrefix(body, "\"") || strings.HasPrefix(body, "{") {
				candidate := "{" + strings.TrimPrefix(strings.TrimSuffix(body, "}"), "{") + "}"
				if !strings.HasPrefix(body, "{") {
					candidate = "{" + body + "}"
				}
				candidate = strings.ReplaceAll(candidate, `\/`, `/`)
				var probe map[string]any
				if err := json.Unmarshal([]byte(candidate), &probe); err == nil {
					shot.Profile = json.RawMessage(candidate)
					if t, ok := probe["title"].(string); ok {
						shot.ProfileTitle = t
					}
				}
			}
		case (key == "settings" || key == "machine") && rest == "{":
			body, next := collectBlock(lines, i)
			i = next
			if key == "settings" {
				settings = parseTclDictLines(body)
			}
		default:
			// Possibly a series array: key {v v v ...}, single line.
			if fn, ok := tclSeriesKeys[key]; ok && strings.HasPrefix(rest, "{") {
				// Arrays can in principle span lines until braces balance.
				full := rest
				for strings.Count(full, "{") > strings.Count(full, "}") && i+1 < len(lines) {
					i++
					full += " " + strings.TrimSpace(lines[i])
				}
				fn(&shot.Series, parseTclFloats(full))
				sawSeries = true
			}
			i++
		}
	}

	if !sawSeries || len(shot.Series.Elapsed) == 0 {
		return nil, fmt.Errorf("%w: no espresso_elapsed series found", ErrNotAShot)
	}

	applyTclSettings(shot, settings)
	return shot, nil
}

// collectBlock gathers the lines of a brace block opened at lines[start]
// ("key {") until braces balance, returning the inner body and the index
// after the closing line.
func collectBlock(lines []string, start int) (string, int) {
	depth := 0
	var body []string
	i := start
	for ; i < len(lines); i++ {
		line := lines[i]
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if i > start {
			if depth <= 0 {
				// Strip the trailing close brace from the last line.
				trimmed := strings.TrimSpace(line)
				if trimmed != "}" {
					body = append(body, strings.TrimSuffix(trimmed, "}"))
				}
				return strings.Join(body, "\n"), i + 1
			}
			body = append(body, line)
		} else if depth <= 0 {
			// Block opened and closed on one line.
			inner := line[strings.Index(line, "{")+1:]
			inner = strings.TrimSuffix(strings.TrimSpace(inner), "}")
			return inner, i + 1
		}
	}
	return strings.Join(body, "\n"), i
}

// parseTclFloats parses "{1.0 2.0 ...}" into a float slice. The de1app
// uses -10000000.0/10000000.0 sentinels in state_change; they are kept
// as-is (the frontend interprets sign changes as phase advances).
func parseTclFloats(s string) []float64 {
	s = strings.Trim(strings.TrimSpace(s), "{}")
	fields := strings.Fields(s)
	out := make([]float64, 0, len(fields))
	for _, f := range fields {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			continue
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseTclDictLines parses the body of the settings block: one
// "key value" pair per line, where value may be {braced possibly with
// spaces} or a bare scalar. Nested multi-line values (advanced_shot) are
// captured whole.
func parseTclDictLines(body string) map[string]string {
	out := map[string]string{}
	lines := strings.Split(body, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		key, rest, ok := strings.Cut(line, " ")
		if !ok {
			out[key] = ""
			continue
		}
		rest = strings.TrimSpace(rest)
		// Balance braces across lines if needed.
		for strings.Count(rest, "{") > strings.Count(rest, "}") && i+1 < len(lines) {
			i++
			rest += "\n" + strings.TrimSpace(lines[i])
		}
		if strings.HasPrefix(rest, "{") && strings.HasSuffix(rest, "}") {
			rest = strings.TrimSuffix(strings.TrimPrefix(rest, "{"), "}")
		}
		out[key] = rest
	}
	return out
}

func applyTclSettings(shot *Shot, settings map[string]string) {
	if settings == nil {
		return
	}
	get := func(k string) string { return strings.TrimSpace(settings[k]) }
	getF := func(k string) float64 {
		v, err := strconv.ParseFloat(get(k), 64)
		if err != nil {
			return 0
		}
		return v
	}

	m := &shot.Meta
	m.BeanBrand = get("bean_brand")
	m.BeanType = get("bean_type")
	m.BeanNotes = get("bean_notes")
	m.RoastLevel = get("roast_level")
	m.RoastDate = get("roast_date")
	m.GrinderModel = get("grinder_model")
	m.GrinderSetting = get("grinder_setting")
	m.Notes = get("espresso_notes")
	m.Barista = get("my_name")
	m.DrinkWeight = getF("drink_weight")
	m.DrinkTDS = getF("drink_tds")
	m.DrinkEY = getF("drink_ey")
	m.Enjoyment = int(getF("espresso_enjoyment"))
	for _, k := range []string{"grinder_dose_weight", "DSx_bean_weight", "bean_weight"} {
		if m.DoseWeight == 0 {
			m.DoseWeight = getF(k)
		}
	}

	if shot.ProfileTitle == "" {
		shot.ProfileTitle = get("profile_title")
	}
	if shot.ProfileTitle == "" {
		shot.ProfileTitle = get("profile")
	}
}
