import { useEffect, useRef, useState } from 'react'
import { AlertTriangle } from 'lucide-react'
import { Modal } from '../components'

import type { IncompleteAnalysis, SecurityRule } from '../features/audit/types'
import { useI18n } from '../i18n'
import { SecurityAnalysisDiagnostics } from './security_analysis_diagnostics'
import { buildSecurityDiagnostics } from './security_diagnostic_model'

const EMPTY_DIAGNOSTICS: IncompleteAnalysis[] = []

// SecurityDiagnosticsDialog presents scan diagnostics in a grouped, centered dialog.
export function SecurityDiagnosticsDialog({ items = EMPTY_DIAGNOSTICS, message = '', rules = [] }: { items?: IncompleteAnalysis[]; message?: string; rules?: SecurityRule[] }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const trigger = useRef<HTMLButtonElement>(null)
  const diagnostics = buildSecurityDiagnostics(items)
  for (const rule of diagnostics) rule.name ||= rules.find((entry) => entry.id === rule.id)?.name
  const count = diagnostics.reduce((sum, rule) => sum + rule.groups.length, 0) || (message ? 1 : 0)
  const visible = open && count > 0
  const ruleCount = new Set(items.map((item) => item.rule_id || item.rule_name).filter(Boolean)).size
  // closeDiagnostics restores focus to the toolbar entry after closing.
  const closeDiagnostics = () => { setOpen(false); trigger.current?.focus() }
  useEffect(() => { setOpen(false) }, [items, message])
  return <>
    <button type="button" ref={trigger} className={`security-diagnostics-trigger${count ? ' flow-warning-button' : ''}`} aria-haspopup="dialog" aria-expanded={visible} disabled={count === 0} onClick={() => setOpen(true)}>
      <AlertTriangle size={15} />{t('scanDiagnostics')} ({count})
    </button>
    <Modal open={visible} title={`${t('scanDiagnostics')} (${count})`} className="security-diagnostics-modal" onClose={closeDiagnostics} closeLabel={t('scanDiagnosticClose')} footer={<div className="modal-actions"><button type="button" autoFocus onClick={closeDiagnostics}>{t('scanDiagnosticClose')}</button></div>}>
      <div className="security-diagnostics-summary" role="status"><strong>{t('scanDiagnosticSummary', { count, rules: ruleCount })}</strong><p>{t('scanDiagnosticImpact')}</p><p>{t('scanDiagnosticCountHint')}</p></div>
      {message && <p className="security-diagnostic-message">{t('scanDiagnosticExecutionIncomplete')}</p>}
      <SecurityAnalysisDiagnostics diagnostics={diagnostics} grouped />
    </Modal>
  </>
}
