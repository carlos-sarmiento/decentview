import { useEffect, useState } from 'react'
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
import { useTheme } from '@astryxdesign/core/theme'
import { getAnalytics, listShots, fmtDate, fmtDur, fmtRatio, type Analytics, type ShotSummary } from '../api'
import { EChart } from '../charts/EChart'
import { weeklyCountOption, weeklyTrendOption } from '../charts/shotChart'
import { vizColors } from '../charts/theme'

function Stat({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <Card padding={4}>
      <VStack gap={1}>
        <Text type="label" color="secondary">{label}</Text>
        <Heading level={2} type="display-3">{value}</Heading>
        {hint ? <Text type="supporting" color="secondary">{hint}</Text> : null}
      </VStack>
    </Card>
  )
}

export default function Dashboard() {
  const [analytics, setAnalytics] = useState<Analytics | null>(null)
  const [recent, setRecent] = useState<ShotSummary[]>([])
  const [error, setError] = useState('')
  const { mode } = useTheme()
  const navigate = useNavigate()
  const colors = vizColors(mode)

  useEffect(() => {
    Promise.all([getAnalytics(), listShots({ limit: 5 })])
      .then(([a, l]) => {
        setAnalytics(a)
        setRecent(l.shots)
      })
      .catch((e) => setError(String(e)))
  }, [])

  if (error) return <EmptyState title="Could not load analytics" description={error} />
  if (!analytics) return <HStack justify="center"><Spinner size="lg" label="Loading" /></HStack>

  if (analytics.total_shots === 0) {
    return (
      <EmptyState
        title="No shots yet"
        description="Point your DE1 tablet's Visualizer uploader at this server, or import your shot history files."
        actions={<Button label="Import shots" variant="primary" onClick={() => navigate('/import')} />}
      />
    )
  }

  const weekly = analytics.weekly
  return (
    <VStack gap={4}>
      <Heading level={1}>Dashboard</Heading>

      <Grid columns={{ minWidth: 200 }} gap={3}>
        <Stat label="Total shots" value={String(analytics.total_shots)} />
        <Stat label="This week" value={String(analytics.shots_this_week)} />
        <Stat label="Avg duration" value={fmtDur(analytics.avg_duration)} />
        <Stat label="Avg ratio" value={fmtRatio(analytics.avg_ratio)} />
        {analytics.avg_enjoyment > 0
          ? <Stat label="Avg enjoyment" value={analytics.avg_enjoyment.toFixed(0)} hint="of 100" />
          : null}
      </Grid>

      <Card padding={4}>
        <VStack gap={2}>
          <Text type="label">Shots per week</Text>
          <EChart option={weeklyCountOption(weekly, mode)} height={220} />
        </VStack>
      </Card>

      <Grid columns={{ minWidth: 380 }} gap={3}>
        <Card padding={4}>
          <VStack gap={2}>
            <Text type="label">Shot duration (weekly avg, min–max band)</Text>
            <EChart
              option={weeklyTrendOption(
                weekly.map((w) => ({ week: w.week, avg: w.avg_duration, min: w.min_duration, max: w.max_duration })),
                'Duration (s)', mode, colors.pressure,
              )}
              height={220}
            />
          </VStack>
        </Card>
        <Card padding={4}>
          <VStack gap={2}>
            <Text type="label">Ratio trend (weekly avg)</Text>
            <EChart
              option={weeklyTrendOption(
                weekly.filter((w) => w.avg_ratio > 0).map((w) => ({ week: w.week, avg: w.avg_ratio })),
                'Ratio', mode, colors.weight,
              )}
              height={220}
            />
          </VStack>
        </Card>
      </Grid>

      <Card padding={4}>
        <VStack gap={2}>
          <HStack justify="between" align="center">
            <Text type="label">Recent shots</Text>
            <Button label="All shots" variant="ghost" size="sm" onClick={() => navigate('/shots')} />
          </HStack>
          <VStack gap={1}>
            {recent.map((s) => (
              <Card key={s.id} padding={2} variant="muted">
                <HStack justify="between" align="center" gap={3}>
                  <VStack gap={0}>
                    <Text weight="semibold">{s.profile_title || 'Unknown profile'}</Text>
                    <Text type="supporting" color="secondary">
                      {fmtDate(s.clock)}
                      {s.bean_brand || s.bean_type ? ` · ${[s.bean_brand, s.bean_type].filter(Boolean).join(' ')}` : ''}
                    </Text>
                  </VStack>
                  <HStack gap={3} align="center">
                    <Text type="supporting" color="secondary">{fmtDur(s.duration_sec)} · {fmtRatio(s.ratio)}</Text>
                    <Button label="View" variant="secondary" size="sm" onClick={() => navigate(`/shots/${s.id}`)} />
                  </HStack>
                </HStack>
              </Card>
            ))}
          </VStack>
        </VStack>
      </Card>
    </VStack>
  )
}
