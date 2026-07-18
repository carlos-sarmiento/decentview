// Chart color system. Series hues validated for CVD separation and
// surface contrast in both modes (dataviz validator, 4-slot palette).
// Identity is fixed per measure: pressure=green, flow=blue,
// weight=orange, temperature=red. Goals are dashed strokes of the same
// hue so goal-vs-actual reads as one entity.

export interface VizColors {
  pressure: string
  flow: string
  weight: string
  temp: string
  ink: string
  inkSecondary: string
  inkMuted: string
  grid: string
  axis: string
  surface: string
  tooltipBg: string
  // Ring color for line symbols so dots stay legible over lines.
  symbolRing: string
  // Comparison overlay: per-shot accents (shot identity), same validated
  // 4-slot palette reused because measure identity is carried by dash
  // pattern in overlay mode.
  compare: string[]
}

export function vizColors(mode: 'light' | 'dark'): VizColors {
  if (mode === 'dark') {
    return {
      pressure: '#008300',
      flow: '#3987e5',
      weight: '#d95926',
      temp: '#e66767',
      ink: '#ffffff',
      inkSecondary: '#c3c2b7',
      inkMuted: '#898781',
      grid: '#2c2c2a',
      axis: '#383835',
      surface: 'transparent',
      tooltipBg: '#26262a',
      symbolRing: '#1a1a19',
      // 8-slot CVD-ordered palette (dark steps); cycles past 8.
      compare: ['#3987e5', '#199e70', '#c98500', '#008300', '#9085e9', '#e66767', '#d55181', '#d95926'],
    }
  }
  return {
    pressure: '#008300',
    flow: '#2a78d6',
    weight: '#eb6834',
    temp: '#e34948',
    ink: '#0b0b0b',
    inkSecondary: '#52514e',
    inkMuted: '#898781',
    grid: '#ececea',
    axis: '#c9c8c2',
    surface: 'transparent',
    tooltipBg: '#ffffff',
    symbolRing: '#ffffff',
    // 8-slot CVD-ordered palette (light steps); cycles past 8.
    compare: ['#2a78d6', '#1baf7a', '#eda100', '#008300', '#4a3aa7', '#e34948', '#e87ba4', '#eb6834'],
  }
}

export const FONT = 'system-ui, sans-serif'
