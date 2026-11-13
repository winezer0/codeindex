import type { IncompleteAnalysis } from '../features/audit/types'
import { useI18n } from '../i18n'
import { buildSecurityDiagnostics, type DiagnosticGroup, type RuleDiagnostics } from './security_diagnostic_model'

// DiagnosticRow shows localized summaries and optional source locations.
function DiagnosticRow({ group }: { group: DiagnosticGroup }) {
  const { t } = useI18n()
  const locations = [...new Set(group.occurrences.map((entry) => entry.file && entry.line > 0 ? `${entry.file}:${entry.line}` : '').filter(Boolean))]
  return <div className={`security-diagnostic-row security-diagnostic-${group.kind}`}>
    <div><strong>{t(group.label)} ×{group.occurrences.length}</strong><span>{t(group.stage)} · {t(group.scope)}</span></div>
    {locations.length > 0 && <details><summary>{t('scanDiagnosticLocations', { count: locations.length })}</summary><ul>{locations.map((location) => <li key={location}>{location}</li>)}</ul></details>}
  </div>
}

// SecurityAnalysisDiagnostics renders deduplicated summaries without raw evidence.
export function SecurityAnalysisDiagnostics({ items = [], diagnostics, grouped = false }: { items?: IncompleteAnalysis[]; diagnostics?: RuleDiagnostics[]; grouped?: boolean; defaultExpanded?: boolean }) {
  const { t } = useI18n()
  const rules = diagnostics || buildSecurityDiagnostics(items)
  if (!rules.length) return null
  return <section className="security-analysis-diagnostics" aria-label={t('analysisIncomplete')}>
    {!grouped && <p role="status">{t('analysisIncompleteHint')}</p>}
    {rules.map((rule) => <section className="security-diagnostic-rule-group" key={rule.key}>
      <header><h3>{rule.name || rule.id || t('scanDiagnosticOtherStage')}</h3><span>{t('scanDiagnosticRecordCount', { count: rule.groups.length })}</span></header>
      {rule.groups.filter((group) => group.kind !== 'normal').map((group) => <DiagnosticRow key={group.key} group={group} />)}
      {rule.groups.some((group) => group.kind === 'normal') && <details className="security-diagnostic-normal"><summary>{t('scanDiagnosticFiltered')}</summary><p>{t('scanDiagnosticFilteredHint')}</p>{rule.groups.filter((group) => group.kind === 'normal').map((group) => <DiagnosticRow key={group.key} group={group} />)}</details>}
      {rule.statistics.length > 0 && <details className="security-diagnostic-statistics"><summary>{t('scanDiagnosticAnalysisDetails')}</summary>{rule.statistics.map((statistic, index) => <p key={index}>{t(statistic.stage)} · {t('scanDiscoveryWork', statistic)}</p>)}</details>}
    </section>)}
  </section>
}
