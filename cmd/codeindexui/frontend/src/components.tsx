import { ChevronDown, ChevronsLeft, ChevronsRight, ChevronLeft, ChevronRight, type LucideIcon } from 'lucide-react'
import { useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { useI18n } from './i18n'
import { formatNumber } from './utils'

export function EmptyState({ title, detail }: { title: string; detail?: string }) {
  return <div className="empty-state"><strong>{title}</strong>{detail && <span>{detail}</span>}</div>
}

export function RuleSelect({ value, onChange, children, ariaLabel, className = '' }: { value: string | undefined; onChange: (value: string) => void; children: ReactNode; ariaLabel?: string; className?: string }) {
  return <span className={`security-rule-native-select${className ? ` ${className}` : ''}`}>
    <select aria-label={ariaLabel} value={value} onChange={(event) => onChange(event.target.value)}>{children}</select>
    <ChevronDown size={16} aria-hidden="true" />
  </span>
}

export function Modal({ open, title, children, footer, onClose, closeLabel = 'Close', headerActions, className = '' }: { open: boolean; title: string; children: ReactNode; footer?: ReactNode; onClose?: () => void; closeLabel?: string; headerActions?: ReactNode; className?: string }) {
  const titleID = useId()
  useEffect(() => {
    if (!open || !onClose) return
    const onKeyDown = (event: KeyboardEvent) => { if (event.key === 'Escape') onClose() }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [open, onClose])
  if (!open) return null
  return <div className={`modal-backdrop ${className}`} onMouseDown={(event) => { if (event.target === event.currentTarget) onClose?.() }}><div className="modal" role="dialog" aria-modal="true" aria-labelledby={titleID}><div className="modal-header"><h2 id={titleID}>{title}</h2><div className="modal-header-actions">{headerActions}{onClose && <button type="button" className="modal-close" aria-label={closeLabel} onClick={onClose}>×</button>}</div></div><div className="modal-body">{children}</div>{footer && <div className="modal-footer">{footer}</div>}</div></div>
}

export function ConfirmDialog({ open, title, message, onCancel, onConfirm, confirmLabel, cancelLabel }: { open: boolean; title: string; message: string; onCancel: () => void; onConfirm: () => void; confirmLabel: string; cancelLabel: string }) {
  return <Modal open={open} title={title} onClose={onCancel} closeLabel={cancelLabel} footer={<div className="modal-actions"><button type="button" className="danger-button" autoFocus onClick={onConfirm}>{confirmLabel}</button><button type="button" onClick={onCancel}>{cancelLabel}</button></div>}><p className="modal-message">{message}</p></Modal>
}

export function ErrorBanner({ message, onDismiss }: { message?: string; onDismiss?: () => void }) {
  const { t } = useI18n()
  const [dismissed, setDismissed] = useState(false)
  const dialogID = useId()
  const titleID = `${dialogID}-title`
  const messageID = `${dialogID}-message`
  useEffect(() => setDismissed(false), [message])
  if (!message) return null
  const request = message.match(/^Request failed \((\d+)\)$/i)
  const lower = message.toLowerCase()
	const normalized = request ? t('errorRequestFailed', { status: request[1] }) : lower.includes('a project task is already running') ? t('taskAlreadyRunning') : lower === 'code index requires rebuild' ? t('errorIndexRebuildRequired') : lower === 'code index unavailable' ? t('errorIndexUnavailable') : lower === 'incremental update failed' ? t('incrementalUpdateFailed') : lower.includes('incomplete project scope') || (lower.includes('scope id') && lower.includes('does not match identity tuple')) ? t('errorInvalidProjectScope') : lower === 'open a project first' ? t('errorProjectNotLoaded') : lower === 'failed to open project' ? t('errorOpenProject') : message
  if (dismissed) return null
  return <div className="error-dialog-backdrop"><div className="error-dialog" role="alertdialog" aria-modal="true" aria-labelledby={titleID} aria-describedby={messageID}><h2 id={titleID}>{t('errorDialogTitle')}</h2><p id={messageID}>{normalized}</p><div className="error-dialog-actions"><button type="button" className="primary" autoFocus onClick={() => { setDismissed(true); onDismiss?.() }}>{t('confirm')}</button></div></div></div>
}

export function Toast({ message }: { message?: string }) {
  if (!message) return null
  return <div className="toast" role="status" aria-live="polite">{message}</div>
}

export function Loading({ label = 'Loading' }: { label?: string }) {
  const { t } = useI18n()
  return <div className="loading" role="status" aria-live="polite" aria-busy="true"><span className="spinner" aria-hidden="true" />{label === 'Loading' ? t('loading') : label}</div>
}

export function Metric({ label, value, tone, help }: { label: string; value: string | number; tone?: string; help?: string }) {
  return <div className={`metric ${tone || ''}`}><span className="metric-label"><span>{label}</span>{help && <HelpTooltip label={label} help={help} className="metric-help" />}</span><strong>{value}</strong></div>
}

export function Badge({ children, tone }: { children: ReactNode; tone?: string }) {
  return <span className={`badge ${tone || ''}`}>{children}</span>
}

// HelpTooltip shares the graph guide's focus/hover behavior: losing focus hides it.
export function HelpTooltip({ label, help, className = '' }: { label: string; help: string; className?: string }) {
  const tooltipID = useId()
  return <span className={`graph-legend-help ${className}`.trim()}><button type="button" className="graph-legend-trigger" title={help} aria-label={`${label}: ${help}`} aria-describedby={tooltipID}>?</button><span id={tooltipID} className="graph-legend-tooltip" role="tooltip">{help}</span></span>
}

// PropertyLabel renders a reusable graph-guide style help trigger beside detail-panel fields.
export function PropertyLabel({ label, help }: { label: string; help: string }) {
  return <span className="property-label"><span>{label}</span><HelpTooltip label={label} help={help} className="property-help" /></span>
}

// DetailSection groups related properties and keeps advanced metadata collapsible.
export function DetailSection({ title, children, defaultOpen = true }: { title: string; children: ReactNode; defaultOpen?: boolean }) {
  const [open, setOpen] = useState(defaultOpen)
  return <details className="detail-section" open={open} onToggle={(event) => setOpen(event.currentTarget.open)}><summary>{title}</summary>{children}</details>
}

export function IconButton({ icon: Icon, label, onClick, disabled }: {
  icon: LucideIcon; label: string; onClick: () => void; disabled?: boolean
}) {
  return <button type="button" className="icon-button" title={label} aria-label={label} onClick={onClick} disabled={disabled}><Icon size={17} /></button>
}

// CheckboxFilter renders a button-like multi-select filter with checkbox options.
export type CheckboxFilterPreset = { label: string; values: string[] }
export type CheckboxFilterSubfilter = { label: string; options: string[]; selected: string[]; labelFor?: (value: string) => string; onChange: (values: string[]) => void }

// useDismissibleDetails closes a details element on outside clicks or Escape.
export function useDismissibleDetails() {
  const detailsRef = useRef<HTMLDetailsElement>(null)
  useEffect(() => {
    const closeOnOutsideClick = (event: MouseEvent) => {
      const details = detailsRef.current
      if (details?.open && !details.contains(event.target as Node)) details.open = false
    }
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && detailsRef.current?.open) detailsRef.current.open = false
    }
    document.addEventListener('click', closeOnOutsideClick)
    document.addEventListener('keydown', closeOnEscape)
    return () => {
      document.removeEventListener('click', closeOnOutsideClick)
      document.removeEventListener('keydown', closeOnEscape)
    }
  }, [])
  return detailsRef
}

export function CheckboxFilter({ label, options, selected, labelFor = (value) => value, onChange, className = '', presets = [], defaultValues = [], subfilters = [], allOption }: {
  label: string
  options: string[]
  selected: string[]
  labelFor?: (value: string) => string
  onChange: (values: string[]) => void
  className?: string
  presets?: CheckboxFilterPreset[]
  defaultValues?: string[]
  subfilters?: CheckboxFilterSubfilter[]
  allOption?: { label: string; count: number }
}) {
  const filterRef = useDismissibleDetails()
  const subfilterRef = useRef<HTMLDivElement>(null)
  const { t } = useI18n()
  const subfilterPanelID = useId()
  const [activeSubfilterIndex, setActiveSubfilterIndex] = useState<number | null>(null)
  const activeSubfilter = activeSubfilterIndex === null ? undefined : subfilters[activeSubfilterIndex]
  useEffect(() => {
    const closeSubfilter = (event: MouseEvent) => {
      if (!subfilterRef.current?.contains(event.target as Node)) setActiveSubfilterIndex(null)
    }
    document.addEventListener('click', closeSubfilter)
    return () => document.removeEventListener('click', closeSubfilter)
  }, [])
  const toggle = (value: string) => onChange(selected.includes(value) ? selected.filter((item) => item !== value) : [...selected, value])
  const addPresetValues = (values: string[]) => onChange(Array.from(new Set([...selected, ...values])))
  return <details ref={filterRef} className={`graph-filter ${className}`.trim()}>
    <summary>{allOption && selected.length === 0 ? `${allOption.label} (${allOption.count})` : `${label} (${selected.length})`}</summary>
    <div className="graph-filter-menu">
      {subfilters.length > 0 && <div ref={subfilterRef} className="graph-filter-subfilters"><div className="graph-filter-subfilter-tabs" role="tablist">{subfilters.map((subfilter, index) => <button type="button" role="tab" aria-selected={index === activeSubfilterIndex} aria-expanded={index === activeSubfilterIndex} aria-controls={subfilterPanelID} key={subfilter.label} onClick={() => setActiveSubfilterIndex((current) => current === index ? null : index)}>{subfilter.label} ({subfilter.selected.length})</button>)}</div>{activeSubfilter && <div id={subfilterPanelID} className="graph-filter-subfilter-panel" role="tabpanel"><div className="graph-filter-subfilter-actions"><button type="button" onClick={() => activeSubfilter.onChange(activeSubfilter.options)}>{t('selectAll')}</button><button type="button" onClick={() => activeSubfilter.onChange([])}>{t('clearAll')}</button></div><div className="graph-filter-subfilter-options">{activeSubfilter.options.map((value) => <label key={value} title={activeSubfilter.labelFor?.(value) || value}><input type="checkbox" checked={activeSubfilter.selected.includes(value)} onChange={() => activeSubfilter.onChange(activeSubfilter.selected.includes(value) ? activeSubfilter.selected.filter((item) => item !== value) : [...activeSubfilter.selected, value])} /><span>{activeSubfilter.labelFor?.(value) || value}</span></label>)}</div></div>}</div>}
      <div className="graph-filter-actions"><button type="button" onClick={() => onChange(options)}>{t('selectAll')}</button><button type="button" onClick={() => onChange([])}>{t('clearAll')}</button><button type="button" onClick={() => onChange(defaultValues.filter((value) => options.includes(value)))}>{t('defaultFilter')}</button>{presets.map((preset, index) => <button key={`${preset.label}-${index}`} type="button" onClick={() => addPresetValues(preset.values)}>{preset.label}</button>)}</div>
      {allOption && <label title={`${allOption.label} (${allOption.count})`}><input type="checkbox" checked={selected.length === 0} onChange={() => onChange([])} /><span>{allOption.label} ({allOption.count})</span></label>}
      {options.map((value) => <label key={value} title={labelFor(value)}><input type="checkbox" checked={selected.includes(value)} onChange={() => toggle(value)} /><span>{labelFor(value)}</span></label>)}
    </div>
  </details>
}

// Pagination renders a consistent range and page navigation control.
export function Pagination({ page, pageSize, total, totalPages, onPageChange, onPageSizeChange }: {
  page: number
  pageSize: number
  total: number
  totalPages: number
  onPageChange: (page: number) => void
  onPageSizeChange?: (pageSize: number) => void
}) {
  const { t } = useI18n()
  const start = total === 0 ? 0 : (page - 1) * pageSize + 1
  const end = Math.min(page * pageSize, total)
  return <div className="pagination" aria-label={t('pagination')}>
    <span>{t('showing', { start: formatNumber(start), end: formatNumber(end), total: formatNumber(total) })}</span>
    {onPageSizeChange && <label className="page-size-control">{t('pageSize')}<select value={pageSize} onChange={(event) => onPageSizeChange(Number(event.target.value))} aria-label={t('pageSize')}><option value="25">25</option><option value="50">50</option><option value="100">100</option><option value="250">250</option></select></label>}
    <button type="button" className="icon-button" aria-label={t('firstPage')} title={t('firstPage')} disabled={page <= 1} onClick={() => onPageChange(1)}><ChevronsLeft size={16} /></button>
    <button type="button" className="icon-button" aria-label={t('previousPage')} title={t('previousPage')} disabled={page <= 1} onClick={() => onPageChange(page - 1)}><ChevronLeft size={16} /></button>
    <span className="page-number">{page} / {totalPages}</span>
    <button type="button" className="icon-button" aria-label={t('nextPage')} title={t('nextPage')} disabled={page >= totalPages} onClick={() => onPageChange(page + 1)}><ChevronRight size={16} /></button>
    <button type="button" className="icon-button" aria-label={t('lastPage')} title={t('lastPage')} disabled={page >= totalPages} onClick={() => onPageChange(totalPages)}><ChevronsRight size={16} /></button>
  </div>
}
