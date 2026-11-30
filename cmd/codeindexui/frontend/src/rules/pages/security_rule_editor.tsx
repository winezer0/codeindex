import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { ChevronDown, Download, ShieldCheck, Shuffle } from 'lucide-react'

import { RuleSelect } from '../components'
import { useI18n } from '../i18n'
import { MultiSelectCandidateOption, useCandidatePopoverDismissal } from '../multi_select_candidate_popover'
import { downloadRuleFile } from '../rule_serialization'
import { RULE_MATCHES, RULE_CONFIRMATION_KINDS } from '../rule_contract'
import type { SecurityRule } from '../features/audit/types'
import { RuleTestCasesEditor } from './security_rule_test_cases'

type Format = 'json' | 'yaml'
type ListField = 'sources' | 'sinks' | 'sanitizers' | 'gadgets'
type EndpointFilterGroup = 'source_filters' | 'sink_filters'
type EndpointFilterKey = 'kinds' | 'packages'
type EdgeFilterKey = 'kinds' | 'origins'
type RuleValidation = { message: string; section: 'basic' | 'test'; field: string }


// createSecurityRuleDraft initializes a project-independent rule.
export function createSecurityRuleDraft(): SecurityRule {
  return {
  name: '', description: '', severity: 'high', category: '', match: 'direct', confirmation_kind: 'secret', locate: 'CODE',
  languages: [], suffixes: [], sources: [], sinks: [], sanitizers: [], gadgets: [], test_cases: [], max_depth: 8,
  }
}

export function SecurityRuleEditor({ categoryContracts = {}, busy, scanError, testResult, edgeKindOptions, languageOptions, severityOptions, rule, onChange, onClose, onScan, onSave, title, showTitle = true, allowIDEdit = false, saveLabel }: { categoryContracts?: Record<string, string[]>; busy: boolean; scanError?: string; testResult?: ReactNode; edgeKindOptions: string[]; languageOptions: string[]; severityOptions: string[]; rule: SecurityRule; onChange: (rule: SecurityRule) => void; onClose: () => void; onScan: (rule: SecurityRule) => void; onSave: (rule: SecurityRule) => void; title: string; showTitle?: boolean; allowIDEdit?: boolean; saveLabel?: string }) {
  const { t } = useI18n()
  const confirmationKindHintID = useId()
  const formRef = useRef<HTMLFormElement>(null)
  const [format, setFormat] = useState<Format>('yaml')
  const [openSections, setOpenSections] = useState({ basic: true, advanced: false, test: false })
  const [focusField, setFocusField] = useState('')
  const invalidTestCase = (rule.test_cases || []).some((testCase) => !testCase.name.trim() || testCase.files.length === 0 || testCase.files.some((file) => !file.path.trim()))
  const hasTestResult = Boolean(testResult)
  useEffect(() => {
    if (invalidTestCase || hasTestResult || scanError) setOpenSections((current) => current.test ? current : { ...current, test: true })
  }, [invalidTestCase, hasTestResult, scanError])
  useEffect(() => {
    if (!focusField) return
    const testLabel = focusField === 'test_case_name' ? t('ruleTestCaseName') : focusField === 'test_case_path' ? t('ruleTestFilePath') : t('addRuleTestFile')
    const target = focusField.startsWith('test_case_')
      ? Array.from(formRef.current?.querySelectorAll<HTMLElement>('.security-rule-test-cases input, .security-rule-test-cases button') || []).find((element) => element.getAttribute('aria-label') === testLabel || element.textContent === testLabel) || formRef.current?.querySelector<HTMLElement>('.rule-test-case-toggle')
      : formRef.current?.querySelector<HTMLElement>(`[data-rule-field="${focusField}"] input, [data-rule-field="${focusField}"] textarea, [data-rule-field="${focusField}"] select`)
    target?.focus()
    target?.scrollIntoView?.({ block: 'nearest' })
    setFocusField('')
  }, [focusField, openSections, t])
  const toggleSection = (section: keyof typeof openSections) => setOpenSections((current) => ({ ...current, [section]: !current[section] }))
  const validation = useMemo(() => {
    const basic = validateRule(rule, t('ruleRequired'), t('ruleNodeModeRequired'), t('ruleSuffixModeRequired'), t('ruleSuffixInvalid'))
    if (basic) return basic
    const expected = categoryContracts[rule.category]
    if (Object.keys(categoryContracts).length > 0 && !expected) return { message: t('ruleCategoryUnknown'), section: 'basic' as const, field: 'category' }
    if (expected && !expected.includes(rule.confirmation_kind)) return { message: t('ruleConfirmationKindMismatch', { kind: expected.join(', ') }), section: 'basic' as const, field: 'confirmation_kind' }
    return null
  }, [rule, categoryContracts, t])
  const error = validation?.message || ''
  const revealValidation = () => {
    if (!validation) return false
    setOpenSections((current) => ({ ...current, [validation.section]: true }))
    setFocusField(validation.field)
    return true
  }
  const setValue = <K extends keyof SecurityRule>(key: K, value: SecurityRule[K]) => onChange({ ...rule, [key]: value })
  const listValue = (key: ListField) => (rule[key] || []).join('\n')
  const setList = (key: ListField, value: string) => setValue(key, value.split(/[,\n]/).map((item) => item.trim()).filter(Boolean))
  const endpointFilterValue = (group: EndpointFilterGroup, key: EndpointFilterKey) => (rule[group]?.[key] || []).join('\n')
  const setEndpointFilter = (group: EndpointFilterGroup, key: EndpointFilterKey, values: string[]) => onChange({ ...rule, [group]: { ...(rule[group] || {}), [key]: values } })
  const setEndpointFilterList = (group: EndpointFilterGroup, key: EndpointFilterKey, value: string) => setEndpointFilter(group, key, value.split(/[,\n]/).map((item) => item.trim()).filter(Boolean))
  const edgeFilterValue = (key: EdgeFilterKey) => (rule.edge_filters?.[key] || []).join('\n')
  const setEdgeFilter = (key: EdgeFilterKey, values: string[]) => onChange({ ...rule, edge_filters: { ...(rule.edge_filters || {}), [key]: values } })
  const setEdgeFilterList = (key: EdgeFilterKey, value: string) => setEdgeFilter(key, value.split(/[,\n]/).map((item) => item.trim()).filter(Boolean))
  const footer = <div className="modal-actions security-rule-editor-actions">
    <div className="security-rule-export"><select aria-label={t('ruleExportFormat')} value={format} onChange={(event) => setFormat(event.target.value as Format)}><option value="yaml">YAML</option><option value="json">JSON</option></select><button type="button" disabled={Boolean(error)} onClick={() => downloadRuleFile(normalizeRule(rule), format)}><Download size={15} />{t('exportRule')}</button></div>
    <button type="button" onClick={onClose}>{t('cancel')}</button>
    <button type="button" className="primary" disabled={busy || !rule.test_cases?.length} onClick={() => { if (revealValidation()) return; setOpenSections((current) => ({ ...current, test: true })); onScan(normalizeRule(rule)) }}><ShieldCheck size={15} />{busy ? t('scanning') : t('testRule')}</button>
    <button type="button" className="primary" disabled={busy} onClick={() => { if (!revealValidation()) onSave(normalizeRule(rule)) }}>{saveLabel || t('save')}</button>
  </div>
  return <section className="page page-shell security-rule-editor-page">{showTitle && <div className="page-heading"><h1>{title}</h1></div>}
    <form ref={formRef} className="security-rule-editor" onSubmit={(event) => event.preventDefault()}>
      <EditorSection title={t('ruleBasicConfig')} open={openSections.basic} onToggle={() => toggleSection('basic')}>
      <div className="security-rule-form-grid">
        <label className="security-rule-field">ID<input value={rule.id || ''} readOnly={!allowIDEdit && Boolean(rule.revision)} onChange={(event) => setValue('id', event.target.value)} /></label>
        <RuleNameField label={t('ruleName')} generateLabel={t('generateRuleName')} value={rule.name} onChange={(value) => setValue('name', value)} />
        <Field label={t('severity')} required><RuleSelect value={rule.severity} onChange={(value) => setValue('severity', value)}>{severityOptions.map((value) => <option key={value}>{value}</option>)}</RuleSelect></Field>
        <CategoryField options={Object.keys(categoryContracts)} label={t('ruleCategory')} value={rule.category} onChange={(value) => setValue('category', value)} />
        <Field label={t('ruleMode')} fieldName="match" required><RuleSelect value={rule.match} onChange={(match) => onChange({ ...rule, match, locate: match === 'direct' ? 'CODE' : rule.locate })}>{RULE_MATCHES.map((value) => <option key={value}>{value}</option>)}</RuleSelect></Field>
        <Field label={t('ruleConfirmationKind')} fieldName="confirmation_kind" required><RuleSelect ariaLabel={t('ruleConfirmationKind')} ariaDescribedBy={confirmationKindHintID} required value={rule.confirmation_kind} onChange={(value) => setValue('confirmation_kind', value)}>{RULE_CONFIRMATION_KINDS.map((value) => <option key={value}>{value}</option>)}</RuleSelect><small id={confirmationKindHintID}>{t('ruleConfirmationKindHelp')}</small></Field>
        <Field label={t('ruleLocate')} fieldName="locate" required><RuleSelect value={rule.locate} onChange={(value) => setValue('locate', value)}><option>CODE</option><option disabled={rule.match === 'direct'}>NODE</option></RuleSelect></Field>
      </div>
      <Field label={t('description')} fieldName="description" required><textarea rows={2} value={rule.description} onChange={(event) => setValue('description', event.target.value)} /></Field>
      <div className="security-rule-form-grid">
        <SearchMultiSelect label={t('languages')} options={languageOptions} selected={rule.languages || []} onChange={(value) => setValue('languages', value)} onClear={() => setValue('languages', [])} clearLabel={t('clearLanguagesShort')} clearAriaLabel={t('clearLanguages')} />
        <Field label={t('suffixes')} fieldName="suffixes"><input value={(rule.suffixes || []).join('|')} onChange={(event) => setValue('suffixes', event.target.value.split('|').map((item) => item.trim()).filter(Boolean))} /></Field>
        <ListFieldControl label={t('sourcesPatterns')} value={listValue('sources')} onChange={(value) => setList('sources', value)} />
        <ListFieldControl label={t('sinksPatterns')} fieldName="sinks" value={listValue('sinks')} onChange={(value) => setList('sinks', value)} />
      </div>
      </EditorSection>
      <EditorSection title={t('ruleAdvancedConfig')} open={openSections.advanced} onToggle={() => toggleSection('advanced')}>
      <div className="security-rule-form-grid">
        <Field label={t('maxDepth')}><input type="number" min="0" value={rule.max_depth || 0} onChange={(event) => setValue('max_depth', Number(event.target.value))} /></Field>
        <SearchMultiSelect label={t('edgeKinds')} hint={t('edgeKindsDefaultHint')} options={edgeKindOptions} selected={rule.edge_filters?.kinds || []} onChange={(value) => setEdgeFilter('kinds', value)} />
        <ListFieldControl label={t('edgeOrigins')} value={edgeFilterValue('origins')} onChange={(value) => setEdgeFilterList('origins', value)} />
        <ListFieldControl label={t('sourceKinds')} value={endpointFilterValue('source_filters', 'kinds')} onChange={(value) => setEndpointFilterList('source_filters', 'kinds', value)} />
        <ListFieldControl label={t('sourcePackages')} value={endpointFilterValue('source_filters', 'packages')} onChange={(value) => setEndpointFilterList('source_filters', 'packages', value)} />
        <ListFieldControl label={t('sinkKinds')} value={endpointFilterValue('sink_filters', 'kinds')} onChange={(value) => setEndpointFilterList('sink_filters', 'kinds', value)} />
        <ListFieldControl label={t('sinkPackages')} value={endpointFilterValue('sink_filters', 'packages')} onChange={(value) => setEndpointFilterList('sink_filters', 'packages', value)} />
        <ListFieldControl label={t('sanitizers')} value={listValue('sanitizers')} onChange={(value) => setList('sanitizers', value)} />
        <ListFieldControl label={t('gadgets')} value={listValue('gadgets')} onChange={(value) => setList('gadgets', value)} />
      </div>
      </EditorSection>
      <EditorSection title={t('ruleTestConfig')} summary={String(rule.test_cases?.length || 0)} open={openSections.test} onToggle={() => toggleSection('test')}>
      <RuleTestCasesEditor value={rule.test_cases || []} onChange={(value) => setValue('test_cases', value)} />
      {testResult}
      </EditorSection>
      {(error || scanError) && <p className="security-rule-validation" role="status">{error || scanError}</p>}
    </form>
    {footer}
  </section>
}

// EditorSection keeps rule fields grouped behind a keyboard-accessible toggle.
function EditorSection({ title, summary, open, onToggle, children }: { title: string; summary?: string; open: boolean; onToggle: () => void; children: ReactNode }) {
  const panelID = useId()
  return <section className="rule-editor-section"><button type="button" className="rule-editor-section-toggle" aria-expanded={open} aria-controls={panelID} onClick={onToggle}><ChevronDown size={16} className={open ? 'expanded' : ''} /><span>{title}</span>{summary && <small>{summary}</small>}</button>{open && <div className="rule-editor-section-body" id={panelID}>{children}</div>}</section>
}

function Field({ label, fieldName, required, children }: { label: string; fieldName?: string; required?: boolean; children: ReactNode }) {
  return <label className="security-rule-field" data-rule-field={fieldName}><span>{label}{required && ' *'}</span>{children}</label>
}

// RuleNameField generates a fresh test name on every button press.
function RuleNameField({ label, generateLabel, value, onChange }: { label: string; generateLabel: string; value: string; onChange: (value: string) => void }) {
  const inputID = useId()
  return <div className="security-rule-field" data-rule-field="name">
    <label htmlFor={inputID}>{label} *</label>
    <div className="security-rule-category-input">
      <input id={inputID} autoFocus value={value} onChange={(event) => onChange(event.target.value)} />
      <button type="button" aria-label={generateLabel} title={generateLabel} onClick={() => onChange(`test-rule-${crypto.getRandomValues(new Uint32Array(1))[0].toString(36).padStart(7, '0')}`)}><Shuffle size={16} /></button>
    </div>
  </div>
}

// CategoryField lets the arrow show every category while typed text filters suggestions.
function CategoryField({ options, label, value, onChange }: { options: string[]; label: string; value: string; onChange: (value: string) => void }) {
  const { t } = useI18n()
  const inputID = useId()
  const listID = `${inputID}-options`
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const rootRef = useCandidatePopoverDismissal(open, () => setOpen(false))
  const filtered = options.filter((option) => option.toLowerCase().includes(query.trim().toLowerCase()))
  const showAll = () => { setQuery(''); setOpen(true) }
  return <div className="security-rule-field security-rule-category" data-rule-field="category" ref={rootRef}>
    <label htmlFor={inputID}>{label} *</label>
    <div className="security-rule-category-input">
      <input id={inputID} value={value} role="combobox" aria-expanded={open} aria-controls={listID} aria-autocomplete="list" onFocus={showAll} onChange={(event) => { onChange(event.target.value); setQuery(event.target.value); setOpen(true) }} onKeyDown={(event) => { if (event.key === 'Escape') setOpen(false) }} />
      <button type="button" aria-label={`${label}: show categories`} aria-expanded={open} aria-controls={listID} onClick={() => open && !query ? setOpen(false) : showAll()}><ChevronDown size={16} /></button>
    </div>
    {open && <div className="node-results security-rule-options" id={listID} role="listbox">{filtered.map((option) => <button key={option} type="button" className="node-result-option" role="option" aria-selected={value === option} onMouseDown={(event) => event.preventDefault()} onClick={() => { onChange(option); setOpen(false); setQuery('') }}>{option}</button>)}{filtered.length === 0 && <span className="security-rule-no-options">{t('noMatchingOptions')}</span>}</div>}
  </div>
}

function ListFieldControl({ label, fieldName, value, required, onChange }: { label: string; fieldName?: string; value: string; required?: boolean; onChange: (value: string) => void }) {
  return <Field label={label} fieldName={fieldName} required={required}><textarea rows={3} value={value} placeholder="One value per line" onChange={(event) => onChange(event.target.value)} /></Field>
}

function SearchMultiSelect({ label, hint, options, selected, onChange, onClear, clearLabel, clearAriaLabel }: { label: string; hint?: string; options: string[]; selected: string[]; onChange: (value: string[]) => void; onClear?: () => void; clearLabel?: string; clearAriaLabel?: string }) {
  const { t } = useI18n()
  const inputID = useId()
  const listID = `${inputID}-options`
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const rootRef = useCandidatePopoverDismissal(open, () => setOpen(false))
  const filtered = options.filter((option) => option.toLowerCase().includes(query.trim().toLowerCase()))
  const toggle = (option: string) => onChange(selected.includes(option) ? selected.filter((value) => value !== option) : [...selected, option])
  return <div className="security-rule-field security-rule-multi-select" ref={rootRef}>
    <div className="security-rule-multi-heading"><label htmlFor={inputID}>{label}</label>{onClear && selected.length > 0 && <button type="button" className="security-rule-multi-clear" aria-label={clearAriaLabel || clearLabel} onClick={onClear}>{clearLabel}</button>}</div>
    <div className="security-rule-multi-input">
      <div className="security-rule-multi-content">
        <div className="security-rule-chips">{selected.map((value) => <span key={value}>{value}<button type="button" aria-label={`${label}: ${value}`} onClick={() => toggle(value)}>×</button></span>)}</div>
        <input id={inputID} className="security-rule-multi-query" value={query} placeholder={selected.length === 0 ? hint || '' : ''} role="combobox" aria-expanded={open} aria-controls={listID} onFocus={() => setOpen(true)} onChange={(event) => { setQuery(event.target.value); setOpen(true) }} />
      </div>
      <button type="button" className="security-rule-multi-toggle" aria-label={`${label}: show options`} aria-expanded={open} aria-controls={listID} onClick={() => { if (query) { setQuery(''); setOpen(true) } else setOpen(!open) }}><ChevronDown size={16} /></button>
    </div>
    {open && <div className="node-results security-rule-options" id={listID} role="listbox" aria-multiselectable="true">{filtered.map((option) => <MultiSelectCandidateOption key={option} selected={selected.includes(option)} onToggle={() => toggle(option)}>{option}</MultiSelectCandidateOption>)}{filtered.length === 0 && <span className="security-rule-no-options">{t('noMatchingOptions')}</span>}</div>}
  </div>
}

function validateRule(rule: SecurityRule, required: string, nodeModeRequired: string, suffixModeRequired: string, invalidSuffix: string): RuleValidation | null {
  if (!RULE_MATCHES.some((value) => value === rule.match)) return { message: required, section: 'basic', field: 'match' }
  if (!RULE_CONFIRMATION_KINDS.some((value) => value === rule.confirmation_kind)) return { message: required, section: 'basic', field: 'confirmation_kind' }
  if (!rule.name.trim()) return { message: required, section: 'basic', field: 'name' }
  if (!rule.description.trim()) return { message: required, section: 'basic', field: 'description' }
  if (!rule.category.trim()) return { message: required, section: 'basic', field: 'category' }
  if ((rule.sinks || []).length === 0 && (rule.sources || []).length === 0) return { message: required, section: 'basic', field: 'sinks' }
  if (rule.locate === 'NODE' && !['call', 'taint'].includes(rule.match)) return { message: nodeModeRequired, section: 'basic', field: 'locate' }
  if (rule.locate === 'CODE' && !['call', 'taint'].includes(rule.match) && (rule.sinks || []).length === 0) return { message: required, section: 'basic', field: 'sinks' }
  if ((rule.suffixes || []).length > 0 && (rule.locate !== 'CODE' || rule.match !== 'direct')) return { message: suffixModeRequired, section: 'basic', field: 'suffixes' }
  if ((rule.suffixes || []).some((value) => !/^\.[^.*?/\\]+$/.test(value))) return { message: invalidSuffix, section: 'basic', field: 'suffixes' }
  for (const testCase of rule.test_cases || []) {
    if (!testCase.name.trim()) return { message: required, section: 'test', field: 'test_case_name' }
    if (testCase.files.length === 0) return { message: required, section: 'test', field: 'test_case_file' }
    if (testCase.files.some((file) => !file.path.trim())) return { message: required, section: 'test', field: 'test_case_path' }
  }
  return null
}

function normalizeRule(rule: SecurityRule): SecurityRule {
  const sourceFilters = normalizeEndpointFilters(rule.source_filters)
  const sinkFilters = normalizeEndpointFilters(rule.sink_filters)
  const edgeFilters = normalizeEdgeFilters(rule.edge_filters)
  const testCases = (rule.test_cases || []).map((testCase) => ({ ...testCase, name: testCase.name.trim(), language: testCase.language?.trim() || undefined, files: testCase.files.map((file) => ({ ...file, path: file.path.trim() })) }))
  return { ...rule, name: rule.name.trim(), description: rule.description.trim(), category: rule.category.trim(), match: rule.match, locate: rule.locate?.toUpperCase(), suffixes: [...new Set((rule.suffixes || []).map((value) => value.toLowerCase().trim()))], source_filters: sourceFilters, sink_filters: sinkFilters, edge_filters: edgeFilters, test_cases: testCases }
}

function normalizeEndpointFilters(filters: SecurityRule['source_filters']): SecurityRule['source_filters'] {
  if (!filters) return undefined
  const kinds = normalizeList(filters.kinds)
  const packages = normalizeList(filters.packages)
  return kinds.length || packages.length ? { ...(kinds.length ? { kinds } : {}), ...(packages.length ? { packages } : {}) } : undefined
}

function normalizeEdgeFilters(filters: SecurityRule['edge_filters']): SecurityRule['edge_filters'] {
  if (!filters) return undefined
  const kinds = normalizeList(filters.kinds)
  const origins = normalizeList(filters.origins)
  return kinds.length || origins.length ? { ...(kinds.length ? { kinds } : {}), ...(origins.length ? { origins } : {}) } : undefined
}

function normalizeList(values?: string[]): string[] {
  return [...new Set((values || []).map((value) => value.trim()).filter(Boolean))]
}
