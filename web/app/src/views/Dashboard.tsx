import { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Card } from '@astryxdesign/core/Card'
import { Grid } from '@astryxdesign/core/Grid'
import { VStack } from '@astryxdesign/core/VStack'
import { HStack } from '@astryxdesign/core/HStack'
import { Heading } from '@astryxdesign/core/Heading'
import { Text } from '@astryxdesign/core/Text'
import { Spinner } from '@astryxdesign/core/Spinner'
import { EmptyState } from '@astryxdesign/core/EmptyState'
import { Button } from '@astryxdesign/core/Button'
import { SegmentedControl, SegmentedControlItem } from '@astryxdesign/core/SegmentedControl'
import { DateRangeInput, type DateRange } from '@astryxdesign/core/DateRangeInput'
import { useTheme } from '@astryxdesign/core/theme'
import { getAnalytics, listShots, fmtDate, fmtDur, fmtRatio, type Analytics, type Bucket, type ShotSummary } from '../api'
import { EChart } from '../charts/EChart'
import { weeklyCountOption, weeklyTrendOption } from '../charts/shotChart'
import { vizColors } from '../charts/theme'

type Preset = '7d' | '30d' | '90d' | '1y' | 'all' | 'custom'

function presetRange(p: Preset): { from?: number; to?: number } {
  const day = 86400
  const now = Math.floor(Date.now() / 1000)
  switch (p) {
    case '7d': return { from: now - 7 * day }
    case '30d': return { from: now - 30 * day }
    case '90d': return { from: now - 90 * day }
    case '1y': return { from: now - 365 * day }
    default: return {}
  }
}

function isoToUnix(iso: string, endOfDay = false): number {
  const d = new Date(`${iso}T${endOfDay ? '23:59:59' : '00:00:00'}`)
  return Math.floor(d.getTime() / 1000)
}

function Stat({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <Card padding={4}>
      <VStack gap={1}>
        <Text type="supporting" color="secondary">{label}</Text>
        <HStack gap={1} align="end">
          <Heading level={2} type="display-3">{value}</Heading>
          {hint ? <Text type="supporting" color="secondary">{hint}</Text> : null}
        </HStack>
      </VStack>
    </Card>
  )
}

export default function Dashboard() {
  const [analytics, setAnalytics] = useState<Analytics | null>(null)
  const [recent, setRecent] = useState<ShotSummary[]>([])
  const [error, setError] = useState('')
  const [preset, setPreset] = useState<Preset>('all')
  const [custom, setCustom] = useState<DateRange | null>(null)
  const [bucket, setBucket] = useState<Bucket>('day')
  const { mode } = useTheme()
  const navigate = useNavigate()
  const colors = vizColors(mode)

  const range = useMemo(() => {
    if (preset === 'custom' && custom) {
      return { from: isoToUnix(custom.start), to: isoToUnix(custom.end, true) }
    }
    return presetRange(preset)
  }, [preset, custom])

  useEffect(() => {
    getAnalytics(range.from, range.to, bucket)
      .then(setAnalytics)
      .catch((e) => setError(String(e)))
  }, [range, bucket])

  useEffect(() => {
    listShots({ limit: 5 }).then((l) => setRecent(l.shots)).catch(() => {})
  }, [])

  if (error) return <EmptyState title="Could not load analytics" description={error} />
  if (!analytics) return <HStack justify="center"><Spinner size="lg" label="Loading" /></HStack>

  const noShotsAtAll = analytics.total_shots === 0 && preset === 'all'
  if (noShotsAtAll) {
    return (
      <EmptyState
        title="No shots yet"
        description="Point your DE1 tablet's Visualizer uploader at this server, or import your shot history files."
        actions={<Button label="Import shots" variant="primary" onClick={() => navigate('/import')} />}
      />
    )
  }

  const weekly = analytics.buckets
  const bucketNoun = { hour: 'hour', day: 'day', week: 'week', month: 'month', year: 'year' }[analytics.bucket_size]
  return (
    <VStack gap={4}>
      <HStack justify="between" align="center" wrap="wrap" gap={2}>
        <Heading level={1}>Dashboard</Heading>
        <HStack gap={2} align="center" wrap="wrap">
          <SegmentedControl
            label="Date range"
            value={preset}
            onChange={(v) => setPreset(v as Preset)}
            size="sm">
            <SegmentedControlItem value="7d" label="7 days" />
            <SegmentedControlItem value="30d" label="30 days" />
            <SegmentedControlItem value="90d" label="90 days" />
            <SegmentedControlItem value="1y" label="1 year" />
            <SegmentedControlItem value="all" label="All time" />
            <SegmentedControlItem value="custom" label="Custom" />
          </SegmentedControl>
          {preset === 'custom' && (
            <DateRangeInput
              label="Custom range"
              isLabelHidden
              size="sm"
              value={custom}
              onChange={setCustom}
            />
          )}
          <SegmentedControl
            label="Group by"
            value={bucket}
            onChange={(v) => setBucket(v as Bucket)}
            size="sm">
            <SegmentedControlItem value="hour" label="Hour" />
            <SegmentedControlItem value="day" label="Day" />
            <SegmentedControlItem value="week" label="Week" />
            <SegmentedControlItem value="month" label="Month" />
            <SegmentedControlItem value="year" label="Year" />
          </SegmentedControl>
        </HStack>
      </HStack>

      <Grid columns={{ minWidth: 180 }} gap={3}>
        <Stat label="Shots" value={String(analytics.total_shots)} />
        <Stat label="This week" value={String(analytics.shots_this_week)} />
        <Stat label="Avg duration" value={analytics.avg_duration.toFixed(1)} hint="sec" />
        <Stat label="Avg ratio" value={fmtRatio(analytics.avg_ratio)} />
        {analytics.avg_enjoyment > 0 && (
          <Stat label="Avg enjoyment" value={analytics.avg_enjoyment.toFixed(0)} hint="/ 100" />
        )}
      </Grid>

      {analytics.total_shots === 0 ? (
        <EmptyState isCompact title="No shots in this range" description="Widen the date range to see analytics." />
      ) : (
        <>
          <Card padding={4}>
            <VStack gap={3}>
              <Text weight="semibold">Shots per {bucketNoun}</Text>
              <EChart option={weeklyCountOption(weekly, analytics.bucket_size, mode)} height={220} />
            </VStack>
          </Card>

          <Grid columns={{ minWidth: 380 }} gap={3}>
            <Card padding={4}>
              <VStack gap={3}>
                <VStack gap={0}>
                  <Text weight="semibold">Shot duration</Text>
                  <Text type="supporting" color="secondary">Average per {bucketNoun} with min–max band</Text>
                </VStack>
                <EChart
                  option={weeklyTrendOption(
                    weekly.map((w) => ({
                      bucket: w.bucket,
                      avg: w.count > 0 ? w.avg_duration : null,
                      min: w.min_duration,
                      max: w.max_duration,
                    })),
                    analytics.bucket_size, 'Duration (s)', mode, colors.pressure,
                  )}
                  height={220}
                />
              </VStack>
            </Card>
            <Card padding={4}>
              <VStack gap={3}>
                <VStack gap={0}>
                  <Text weight="semibold">Brew ratio</Text>
                  <Text type="supporting" color="secondary">Average per {bucketNoun}, dose → beverage</Text>
                </VStack>
                <EChart
                  option={weeklyTrendOption(
                    weekly.map((w) => ({
                      bucket: w.bucket,
                      avg: w.avg_ratio > 0 ? w.avg_ratio : null,
                    })),
                    analytics.bucket_size, 'Ratio', mode, colors.weight,
                  )}
                  height={220}
                />
              </VStack>
            </Card>
          </Grid>
        </>
      )}

      <Card padding={4}>
        <VStack gap={3}>
          <HStack justify="between" align="center">
            <Text weight="semibold">Recent shots</Text>
            <Button label="All shots" variant="ghost" size="sm" onClick={() => navigate('/shots')} />
          </HStack>
          <VStack gap={1.5}>
            {recent.map((s) => (
              <Card key={s.id} padding={3} variant="muted">
                <div style={{ cursor: 'pointer' }} onClick={() => navigate(`/shots/${s.id}`)}>
                  <HStack justify="between" align="center" gap={3}>
                    <VStack gap={0.5}>
                      <Text weight="semibold">{s.profile_title || 'Unknown profile'}</Text>
                      <Text type="supporting" color="secondary">
                        {fmtDate(s.clock)}
                        {s.bean_brand || s.bean_type ? ` · ${[s.bean_brand, s.bean_type].filter(Boolean).join(' ')}` : ''}
                      </Text>
                    </VStack>
                    <Text type="supporting" color="secondary" hasTabularNumbers>
                      {fmtDur(s.duration_sec)} · {fmtRatio(s.ratio)}
                    </Text>
                  </HStack>
                </div>
              </Card>
            ))}
          </VStack>
        </VStack>
      </Card>
    </VStack>
  )
}
