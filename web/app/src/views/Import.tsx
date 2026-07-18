import { useState } from 'react'
import { Card } from '@astryxdesign/core/Card'
import { VStack } from '@astryxdesign/core/VStack'
import { HStack } from '@astryxdesign/core/HStack'
import { Heading } from '@astryxdesign/core/Heading'
import { Text } from '@astryxdesign/core/Text'
import { Badge } from '@astryxdesign/core/Badge'
import { FileInput } from '@astryxdesign/core/FileInput'
import { CodeBlock } from '@astryxdesign/core/CodeBlock'
import { Spinner } from '@astryxdesign/core/Spinner'
import { uploadShotFile, type UploadResult } from '../api'

export default function ImportView() {
  const [results, setResults] = useState<UploadResult[]>([])
  const [busy, setBusy] = useState(false)
  const [files, setFiles] = useState<File[] | null>(null)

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
