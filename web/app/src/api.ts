// API client + shared types mirroring the Go store package.

export interface Series {
  elapsed: number[]
  pressure?: number[]
  pressure_goal?: number[]
  flow?: number[]
  flow_goal?: number[]
  flow_weight?: number[]
  flow_weight_raw?: number[]
  weight?: number[]
  water_dispensed?: number[]
  temp_basket?: number[]
  temp_mix?: number[]
  temp_goal?: number[]
  state_change?: number[]
}

export interface ShotSummary {
  id: number
  clock: number
  profile_title: string
  bean_brand: string
  bean_type: string
  roast_level: string
  roast_date: string
  grinder_model: string
  grinder_setting: string
  dose_weight: number
  drink_weight: number
  drink_tds: number
  drink_ey: number
  enjoyment: number
  notes: string
  duration_sec: number
  peak_pressure: number
  avg_pressure: number
  peak_flow: number
  avg_flow: number
  first_drips_sec: number
  ratio: number
}

export interface ShotDetail extends ShotSummary {
  bean_notes: string
  barista: string
  app_version: string
  series: Series
  profile?: ProfileDef
}

export interface ProfileStep {
  name?: string
  pump?: string
  pressure?: string
  flow?: string
  temperature?: string
  seconds?: string
  [key: string]: unknown
}

export interface ProfileDef {
  title?: string
  author?: string
  notes?: string
  beverage_type?: string
  steps?: ProfileStep[]
  target_weight?: string
  [key: string]: unknown
}

export type Bucket = 'hour' | 'day' | 'week' | 'month' | 'year'

export interface WeekBucket {
  bucket: number
  count: number
  avg_duration: number
  avg_ratio: number
  avg_enjoyment: number
  min_duration: number
  max_duration: number
}

export interface ProfileAgg {
  profile_title: string
  count: number
  avg_duration: number
  avg_ratio: number
  avg_enjoyment: number
  last_used: number
}

export interface Analytics {
  total_shots: number
  shots_this_week: number
  first_shot?: number
  last_shot?: number
  avg_duration: number
  avg_ratio: number
  avg_enjoyment: number
  bucket_size: Bucket
  buckets: WeekBucket[]
  per_profile: ProfileAgg[]
}

export interface FilterOptions {
  profiles: string[]
  beans: string[]
  grinders: string[]
}

export interface ListParams {
  q?: string
  profile?: string
  bean?: string
  grinder?: string
  from?: number
  to?: number
  sort?: string
  dir?: 'asc' | 'desc'
  limit?: number
  offset?: number
}

async function getJSON<T>(url: string): Promise<T> {
  const res = await fetch(url)
  if (!res.ok) {
    const body = await res.text()
    throw new Error(`${res.status}: ${body}`)
  }
  return res.json()
}

export function listShots(p: ListParams): Promise<{ shots: ShotSummary[]; total: number }> {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(p)) {
    if (v !== undefined && v !== '' && v !== 0) q.set(k, String(v))
  }
  return getJSON(`/api/shots?${q}`)
}

export function getShot(id: number | string): Promise<ShotDetail> {
  return getJSON(`/api/shots/${id}`)
}

export function getAnalytics(from?: number, to?: number, bucket?: Bucket): Promise<Analytics> {
  const q = new URLSearchParams()
  if (from) q.set('from', String(from))
  if (to) q.set('to', String(to))
  if (bucket) q.set('bucket', bucket)
  const qs = q.toString()
  return getJSON(`/api/analytics${qs ? `?${qs}` : ''}`)
}

export async function deleteShot(id: number): Promise<void> {
  const res = await fetch(`/api/shots/${id}`, { method: 'DELETE' })
  if (!res.ok) throw new Error(`delete failed: ${res.status}`)
}

export async function deleteShots(ids: number[]): Promise<number> {
  const res = await fetch('/api/shots', {
    method: 'DELETE',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ids }),
  })
  if (!res.ok) {
    const body = await res.text()
    throw new Error(`bulk delete failed: ${res.status}: ${body}`)
  }
  const body = await res.json() as { deleted: number }
  return body.deleted
}

export function getFilterOptions(): Promise<FilterOptions> {
  return getJSON('/api/filters')
}

export interface UploadRecord {
  id: number
  received_at: number
  size_bytes: number
  outcome: 'imported' | 'duplicate' | 'rejected' | 'error'
  detail?: string
  shot_id?: number
}

export function getUploadLog(limit = 50): Promise<{ uploads: UploadRecord[] }> {
  return getJSON(`/api/uploads?limit=${limit}`)
}

export interface UploadResult {
  file: string
  status: 'imported' | 'duplicate' | 'error'
  id?: number
  error?: string
}

export async function uploadShotFile(file: File): Promise<UploadResult> {
  const form = new FormData()
  form.append('file', file)
  try {
    const res = await fetch('/api/shots/upload', { method: 'POST', body: form })
    const body = await res.json()
    if (!res.ok) return { file: file.name, status: 'error', error: body.error ?? `HTTP ${res.status}` }
    if (body.duplicate) return { file: file.name, status: 'duplicate' }
    return { file: file.name, status: 'imported', id: body.id }
  } catch (e) {
    return { file: file.name, status: 'error', error: String(e) }
  }
}

export function fmtDate(unix: number): string {
  return new Date(unix * 1000).toLocaleString(undefined, {
    year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit',
  })
}

// Chart axis label for a time bucket. Always carries the full 4-digit
// year — multi-year datasets make "Oct 10" ambiguous — and adapts the
// detail level to the bucket size.
//
// Day-and-larger buckets arrive as server-local datetimes encoded "as
// UTC" (see the backend bucketExprs comment), so they must be formatted
// with timeZone UTC; hour buckets are true instants formatted locally.
export function fmtBucket(unix: number, bucket: Bucket): string {
  const d = new Date(unix * 1000)
  const utc = { timeZone: 'UTC' } as const
  switch (bucket) {
    case 'hour':
      return d.toLocaleString(undefined, {
        year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit',
      })
    case 'year':
      return d.toLocaleDateString(undefined, { ...utc, year: 'numeric' })
    case 'month':
      return d.toLocaleDateString(undefined, { ...utc, year: 'numeric', month: 'short' })
    default: // day, week
      return d.toLocaleDateString(undefined, { ...utc, year: 'numeric', month: 'short', day: 'numeric' })
  }
}

export function fmtDur(sec: number): string {
  return `${sec.toFixed(1)}s`
}

export function fmtRatio(r: number): string {
  return r > 0 ? `1:${r.toFixed(1)}` : '—'
}
