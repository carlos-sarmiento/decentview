import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Table, proportional, pixel, type TableColumn } from '@astryxdesign/core/Table'
import { TextInput } from '@astryxdesign/core/TextInput'
import { Selector } from '@astryxdesign/core/Selector'
import { Pagination } from '@astryxdesign/core/Pagination'
import { CheckboxInput } from '@astryxdesign/core/CheckboxInput'
import { VStack } from '@astryxdesign/core/VStack'
import { HStack } from '@astryxdesign/core/HStack'
import { Heading } from '@astryxdesign/core/Heading'
import { Text } from '@astryxdesign/core/Text'
import { Button } from '@astryxdesign/core/Button'
import { Badge } from '@astryxdesign/core/Badge'
import { EmptyState } from '@astryxdesign/core/EmptyState'
import {
  listShots, getFilterOptions, fmtDate, fmtDur, fmtRatio,
  type ShotSummary, type FilterOptions,
} from '../api'
import { useCompare, MAX_COMPARE } from '../compare'

const PAGE_SIZE = 25

interface Row extends Record<string, unknown> {
  id: number
  shot: ShotSummary
}

export default function ShotList() {
  const [shots, setShots] = useState<ShotSummary[]>([])
  const [total, setTotal] = useState(0)
  const [options, setOptions] = useState<FilterOptions | null>(null)
  const [q, setQ] = useState('')
  const [profile, setProfile] = useState<string | null>(null)
  const [bean, setBean] = useState<string | null>(null)
  const [grinder, setGrinder] = useState<string | null>(null)
  const [sort, setSort] = useState('clock')
  const [dir, setDir] = useState<'asc' | 'desc'>('desc')
  const [page, setPage] = useState(1)
  const [loaded, setLoaded] = useState(false)
  const navigate = useNavigate()
  const { ids, toggle } = useCompare()

  const fetchShots = useCallback(() => {
    listShots({
      q, profile: profile ?? '', bean: bean ?? '', grinder: grinder ?? '',
      sort, dir, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE,
    }).then((r) => {
      setShots(r.shots)
      setTotal(r.total)
      setLoaded(true)
    })
  }, [q, profile, bean, grinder, sort, dir, page])

  useEffect(() => { fetchShots() }, [fetchShots])
  useEffect(() => { getFilterOptions().then(setOptions) }, [])
  // Reset to page 1 when any filter changes.
  useEffect(() => { setPage(1) }, [q, profile, bean, grinder])

  const sortBtn = (label: string, key: string) => (
    <Button
      label={sort === key ? `${label} ${dir === 'desc' ? '↓' : '↑'}` : label}
      variant="ghost"
      size="sm"
      onClick={() => {
        if (sort === key) setDir(dir === 'desc' ? 'asc' : 'desc')
        else { setSort(key); setDir('desc') }
      }}
    />
  )

  const columns: TableColumn<Row>[] = [
    {
      key: 'compare', header: '', width: pixel(40),
      renderCell: (r) => (
        // Stop propagation so ticking the box doesn't also open the shot.
        <div onClick={(e) => e.stopPropagation()}>
          <CheckboxInput
            label=""
            value={ids.includes(r.id)}
            onChange={() => toggle(r.id)}
            isDisabled={!ids.includes(r.id) && ids.length >= MAX_COMPARE}
          />
        </div>
      ),
    },
    {
      key: 'when', header: sortBtn('When', 'clock'), width: pixel(150),
      renderCell: (r) => <Text type="supporting">{fmtDate(r.shot.clock)}</Text>,
    },
    {
      key: 'profile', header: 'Profile', width: proportional(2),
      renderCell: (r) => <Text weight="semibold">{r.shot.profile_title || '—'}</Text>,
    },
    {
      key: 'bean', header: 'Bean', width: proportional(1.5),
      renderCell: (r) => {
        const b = [r.shot.bean_brand, r.shot.bean_type].filter(Boolean).join(' ')
        return <Text type="supporting">{b || '—'}</Text>
      },
    },
    {
      key: 'grind', header: 'Grind', width: pixel(64),
      renderCell: (r) => <Text type="supporting">{r.shot.grinder_setting || '—'}</Text>,
    },
    {
      key: 'duration', header: sortBtn('Time', 'duration_sec'), width: pixel(76), align: 'end',
      renderCell: (r) => <Text hasTabularNumbers>{fmtDur(r.shot.duration_sec)}</Text>,
    },
    {
      key: 'ratio', header: sortBtn('Ratio', 'ratio'), width: pixel(76), align: 'end',
      renderCell: (r) => <Text hasTabularNumbers>{fmtRatio(r.shot.ratio)}</Text>,
    },
    {
      key: 'weight', header: 'Out', width: pixel(64), align: 'end',
      renderCell: (r) => <Text hasTabularNumbers>{r.shot.drink_weight > 0 ? `${r.shot.drink_weight.toFixed(1)}g` : '—'}</Text>,
    },
    {
      key: 'enjoyment', header: sortBtn('Score', 'enjoyment'), width: pixel(80), align: 'end',
      renderCell: (r) =>
        r.shot.enjoyment > 0
          ? <Badge variant={r.shot.enjoyment >= 80 ? 'success' : r.shot.enjoyment >= 50 ? 'neutral' : 'warning'} label={String(r.shot.enjoyment)} />
          : <Text type="supporting" color="secondary">—</Text>,
    },
  ]

  const rows: Row[] = shots.map((s) => ({ id: s.id, shot: s }))

  return (
    <VStack gap={4}>
      <HStack justify="between" align="center">
        <Heading level={1}>Shots</Heading>
        {ids.length >= 2 && (
          <Button label={`Compare ${ids.length} shots`} variant="primary" onClick={() => navigate('/compare')} />
        )}
      </HStack>

      <HStack gap={2} align="end" wrap="wrap">
        <TextInput label="Search" isLabelHidden placeholder="Search profile, bean, notes…" value={q} onChange={setQ} hasClear width={260} />
        <Selector label="Profile" isLabelHidden placeholder="Profile" options={options?.profiles ?? []} value={profile} onChange={setProfile} hasClear hasSearch />
        <Selector label="Bean" isLabelHidden placeholder="Bean" options={options?.beans ?? []} value={bean} onChange={setBean} hasClear hasSearch />
        <Selector label="Grinder" isLabelHidden placeholder="Grinder" options={options?.grinders ?? []} value={grinder} onChange={setGrinder} hasClear />
      </HStack>

      {loaded && total === 0 ? (
        <EmptyState title="No shots match" description="Adjust the filters, or import shots first." />
      ) : (
        <>
          {/* Astryx Table has no row-click API; delegate clicks from the
              wrapper and resolve the body-row index to a shot. */}
          <div
            style={{ cursor: 'pointer' }}
            onClick={(e) => {
              const tr = (e.target as HTMLElement).closest('tbody tr')
              if (!tr?.parentElement) return
              const idx = Array.from(tr.parentElement.children).indexOf(tr)
              const shot = rows[idx]
              if (shot) navigate(`/shots/${shot.id}`)
            }}>
            <Table<Row>
              data={rows}
              columns={columns}
              idKey="id"
              density="compact"
              dividers="rows"
              hasHover
            />
          </div>
          {total > PAGE_SIZE && (
            <Pagination page={page} onChange={setPage} totalItems={total} pageSize={PAGE_SIZE} />
          )}
        </>
      )}
    </VStack>
  )
}
