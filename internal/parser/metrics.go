package parser

// Metrics are the derived per-shot numbers stored alongside the raw data
// so list views and analytics work with plain SQL.
type Metrics struct {
	DurationSec   float64 `json:"duration_sec"`
	PeakPressure  float64 `json:"peak_pressure"`
	AvgPressure   float64 `json:"avg_pressure"`
	PeakFlow      float64 `json:"peak_flow"`
	AvgFlow       float64 `json:"avg_flow"`
	MaxTempBasket float64 `json:"max_temp_basket"`
	// FirstDripsSec is the elapsed time when scale weight first exceeded
	// 1g — a proxy for when coffee started flowing. 0 when no scale data.
	FirstDripsSec float64 `json:"first_drips_sec"`
	// Ratio is drink weight / dose weight, 0 when either is unknown.
	Ratio float64 `json:"ratio"`
}

// ComputeMetrics derives Metrics from a parsed shot.
func ComputeMetrics(s *Shot) Metrics {
	m := Metrics{DurationSec: s.Duration()}

	m.PeakPressure, m.AvgPressure = peakAndAvg(s.Series.Pressure)
	m.PeakFlow, m.AvgFlow = peakAndAvg(s.Series.Flow)
	m.MaxTempBasket, _ = peakAndAvg(s.Series.TempBasket)

	for i, w := range s.Series.Weight {
		if w > 1.0 && i < len(s.Series.Elapsed) {
			m.FirstDripsSec = s.Series.Elapsed[i]
			break
		}
	}

	if s.Meta.DoseWeight > 0 && s.Meta.DrinkWeight > 0 {
		m.Ratio = s.Meta.DrinkWeight / s.Meta.DoseWeight
	}
	return m
}

func peakAndAvg(v []float64) (peak, avg float64) {
	if len(v) == 0 {
		return 0, 0
	}
	var sum float64
	for _, x := range v {
		if x > peak {
			peak = x
		}
		sum += x
	}
	return peak, sum / float64(len(v))
}
