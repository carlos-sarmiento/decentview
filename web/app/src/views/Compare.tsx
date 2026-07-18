import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Card } from '@astryxdesign/core/Card'
import { Grid } from '@astryxdesign/core/Grid'
import { VStack } from '@astryxdesign/core/VStack'
import { HStack } from '@astryxdesign/core/HStack'
import { Heading } from '@astryxdesign/core/Heading'
import { Text } from '@astryxdesign/core/Text'
import { Button } from '@astryxdesign/core/Button'
import { Spinner } from '@astryxdesign/core/Spinner'
import { EmptyState } from '@astryxdesign/core/EmptyState'
import { SegmentedControl, SegmentedControlItem } from '@astryxdesign/core/SegmentedControl'
import { Switch } from '@astryxdesign/core/Switch'
import { useTheme } from '@astryxdesign/core/theme'
import { getShot, fmtDate, fmtDur, fmtRatio, type ShotDetail } from '../api'
import { EChart } from '../charts/EChart'
import { overlayOption, shotLabel, type OverlayMeasure } from '../charts/shotChart'
import { vizColors } from '../charts/theme'
import { useCompare } from '../compare'

export default function Compare() {
  const { ids, toggle, clear } = useCompare()
  const [shots, setShots] = useState<ShotDetail[]>([])
  const [loading, setLoading] = useState(false)
  const [measure, setMeasure] = useState<OverlayMeasure>('pressure')
  const [alignDrips, setAlignDrips] = useState(false)
  const { mode } = useTheme()
  const navigate = useNavigate()
  const colors = vizColors(mode)

  useEffect(() => {
    if (ids.length === 0) {
      setShots([])
      return
    }
    setLoading(true)
    Promise.all(ids.map((id) => getShot(id).catch(() => null)))
      .then((r) => setShots(r.filter((s): s is ShotDetail => s !== null)))
      .finally(() => setLoading(false))
  }, [ids])

  if (ids.length < 2) {
    return (
      <EmptyState
        title="Pick shots to compare"
        description="Select two to four shots from the shots list using the checkboxes, then come back here."
        actions={<Button label="Go to shots" variant="primary" onClick={() => navigate('/shots')} />}
      />
    )
  }
  if (loading && shots.length === 0) {
    return <HStack justify="center"><Spinner size="lg" label="Loading shots" /></HStack>
  }

  const anyDrips = shots.some((s) => s.first_drips_sec > 0)

  return (
    <VStack gap={4}>
      <HStack justify="between" align="center" wrap="wrap" gap={2}>
        <Heading level={1}>Compare {shots.length} shots</Heading>
        <Button label="Clear selection" variant="ghost" onClick={clear} />
      </HStack>

      <Grid columns={{ minWidth: 240 }} gap={3}>
        {shots.map((s, i) => (
          <Card key={s.id} padding={3}>
            <VStack gap={1}>
              <HStack gap={2} align="center">
                <span style={{
                  width: 10, height: 10, borderRadius: 5, flexShrink: 0,
                  background: colors.compare[i % colors.compare.length],
                }} />
                <Text weight="semibold" maxLines={1}>{s.profile_title || 'Unknown profile'}</Text>
              </HStack>
              <Text type="supporting" color="secondary">{fmtDate(s.clock)}</Text>
              <Text type="supporting" color="secondary">
                {[s.bean_brand, s.bean_type].filter(Boolean).join(' ') || 'Unknown bean'}
                {s.grinder_setting ? ` · grind ${s.grinder_setting}` : ''}
              </Text>
              <HStack gap={3}>
                <Text type="supporting" hasTabularNumbers>{fmtDur(s.duration_sec)}</Text>
                <Text type="supporting" hasTabularNumbers>{fmtRatio(s.ratio)}</Text>
                <Text type="supporting" hasTabularNumbers>{s.peak_pressure.toFixed(1)} bar pk</Text>
                {s.enjoyment > 0 && <Text type="supporting" hasTabularNumbers>{s.enjoyment}/100</Text>}
              </HStack>
              <HStack gap={1}>
                <Button label="View" variant="secondary" size="sm" onClick={() => navigate(`/shots/${s.id}`)} />
                <Button label="Remove" variant="ghost" size="sm" onClick={() => toggle(s.id)} />
              </HStack>
            </VStack>
          </Card>
        ))}
      </Grid>

      <Card padding={4}>
        <VStack gap={3}>
          <HStack justify="between" align="center" wrap="wrap" gap={2}>
            <Text type="label">Overlay</Text>
            <HStack gap={3} align="center">
              <SegmentedControl label="Measure" value={measure} onChange={(v) => setMeasure(v as OverlayMeasure)} size="sm">
                <SegmentedControlItem value="pressure" label="Pressure" />
                <SegmentedControlItem value="flow" label="Flow" />
                <SegmentedControlItem value="weight_flow" label="Weight flow" />
              </SegmentedControl>
              {anyDrips && (
                <Switch label="Align at first drips" value={alignDrips} onChange={setAlignDrips} />
              )}
            </HStack>
          </HStack>
          <EChart option={overlayOption(shots, measure, alignDrips, mode)} height={420} />
          {alignDrips && (
            <Text type="supporting" color="secondary">
              Curves shifted so t=0 is when each shot first registered weight on the scale.
            </Text>
          )}
        </VStack>
      </Card>

      <Card padding={4}>
        <VStack gap={2}>
          <Text type="label">Side by side</Text>
          <Grid columns={{ minWidth: 380 }} gap={3}>
            {shots.map((s, i) => (
              <VStack key={s.id} gap={1}>
                <Text type="supporting" weight="semibold">{shotLabel(s)}</Text>
                <EChart
                  option={overlayOption([s], measure, false, mode, { colorOffset: i, hideLegend: true })}
                  height={220}
                />
              </VStack>
            ))}
          </Grid>
        </VStack>
      </Card>
    </VStack>
  )
}
