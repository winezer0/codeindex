import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useEffect, useRef, useState, type CSSProperties, type PointerEvent, type ReactNode } from 'react'

import { useI18n } from './i18n'
import './resizable_detail_layout.css'
import { ViewportTableScrollbar } from './viewport_table_scrollbar'

const defaultStorageKey = 'codeindexui.codegraph.detail-panel'
const defaultWidth = 330
const minimumWidth = 240

type StoredPanelState = { collapsed: boolean; pinned: boolean; width: number }

function loadPanelState(storageKey: string, defaultPinned: boolean): StoredPanelState {
  try {
    const stored = JSON.parse(localStorage.getItem(storageKey) || '{}') as Partial<StoredPanelState>
    return { collapsed: Boolean(stored.collapsed), pinned: typeof stored.pinned === 'boolean' ? stored.pinned : defaultPinned, width: Math.max(minimumWidth, Number(stored.width) || defaultWidth) }
  } catch {
    return { collapsed: false, pinned: defaultPinned, width: defaultWidth }
  }
}

// ResizableDetailLayout keeps the main content full width and renders details as an optional overlay or pinned panel.
export function ResizableDetailLayout({ className, main, detail, storageKey = defaultStorageKey, defaultPinned = false, revealToken = 0 }: { className: string; main: ReactNode; detail: ReactNode; storageKey?: string; defaultPinned?: boolean; revealToken?: number }) {
  const { t } = useI18n()
  const layoutRef = useRef<HTMLDivElement>(null)
  const mainRef = useRef<HTMLDivElement>(null)
  const [panel, setPanel] = useState(() => loadPanelState(storageKey, defaultPinned))

  useEffect(() => {
    if (revealToken > 0) setPanel((current) => current.collapsed ? { ...current, collapsed: false } : current)
  }, [revealToken])

  useEffect(() => {
    localStorage.setItem(storageKey, JSON.stringify(panel))
    window.dispatchEvent(new Event('resize'))
  }, [panel, storageKey])

  const resizeTo = (requestedWidth: number) => {
    const availableWidth = layoutRef.current?.getBoundingClientRect().width || window.innerWidth
    const maximumWidth = Math.max(minimumWidth, Math.floor(availableWidth * 0.7))
    setPanel((current) => ({ ...current, collapsed: false, width: Math.min(maximumWidth, Math.max(minimumWidth, requestedWidth)) }))
  }

  const startResize = (event: PointerEvent<HTMLDivElement>) => {
    if (panel.collapsed) return
    event.currentTarget.setPointerCapture(event.pointerId)
    const startX = event.clientX
    const startWidth = panel.width
    const onMove = (moveEvent: globalThis.PointerEvent) => resizeTo(startWidth + startX - moveEvent.clientX)
    const onEnd = () => {
      document.removeEventListener('pointermove', onMove)
      document.removeEventListener('pointerup', onEnd)
    }
    document.addEventListener('pointermove', onMove)
    document.addEventListener('pointerup', onEnd)
  }

  const style = { '--detail-panel-width': `${panel.width}px` } as CSSProperties
  const panelToggleLabel = panel.collapsed ? t('expandDetailPanel') : t('collapseDetailPanel')
  const panelModeLabel = panel.pinned ? t('unpinDetailPanel') : t('pinDetailPanel')
  return <div ref={layoutRef} className={`${className} resizable-detail-layout${panel.collapsed ? ' detail-panel-collapsed' : ''}${panel.pinned ? ' detail-panel-pinned' : ''}`} style={style}>
    <div ref={mainRef} className="resizable-detail-main">{main}</div>
    <div className="resizable-detail-panel">
      <div className="detail-panel-resizer" role="separator" aria-label={t('resizeDetailPanel')} aria-orientation="vertical" aria-valuemin={minimumWidth} aria-valuenow={panel.width} tabIndex={panel.collapsed ? -1 : 0} onPointerDown={startResize} onKeyDown={(event) => {
        if (event.key === 'ArrowLeft') resizeTo(panel.width + 20)
        if (event.key === 'ArrowRight') resizeTo(panel.width - 20)
      }} />
      <button type="button" className="detail-panel-toggle" aria-label={panelToggleLabel} title={panelToggleLabel} onClick={() => setPanel((current) => ({ ...current, collapsed: !current.collapsed }))}>{panel.collapsed ? <ChevronLeft size={17} /> : <ChevronRight size={17} />}</button>
      <div className="detail-panel-body">
        <div className="detail-panel-toolbar"><button type="button" className="detail-panel-mode-toggle" aria-pressed={panel.pinned} title={panelModeLabel} onClick={() => setPanel((current) => ({ ...current, pinned: !current.pinned }))}>{panelModeLabel}</button></div>
        <div className="resizable-detail-content" aria-hidden={panel.collapsed}>{detail}</div>
      </div>
    </div>
    <ViewportTableScrollbar containerRef={mainRef} />
  </div>
}
