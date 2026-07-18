import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { Card } from '@astryxdesign/core/Card'
import { Grid } from '@astryxdesign/core/Grid'
import { VStack } from '@astryxdesign/core/VStack'
import { HStack } from '@astryxdesign/core/HStack'
import { Heading } from '@astryxdesign/core/Heading'
import { Text } from '@astryxdesign/core/Text'
import { Button } from '@astryxdesign/core/Button'
import { Spinner } from '@astryxdesign/core/Spinner'
import { EmptyState } from '@astryxdesign/core/EmptyState'
import { Divider } from '@astryxdesign/core/Divider'
import { AlertDialog } from '@astryxdesign/core/AlertDialog'
import { useTheme } from '@astryxdesign/core/theme'
import { getShot, deleteShot, fmtDate, fmtDur, fmtRatio, type ShotDetail } from '../api'
import { EChart } from '../charts/EChart'
import { shotDetailOption } from '../charts/shotChart'
import { useCompare, MAX_COMPARE } from '../compare'

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <VStack gap={0}>
      <Text type="supporting" color="secondary">{label}</Text>
      <Text weight="semibold">{value}</Text>
    </VStack>
  )
}

export default function ShotDetailView() {
  const { id } = useParams()
  const [shot, setShot] = useState<ShotDetail | null>(null)
  const [error, setError] = useState('')
  const [confirmDelete, setConfirmDelete] = useState(false)
  const { mode } = useTheme()
  const navigate = useNavigate()
  const { ids, toggle } = useCompare()

  useEffect(() => {
    setShot(null)
    getShot(id!).then(setShot).catch((e) => setError(String(e)))
  }, [id])

  if (error) return <EmptyState title="Shot not found" description={error} actions={<Button label="Back to shots" onClick={() => navigate('/shots')} />} />
  if (!shot) return <HStack justify="center"><Spinner size="lg" label="Loading shot" /></HStack>

  const inCompare = ids.includes(shot.id)
  const bean = [shot.bean_brand, shot.bean_type].filter(Boolean).join(' ')
  const doseStr = shot.dose_weight > 0 ? `${shot.dose_weight.toFixed(1)}g` : '—'
  const outStr = shot.drink_weight > 0 ? `${shot.drink_weight.toFixed(1)}g` : '—'

  return (
    <VStack gap={4}>
      <HStack justify="between" align="center" wrap="wrap" gap={2}>
        <VStack gap={0}>
          <Heading level={1}>{shot.profile_title || 'Espresso shot'}</Heading>
          <Text color="secondary">{fmtDate(shot.clock)}{bean ? ` · ${bean}` : ''}</Text>
        </VStack>
        <HStack gap={2}>
          <Button
            label={inCompare ? 'Remove from compare' : 'Add to compare'}
            variant={inCompare ? 'secondary' : 'primary'}
            isDisabled={!inCompare && ids.length >= MAX_COMPARE}
            onClick={() => toggle(shot.id)}
          />
          <Button label="Delete" variant="destructive" onClick={() => setConfirmDelete(true)} />
          <Button label="Back" variant="ghost" onClick={() => navigate(-1)} />
        </HStack>
      </HStack>

      <AlertDialog
        isOpen={confirmDelete}
        onOpenChange={setConfirmDelete}
        title="Delete this shot?"
        description={`${shot.profile_title || 'Shot'} from ${fmtDate(shot.clock)} will be permanently removed.`}
        actionLabel="Delete"
        onAction={async () => {
          await deleteShot(shot.id)
          if (inCompare) toggle(shot.id)
          setConfirmDelete(false)
          navigate('/shots')
        }}
      />

      <Grid columns={{ minWidth: 130 }} gap={3}>
        <Card padding={3}><Fact label="Duration" value={fmtDur(shot.duration_sec)} /></Card>
        <Card padding={3}><Fact label="Dose → out" value={`${doseStr} → ${outStr}`} /></Card>
        <Card padding={3}><Fact label="Ratio" value={fmtRatio(shot.ratio)} /></Card>
        <Card padding={3}><Fact label="Peak pressure" value={`${shot.peak_pressure.toFixed(1)} bar`} /></Card>
        <Card padding={3}><Fact label="Avg flow" value={`${shot.avg_flow.toFixed(1)} ml/s`} /></Card>
        {shot.first_drips_sec > 0 && <Card padding={3}><Fact label="First drips" value={fmtDur(shot.first_drips_sec)} /></Card>}
        {shot.drink_tds > 0 && <Card padding={3}><Fact label="TDS / EY" value={`${shot.drink_tds.toFixed(2)}% / ${shot.drink_ey.toFixed(1)}%`} /></Card>}
        {shot.enjoyment > 0 && <Card padding={3}><Fact label="Enjoyment" value={`${shot.enjoyment} / 100`} /></Card>}
      </Grid>

      <Card padding={4}>
        <VStack gap={2}>
          <Text type="label">Shot curve</Text>
          <EChart option={shotDetailOption(shot, mode)} height={420} />
          <Text type="supporting" color="secondary">
            Dashed lines are profile goals; vertical lines mark profile step changes.
          </Text>
        </VStack>
      </Card>

      <Grid columns={{ minWidth: 320 }} gap={3}>
        <Card padding={4}>
          <VStack gap={2}>
            <Text type="label">Preparation</Text>
            <Grid columns={2} gap={3}>
              <Fact label="Bean" value={bean || '—'} />
              <Fact label="Roast" value={[shot.roast_level, shot.roast_date].filter(Boolean).join(' · ') || '—'} />
              <Fact label="Grinder" value={shot.grinder_model || '—'} />
              <Fact label="Grind setting" value={shot.grinder_setting || '—'} />
              <Fact label="Barista" value={shot.barista || '—'} />
              <Fact label="App version" value={shot.app_version || '—'} />
            </Grid>
            {(shot.notes || shot.bean_notes) && (
              <>
                <Divider />
                {shot.notes && <VStack gap={0}><Text type="supporting" color="secondary">Shot notes</Text><Text>{shot.notes}</Text></VStack>}
                {shot.bean_notes && <VStack gap={0}><Text type="supporting" color="secondary">Bean notes</Text><Text>{shot.bean_notes}</Text></VStack>}
              </>
            )}
          </VStack>
        </Card>

        <Card padding={4}>
          <VStack gap={2}>
            <Text type="label">Profile</Text>
            {shot.profile?.steps?.length ? (
              <VStack gap={1}>
                {shot.profile.author && <Text type="supporting" color="secondary">by {shot.profile.author}</Text>}
                {shot.profile.steps.map((st, i) => (
                  <HStack key={i} gap={2} align="center" justify="between">
                    <Text type="supporting" weight="semibold">{i + 1}. {st.name ?? `step ${i + 1}`}</Text>
                    <Text type="supporting" color="secondary">
                      {st.pump === 'pressure' ? `${st.pressure} bar` : `${st.flow} ml/s`}
                      {` · ${st.temperature}°C · ${st.seconds}s`}
                    </Text>
                  </HStack>
                ))}
                {shot.profile.target_weight && Number(shot.profile.target_weight) > 0 && (
                  <Text type="supporting" color="secondary">Stop at {shot.profile.target_weight}g</Text>
                )}
              </VStack>
            ) : (
              <Text type="supporting" color="secondary">No profile definition stored with this shot.</Text>
            )}
          </VStack>
        </Card>
      </Grid>
    </VStack>
  )
}
