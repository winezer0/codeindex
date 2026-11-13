import { useState } from 'react'

import type { RuleBatchRun, RuleBatchStatus } from '../api'
import { useI18n } from '../i18n'
import { formatRuleTestTime } from './rule_test_time'

function useBatchStatusLabel() {
  const { t } = useI18n()
  return (status: RuleBatchStatus): string => {
    switch (status) {
      case 'passed': return t('testPassed')
      case 'failed': return t('testFailed')
      case 'error': return t('batchError')
      case 'skipped': return t('batchSkipped')
      case 'canceled': return t('batchCanceled')
      case 'running': return t('batchRunning')
      default: return t('batchPending')
    }
  }
}

export function RuleBatchTestResults({ run, busy, onCancel, onEdit, onRetest }: {
  run: RuleBatchRun
  busy: boolean
  onCancel: () => void
  onEdit: (id: string) => void
  onRetest: (id: string) => void
}) {
  const { locale, t } = useI18n()
  const statusLabel = useBatchStatusLabel()
  const [issuesOnly, setIssuesOnly] = useState(false)
  const results = issuesOnly ? run.results.filter((item) => ['failed', 'error', 'skipped', 'canceled'].includes(item.status)) : run.results
  const running = run.state === 'running' || run.state === 'cancelling'
  return <section className="rule-batch-results">
    <div className="rule-batch-summary" role="status">
      <div><strong>{t('batchProgress', { completed: run.counts.completed, total: run.counts.total })}</strong><span>{t(run.state === 'running' ? 'batchRunning' : run.state === 'cancelling' ? 'batchCancelling' : run.state === 'canceled' ? 'batchCanceled' : 'batchCompleted')}</span></div>
      <progress max={run.counts.total || 1} value={run.counts.completed} />
      <small className="rule-batch-time"><span>{t('batchElapsedEstimate')}: {formatRuleTestTime(run.elapsed_ms)}/{run.estimated_total_ms > 0 || !running ? formatRuleTestTime(run.estimated_total_ms) : '—'}</span>{running && run.estimated_total_ms > 0 && <span> · {t('batchRemaining')}: {formatRuleTestTime(Math.max(0, run.estimated_total_ms - run.elapsed_ms))}</span>}</small>
      <small>{new Date(run.started_at).toLocaleString(locale)}</small>
    </div>
    <div className="rule-batch-counts">
      <span>{t('testPassed')} {run.counts.passed}</span><span>{t('testFailed')} {run.counts.failed}</span><span>{t('batchError')} {run.counts.error}</span><span>{t('batchSkipped')} {run.counts.skipped}</span><span>{t('batchCanceled')} {run.counts.canceled}</span>
    </div>
    <div className="rule-batch-controls">
      <label><input type="checkbox" checked={issuesOnly} onChange={(event) => setIssuesOnly(event.target.checked)} />{t('batchOnlyIssues')}</label>
      {running && <button type="button" disabled={busy || run.state === 'cancelling'} onClick={onCancel}>{t('batchCancel')}</button>}
    </div>
    <div className="rule-batch-list">
      {results.map((item) => <details key={item.id} className={`rule-batch-item rule-batch-${item.status}`}>
        <summary><strong>{item.name || item.id}</strong><span>{statusLabel(item.status)}</span></summary>
        <div className="rule-batch-item-body">
          <small>{t('batchRevision')}: {item.revision || '—'}</small>
          {item.error && <p className="rule-batch-error">{item.error}</p>}
          {item.report?.cases.map((testCase, index) => <div className="rule-batch-case" key={`${testCase.name}-${index}`}>
            <strong>{testCase.name}</strong><span>{testCase.passed ? t('testPassed') : t('testFailed')}</span>
            <small>{t('batchExpected')}: {testCase.expect} · {t('batchObserved')}: {testCase.matched ? t('batchYes') : t('batchNo')} · {t('batchFindingCount')}: {testCase.finding_count}</small>
            {testCase.error && <p className="rule-batch-error">{testCase.error}</p>}
          </div>)}
          <div className="rule-batch-item-actions"><button type="button" onClick={() => onEdit(item.id)}>{t('editAction')}</button><button type="button" disabled={running || item.status === 'skipped'} onClick={() => onRetest(item.id)}>{t('batchRetest')}</button></div>
        </div>
      </details>)}
    </div>
  </section>
}
