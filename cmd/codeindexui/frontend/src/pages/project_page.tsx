import { DatabaseZap, FileSearch, FolderOpen, Play, RefreshCw, X } from 'lucide-react'
import { useState } from 'react'

import { ErrorBanner } from '../components'
import type { ProjectTask, SemanticConfig, Status } from '../features/workspace/types'
import { ServerPathBrowser } from '../features/workspace/server_path_browser'
import { useI18n, type MessageKey } from '../i18n'
import type { ProjectAction, ServerPathBrowseKind } from '../api'

export type SavedProject = {
  id: string
  name: string
  root: string
  lastScope?: string
  status?: 'indexed' | 'unindexed' | 'deleted'
}

// formatDuration renders task durations in a compact human-readable format.
function formatDuration(milliseconds: number): string {
  const seconds = Math.max(0, Math.round(milliseconds / 1000))
  if (seconds < 60) return `${seconds}s`
  const minutes = Math.floor(seconds / 60)
  return `${minutes}m ${String(seconds % 60).padStart(2, '0')}s`
}

// taskStageSequence returns the visible stages for the selected project action.
function taskStageSequence(task: ProjectTask): string[] {
  const stages = task.action === 'load' ? ['resolving', 'loading', 'opening', 'ready'] : ['resolving', 'indexing', 'opening', 'ready']
  if (task.action === 'rebuild' || task.stage === 'removing') stages.splice(1, 0, 'removing')
  return stages
}

// taskPhaseKey maps backend indexer phases to localized progress labels.
function taskPhaseKey(phase?: string): MessageKey | undefined {
  return ({
    phase0_pre_scan: 'indexPhasePreScan', phase0_prepare: 'indexPhasePrepare', phase1_walk: 'indexPhaseWalk',
    phase1_parse: 'indexPhaseParse', phase2_enrich: 'indexPhaseEnrich', phase3_resolver: 'indexPhaseResolver',
    drain_shadow: 'indexPhaseDrain', opening: 'indexPhaseOpening', preparation: 'indexPhasePreScan',
    publishing: 'indexPhasePublish', checking: 'indexPhaseCheck',
  }[phase || ''] || undefined) as MessageKey | undefined
}

const indexOperationKeys: Record<string, MessageKey> = {
  resolve_index_path: 'indexOperationResolvePath', acquire_index_slot: 'indexOperationAcquireSlot',
  index_worker_process: 'indexOperationWorkerProcess', scan_repository_layout: 'indexOperationRepositoryLayout',
  build_resolution_report: 'indexOperationResolutionReport', validate_existing_index: 'indexOperationValidateIndex',
  open_index_store: 'indexOperationOpenStore', prepare_project_index: 'indexOperationProjectIndex',
  publish_index_file: 'indexOperationPublishIndex', prepare_index_context: 'indexOperationPrepareContext',
  walk_source_files: 'indexOperationWalkFiles', register_graph_scopes: 'indexOperationRegisterScopes',
  parse_source_files: 'indexOperationParseFiles', prepare_existing_dataflow: 'indexOperationPrepareDataflow',
  enrich_routes: 'indexOperationEnrichRoutes', enrich_graph: 'indexOperationEnrichGraph',
  resolve_unresolved: 'indexOperationResolveUnresolved', materialize_params: 'indexOperationMaterializeParams',
  infer_implements: 'indexOperationInferImplementations', bind_bare_names: 'indexOperationBindBareNames',
  rebind_receivers: 'indexOperationRebindReceivers', synthesize_external_calls: 'indexOperationSynthesizeCalls',
  resolve_post_external_calls: 'indexOperationResolvePostExternal', rebind_receiver_calls: 'indexOperationRebindCalls',
  normalize_external_call_provenance: 'indexOperationNormalizeProvenance', resolve_post_rebind: 'indexOperationResolvePostRebind',
  resolve_language_builtins: 'indexOperationResolveBuiltins', resolve_cross_repo: 'indexOperationResolveCrossRepo',
  resolve_dynamic_dispatch: 'indexOperationResolveDynamicDispatch', guard_cross_package_calls: 'indexOperationGuardCrossPackage',
  materialize_final_params: 'indexOperationFinalizeParams', resolve_pending_dataflow: 'indexOperationResolveDataflow',
  resolver_pipeline: 'indexOperationResolverPipeline', resolve_post_semantic_enrichment: 'indexOperationPostSemanticResolve',
  normalize_post_semantic_provenance: 'indexOperationNormalizeSemantic', semantic_enrichment: 'indexOperationSemantic',
  resolve_contracts: 'indexOperationContracts', finalize_pending_dataflow: 'indexOperationFinalizeDataflow',
  audit_graph_integrity: 'indexOperationAuditGraph', publish_graph_snapshot: 'indexOperationPublishGraph',
  persist_index_metadata: 'indexOperationPersistMetadata', checkpoint_index_store: 'indexOperationCheckpoint',
}

function operationText(operation?: string): string {
  return (operation || '').replaceAll('_', ' ')
}

type Props = {
  root: string
  projects: SavedProject[]
  status: Status
  task?: ProjectTask
  error: string
  busy: boolean
  refreshing?: boolean
  includeTestFiles: boolean
  semanticConfig: SemanticConfig
  onRootChange: (root: string) => void
  onIncludeTestFilesChange: (value: boolean) => void
  onSemanticConfigChange: (value: SemanticConfig) => void
  onLoad: (action: ProjectAction) => void
  onSelect: (project: SavedProject) => void
  onClose: () => void
  onRefresh: () => void
  onRemove: (project: SavedProject) => void
  onCancel: () => void
}

export function ProjectPage(props: Props) {
  const { t } = useI18n()
  const [pickerKind, setPickerKind] = useState<ServerPathBrowseKind | null>(null)
  const [pickerBusy, setPickerBusy] = useState(false)
  const taskKey = (state?: ProjectTask['state']): MessageKey => ({
    queued: 'taskQueued', running: 'taskRunning', cancelling: 'taskCancelling',
    succeeded: 'taskSucceeded', failed: 'taskFailed', cancelled: 'taskCancelled',
  }[state || 'queued'] as MessageKey)
  const stageKey = (stage?: string): MessageKey => ({
    resolving: 'indexStageResolving', removing: 'indexStageRemoving', indexing: 'indexStageIndexing', loading: 'indexStageLoading', opening: 'indexStageOpening', ready: 'indexStageReady',
  }[stage || ''] as MessageKey || 'indexStatus')
  const activeTask = props.task && (props.task.state === 'queued' || props.task.state === 'running' || props.task.state === 'cancelling') ? props.task : undefined
  const visibleTask = activeTask || (props.task?.state === 'cancelled' ? props.task : undefined)
  const taskBusy = activeTask !== undefined
  const taskProgress = visibleTask?.progress
  const taskStages = visibleTask ? taskStageSequence(visibleTask) : []
  const activeStageIndex = visibleTask ? Math.max(0, taskStages.indexOf(visibleTask.stage || 'resolving')) : 0
  const phaseLabel = taskPhaseKey(taskProgress?.phase)
  const stageLabel = visibleTask ? t(stageKey(visibleTask.stage)) : ''
  const currentPhaseLabel = phaseLabel ? t(phaseLabel) : stageLabel
  const endAt = visibleTask?.finished_at ? Date.parse(visibleTask.finished_at) : Date.now()
  const elapsedMs = taskProgress?.elapsed_ms ?? (visibleTask ? endAt - Date.parse(visibleTask.started_at) : 0)
  const cancelling = activeTask?.state === 'cancelling'
  const progressPercent = cancelling ? undefined : taskProgress?.percent
  const progressSummary = cancelling
    ? t('taskCancelWaiting')
    : visibleTask?.state === 'cancelled'
      ? t('taskCancelledDetail', { value: formatDuration(visibleTask.cancel_elapsed_ms ?? elapsedMs) })
      : taskProgress && taskProgress.total > 0
    ? t('taskProgressUnits', { completed: taskProgress.completed, total: taskProgress.total, unit: taskProgress.unit || '' })
    : taskProgress && taskProgress.completed > 0
      ? t('taskProgressUnknownTotal', { completed: taskProgress.completed, unit: taskProgress.unit || '' })
    : t('taskProgressUnavailable')
  const operationStateLabel = taskProgress?.state ? t(({
    started: 'taskProgressStateStarted', running: 'taskProgressStateRunning', completed: 'taskProgressStateCompleted',
    failed: 'taskProgressStateFailed', cancelled: 'taskProgressStateCancelled',
  } as const)[taskProgress.state]) : ''
  const operationDetail = taskProgress?.operation
    ? t('taskProgressOperation', { operation: indexOperationKeys[taskProgress.operation] ? t(indexOperationKeys[taskProgress.operation]) : operationText(taskProgress.operation), execution: taskProgress.execution || 1, state: operationStateLabel })
    : ''
  const operationElapsedMs = taskProgress?.operation_elapsed_ms ?? elapsedMs
  const speed = taskProgress?.unit === 'files' && operationElapsedMs > 0
    ? (taskProgress.completed / (operationElapsedMs / 1000)).toFixed(1)
    : ''

  return <section className="page project-page">
    <div className="page-heading"><div><h1>{t('projects')}</h1><p>{t('projectRecordsHint')}</p></div></div>
    <ErrorBanner message={props.error} />
    <div className="project-layout">
      <div className="panel project-form">
        <h2>{t('addProject')}</h2>
        <label className="stack-label">{t('projectPath')}<input value={props.root} onChange={(event) => props.onRootChange(event.target.value)} placeholder={t('projectPath')} /></label>
        <div className="path-picker-buttons project-picker-actions">
          <button onClick={() => setPickerKind('directory')} disabled={props.busy || pickerBusy || taskBusy}><FolderOpen size={15} />{t('selectCodeDirectory')}</button>
          <button onClick={() => setPickerKind('database')} disabled={props.busy || pickerBusy || taskBusy}><FileSearch size={15} />{t('selectDatabase')}</button>
        </div>
        <label className="check-control project-test-files-option"><input type="checkbox" checked={props.includeTestFiles} onChange={(event) => props.onIncludeTestFilesChange(event.target.checked)} disabled={props.busy || pickerBusy || taskBusy} /> {t('includeTestFiles')}</label>
        <p className="muted project-test-files-hint">{t('includeTestFilesHint')}</p>
        <div className="project-semantic-options">
          <label className="check-control"><input type="checkbox" checked={props.semanticConfig.enable_lsp} onChange={(event) => props.onSemanticConfigChange({ ...props.semanticConfig, enable_lsp: event.target.checked })} disabled={props.busy || pickerBusy || taskBusy} /> {t('enableLSP')}</label>
          <label className="check-control"><input type="checkbox" checked={props.semanticConfig.enable_scip} onChange={(event) => props.onSemanticConfigChange({ ...props.semanticConfig, enable_scip: event.target.checked })} disabled={props.busy || pickerBusy || taskBusy} /> {t('enableSCIP')}</label>
          <label className="check-control"><input type="checkbox" checked={props.semanticConfig.enable_go_analysis} onChange={(event) => props.onSemanticConfigChange({ ...props.semanticConfig, enable_go_analysis: event.target.checked })} disabled={props.busy || pickerBusy || taskBusy} /> {t('enableGoAnalysis')}</label>
          <label className="check-control"><input type="checkbox" checked={props.semanticConfig.enable_ts_types} onChange={(event) => props.onSemanticConfigChange({ ...props.semanticConfig, enable_ts_types: event.target.checked })} disabled={props.busy || pickerBusy || taskBusy} /> {t('enableTSTypes')}</label>
		  <label className="check-control"><input type="checkbox" checked={props.semanticConfig.enable_stdlib_callable_fallback} onChange={(event) => props.onSemanticConfigChange({ ...props.semanticConfig, enable_stdlib_callable_fallback: event.target.checked })} disabled={props.busy || pickerBusy || taskBusy} /> {t('enableStdlibCallableFallback')}</label>
        </div>
        <p className="muted project-semantic-hint">{t('semanticOptionsHint')}</p>
        <div className="project-actions">
          <button onClick={() => props.onLoad('load')} disabled={props.busy || pickerBusy || taskBusy || !props.root.trim()}><Play size={15} />{t('loadExisting')}</button>
          <button className="primary" onClick={() => props.onLoad('auto')} disabled={props.busy || pickerBusy || taskBusy || !props.root.trim()}><RefreshCw size={15} />{t('startIndex')}</button>
          <button onClick={() => { if (window.confirm(t('confirmRebuildIndex'))) props.onLoad('rebuild') }} disabled={props.busy || pickerBusy || taskBusy || !props.root.trim()}><DatabaseZap size={15} />{t('rebuildIndex')}</button>
        </div>
      </div>
      <div className="panel project-records">
        <div className="project-records-heading">
          <h2>{t('recentProjects')}</h2>
          <button className="icon-button" title={t('refresh')} aria-label={t('refresh')} aria-busy={props.refreshing || false} disabled={props.busy || props.refreshing} onClick={props.onRefresh}><RefreshCw size={16} /></button>
        </div>
        {props.projects.length === 0 ? <p className="muted">{t('noSavedProjects')}</p> : props.projects.map((project) => <div className="project-record" key={project.id}>
          <button className={`project-record-select ${project.root === props.status.root ? 'active' : ''}`} onClick={() => props.onSelect(project)} disabled={props.busy || taskBusy}>
            <span className="project-record-title">
              <strong>{project.name}</strong>
              {project.status && <span className={`project-status project-status-${project.status}`}>{t(({ indexed: 'projectIndexed', unindexed: 'projectUnindexed', deleted: 'projectDeleted' } as const)[project.status])}</span>}
            </span>
            <span className="project-record-path">{project.root}</span>
          </button>
          {project.root === props.status.root && props.status.ready && <button className="project-record-close" title={t('closeConnection')} onClick={props.onClose} disabled={props.busy || taskBusy}>{t('closeConnection')}</button>}
          <button className="icon-button" title={t('remove')} aria-label={t('remove')} onClick={() => props.onRemove(project)} disabled={props.busy || taskBusy}><X size={15} /></button>
        </div>)}
      </div>
    </div>
    {pickerKind && <ServerPathBrowser key={`${pickerKind}:${props.root}`} kind={pickerKind} initialPath={props.root} onBusyChange={setPickerBusy} onClose={() => setPickerKind(null)} onSelect={(path) => { props.onRootChange(path); setPickerKind(null) }} />}
    {visibleTask && <div className="panel task-card task-progress-card">
      <div className="task-card-header">
        <div>
          <h2>{t('projectTask')}</h2>
          <p className="task-stage"><strong>{currentPhaseLabel}</strong>{currentPhaseLabel !== stageLabel && <span> · {stageLabel}</span>}</p>
          <p className="task-meta">{t(taskKey(visibleTask.state))} · {t('taskElapsed', { value: formatDuration(elapsedMs) })} · {cancelling ? t('taskCancelRequested') : visibleTask.state === 'cancelled' ? t('taskCancelled') : progressPercent !== undefined && taskProgress?.eta_ms !== undefined ? t('taskRemaining', { value: formatDuration(taskProgress.eta_ms) }) : t('taskEtaCalculating')}</p>
          {cancelling && visibleTask.cancel_slow && <p className="task-progress-meta">{t('taskCancelSlow')}</p>}
        </div>
        {activeTask && activeTask.state !== 'cancelling' && <button onClick={props.onCancel}>{t('cancel')}</button>}
      </div>
      <ol className="task-steps" aria-label={t('projectTask')}>
        {taskStages.map((stage, index) => <li className={`task-step ${index < activeStageIndex ? 'complete' : ''} ${index === activeStageIndex ? 'current' : ''}`} key={stage}>
          <span>{index < activeStageIndex ? '✓' : index + 1}</span>{t(stage === 'loading' ? 'indexStageLoading' : stageKey(stage))}
        </li>)}
      </ol>
      <div className="task-progress">
        <div className="task-progress-label"><span>{progressSummary}</span><strong>{progressPercent !== undefined ? `${progressPercent}%` : '—'}</strong></div>
        <div className={`task-progress-bar ${progressPercent === undefined ? 'indeterminate' : ''}`} role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={progressPercent} aria-label={progressSummary}><span style={{ width: `${progressPercent ?? 100}%` }} /></div>
        {operationDetail && <p className="task-progress-meta">{operationDetail} · {formatDuration(operationElapsedMs)}</p>}
        {speed && <p className="task-progress-meta">{t('taskProgressSpeed', { value: speed })}</p>}
      </div>
    </div>}
    {props.task?.state === 'failed' && <div className="panel task-error"><strong>{t('projectTaskError')}</strong><ErrorBanner message={props.task.error} /></div>}
  </section>
}
