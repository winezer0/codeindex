import { useEffect, useMemo, useState } from 'react'
import { ArrowDownAZ, ArrowUpAZ, FileSearch } from 'lucide-react'

import { APIRequestError, cancelRuleBatchTests, deleteSecurityRule, getRuleBatchTests, loadSecurityRules, saveSecurityRule, startRuleBatchTests, testSecurityRuleCases, type RuleBatchRun, type RuleTestReport } from '../api'
import { Badge, CheckboxFilter, ConfirmDialog, DetailSection, EmptyState, ErrorBanner, Loading, Metric, Modal, Pagination } from '../components'
import { useI18n } from '../i18n'
import { ResizableDetailLayout } from '../resizable_detail_layout'
import { TableColumnResizeManager } from '../table_resize'
import type { SecurityRule } from '../features/audit/types'
import { createSecurityRuleDraft, SecurityRuleEditor } from './security_rule_editor'
import { RuleBatchTestResults } from './rule_batch_test_results'
import { formatRuleTestTime } from './rule_test_time'
import { loadBuiltinRule, saveRulePolicy, type RulePolicy } from '../features/audit/api'

type Props = {
  onRun?: (id: string) => void
  codeindexLayout?: boolean
}

type SortField = 'name' | 'description' | 'severity'
type SortOrder = 'asc' | 'desc'
const ruleColumnMinimums = [48, 130, 110, 160, 215]
const codeindexColumnMinimums = [48, 130, 80, 110, 160, 400]
const batchStorageKey = 'mgsast.rules.batch-test-id'

function normalizedSeverity(value: string | undefined): string {
  return (value || '').trim().toLowerCase()
}

function severityBucket(value: string | undefined, ranks: Record<string, number>): string {
  const severity = normalizedSeverity(value)
  return Object.prototype.hasOwnProperty.call(ranks, severity) ? severity : 'other'
}

function displayTime(value: string | undefined, locale: string): string {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString(locale)
}

// RuleManagementPage manages user rules and keeps create/edit work in a dialog.
export function RuleManagementPage({ onRun, codeindexLayout = false }: Props) {
  const { locale, t, labelSeverity } = useI18n()
  const [rules, setRules] = useState<SecurityRule[]>([])
  const [policy, setPolicy] = useState<RulePolicy>()
  const [original, setOriginal] = useState<SecurityRule>()
  const [edgeKindOptions, setEdgeKindOptions] = useState<string[]>([])
  const [languageOptions, setLanguageOptions] = useState<string[]>([])
  const [severityOptions, setSeverityOptions] = useState<string[]>([])
  const [editing, setEditing] = useState<SecurityRule | null>()
  const [draft, setDraft] = useState<SecurityRule>(createSecurityRuleDraft)
  const idChanged = codeindexLayout && !!editing && draft.id !== editing.id
  const [selectedRuleKey, setSelectedRuleKey] = useState('')
  const [revealToken, setRevealToken] = useState(0)
  const [testing, setTesting] = useState<SecurityRule>()
  const [confirming, setConfirming] = useState<SecurityRule>()
  const [query, setQuery] = useState('')
  const [categoriesSelected, setCategoriesSelected] = useState<string[]>([])
  const [severitiesSelected, setSeveritiesSelected] = useState<string[]>([])
  const [categoryContracts, setCategoryContracts] = useState<Record<string, string[]>>({})
  const [modesSelected, setModesSelected] = useState<string[]>([])
  const [languagesSelected, setLanguagesSelected] = useState<string[]>([])
  const [testCasesSelected, setTestCasesSelected] = useState<string[]>([])
  const [originsSelected, setOriginsSelected] = useState<string[]>([])
  const [sort, setSort] = useState<SortField>('name')
  const [order, setOrder] = useState<SortOrder>('asc')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(25)
  const [busy, setBusy] = useState(false)
  const [dirty, setDirty] = useState(false)
  const [error, setError] = useState('')
  const [report, setReport] = useState<RuleTestReport>()
  const [savedReport, setSavedReport] = useState<RuleTestReport>()
  const [batchID, setBatchID] = useState(() => sessionStorage.getItem(batchStorageKey) || '')
  const [batchRun, setBatchRun] = useState<RuleBatchRun>()
  const [batchOpen, setBatchOpen] = useState(false)
  const [batchBusy, setBatchBusy] = useState(false)
  const [batchError, setBatchError] = useState('')

  const refresh = async () => {
    const result = await loadSecurityRules()
    setRules(result.rules || [])
    setPolicy(result.policy)
    setEdgeKindOptions(result.edge_kinds || [])
    setLanguageOptions(result.languages || [])
    setSeverityOptions(result.severities || [])
    setCategoryContracts(result.category_contracts || {})
  }

  useEffect(() => { void refresh().catch((cause) => setError((cause as Error).message)) }, [])
  useEffect(() => {
    if (!batchID) return
    let active = true
    let inFlight = false
    const poll = async () => {
      if (inFlight) return
      inFlight = true
      try {
        const next = await getRuleBatchTests(batchID)
        if (!active) return
        setBatchRun(next)
        setBatchError('')
        if (next.state === 'completed' || next.state === 'canceled') window.clearInterval(timer)
      } catch (cause) {
        if (!active) return
        setBatchError((cause as Error).message)
        if (cause instanceof APIRequestError && cause.status === 404) {
          setBatchID('')
          sessionStorage.removeItem(batchStorageKey)
          window.clearInterval(timer)
        }
      } finally { inFlight = false }
    }
    const timer = window.setInterval(() => { void poll() }, 1000)
    void poll()
    return () => { active = false; window.clearInterval(timer) }
  }, [batchID])
  useEffect(() => {
    if (editing === undefined || !dirty) return
    const guard = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = '' }
    addEventListener('beforeunload', guard)
    return () => removeEventListener('beforeunload', guard)
  }, [editing, dirty])

  const severityRank = useMemo(() => Object.fromEntries(severityOptions.map((value, index) => [value, index])), [severityOptions])
  const filtered = useMemo(() => rules.filter((rule) => {
    if (codeindexLayout && originsSelected.length && !originsSelected.includes(rule.origin === 'builtin' ? 'builtin' : 'user')) return false
    const text = `${rule.name} ${rule.description} ${rule.id || ''}`.toLowerCase()
    if (severitiesSelected.length && !severitiesSelected.includes(severityBucket(rule.severity, severityRank))) return false
    return text.includes(query.toLowerCase()) && (!categoriesSelected.length || categoriesSelected.includes(rule.category)) && (!modesSelected.length || modesSelected.includes(rule.match)) && (!languagesSelected.length || (rule.languages || []).some((value) => languagesSelected.includes(value))) && (!testCasesSelected.length || testCasesSelected.includes(rule.test_cases?.length ? 'yes' : 'no'))
  }), [rules, query, categoriesSelected, severitiesSelected, severityRank, modesSelected, languagesSelected, testCasesSelected, originsSelected, codeindexLayout])
  const filterCounts = useMemo(() => {
    const counts = { categories: {} as Record<string, number>, severities: {} as Record<string, number>, modes: {} as Record<string, number>, languages: {} as Record<string, number>, testCases: { yes: 0, no: 0 } }
    for (const rule of rules) {
      counts.categories[rule.category] = (counts.categories[rule.category] || 0) + 1
      const severity = severityBucket(rule.severity, severityRank)
      counts.severities[severity] = (counts.severities[severity] || 0) + 1
      counts.modes[rule.match] = (counts.modes[rule.match] || 0) + 1
      for (const language of new Set(rule.languages || [])) counts.languages[language] = (counts.languages[language] || 0) + 1
      counts.testCases[rule.test_cases?.length ? 'yes' : 'no'] += 1
    }
    return counts
  }, [rules, severityRank])
  const severityCounts = useMemo(() => rules.reduce<Record<string, number>>((counts, rule) => {
    const severity = severityBucket(rule.severity, severityRank)
    if (severity in counts) counts[severity] += 1
    return counts
  }, { critical: 0, high: 0, medium: 0, low: 0, info: 0 }), [rules, severityRank])
  const sorted = useMemo(() => [...filtered].sort((left, right) => {
    const comparison = sort === 'severity'
      ? (severityRank[severityBucket(left.severity, severityRank)] ?? severityOptions.length) - (severityRank[severityBucket(right.severity, severityRank)] ?? severityOptions.length)
      : (left[sort] || '').localeCompare(right[sort] || '', locale)
    return (order === 'asc' ? comparison : -comparison) || left.name.localeCompare(right.name, locale) || (left.id || '').localeCompare(right.id || '')
  }), [filtered, sort, order, locale, severityRank, severityOptions.length])
  const totalPages = Math.max(1, Math.ceil(sorted.length / pageSize))
  const visiblePage = Math.min(page, totalPages)
  const visible = sorted.slice((visiblePage - 1) * pageSize, visiblePage * pageSize)
  const selectedRule = rules.find((rule) => (rule.id || rule.name) === selectedRuleKey)
  const viewRule = (rule: SecurityRule) => { setSelectedRuleKey(rule.id || rule.name); setRevealToken((value) => value + 1) }
  useEffect(() => setPage(1), [query, categoriesSelected, severitiesSelected, modesSelected, languagesSelected, testCasesSelected, originsSelected, sort, order])
  const categories = Object.keys(filterCounts.categories).filter(Boolean).sort()
  const modes = Object.keys(filterCounts.modes).filter(Boolean).sort()
  const languages = Object.keys(filterCounts.languages).filter(Boolean).sort()
  const toggleSort = (field: SortField) => {
    if (sort === field) setOrder((value) => value === 'asc' ? 'desc' : 'asc')
    else { setSort(field); setOrder('asc') }
  }
  const sortHeader = (field: SortField, label: string) => <button type="button" className="sort-button" onClick={() => toggleSort(field)}>{label}{sort === field && (order === 'asc' ? <ArrowDownAZ size={14} /> : <ArrowUpAZ size={14} />)}</button>

  const openEditor = (current: SecurityRule | null) => {
    setEditing(current)
    setDraft(current ? { ...current } : createSecurityRuleDraft())
    setReport(undefined)
    setError('')
    setDirty(false)
  }
  const closeEditor = () => {
    if (busy || (dirty && !confirm(t('discardChanges')))) return
    setEditing(undefined)
    setReport(undefined)
    setError('')
    setDirty(false)
  }
  const test = async (current: SecurityRule, caseIndex?: number) => {
    setBusy(true)
    setError('')
    setReport(undefined)
    try { setReport(await testSecurityRuleCases(current, caseIndex)) }
    catch (cause) { setError((cause as Error).message) }
    finally { setBusy(false) }
  }
  const save = async (current: SecurityRule) => {
    setBusy(true)
    setError('')
    try {
      const createCopy = codeindexLayout && editing && current.id !== editing.id
      if (codeindexLayout && !/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$/.test(current.id || '')) throw new Error(t('ruleIDInvalid'))
      if (createCopy) {
        const latest = await loadSecurityRules()
        if (latest.rules.some((rule) => rule.id === current.id)) throw new Error(t('ruleIDExists'))
      }
      const definition = createCopy ? { ...current, revision: undefined, origin: undefined, overridden: undefined, disabled: undefined, builtin_revision: undefined, builtin_base_revision: undefined, builtin_changed: undefined, content_hash: undefined, created_at: undefined, updated_at: undefined } : current
      const result = await saveSecurityRule(definition)
      await refresh()
      viewRule(result.entry.rule)
      setSavedReport(result.test_report)
      if (result.test_error) setError(result.test_error)
      setEditing(undefined)
      setDirty(false)
    } catch (cause) { setError((cause as Error).message) }
    finally { setBusy(false) }
  }
  const remove = async (current: SecurityRule) => {
    setConfirming(undefined)
    setBusy(true)
    setError('')
    try { await deleteSecurityRule(current); await refresh(); if (selectedRuleKey === (current.id || current.name)) setSelectedRuleKey('') }
    catch (cause) { setError((cause as Error).message) }
    finally { setBusy(false) }
  }
  const startBatch = async () => {
    setBatchBusy(true)
    setBatchError('')
    try {
      const next = await startRuleBatchTests(sorted.map((current) => ({ id: current.id || '', revision: current.revision || '' })))
      setBatchRun(next)
      setBatchID(next.id)
      sessionStorage.setItem(batchStorageKey, next.id)
      setBatchOpen(true)
    } catch (cause) { setBatchError((cause as Error).message); setBatchOpen(true) }
    finally { setBatchBusy(false) }
  }
  const cancelBatch = async () => {
    if (!batchID) return
    setBatchBusy(true)
    try { setBatchRun(await cancelRuleBatchTests(batchID)) }
    catch (cause) { setBatchError((cause as Error).message) }
    finally { setBatchBusy(false) }
  }
  const openBatchRule = (id: string, edit: boolean) => {
    const current = rules.find((item) => item.id === id)
    if (!current) { setBatchError(t('ruleNotFound')); return }
    setBatchOpen(false)
    if (edit) openEditor(current)
    else { setTesting(current); void test(current) }
  }
  const batchActive = batchRun?.state === 'running' || batchRun?.state === 'cancelling'

  // changePolicy applies source selection only to future scans.
  const changePolicy = async (next: RulePolicy) => {
    setBusy(true)
    try { await saveRulePolicy(next); await refresh(); setError('') }
    catch (cause) { setError((cause as Error).message) }
    finally { setBusy(false) }
  }

  const actions = <div className="rule-management-heading-actions">{policy && codeindexLayout && <button type="button" title={t('builtinRulesForScansHint')} disabled={busy} onClick={() => void changePolicy({ ...policy, builtin_enabled: !policy.builtin_enabled })}>{t(policy.builtin_enabled ? 'disableBuiltinRules' : 'enableBuiltinRules')}</button>}{batchRun && <button type="button" onClick={() => setBatchOpen(true)}>{t('batchViewResults')}</button>}<button type="button" disabled={busy || batchBusy || batchActive || sorted.length === 0} onClick={() => void startBatch()}>{t('batchTestFiltered', { count: sorted.length })}</button><button type="button" className="primary" onClick={() => openEditor(null)}>{t('newRule')}</button></div>
  return <section className="page page-shell page-no-tabs page-table graph-subpage rule-management-page">
    {policy && !codeindexLayout && <label><input type="checkbox" checked={policy.builtin_enabled} disabled={busy} onChange={(event) => void changePolicy({ ...policy, builtin_enabled: event.target.checked })} />{locale === 'zh-CN' ? '启用内置规则' : 'Enable built-in rules'}</label>}
    <TableColumnResizeManager enabled rootSelector=".rule-management-page" includeLastColumn minimumWidths={codeindexLayout ? codeindexColumnMinimums : ruleColumnMinimums} />
    <div className="page-heading page-header"><div><h1>{t('ruleManagement')}</h1>{codeindexLayout && <p>{t('ruleManagementDescription')}</p>}</div>{!codeindexLayout && actions}</div>
    <ErrorBanner message={editing === undefined ? error : ''} />
    {savedReport && <details className="rule-save-result"><summary>{t('testResults')}: {savedReport.passed ? t('testPassed') : t('testFailed')} ({savedReport.cases.filter((item) => item.passed).length}/{savedReport.cases.length})</summary><RuleTestResult report={savedReport} /></details>}
    <div className="metrics security-metrics rule-management-metrics"><Metric label={t('critical')} value={severityCounts.critical} tone="danger" /><Metric label={t('high')} value={severityCounts.high} tone="warning" /><Metric label={t('medium')} value={severityCounts.medium} tone="info" /><Metric label={t('low')} value={severityCounts.low} /><Metric label={t('info')} value={severityCounts.info} /><Metric label={t('totalRules')} value={rules.length} /></div>
    <div className="page-toolbar file-filters rule-management-filters">
      <label className="search-field"><FileSearch size={16} /><input aria-label={t('searchRules')} placeholder={t('searchRules')} value={query} onChange={(event) => setQuery(event.target.value)} /></label>
      {codeindexLayout && <CheckboxFilter className="rule-filter-select" label={t('ruleLocationFilter')} allOption={{ label: t('allRuleLocations'), count: rules.length }} options={['builtin', 'user']} selected={originsSelected} labelFor={(value) => `${t(value === 'builtin' ? 'builtinRuleLocation' : 'userRuleLocation')} (${rules.filter((rule) => (rule.origin === 'builtin' ? 'builtin' : 'user') === value).length})`} onChange={setOriginsSelected} />}
      <CheckboxFilter className="rule-filter-select" label={t('ruleCategory')} allOption={{ label: t(codeindexLayout ? 'allRuleCategories' : 'allCategories'), count: rules.length }} options={categories} selected={categoriesSelected} labelFor={(value) => `${value} (${filterCounts.categories[value]})`} onChange={setCategoriesSelected} />
      <CheckboxFilter className="rule-filter-select" label={t('ruleSeverity')} allOption={{ label: t('allSeverityLevels'), count: rules.length }} options={[...severityOptions, 'other']} selected={severitiesSelected} labelFor={(value) => `${value === 'other' ? t('severityFilterOther') : labelSeverity(value)} (${filterCounts.severities[value] || 0})`} onChange={setSeveritiesSelected} />
      <CheckboxFilter className="rule-filter-select" label={t('ruleMode')} allOption={{ label: t('allModes'), count: rules.length }} options={modes} selected={modesSelected} labelFor={(value) => `${value} (${filterCounts.modes[value]})`} onChange={setModesSelected} />
      <CheckboxFilter className="rule-filter-select" label={t('languages')} allOption={{ label: t('allLanguages'), count: rules.length }} options={languages} selected={languagesSelected} labelFor={(value) => `${value} (${filterCounts.languages[value]})`} onChange={setLanguagesSelected} />
      <CheckboxFilter className="rule-filter-select" label={t('testCasesFilter')} allOption={{ label: t(codeindexLayout ? 'allRuleTestCases' : 'allTestCases'), count: rules.length }} options={['yes', 'no']} selected={testCasesSelected} labelFor={(value) => `${value === 'yes' ? t('hasTestCases') : t('noTestCases')} (${filterCounts.testCases[value as 'yes' | 'no']})`} onChange={setTestCasesSelected} />
      {codeindexLayout ? actions : <span>{t('shown', { count: filtered.length })}</span>}
    </div>
    {busy && <Loading label={t('scanning')} />}
    <ResizableDetailLayout className={`graph-info-layout rule-management-layout${codeindexLayout && !selectedRule ? ' rule-no-selection' : ''}`} storageKey={codeindexLayout ? 'codeindex.rules.detail-panel' : 'mgsast.rules.detail-panel'} defaultPinned={!codeindexLayout} revealToken={revealToken} main={<div className="rule-management-main">
    <div className="table-wrap rule-table-wrap"><table className="rule-management-table">
      <caption className="sr-only">{t('ruleManagement')}</caption>
      <thead><tr><th scope="col" aria-label={t('ruleSerialNumber')}>{t('ruleSerialNumber')}</th><th scope="col" aria-label={t('ruleName')} aria-sort={sort === 'name' ? (order === 'asc' ? 'ascending' : 'descending') : 'none'}>{sortHeader('name', t('ruleName'))}</th>{codeindexLayout && <th scope="col">{t('location')}</th>}<th scope="col" aria-label={t('ruleSeverity')} aria-sort={sort === 'severity' ? (order === 'asc' ? 'ascending' : 'descending') : 'none'}>{sortHeader('severity', t('ruleSeverity'))}</th><th scope="col" aria-label={t('ruleVulnerabilityDescription')} aria-sort={sort === 'description' ? (order === 'asc' ? 'ascending' : 'descending') : 'none'}>{sortHeader('description', t('ruleVulnerabilityDescription'))}</th><th scope="col" aria-label={t('actions')}>{t('actions')}</th></tr></thead>
      <tbody>{visible.map((current, index) => <tr key={current.id || current.name} className={selectedRuleKey === (current.id || current.name) ? 'active' : undefined} onClick={() => viewRule(current)}>
        <td>{(visiblePage - 1) * pageSize + index + 1}</td><td title={current.id}>{current.name}{!codeindexLayout && current.origin && <small>{current.origin === 'builtin' ? (locale === 'zh-CN' ? '内置' : 'Built-in') : current.overridden ? (locale === 'zh-CN' ? '用户覆盖' : 'User replacement') : (locale === 'zh-CN' ? '用户' : 'User')}{current.disabled ? (locale === 'zh-CN' ? ' · 已禁用' : ' · Disabled') : ''}</small>}</td>
        {codeindexLayout && <td>{t(current.origin === 'builtin' ? 'builtinRuleLocation' : 'userRuleLocation')}{current.disabled && <small>{locale === 'zh-CN' ? '已禁用' : 'Disabled'}</small>}</td>}
        <td><Badge tone={normalizedSeverity(current.severity)}>{labelSeverity(normalizedSeverity(current.severity))}</Badge></td>
        <td className="rule-description-cell" title={current.description}>{current.description}</td>
        <td><div className="rule-management-actions">
          {onRun && <button type="button" disabled={busy || !current.id || current.disabled} onClick={(event) => { event.stopPropagation(); if (current.id) onRun(current.id) }}>{t('runRule')}</button>}
          <button type="button" disabled={busy} onClick={(event) => { event.stopPropagation(); viewRule(current) }}>{t('viewRule')}</button>
          {!codeindexLayout && current.overridden && <button type="button" disabled={busy} onClick={(event) => { event.stopPropagation(); void loadBuiltinRule(current.id!).then((result) => setOriginal(result.entry.rule)).catch((cause) => setError((cause as Error).message)) }}>{locale === 'zh-CN' ? '查看内置原版' : 'View built-in original'}</button>}
          <button type="button" disabled={busy} onClick={(event) => { event.stopPropagation(); openEditor(current) }}>{codeindexLayout ? t('editAction') : current.origin === 'builtin' ? (locale === 'zh-CN' ? '创建覆盖' : 'Create replacement') : t('editAction')}</button>
          {!codeindexLayout && <button type="button" disabled={busy} onClick={(event) => { event.stopPropagation(); openEditor(null); setDraft({ ...current, id: undefined, revision: undefined, origin: 'user', overridden: false, disabled: false, builtin_revision: undefined, builtin_base_revision: undefined, builtin_changed: false, created_at: undefined, updated_at: undefined }); setDirty(true) }}>{locale === 'zh-CN' ? '复制为新规则' : 'Copy as new rule'}</button>}
          <button type="button" disabled={busy || batchActive || !current.test_cases?.length} onClick={(event) => { event.stopPropagation(); setTesting(current); void test(current) }}>{t('testAction')}</button>
          {policy && current.id && <button type="button" disabled={busy || (current.origin === 'builtin' && !policy.builtin_enabled)} onClick={(event) => { event.stopPropagation(); const id = current.id!; void changePolicy({ ...policy, disabled_ids: policy.disabled_ids.includes(id) ? policy.disabled_ids.filter((value) => value !== id) : [...policy.disabled_ids, id] }) }}>{current.disabled ? (locale === 'zh-CN' ? '启用' : 'Enable') : (locale === 'zh-CN' ? '禁用' : 'Disable')}</button>}
          <button type="button" disabled={busy || current.origin === 'builtin'} onClick={(event) => { event.stopPropagation(); setConfirming(current) }}>{!codeindexLayout && current.overridden ? (locale === 'zh-CN' ? '删除覆盖' : 'Delete replacement') : t('deleteAction')}</button>
        </div></td>
      </tr>)}</tbody>
    </table></div>
    <Pagination page={visiblePage} pageSize={pageSize} total={sorted.length} totalPages={totalPages} onPageChange={setPage} onPageSizeChange={(value) => { setPageSize(value); setPage(1) }} />
    </div>} detail={<RuleDetail rule={selectedRule} locale={locale} />} />
    <Modal className="rule-editor-modal" open={editing !== undefined} title={editing ? t('editRule') : t('newRule')} description={codeindexLayout && editing ? `${t('ruleEditHintLabel')}${t('ruleEditBehavior')}` : undefined} closeLabel={t('cancel')} onClose={closeEditor}>
      <ErrorBanner message={error} />
      {idChanged && <p role="status" className="rule-id-change-hint">{t('ruleIDChangedHint')}</p>}
      <SecurityRuleEditor allowIDEdit={codeindexLayout} saveLabel={idChanged ? t('saveAsNewRule') : undefined} categoryContracts={categoryContracts} busy={busy} title={editing ? t('editRule') : t('newRule')} showTitle={false} edgeKindOptions={edgeKindOptions} languageOptions={languageOptions} severityOptions={severityOptions} rule={draft} testResult={report && <RuleTestResult report={report} />} onChange={(next) => { setDraft(next); setDirty(true) }} onClose={closeEditor} onScan={(current) => void test(current)} onSave={(current) => void save(current)} />
    </Modal>
    <Modal open={Boolean(original)} title={locale === 'zh-CN' ? '内置原版（只读）' : 'Built-in original (read-only)'} onClose={() => setOriginal(undefined)}>{original && <RuleDetail rule={original} locale={locale} />}</Modal>
    <Modal open={Boolean(testing)} title={testing ? `${t('testRule')}: ${testing.name}` : ''} closeLabel={t('cancel')} onClose={() => setTesting(undefined)}>
      <ErrorBanner message={error} />
      {busy && <Loading label={t('scanning')} />}
      {report && <RuleTestResult report={report} />}
    </Modal>
    <Modal className="rule-batch-modal" open={batchOpen} title={t('batchTestResults')} closeLabel={t('cancel')} onClose={() => setBatchOpen(false)}>
      <ErrorBanner message={batchError} />
      {batchRun && <RuleBatchTestResults run={batchRun} busy={batchBusy} onCancel={() => void cancelBatch()} onEdit={(id) => openBatchRule(id, true)} onRetest={(id) => openBatchRule(id, false)} />}
    </Modal>
    <ConfirmDialog open={Boolean(confirming)} title={t('deleteRule')} message={confirming ? t('deleteRuleConfirm', { name: confirming.name }) + (confirming.overridden ? codeindexLayout ? ` ${t('deleteReplacementHint')}` : (locale === 'zh-CN' ? ' 删除后将按当前启停配置恢复内置规则。' : ' The built-in definition will be restored according to the current source policy.') : '') : ''} cancelLabel={t('cancel')} confirmLabel={t('deleteAction')} onCancel={() => setConfirming(undefined)} onConfirm={() => { if (confirming) void remove(confirming) }} />
  </section>
}

function RuleDetail({ rule, locale }: { rule?: SecurityRule; locale: string }) {
  const { t } = useI18n()
  if (!rule) return <aside className="node-detail rule-detail"><EmptyState title={t('selectRuleForDetail')} /></aside>
  const fields = [
    ...(rule.builtin_changed ? [[locale === 'zh-CN' ? '内置更新' : 'Built-in update', locale === 'zh-CN' ? '内置原版已更新，请复核用户覆盖。保存将确认当前内置版本。' : 'The built-in original changed. Review the user replacement before saving to acknowledge the new version.']] : []),
    [t('description'), rule.description],
    [t('ruleCategory'), rule.category],
    [t('severity'), rule.severity],
    [t('ruleMode'), rule.match],
    [t('ruleConfirmationKind'), rule.confirmation_kind],
    [t('ruleLocate'), rule.locate],
    [t('languages'), rule.languages?.join(', ')],
    [t('suffixes'), rule.suffixes?.join(' | ')],
    [t('ruleUpdatedAt'), displayTime(rule.updated_at, locale)],
  ]
  return <aside className="node-detail rule-detail" aria-label={t('ruleDetail')}>
    <h2>{rule.name}</h2>
    <dl>{fields.filter(([, value]) => value).map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}</dl>
    {!!rule.sources?.length && <DetailSection title={t('sourcesPatterns')}><pre>{rule.sources.join('\n')}</pre></DetailSection>}
    {!!rule.sinks?.length && <DetailSection title={t('sinksPatterns')}><pre>{rule.sinks.join('\n')}</pre></DetailSection>}
    {!!rule.test_cases?.length && <DetailSection title={t('testResults')}><ul>{rule.test_cases.map((testCase, index) => <li key={`${testCase.name}-${index}`}>{testCase.name} · {testCase.expect}</li>)}</ul></DetailSection>}
    <DetailSection title={t('ruleRawData')} defaultOpen={false}><pre>{JSON.stringify(rule, null, 2)}</pre></DetailSection>
  </aside>
}

function RuleTestResult({ report }: { report: RuleTestReport }) {
  const { t } = useI18n()
  return <div className="rule-test-report" role="status"><p className="rule-test-summary">{t('testResults')}: {report.passed ? t('testPassed') : t('testFailed')}</p><p className="rule-test-summary">{t('testDuration')}: {formatRuleTestTime(report.duration_ms)}</p>{report.cases.map((item, index) => <div key={`${item.name}-${index}`} className="rule-test-case-result"><strong>{item.name}</strong><span>{item.passed ? t('testPassed') : t('testFailed')} · {item.finding_count}</span>{item.error && <p>{item.error}</p>}</div>)}</div>
}
