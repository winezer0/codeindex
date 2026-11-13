import { useEffect, useState } from 'react'

import { EmptyState } from '../components'
import { useI18n, type MessageKey } from '../i18n'
import { CallTreeSearchPanel } from './call_tree_search_panel'
import { FlowSearchPage } from './flow_search_page'

type CallFlowTab = 'callers' | 'callees' | 'flowsearch'

const flowTabs: { id: CallFlowTab; label: MessageKey }[] = [
  { id: 'callers', label: 'sinkCallers' },
  { id: 'callees', label: 'sinkCallees' },
  { id: 'flowsearch', label: 'flowSearch' },
]

function tabFromLocation(): CallFlowTab {
  const params = new URLSearchParams(location.search)
  const value = params.get('flow_tab')
  return flowTabs.some((tab) => tab.id === value) ? value as CallFlowTab : 'flowsearch'
}

// CallFlowPage groups caller, callee, and explicit flow search tools in one tabbed page.
export function CallFlowPage({ ready, contextKey = '', packageFilter = '' }: { ready: boolean; contextKey?: string; packageFilter?: string }) {
  const { t } = useI18n()
  const [tab, setTab] = useState<CallFlowTab>(tabFromLocation)
  const [visitedTabs, setVisitedTabs] = useState<CallFlowTab[]>(() => [tabFromLocation()])

  useEffect(() => {
    const onPopState = () => {
      const next = tabFromLocation()
      setTab(next)
      setVisitedTabs((visited) => visited.includes(next) ? visited : [...visited, next])
    }
    addEventListener('popstate', onPopState)
    return () => removeEventListener('popstate', onPopState)
  }, [])

  const selectTab = (next: CallFlowTab) => {
    setTab(next)
    setVisitedTabs((visited) => visited.includes(next) ? visited : [...visited, next])
    const url = new URL(location.href)
    url.searchParams.set('view', 'flow')
    url.searchParams.set('flow_tab', next)
    history.pushState(null, '', url)
  }

  if (!ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: t('callFlow').toLowerCase() })} />
  return <section className="page page-shell page-with-tabs flow-explorer graph-subpage call-flow-page">
    <div className="page-heading page-header"><div><h1>{t('callFlow')}</h1><p>{t('callFlowDetail')}</p></div></div>
    <div className="call-flow-tabs page-tabs" role="tablist" aria-label={t('callFlow')}>
      {flowTabs.map(({ id, label }) => <button type="button" role="tab" key={id} className={`call-flow-tab ${tab === id ? 'active' : ''}`} aria-selected={tab === id} onClick={() => selectTab(id)}>{t(label)}</button>)}
    </div>
    {visitedTabs.map((id) => <div key={JSON.stringify([id, contextKey, packageFilter])} className="call-flow-tab-panel" role="tabpanel" hidden={tab !== id} style={tab !== id ? { display: 'none' } : undefined}>
      {id === 'callers' && <CallTreeSearchPanel embedded title={t('sinkCallers')} ready direction="callers" contextKey={contextKey} packageFilter={packageFilter} />}
      {id === 'callees' && <CallTreeSearchPanel embedded title={t('sinkCallees')} ready direction="callees" contextKey={contextKey} packageFilter={packageFilter} />}
      {id === 'flowsearch' && <FlowSearchPage embedded ready contextKey={contextKey} packageFilter={packageFilter} />}
    </div>)}
  </section>
}
