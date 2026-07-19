import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Card } from '@astryxdesign/core/Card'
import { VStack } from '@astryxdesign/core/VStack'
import { HStack } from '@astryxdesign/core/HStack'
import { Heading } from '@astryxdesign/core/Heading'
import { Text } from '@astryxdesign/core/Text'
import { Badge } from '@astryxdesign/core/Badge'
import { Button } from '@astryxdesign/core/Button'
import { FileInput } from '@astryxdesign/core/FileInput'
import { CodeBlock } from '@astryxdesign/core/CodeBlock'
import { Spinner } from '@astryxdesign/core/Spinner'
import { uploadShotFile, getUploadLog, fmtDate, type UploadRecord, type UploadResult } from '../api'

const outcomeBadge: Record<UploadRecord['outcome'], 'success' | 'neutral' | 'warning' | 'error'> = {
  imported: 'success', duplicate: 'neutral', rejected: 'warning', error: 'error',
}

export default function ImportView() {
  const [results, setResults] = useState<UploadResult[]>([])
  const [busy, setBusy] = useState(false)
  const [files, setFiles] = useState<File[] | null>(null)
  const [log, setLog] = useState<UploadRecord[]>([])
  const navigate = useNavigate()

  const refreshLog = () => getUploadLog().then((r) => setLog(r.uploads)).catch(() => {})
  useEffect(() => { refreshLog() }, [])

  const handleFiles = async (value: File | File[] | null) => {
    const list = value == null ? [] : Array.isArray(value) ? value : [value]
    if (list.length === 0) return
    setBusy(true)
    setFiles(null) // reset the input so the same folder can be re-dropped
    // Sequential: SQLite single-writer, and per-file results in order.
    for (const f of list) {
      const r = await uploadShotFile(f)
      setResults((prev) => [...prev, r])
    }
    setBusy(false)
    refreshLog()
  }

  const counts = results.reduce(
    (acc, r) => ({ ...acc, [r.status]: (acc[r.status] ?? 0) + 1 }),
    {} as Record<string, number>,
  )

  return (
    <VStack gap={4}>
      <Heading level={1}>Import shots</Heading>

      <Card padding={4}>
        <VStack gap={3}>
          <Text>
            Drop your DE1 history files here — both classic <Text as="span" type="code">.shot</Text> files
            (from <Text as="span" type="code">de1plus/history/</Text> on the tablet) and JSON exports work.
            Re-importing the same file is harmless; duplicates are skipped.
          </Text>
          <FileInput
            label="Shot files"
            isLabelHidden
            mode="dropzone"
            isMultiple
            value={files}
            onChange={handleFiles}
          />
          {busy && <HStack gap={2} align="center"><Spinner size="sm" /><Text type="supporting">Importing… {results.length} processed</Text></HStack>}
        </VStack>
      </Card>

      {results.length > 0 && (
        <Card padding={4}>
          <VStack gap={2}>
            <HStack gap={2} align="center" justify="between">
              <Text type="label">Results</Text>
              <HStack gap={2}>
                {counts.imported ? <Badge variant="success" label={`${counts.imported} imported`} /> : null}
                {counts.duplicate ? <Badge variant="neutral" label={`${counts.duplicate} duplicates`} /> : null}
                {counts.error ? <Badge variant="error" label={`${counts.error} failed`} /> : null}
              </HStack>
            </HStack>
            <VStack gap={0}>
              {results.map((r, i) => (
                <HStack key={i} gap={2} align="center" justify="between">
                  <Text type="supporting" maxLines={1}>{r.file}</Text>
                  {r.status === 'imported' && <Badge variant="success" label="imported" />}
                  {r.status === 'duplicate' && <Badge variant="neutral" label="duplicate" />}
                  {r.status === 'error' && <Badge variant="error" label={r.error ?? 'failed'} />}
                </HStack>
              ))}
            </VStack>
          </VStack>
        </Card>
      )}

      <Card padding={4}>
        <VStack gap={2}>
          <HStack justify="between" align="center">
            <VStack gap={0}>
              <Text weight="semibold">Upload history</Text>
              <Text type="supporting" color="secondary">
                Every upload this server has received — from the machine or this page — and what happened to it.
              </Text>
            </VStack>
            <Button label="Refresh" variant="ghost" size="sm" onClick={refreshLog} />
          </HStack>
          {log.length === 0 ? (
            <Text type="supporting" color="secondary">No uploads recorded yet.</Text>
          ) : (
            <VStack gap={0.5}>
              {log.map((u) => (
                <HStack key={u.id} gap={2} align="center" justify="between">
                  <HStack gap={2} align="center">
                    <Badge variant={outcomeBadge[u.outcome]} label={u.outcome} />
                    <Text type="supporting">{fmtDate(u.received_at)}</Text>
                    {u.detail ? <Text type="supporting" color="secondary" maxLines={1}>{u.detail}</Text> : null}
                  </HStack>
                  <HStack gap={1}>
                    {u.shot_id != null && (
                      <Button label="View shot" variant="ghost" size="sm" onClick={() => navigate(`/shots/${u.shot_id}`)} />
                    )}
                    <Button
                      label="Payload"
                      variant="ghost"
                      size="sm"
                      onClick={() => window.open(`/api/uploads/${u.id}/payload`, '_blank')}
                    />
                  </HStack>
                </HStack>
              ))}
            </VStack>
          )}
        </VStack>
      </Card>

      <Card padding={4}>
        <VStack gap={2}>
          <Text type="label">Machine setup</Text>
          <Text>
            In the DE1 app enable the <Text as="span" weight="semibold">Visualizer Upload</Text> extension
            (Settings → App → Extensions) and set its upload URL to this server. Any username and
            password will do — they are ignored. Every finished shot then appears here automatically.
          </Text>
          <Text type="supporting" color="secondary">Bulk import from a computer also works from the command line:</Text>
          <CodeBlock
            language="bash"
            code={`for f in history/*.shot; do\n  curl -fsS -F "file=@$f" ${window.location.origin}/api/shots/upload\ndone`}
          />
        </VStack>
      </Card>
    </VStack>
  )
}
