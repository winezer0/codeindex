import { useEffect, useRef, useState, type RefObject } from 'react'

import './viewport_table_scrollbar.css'
import { useI18n } from './i18n'

type ScrollbarMetrics = { left: number; width: number; contentWidth: number; visible: boolean }
const emptyMetrics: ScrollbarMetrics = { left: 0, width: 0, contentWidth: 0, visible: false }

// ViewportTableScrollbar keeps the active table's horizontal control at the window bottom.
export function ViewportTableScrollbar({ containerRef }: { containerRef: RefObject<HTMLDivElement | null> }) {
  const { t } = useI18n()
  const scrollbarRef = useRef<HTMLDivElement>(null)
  const targetRef = useRef<HTMLElement | null>(null)
  const syncingRef = useRef(false)
  const [metrics, setMetrics] = useState(emptyMetrics)

  useEffect(() => {
    const container = containerRef.current
    if (!container) return

    const update = () => {
      const target = container.querySelector<HTMLElement>('.table-wrap')
      targetRef.current = target
      if (!target) {
        setMetrics(emptyMetrics)
        return
      }
      const rect = container.getBoundingClientRect()
      setMetrics({ left: rect.left, width: rect.width, contentWidth: target.scrollWidth, visible: target.scrollWidth > target.clientWidth + 1 })
      if (scrollbarRef.current) scrollbarRef.current.scrollLeft = target.scrollLeft
    }
    const syncFromTable = () => {
      if (!scrollbarRef.current || !targetRef.current || syncingRef.current) return
      syncingRef.current = true
      scrollbarRef.current.scrollLeft = targetRef.current.scrollLeft
      syncingRef.current = false
    }
    const observer = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(update)
    const mutations = new MutationObserver(update)
    observer?.observe(container)
    mutations.observe(container, { childList: true, subtree: true })
    window.addEventListener('resize', update)
    container.addEventListener('scroll', syncFromTable, true)
    update()
    return () => {
      observer?.disconnect()
      mutations.disconnect()
      window.removeEventListener('resize', update)
      container.removeEventListener('scroll', syncFromTable, true)
    }
  }, [containerRef])

  if (!metrics.visible) return null
  return <div ref={scrollbarRef} className="viewport-table-scrollbar" role="scrollbar" aria-label={t('tableHorizontalScrollbar')} aria-orientation="horizontal" aria-valuemin={0} aria-valuemax={Math.max(0, metrics.contentWidth - metrics.width)} aria-valuenow={targetRef.current?.scrollLeft || 0} tabIndex={0} style={{ left: metrics.left, width: metrics.width }} onScroll={(event) => {
    if (!targetRef.current || syncingRef.current) return
    syncingRef.current = true
    targetRef.current.scrollLeft = event.currentTarget.scrollLeft
    syncingRef.current = false
  }}><div style={{ width: metrics.contentWidth }} /></div>
}
