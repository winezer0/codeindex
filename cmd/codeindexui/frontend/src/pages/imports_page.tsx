import { useEffect, useState, type ReactNode } from 'react'
import { Search } from 'lucide-react'

import { loadProjectImportBindings, type ProjectScopeFilter } from '../api'
import { Badge, DetailSection, EmptyState, ErrorBanner, Loading, Pagination, PropertyLabel } from '../components'
import { useI18n, type MessageKey } from '../i18n'
import { NodeEnumBadge, moduleClassMessageKeys } from '../node_classification'
import type { ImportBinding, ImportBindingFileGroup, ImportBindingResponse, ImportBindingUnitGroup } from '../import_types'
import { ResizableDetailLayout } from '../resizable_detail_layout'
import { formatNumber } from '../utils'

const emptyResponse: ImportBindingResponse = { files: [], total_files: 0, total_bindings: 0, page: 1, page_size: 25, total_pages: 1 }

// ImportsPage displays every persisted import binding in the active project scope.
export function ImportsPage({ ready, scope, packageFilter = '', contextKey = '' }: { ready: boolean; scope?: ProjectScopeFilter; packageFilter?: string; contextKey?: string }) {
  const { t } = useI18n()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(25)
  const [data, setData] = useState(emptyResponse)
  const [selected, setSelected] = useState<ImportBinding>()
  const [language, setLanguage] = useState('')
  const [unitID, setUnitID] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!ready) return
    const controller = new AbortController()
    const timer = window.setTimeout(() => {
      setLoading(true)
	  setData(emptyResponse)
	  setSelected(undefined)
      setError('')
      loadProjectImportBindings(scope, packageFilter, { page, pageSize, language, unitID, signal: controller.signal })
        .then((result) => { setData(result); setSelected(undefined) })
        .catch((cause) => { if ((cause as Error).name !== 'AbortError') { setData(emptyResponse); setSelected(undefined); setError((cause as Error).message) } })
        .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    }, 200)
    return () => { window.clearTimeout(timer); controller.abort() }
  }, [ready, scope, packageFilter, language, unitID, page, pageSize, contextKey])

  useEffect(() => {
    setPage(1)
    setData(emptyResponse)
    setSelected(undefined)
    setError('')
    setLoading(false)
  }, [scope, packageFilter, language, unitID, contextKey])

  useEffect(() => { if (!loading && page > data.total_pages) setPage(1) }, [data.total_pages, loading, page])

  if (!ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: t('importBindings') })} />
  return <section className="page page-shell page-table graph-subpage">
    <div className="page-heading page-header"><div><h1>{t('importBindings')}</h1><p>{t('recordsCount', { count: formatNumber(data.total_bindings) })} · {t('file')}: {formatNumber(data.total_files)}</p></div></div>
    <div className="page-toolbar"><label className="search-field"><Search size={16} /><input value={language} onChange={(event) => setLanguage(event.target.value)} placeholder={t('language')} /></label><label className="search-field"><Search size={16} /><input className="mono" value={unitID} onChange={(event) => setUnitID(event.target.value)} placeholder={t('targetUnit')} /></label></div>
    <ErrorBanner message={error} />
    {loading ? <Loading label={t('loadingImportBindings')} /> : <ResizableDetailLayout className="graph-info-layout" main={<ImportBindingTable files={data.files} selected={selected} onSelect={setSelected} />} detail={<ImportBindingDetail binding={selected} />} />}
    {!loading && <Pagination page={data.page} pageSize={data.page_size} total={data.total_files} totalPages={data.total_pages} onPageChange={setPage} onPageSizeChange={(value) => { setPageSize(value); setPage(1) }} />}
  </section>
}

function ImportBindingTable({ files, selected, onSelect }: { files: ImportBindingFileGroup[]; selected?: ImportBinding; onSelect: (binding: ImportBinding) => void }) {
  const { t } = useI18n()
  return <div className="table-wrap"><table><caption className="sr-only">{t('importBindings')}</caption><thead><tr>
    <th>{t('file')}</th><th>{t('localName')}</th><th>{t('importPath')}</th><th>{t('bindingKind')}</th><th>{t('targetUnit')}</th><th>{t('startLine')}</th><th>{t('resolutionSource')}</th><th>{t('resolutionState')}</th>
  </tr></thead><tbody>{files.flatMap((fileGroup) => fileGroup.units.flatMap((unitGroup) => unitGroup.bindings.map((binding) => <tr key={bindingKey(binding)} className={selected === binding ? 'active' : undefined} onClick={() => onSelect(binding)}>
    <td className="mono path-cell" title={binding.file_path}>{display(binding.file_path)}</td><td className="mono"><strong>{bindingName(binding)}</strong></td><td className="mono path-cell" title={binding.import_path}><strong>{display(binding.import_path)}</strong></td><td><Badge><strong>{display(binding.binding_kind)}</strong></Badge></td><td className="mono path-cell" title={bindingUnitLabel(unitGroup)}><strong>{bindingUnitLabel(unitGroup)}</strong></td><td className="mono">{binding.start_line}:{binding.start_col}</td><td>{display(binding.resolution_source)}</td><td><ImportResolutionState state={binding.resolution_state} /></td>
  </tr>)))}</tbody>{files.length === 0 && <tbody><tr><td colSpan={8}><EmptyState title={t('noImportBindings')} detail={t('adjustFilters')} /></td></tr></tbody>}</table></div>
}

function ImportBindingDetail({ binding }: { binding?: ImportBinding }) {
  const { t } = useI18n()
  if (!binding) return <aside className="node-detail"><EmptyState title={t('importBindings')} detail={t('selectImportBinding')} /></aside>
  const context: ImportDetailField[] = [
    [t('workspace'), binding.workspace_id, 'helpWorkspace'], [t('repo'), binding.repo_prefix, 'helpRepo'], [t('project'), binding.project_id, 'helpProject'], [t('scope'), binding.scope_id, 'helpScope'], [t('file'), binding.file_path, 'helpFile'], [t('language'), binding.language, 'helpLanguage'],
  ]
  const declaration: ImportDetailField[] = [
    [t('rawImportPath'), binding.raw_import_path, 'helpRawImportPath'], [t('importPath'), binding.import_path, 'helpImportPath'], [t('localName'), binding.local_name, 'helpLocalName'], [t('importedName'), binding.imported_name, 'helpImportedName'], [t('exportedName'), binding.exported_name, 'helpExportedName'], [t('declaredPackage'), binding.declared_package_name, 'helpDeclaredPackage'],
  ]
  const target: ImportDetailField[] = [
    [t('unitKind'), binding.unit_hint?.unit_kind, 'helpUnitKind'], [t('unitModule'), binding.unit_hint?.module_id, 'helpUnitModule'], [t('unitLogicalPath'), binding.unit_hint?.logical_path, 'helpUnitLogicalPath'], [t('unitDisplayName'), binding.unit_hint?.display_name, 'helpUnitDisplayName'], [t('targetUnit'), binding.target_unit_id, 'helpTargetUnit'], [t('candidateUnits'), binding.candidate_unit_ids?.join(', '), 'helpCandidateUnits'],
  ]
  const resolution: ImportDetailField[] = [
    [t('bindingKind'), binding.binding_kind, 'helpBindingKind'], [t('startLine'), binding.start_line, 'helpStartLine'], [t('startColumn'), binding.start_col, 'helpStartColumn'], [t('bindingOrdinal'), binding.binding_ordinal, 'helpBindingOrdinal'], [t('resolutionSource'), binding.resolution_source, 'helpResolutionSource'], [t('origin'), binding.origin, 'helpOrigin'], [t('moduleClass'), <ImportModuleClass moduleClass={binding.module_class} />, 'helpModuleClass'], [t('resolutionState'), <ImportResolutionState state={binding.resolution_state} />, 'helpResolutionState'],
  ]
  return <aside className="node-detail"><h2>{t('importBindings')}</h2><DetailSection title={t('detailContext')}><ImportFields fields={context} t={t} /></DetailSection><DetailSection title={t('detailImportDeclaration')}><ImportFields fields={declaration} t={t} /></DetailSection><DetailSection title={t('detailTargetUnit')}><ImportFields fields={target} t={t} /></DetailSection><DetailSection title={t('detailBindingResolution')} defaultOpen={false}><ImportFields fields={resolution} t={t} /></DetailSection></aside>
}

type ImportDetailField = [string, ReactNode, MessageKey]

function ImportFields({ fields, t }: { fields: ImportDetailField[]; t: (key: MessageKey) => string }) {
  return <dl>{fields.map(([label, value, help], index) => <ImportField key={`${label}-${index}`} label={label} value={value} help={t(help)} />)}</dl>
}

function ImportField({ label, value, help }: { label: string; value: ReactNode; help: string }) {
  const { t } = useI18n()
  let display = value
  if (value === undefined || value === null || (typeof value === 'string' && !value.trim())) display = t('detailEmpty')
  else if (typeof value === 'string' && value.trim().toLowerCase() === 'unknown') display = t('detailUnknown')
  return <><dt><PropertyLabel label={label} help={help} /></dt><dd className="mono">{display}</dd></>
}

// ImportResolutionState renders a localized import resolution state with semantic color.
function ImportResolutionState({ state }: { state?: number }) {
  const { t } = useI18n()
  if (state === undefined || state === null) return <Badge>{t('detailEmpty')}</Badge>
  const presentation = importResolutionStatePresentation(state)
  return <Badge tone={`resolution-${presentation.tone}`}>{t(presentation.label)}</Badge>
}

// ImportModuleClass renders the persisted basetypes.ModuleClass value as a localized label.
function ImportModuleClass({ moduleClass }: { moduleClass?: number }) {
  return <NodeEnumBadge value={moduleClass} keys={moduleClassMessageKeys} />
}

// importResolutionStatePresentation maps persisted resolution values to display semantics.
function importResolutionStatePresentation(state: number): { label: MessageKey; tone: string } {
  switch (state) {
    case 1: return { label: 'stateUnresolved', tone: 'unresolved' }
    case 2: return { label: 'stateResolved', tone: 'resolved' }
    case 3: return { label: 'stateAmbiguous', tone: 'ambiguous' }
    case 4: return { label: 'stateMissing', tone: 'missing' }
    case 5: return { label: 'stateExternal', tone: 'external' }
    default: return { label: 'stateUnspecified', tone: 'unspecified' }
  }
}

function display(value: unknown): string { return value === undefined || value === null || value === '' ? '—' : String(value) }
function bindingUnitLabel(unit: ImportBindingUnitGroup): string {
  const hint = [...new Set([unit.hint_display_name, unit.hint_logical_path, unit.hint_module_id].filter(Boolean))].join(' · ')
  return display(hint || unit.target_unit_id || unit.candidate_unit_ids.join(', ') || unit.bindings[0]?.import_path)
}
function bindingName(binding: ImportBinding): string { return display(binding.local_name || binding.imported_name || binding.declared_package_name) }
function bindingKey(binding: ImportBinding): string { return binding.import_site_id ? `${binding.scope_id}-${binding.import_site_id}-${binding.binding_ordinal}` : `${binding.scope_id}-${binding.project_id}-${binding.file_path}-${binding.start_line}-${binding.start_col}-${binding.binding_ordinal}-${binding.import_path}-${binding.local_name}` }
