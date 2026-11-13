import { useEffect, useState } from 'react'
import { RuleManagementPage } from '../rules/pages/rule_management_page'
import { SecurityPage } from '../rules/pages/security_page'
import { I18nProvider } from '../rules/i18n/index'
import type { AuditReport } from '../rules/features/audit/types'
import '../rules/styles.css'
import { useI18n } from '../i18n'

// RuleWorkbench mounts the rule pages extracted from the MGSAST workbench.
export function RuleWorkbench({ view, ready, root, onNavigate }: { view: 'rules' | 'security'; ready: boolean; root?: string; onNavigate: (view: 'rules' | 'security') => void }) {
  const { locale } = useI18n()
  const [report, setReport] = useState<AuditReport>()
  const [ruleID, setRuleID] = useState('')
  useEffect(() => { setReport(undefined); setRuleID('') }, [root])
  return <div className="codeindex-rule-ui"><I18nProvider locale={locale}>{view === 'rules'
    ? <RuleManagementPage codeindexLayout onRun={(id) => { setRuleID(id); onNavigate('security') }} />
    : <SecurityPage status={{ ready, root, report }} initialRuleID={ruleID} onReport={setReport} onManageRules={() => onNavigate('rules')} />}</I18nProvider></div>
}
