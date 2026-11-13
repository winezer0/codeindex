import { useMemo, useRef, useState } from 'react'
import { Download } from 'lucide-react'
import { ErrorBanner, Modal } from '../components'
import type { AuditReport } from '../features/audit/types'
import { useI18n } from '../i18n'
import { downloadAuditReport, ReportExportModes, serializeAuditReport, type ReportExportMode, type ReportExportContext } from './security_report_export'

// ExportOptions resets each time the dialog opens and serializes only the selected format.
function ExportOptions({ report, context, onClose }: { report: AuditReport; context: ReportExportContext; onClose: () => void }) {
  const { t, locale } = useI18n()
  const [mode, setMode] = useState<ReportExportMode>(ReportExportModes.Compact)
  const [error, setError] = useState('')
  const [exportedAt] = useState(() => new Date().toISOString())
  const result = useMemo(() => {
    try { return { content: serializeAuditReport(report, mode, locale, { ...context, exported_at: exportedAt }), failed: false } }
    catch { return { content: '', failed: true } }
  }, [report, mode, locale, context, exportedAt])
  const bytes = new Blob([result.content]).size
  // download handles browser failures without closing the configuration dialog.
  const download = () => {
    try { downloadAuditReport(result.content, mode); onClose() }
    catch { setError(t('reportExportFailed')) }
  }
  return <Modal open title={t('reportExportTitle')} closeLabel={t('cancel')} onClose={onClose} className="security-export-modal" footer={<div className="modal-actions"><button type="button" onClick={onClose}>{t('cancel')}</button><button type="button" className="primary" disabled={result.failed} onClick={download}><Download size={15} />{t(mode === ReportExportModes.Markdown ? 'reportExportDownloadMarkdown' : 'reportExportDownload')}</button></div>}>
    <p className="security-export-scope">{t('reportExportScope', { count: report.candidates?.candidates?.length || 0 })}</p>
    <fieldset className="security-export-options"><legend>{t('reportExportFormat')}</legend>
      <label><input autoFocus type="radio" name="audit-export-mode" checked={mode === ReportExportModes.Compact} onChange={() => setMode(ReportExportModes.Compact)} /><span><strong>{t('reportExportCompact')}</strong><small>{t('reportExportCompactHint')}</small></span></label>
      <label><input type="radio" name="audit-export-mode" checked={mode === ReportExportModes.Markdown} onChange={() => setMode(ReportExportModes.Markdown)} /><span><strong>{t('reportExportMarkdown')}</strong><small>{t('reportExportMarkdownHint')}</small></span></label>
      <label><input type="radio" name="audit-export-mode" checked={mode === ReportExportModes.Full} onChange={() => setMode(ReportExportModes.Full)} /><span><strong>{t('reportExportFull')}</strong><small>{t('reportExportFullHint')}</small></span></label>
    </fieldset>
    <p className="security-export-size">{t('reportExportSize', { size: bytes < 1024 ? `${bytes} B` : bytes < 1024 * 1024 ? `${(bytes / 1024).toFixed(1)} KB` : `${(bytes / (1024 * 1024)).toFixed(1)} MB` })}</p>
    <ErrorBanner message={result.failed ? t('reportExportFailed') : error} />
  </Modal>
}

// SecurityExportDialog presents export choices without changing the underlying scan report.
export function SecurityExportDialog({ report, projectRoot, includeTestFiles }: { report?: AuditReport; projectRoot?: string; includeTestFiles?: boolean }) {
  const { t } = useI18n()
  const [openedReport, setOpenedReport] = useState<AuditReport>()
  const trigger = useRef<HTMLButtonElement>(null)
  const context = useMemo(() => ({ project_root: projectRoot, include_test_files: includeTestFiles }), [projectRoot, includeTestFiles])
  // close restores keyboard focus to the export toolbar button.
  const close = () => { setOpenedReport(undefined); trigger.current?.focus() }
  return <>
    <button type="button" ref={trigger} className="primary security-export-button" disabled={!report} aria-haspopup="dialog" aria-expanded={Boolean(openedReport && openedReport === report)} onClick={() => setOpenedReport(report)}><Download size={15} />{t('exportResults')}</button>
    {openedReport && openedReport === report && <ExportOptions report={openedReport} context={context} onClose={close} />}
  </>
}
