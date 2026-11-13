import { useEffect, useState } from 'react'

import { loadSource } from './api'
import { Loading } from './components'
import { useI18n } from './i18n'
import type { SourceResponse } from './features/graph/types'

const sourceContextLines = 6

// SourceContext loads a bounded excerpt and ignores replies for retired locations.
export function SourceContext({ file, line, showHeading = true }: { file?: string; line?: number; showHeading?: boolean }) {
  const { t } = useI18n()
  const [result, setResult] = useState<{ file: string; line: number; source?: SourceResponse; error?: string }>()
  useEffect(() => {
    if (!file || !line || line < 1) return
    const controller = new AbortController()
    loadSource(file, line, sourceContextLines, controller.signal).then((source) => {
      if (!controller.signal.aborted) setResult({ file, line, source })
    }).catch((cause) => {
      if (!controller.signal.aborted) setResult({ file, line, error: (cause as Error).message })
    })
    return () => controller.abort()
  }, [file, line])
  if (!file || !line || line < 1) return null
  const current = result?.file === file && result.line === line ? result : undefined
  return <section className="source-context">
    {showHeading && <h3>{t('sourceContext')}</h3>}
    <div className="muted">{file}:{line}</div>
    {current?.error ? <p className="detail-error">{t('sourceUnavailable')}: {current.error}</p>
      : !current?.source ? <Loading label={t('loadingSource')} />
        : current.source.lines.length ? <SourceLines source={current.source} /> : <p>{t('sourceUnavailable')}</p>}
  </section>
}

// SourceLines preserves source indentation, line numbers, and target-line highlighting.
export function SourceLines({ source }: { source: SourceResponse }) {
  return <pre className="source-lines">{source.lines.map((item) => <span key={item.number} className={item.target ? 'source-line target' : 'source-line'}><strong>{String(item.number).padStart(5, ' ')}</strong> {item.text}{'\n'}</span>)}</pre>
}
