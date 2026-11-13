import { lazy, Suspense, useEffect, useState } from 'react'
import { ChevronDown, ChevronRight, DatabaseZap, FileCode2, FileInput, FileKey2, Flame, GitFork, LogIn, Network, ScanSearch, FolderOpen, ListChecks, ShieldCheck } from 'lucide-react'

import { cancelProjectTask, closeProject, getCodeIndexProjects, getProjectTask, getRecentProjectStatuses, getStatus, loadPackageOptions, setProjectScope, startProjectTask, type ProjectAction } from './api'
import { CheckboxFilter, ErrorBanner, Loading, Toast } from './components'
import { ProjectPage, type SavedProject } from './pages/project_page'
import type { GraphProject, ProjectTask, SemanticConfig, Status } from './features/workspace/types'
import type { View } from './features/navigation/types'
import { PageBoundary } from './features/navigation/page_boundary'
import { useI18n, type MessageKey } from './i18n'
import { TableColumnResizeManager } from './table_resize'
import { persistProjects, projectName, storedProjects } from './project_storage'

const graphTabs = [
  ['overview', 'projectOverview', DatabaseZap], ['graph', 'relationshipGraph', Network],
  ['nodes', 'nodeInfo', Network], ['edges', 'edgeInfo', GitFork], ['entrypoints', 'entrypointInfo', LogIn],
  ['contracts', 'contracts', FileKey2], ['imports', 'importInfo', FileInput], ['files', 'fileInfo', FileCode2],
  ['hotspots', 'hotspots', Flame], ['flow', 'callFlow', GitFork],
] as const
const allGraphTabs = graphTabs
const graphContextViews: View[] = ['overview', 'graph', 'nodes', 'edges', 'entrypoints', 'contracts', 'imports', 'files', 'hotspots', 'flow']

// Deferred pages keep graph visualization dependencies off the initial project screen.
const GraphPage = lazy(async () => ({ default: (await import('./pages/graph_page')).GraphPage }))
const RuleWorkbench = lazy(async () => ({ default: (await import('./pages/rule_workbench')).RuleWorkbench }))
const FilesPage = lazy(async () => ({ default: (await import('./pages/files_page')).FilesPage }))
const GraphInfoPage = lazy(async () => ({ default: (await import('./pages/graph_info_page')).GraphInfoPage }))
const CallFlowPage = lazy(async () => ({ default: (await import('./pages/call_flow_page')).CallFlowPage }))
const OverviewPage = lazy(async () => ({ default: (await import('./pages/overview_page')).OverviewPage }))
const HotspotsPage = lazy(async () => ({ default: (await import('./pages/hotspots_page')).HotspotsPage }))
const ContractsPage = lazy(async () => ({ default: (await import('./pages/contracts_page')).ContractsPage }))
const EntrypointsPage = lazy(async () => ({ default: (await import('./pages/entrypoints_page')).EntrypointsPage }))
const ImportsPage = lazy(async () => ({ default: (await import('./pages/imports_page')).ImportsPage }))

// viewFromLocation restores the selected workbench view from the URL.
function viewFromLocation(): View {
  const value = new URLSearchParams(location.search).get('view') as View | null
  if (value === 'projects' || value === 'rules' || value === 'security' || (value && allGraphTabs.some(([id]) => id === value))) return value
  return 'projects'
}

function scopeRepositoryLabel(scope: GraphProject): string {
  return scope.repo_prefix || scope.workspace_id || 'unknown repository'
}

function scopeProjectLabel(scope: GraphProject, rootProject: string, fileLabel: (count: number) => string): string {
  const project = scope.project_id === '.' ? `${rootProject} (.)` : scope.project_id
  const languages = scope.languages?.filter(Boolean).join(', ')
	return `${project} · ${fileLabel(scope.file_count)}${languages ? ` · ${languages}` : ''}`
}

// graphContextKey identifies the loaded graph snapshot and its visible filters.
export function graphContextKey(status: Pick<Status, 'root' | 'indexed_at'>, fallbackRoot: string, scope: string, packageFilter: string): string {
  return `${status.root || fallbackRoot}|${status.indexed_at || ''}|${scope}|${packageFilter}`
}

export function App() {
  const { locale, setLocale, t } = useI18n()
  const [view, setViewState] = useState<View>(viewFromLocation)
  const [graphExpanded, setGraphExpanded] = useState(() => localStorage.getItem('codeindexui.codegraph.expanded') !== 'false')
  const [rulesExpanded, setRulesExpanded] = useState(() => localStorage.getItem('codeindexui.rules.expanded') !== 'false')
  const [root, setRoot] = useState(new URLSearchParams(location.search).get('project') || '')
  const [projects, setProjects] = useState<SavedProject[]>(storedProjects)
  const [status, setStatus] = useState<Status>({ ready: false })
  const [scopes, setScopes] = useState<GraphProject[]>([])
  const [scope, setScope] = useState('all')
  const [packageFilter, setPackageFilterState] = useState(new URLSearchParams(location.search).get('package') || '')
  const [packageOptions, setPackageOptions] = useState<string[]>([])
  const [task, setTask] = useState<ProjectTask>()
  const [busy, setBusy] = useState(false)
  const [refreshing, setRefreshing] = useState(false)
  const [includeTestFiles, setIncludeTestFiles] = useState(new URLSearchParams(location.search).get('include_test_files') === 'true')
	const [semanticConfig, setSemanticConfig] = useState<SemanticConfig>({ enable_lsp: false, enable_scip: false, enable_ts_types: true, enable_go_analysis: true, enable_stdlib_callable_fallback: true })
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  // navigateView keeps workbench navigation restorable and browser-friendly.
  const navigateView = (next: View) => {
    setViewState(next)
    const url = new URL(location.href)
    url.searchParams.set('view', next)
    url.searchParams.delete('rule')
    history.pushState(null, '', url)
  }

  const scopeGroups = scopes.reduce<Map<string, GraphProject[]>>((groups, item) => {
    const label = scopeRepositoryLabel(item)
    const group = groups.get(label) || []
    group.push(item)
    groups.set(label, group)
    return groups
  }, new Map())

  // rememberProject preserves inspected metadata when updating recent project identity or scope.
  const rememberProject = (value: string, selectedScope = scope) => {
    setProjects((current) => {
      const previous = current.find((item) => item.root === value)
      const record: SavedProject = { ...previous, id: value, name: projectName(value), root: value, lastScope: selectedScope }
      const next = [record, ...current.filter((item) => item.root !== value)]
      persistProjects(next)
      return next
    })
  }

  const applyStatus = (next: Status) => {
    setStatus(next)
    if (next.include_test_files !== undefined) setIncludeTestFiles(next.include_test_files)
    if (next.root) setRoot(next.root)
    if (next.task) setTask(next.task)
    if (next.root && next.ready) {
      void loadScopes(next.root)
    }
  }

  const loadScopes = async (selectedRoot = root) => {
    try {
      const next = await getCodeIndexProjects()
      setScopes(next)
      const saved = new URLSearchParams(location.search).get('scope') || projects.find((item) => item.root === selectedRoot)?.lastScope || 'all'
      const selected = saved === 'all'
        ? saved
        : next.some((item) => item.scope_id === saved)
          ? saved
          : 'all'
      setScope(selected)
      setProjectScope(next.find((item) => item.scope_id === selected))
    } catch (cause) {
      setError((cause as Error).message)
    }
  }

  // refresh reloads the authoritative workspace state without starting an index task.
  const refresh = async (recent = false) => {
    setRefreshing(true)
    setError('')
    try {
      if (recent) {
        const saved = storedProjects()
        const statuses = await getRecentProjectStatuses(saved.map((project) => project.root))
        const updated = saved.map((project) => ({ ...project, status: statuses.find((item) => item.root === project.root)?.status }))
        setProjects(updated)
        persistProjects(updated)
      }
      const next = await getStatus()
      applyStatus(next)
    } catch (cause) {
      setError((cause as Error).message)
    } finally {
      setRefreshing(false)
    }
  }

  useEffect(() => {
    const controller = new AbortController()
    void getStatus(controller.signal).then((next) => {
      if (controller.signal.aborted) return
      applyStatus(next)
      const project = new URLSearchParams(location.search).get('project')
      const taskActive = next.task && ['queued', 'running', 'cancelling'].includes(next.task.state)
      if (project && !taskActive && !(next.ready && next.root === project)) void start('load', project)
    }).catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) })
    return () => controller.abort()
  }, [])
  useEffect(() => {
    const onPopState = () => {
      const nextView = viewFromLocation()
      setViewState(nextView)
    }
    addEventListener('popstate', onPopState)
    return () => removeEventListener('popstate', onPopState)
  }, [])
  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => setNotice(''), 3000)
    return () => window.clearTimeout(timer)
  }, [notice])
  useEffect(() => { setProjectScope(scopes.find((item) => item.scope_id === scope)) }, [scope, scopes])
  useEffect(() => {
    if (!task || task.state === 'succeeded' || task.state === 'failed' || task.state === 'cancelled') return
    const controller = new AbortController()
    const timer = window.setInterval(() => {
      void getProjectTask(task.id, controller.signal).then((next) => {
        setTask(next)
        if (next.state === 'succeeded' || next.state === 'cancelled') void refresh(next.state === 'succeeded')
        if (next.state === 'failed' && next.action === 'auto' && (next.error || '').toLowerCase().includes('incremental update failed')) {
          window.alert(t('incrementalUpdateFailed'))
        }
      }).catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) })
    }, 800)
    return () => { window.clearInterval(timer); controller.abort() }
  }, [task?.id, task?.state, t])

  const start = async (action: ProjectAction, targetRoot = root, selectedScope?: string) => {
    if (!targetRoot.trim()) {
      setError(t('enterProjectPath'))
      return
    }
    setBusy(true)
    setError('')
    try {
      rememberProject(targetRoot, selectedScope ?? (targetRoot === root ? scope : 'all'))
      setTask(await startProjectTask(targetRoot, action, includeTestFiles, semanticConfig))
    } catch (cause) {
      const message = (cause as Error).message
      if (message.toLowerCase().includes('a project task is already running')) {
        setNotice(t('taskAlreadyRunning'))
      } else if (action === 'auto' && message.toLowerCase().includes('incremental update failed')) {
        window.alert(t('incrementalUpdateFailed'))
      } else {
        setError(message)
      }
    } finally {
      setBusy(false)
    }
  }

  const selectProject = (project: SavedProject) => {
    const savedScope = project.lastScope || 'all'
    const url = new URL(location.href)
    url.searchParams.set('project', project.root)
    url.searchParams.set('scope', savedScope)
    url.searchParams.delete('package')
    history.replaceState(null, '', url)
    setRoot(project.root)
    setScope('all')
    setProjectScope(undefined)
    setPackageFilterState('')
    setPackageOptions([])
    const record = { ...project, lastScope: savedScope }
    const next = [record, ...projects.filter((item) => item.id !== project.id)]
    setProjects(next)
    persistProjects(next)
    void start('load', project.root, savedScope)
  }

  const selectScope = (value: string) => {
    const url = new URL(location.href)
    url.searchParams.set('scope', value)
    url.searchParams.delete('package')
    history.replaceState(null, '', url)
    setScope(value)
    setProjectScope(scopes.find((item) => item.scope_id === value))
    setPackageFilterState('')
    setPackageOptions([])
    rememberProject(root, value)
  }

  const closeActiveProject = async (): Promise<boolean> => {
    if (!status.ready || busy) return false
    setBusy(true)
    setError('')
    try {
      const next = await closeProject()
      setStatus(next)
      setRoot('')
      setScopes([])
      setScope('all')
      setProjectScope(undefined)
      setPackageFilterState('')
      setPackageOptions([])
      setTask(undefined)
      return true
    } catch (cause) {
      setError((cause as Error).message)
      return false
    } finally {
      setBusy(false)
    }
  }

  const removeProject = async (project: SavedProject) => {
    if (status.ready && project.root === status.root && !(await closeActiveProject())) return
    const next = projects.filter((item) => item.id !== project.id)
    setProjects(next)
    persistProjects(next)
  }

  const contextKey = graphContextKey(status, root, scope, packageFilter)
  const showGraphContext = graphContextViews.includes(view)
  const showContextToolbar = view === 'projects' || view === 'security' || view === 'rules' || showGraphContext
  const selectedPackages = packageFilter ? packageFilter.split(',').filter(Boolean) : []

  useEffect(() => {
    if (!status.ready || !showGraphContext || scopes.length === 0) {
      setPackageOptions([])
      return
    }
    const selectedScope = scope === 'all' ? null : scopes.find((item) => item.scope_id === scope)
    if (scope !== 'all' && !selectedScope) {
      setPackageOptions([])
      return
    }
    const controller = new AbortController()
    void loadPackageOptions(selectedScope, controller.signal).then((result) => {
      setPackageOptions(result.packages || [])
    }).catch((cause) => {
      if ((cause as Error).name !== 'AbortError') setError((cause as Error).message)
    })
    return () => controller.abort()
  }, [status.ready, status.root, scope, scopes, showGraphContext])

  const toggleGraph = () => {
    setGraphExpanded((expanded) => {
      const next = !expanded
      localStorage.setItem('codeindexui.codegraph.expanded', String(next))
      return next
    })
  }

  return <div className="app-shell">
    <aside className="sidebar">
      <div className="sidebar-brand"><ScanSearch size={22} /><strong>codeindexui</strong></div>
      <button type="button" className="sidebar-section-title collapsible" onClick={toggleGraph} aria-expanded={graphExpanded} aria-controls="codegraph-navigation"><span>{t('codeGraph')}</span>{graphExpanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}</button>
      {graphExpanded && <div id="codegraph-navigation"><button type="button" className={`sidebar-item nested ${view === 'projects' ? 'active' : ''}`} onClick={() => navigateView('projects')}><FolderOpen size={18} />{t('projects')}</button>{allGraphTabs.map(([id, label, Icon]) => <button type="button" key={id} className={`sidebar-item nested ${view === id ? 'active' : ''}`} onClick={() => navigateView(id)}><Icon size={18} />{t(label as MessageKey)}</button>)}</div>}
      <button type="button" className="sidebar-section-title collapsible" aria-expanded={rulesExpanded} aria-controls="rule-audit-navigation" onClick={() => { const next = !rulesExpanded; setRulesExpanded(next); localStorage.setItem('codeindexui.rules.expanded', String(next)) }}><span>{t('securityAudit')}</span>{rulesExpanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}</button>
      {rulesExpanded && <div id="rule-audit-navigation">
        <button type="button" className={`sidebar-item nested ${view === 'rules' ? 'active' : ''}`} onClick={() => navigateView('rules')}><ListChecks size={15} aria-hidden="true" />{t('ruleManagement')}</button>
        <button type="button" className={`sidebar-item nested ${view === 'security' ? 'active' : ''}`} onClick={() => navigateView('security')}><ShieldCheck size={15} aria-hidden="true" />{t('securityAudit')}</button>
      </div>}
      <div className="sidebar-language"><label>{t('language')}<select value={locale} onChange={(event) => setLocale(event.target.value as typeof locale)} aria-label={t('language')}><option value="zh-CN">{t('chinese')}</option><option value="en-US">{t('english')}</option></select></label></div>
    </aside>
    <div className={`app-content ${showContextToolbar ? '' : 'without-context-toolbar'}`}>
      {showContextToolbar && <header className="topbar">
        <div className={`connection ${status.ready ? 'ready' : ''}`}>{status.ready ? t('connected') : t('notConnected')}</div>
        <div className="active-context"><span>{t('activeProject')}</span><select value={status.ready ? status.root || '' : ''} onChange={(event) => { const project = projects.find((item) => item.root === event.target.value); if (project) selectProject(project) }} aria-label={t('selectProject')}>
          {status.ready && status.root && !projects.some((project) => project.root === status.root) && <option value={status.root}>{projectName(status.root)}</option>}
          <option value="">{t('selectProject')}</option>{projects.map((project) => <option key={project.id} value={project.root}>{project.name}</option>)}
        </select></div>
        {status.ready && showGraphContext && <><div className="scope-context"><span>{t('codeIndexScope')}</span><select value={scope} onChange={(event) => selectScope(event.target.value)} aria-label={t('selectScope')}><option value="all">{`${t('allProjects')} (${scopes.length})`}</option>{Array.from(scopeGroups.entries()).map(([repository, items]) => <optgroup key={repository} label={`${repository} (${items.length})`}>{items.map((item) => <option key={item.scope_id} value={item.scope_id}>{scopeProjectLabel(item, t('rootProject'), (count) => t('scopeFiles', { count }))}</option>)}</optgroup>)}</select></div><CheckboxFilter className="package-filter" label={t('packageFilter')} options={packageOptions} selected={selectedPackages} defaultValues={[]} onChange={(values) => {
          const selected = values.join(',')
          setPackageFilterState(selected)
          const url = new URL(location.href)
          url.searchParams.set('package', selected)
          history.replaceState(null, '', url)
        }} /></>}
      </header>}
      <main className={showGraphContext ? 'codegraph-main' : undefined}>
        <TableColumnResizeManager enabled={showGraphContext} />
        <Toast message={notice} />
        <ErrorBanner message={error} />
        <PageBoundary key={view === 'rules' || view === 'security' ? 'rule-workbench' : view}><Suspense fallback={<Loading label={t('loading')} />}>
        {(view === 'rules' || view === 'security') && <RuleWorkbench view={view} ready={status.ready} root={status.root} onNavigate={navigateView} />}
        {view === 'projects' && <ProjectPage root={root} projects={projects} status={status} task={task} error="" busy={busy} refreshing={refreshing} onRefresh={() => void refresh(true)} includeTestFiles={includeTestFiles} semanticConfig={semanticConfig} onRootChange={setRoot} onIncludeTestFilesChange={setIncludeTestFiles} onSemanticConfigChange={setSemanticConfig} onLoad={(action) => void start(action, root)} onSelect={selectProject} onClose={() => void closeActiveProject()} onRemove={(project) => void removeProject(project)} onCancel={() => { if (task) void cancelProjectTask(task.id).then(setTask).catch((cause) => setError((cause as Error).message)) }} />}
        {view === 'overview' && <OverviewPage status={status} scope={scope === 'all' ? undefined : scopes.find((item) => item.scope_id === scope)} packageFilter={packageFilter} />}
        {view === 'hotspots' && <HotspotsPage ready={status.ready} scope={scope === 'all' ? undefined : scopes.find((item) => item.scope_id === scope)} packageFilter={packageFilter} contextKey={contextKey} />}
        {view === 'entrypoints' && <EntrypointsPage ready={status.ready} scope={scope === 'all' ? undefined : scopes.find((item) => item.scope_id === scope)} packageFilter={packageFilter} contextKey={contextKey} />}
        {view === 'imports' && <ImportsPage ready={status.ready} scope={scope === 'all' ? undefined : scopes.find((item) => item.scope_id === scope)} packageFilter={packageFilter} contextKey={contextKey} />}
        {view === 'graph' && <Suspense fallback={<Loading label={t('loadingGraphTools')} />}><GraphPage ready={status.ready} contextKey={contextKey} packageFilter={packageFilter} /></Suspense>}
        {view === 'flow' && <CallFlowPage ready={status.ready} contextKey={contextKey} packageFilter={packageFilter} />}
        {view === 'files' && <FilesPage ready={status.ready} scope={scope === 'all' ? undefined : scopes.find((item) => item.scope_id === scope)} packageFilter={packageFilter} contextKey={contextKey} />}
        {view === 'nodes' && <GraphInfoPage mode="nodes" ready={status.ready} scope={scope === 'all' ? undefined : scopes.find((item) => item.scope_id === scope)} packageFilter={packageFilter} contextKey={contextKey} />}
        {view === 'edges' && <GraphInfoPage mode="edges" ready={status.ready} scope={scope === 'all' ? undefined : scopes.find((item) => item.scope_id === scope)} packageFilter={packageFilter} contextKey={contextKey} />}
        {view === 'contracts' && <ContractsPage ready={status.ready} scope={scope === 'all' ? undefined : scopes.find((item) => item.scope_id === scope)} packageFilter={packageFilter} contextKey={contextKey} />}
        </Suspense></PageBoundary>
      </main>
    </div>
  </div>
}
