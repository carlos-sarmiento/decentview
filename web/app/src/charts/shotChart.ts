import type { EChartsCoreOption } from 'echarts/core'
import { fmtBucket, type Bucket, type Series, type ShotDetail } from '../api'
import { vizColors, FONT, type VizColors } from './theme'

// state_change uses ±10000000 sentinels; a sign flip marks a frame
// (profile step) advance. Returns elapsed times of each advance.
export function phaseBoundaries(s: Series): number[] {
  const sc = s.state_change
  if (!sc || sc.length === 0) return []
  const out: number[] = []
  let prev = sc[0]
  for (let i = 1; i < sc.length; i++) {
    const cur = sc[i]
    if (cur !== prev && Math.abs(cur) >= 1000000 && Math.abs(prev) >= 1000000) {
      if (Math.sign(cur) !== Math.sign(prev)) out.push(s.elapsed[i])
    }
    prev = cur
  }
  return out
}

function zip(elapsed: number[], values?: number[], shift = 0): [number, number][] {
  if (!values) return []
  const n = Math.min(elapsed.length, values.length)
  const out: [number, number][] = []
  for (let i = 0; i < n; i++) out.push([+(elapsed[i] - shift).toFixed(3), values[i]])
  return out
}

// Round to at most two decimals for display; trailing zeros dropped.
const fmtNum = (v: unknown) =>
  typeof v === 'number' ? String(Math.round(v * 100) / 100) : '—'

function baseOption(c: VizColors): EChartsCoreOption {
  return {
    backgroundColor: 'transparent',
    textStyle: { fontFamily: FONT, color: c.inkSecondary },
    animation: false,
    grid: { left: 48, right: 48, top: 36, bottom: 44, containLabel: false },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'line', lineStyle: { color: c.inkMuted, width: 1 } },
      valueFormatter: fmtNum,
    },
    xAxis: {
      type: 'value',
      name: 'seconds',
      nameLocation: 'middle',
      nameGap: 28,
      axisLine: { lineStyle: { color: c.axis } },
      axisLabel: { color: c.inkMuted },
      splitLine: { show: false },
    },
  }
}

// Single-shot chart: pressure/flow (bar-ish scale, 0–12) on the left
// axis, temperature on the right. Goals dashed. Phase boundaries as
// subtle vertical mark lines.
export function shotDetailOption(shot: ShotDetail, mode: 'light' | 'dark'): EChartsCoreOption {
  const c = vizColors(mode)
  const s = shot.series
  const el = s.elapsed
  const phases = phaseBoundaries(s)

  const mkLine = (
    name: string, data: [number, number][], color: string,
    opts: { dashed?: boolean; yAxis?: number; width?: number } = {},
  ) => ({
    name,
    type: 'line' as const,
    data,
    yAxisIndex: opts.yAxis ?? 0,
    showSymbol: false,
    lineStyle: { color, width: opts.width ?? 2, type: opts.dashed ? 'dashed' as const : 'solid' as const },
    itemStyle: { color },
    emphasis: { disabled: true },
  })

  const series = [
    mkLine('Pressure (bar)', zip(el, s.pressure), c.pressure),
    ...(s.pressure_goal?.length ? [mkLine('Pressure goal', zip(el, s.pressure_goal), c.pressure, { dashed: true, width: 1 })] : []),
    mkLine('Flow (ml/s)', zip(el, s.flow), c.flow),
    ...(s.flow_goal?.length ? [mkLine('Flow goal', zip(el, s.flow_goal), c.flow, { dashed: true, width: 1 })] : []),
    ...(s.flow_weight?.length ? [mkLine('Weight flow (g/s)', zip(el, s.flow_weight), c.weight)] : []),
    ...(s.temp_basket?.length ? [mkLine('Basket temp (°C)', zip(el, s.temp_basket), c.temp, { yAxis: 1 })] : []),
    ...(s.temp_goal?.length ? [mkLine('Temp goal', zip(el, s.temp_goal), c.temp, { yAxis: 1, dashed: true, width: 1 })] : []),
  ]

  // Phase boundaries ride the first series as a markLine.
  if (phases.length && series.length) {
    ;(series[0] as Record<string, unknown>).markLine = {
      silent: true,
      symbol: 'none',
      lineStyle: { color: c.inkMuted, width: 1, type: 'solid', opacity: 0.45 },
      label: { show: false },
      data: phases.map((x) => ({ xAxis: x })),
    }
  }

  return {
    ...baseOption(c),
    legend: {
      top: 0,
      textStyle: { color: c.inkSecondary, fontFamily: FONT },
      icon: 'rect',
      itemWidth: 14,
      itemHeight: 2,
    },
    yAxis: [
      {
        type: 'value',
        name: 'bar · ml/s · g/s',
        nameTextStyle: { color: c.inkMuted, align: 'left' },
        min: 0,
        axisLabel: { color: c.inkMuted },
        splitLine: { lineStyle: { color: c.grid, width: 1 } },
      },
      {
        type: 'value',
        name: '°C',
        nameTextStyle: { color: c.inkMuted, align: 'right' },
        min: (v: { min: number }) => Math.floor(v.min - 2),
        max: (v: { max: number }) => Math.ceil(v.max + 2),
        axisLabel: { color: c.inkMuted },
        splitLine: { show: false },
      },
    ],
    series,
  }
}

export type OverlayMeasure = 'pressure' | 'flow' | 'weight_flow'

// Overlay chart for comparison: one measure, N shots. Shot identity is
// color (validated compare palette); measure picked by toggle.
export function overlayOption(
  shots: ShotDetail[],
  measure: OverlayMeasure,
  alignFirstDrips: boolean,
  mode: 'light' | 'dark',
  opts: { colorOffset?: number; hideLegend?: boolean } = {},
): EChartsCoreOption {
  const c = vizColors(mode)
  const unit = { pressure: 'bar', flow: 'ml/s', weight_flow: 'g/s' }[measure]

  const series = shots.map((shot, i) => {
    const s = shot.series
    const values = measure === 'pressure' ? s.pressure : measure === 'flow' ? s.flow : s.flow_weight
    const shift = alignFirstDrips ? shot.first_drips_sec : 0
    const color = c.compare[((opts.colorOffset ?? 0) + i) % c.compare.length]
    return {
      name: shotLabel(shot),
      type: 'line' as const,
      data: zip(s.elapsed, values, shift),
      showSymbol: false,
      lineStyle: { color, width: 2 },
      itemStyle: { color },
      emphasis: { focus: 'series' as const },
    }
  })

  return {
    ...baseOption(c),
    legend: opts.hideLegend
      ? { show: false }
      : {
          top: 0,
          textStyle: { color: c.inkSecondary, fontFamily: FONT },
          icon: 'rect',
          itemWidth: 14,
          itemHeight: 2,
        },
    xAxis: {
      ...(baseOption(c).xAxis as object),
      name: alignFirstDrips ? 'seconds since first drips' : 'seconds',
    },
    yAxis: {
      type: 'value',
      // Unit rides the axis labels; a name at the top collides with the
      // legend row.
      min: 0,
      axisLabel: {
        color: c.inkMuted,
        formatter: (v: number) => `${v} ${unit}`,
      },
      splitLine: { lineStyle: { color: c.grid, width: 1 } },
    },
    series,
  }
}

export function shotLabel(shot: ShotDetail): string {
  const d = new Date(shot.clock * 1000)
  const date = d.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })
  const time = d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
  return shot.profile_title ? `${date} ${time} · ${shot.profile_title}` : `${date} ${time}`
}

function trendTooltip(c: VizColors) {
  return {
    trigger: 'axis' as const,
    backgroundColor: c.tooltipBg,
    borderColor: c.grid,
    borderWidth: 1,
    padding: [8, 12] as [number, number],
    textStyle: { color: c.ink, fontFamily: FONT, fontSize: 12 },
    valueFormatter: fmtNum,
    axisPointer: {
      type: 'line' as const,
      lineStyle: { color: c.inkMuted, width: 1, type: 'solid' as const },
    },
  }
}

// Bucketed trend charts for the dashboard.
export function weeklyCountOption(
  weeks: { bucket: number; count: number }[],
  bucket: Bucket,
  mode: 'light' | 'dark',
): EChartsCoreOption {
  const c = vizColors(mode)
  return {
    backgroundColor: 'transparent',
    textStyle: { fontFamily: FONT, color: c.inkSecondary },
    animation: false,
    grid: { left: 40, right: 16, top: 16, bottom: 30 },
    tooltip: { ...trendTooltip(c), axisPointer: { type: 'shadow' } },
    xAxis: {
      type: 'category',
      data: weeks.map((w) => fmtBucket(w.bucket, bucket)),
      axisLine: { lineStyle: { color: c.axis } },
      axisLabel: { color: c.inkMuted, fontSize: 11, hideOverlap: true },
      axisTick: { show: false },
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      axisLabel: { color: c.inkMuted, fontSize: 11 },
      splitLine: { lineStyle: { color: c.grid, width: 1 } },
    },
    series: [{
      name: 'Shots',
      type: 'bar',
      data: weeks.map((w) => w.count),
      itemStyle: { color: c.flow, borderRadius: [4, 4, 0, 0] },
      barMaxWidth: 22,
    }],
  }
}

// avg: null marks an empty bucket — rendered as a gap in the line while
// the axis category stays in place, so time stays continuous.
export function weeklyTrendOption(
  weeks: { bucket: number; avg: number | null; min?: number; max?: number }[],
  bucket: Bucket,
  name: string,
  mode: 'light' | 'dark',
  color?: string,
): EChartsCoreOption {
  const c = vizColors(mode)
  const hue = color ?? c.pressure
  const cats = weeks.map((w) => fmtBucket(w.bucket, bucket))
  const hasBand = weeks.some((w) => w.avg !== null && w.min !== undefined && w.max !== undefined && w.max > 0)

  const bandSeries = hasBand
    ? [
        {
          name: 'min', type: 'line' as const,
          data: weeks.map((w) => (w.avg === null ? null : w.min ?? 0)),
          stack: 'band', lineStyle: { opacity: 0 }, symbol: 'none', tooltip: { show: false },
        },
        {
          name: 'range', type: 'line' as const,
          data: weeks.map((w) => (w.avg === null ? null : (w.max ?? 0) - (w.min ?? 0))),
          stack: 'band', lineStyle: { opacity: 0 }, symbol: 'none',
          areaStyle: { color: hue, opacity: 0.1 }, tooltip: { show: false },
        },
      ]
    : []

  return {
    backgroundColor: 'transparent',
    textStyle: { fontFamily: FONT, color: c.inkSecondary },
    animation: false,
    grid: { left: 44, right: 16, top: 16, bottom: 30 },
    tooltip: trendTooltip(c),
    xAxis: {
      type: 'category',
      data: cats,
      boundaryGap: false,
      axisLine: { lineStyle: { color: c.axis } },
      axisLabel: { color: c.inkMuted, fontSize: 11, hideOverlap: true },
      axisTick: { show: false },
    },
    yAxis: {
      type: 'value',
      scale: true,
      axisLabel: { color: c.inkMuted, fontSize: 11 },
      splitLine: { lineStyle: { color: c.grid, width: 1 } },
    },
    series: [
      ...bandSeries,
      {
        name,
        type: 'line',
        data: weeks.map((w) => (w.avg === null ? null : +w.avg.toFixed(2))),
        showSymbol: weeks.length <= 24,
        symbolSize: 6,
        smooth: 0.25,
        connectNulls: false,
        lineStyle: { color: hue, width: 2 },
        itemStyle: { color: hue, borderColor: c.symbolRing, borderWidth: 2 },
        areaStyle: { color: hue, opacity: 0.06 },
      },
    ],
  }
}
