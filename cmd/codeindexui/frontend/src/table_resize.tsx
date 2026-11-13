import { useEffect } from 'react'

const minimumColumnWidth = 72
const defaultColumnWidth = 120

type TableResizeCleanup = { count: number; cleanup: () => void }

// TableColumnResizeManager adds consistent drag handles to tables within a page.
export function TableColumnResizeManager({ enabled, rootSelector = '.codegraph-main', includeLastColumn = false, minimumWidths }: { enabled: boolean; rootSelector?: string; includeLastColumn?: boolean; minimumWidths?: number[] }) {
  useEffect(() => {
    if (!enabled) return
    const states = new Map<HTMLTableElement, TableResizeCleanup>()
    const root = document.querySelector<HTMLElement>(rootSelector)

    const refresh = () => {
      const tables = root ? Array.from(root.querySelectorAll<HTMLTableElement>('.table-wrap > table')) : []
      tables.forEach((table) => setupTable(table))
      states.forEach((state, table) => {
        if (!tables.includes(table)) {
          state.cleanup()
          states.delete(table)
        }
      })
    }

    const observer = root ? new MutationObserver(refresh) : undefined
    if (root) observer?.observe(root, { childList: true, subtree: true })
    refresh()
    return () => {
      observer?.disconnect()
      states.forEach((state) => state.cleanup())
      states.clear()
    }

    function setupTable(table: HTMLTableElement) {
      const headers = Array.from(table.querySelectorAll<HTMLTableCellElement>('thead > tr:first-child > th'))
      if (headers.length < 2) return
      const existing = states.get(table)
      if (existing?.count === headers.length) return
      existing?.cleanup()

      const oldStyle = { tableLayout: table.style.tableLayout, width: table.style.width, minWidth: table.style.minWidth }
      const colgroup = document.createElement('colgroup')
      const columnMinimum = (index: number) => minimumWidths?.[index] ?? minimumColumnWidth
      const widths = headers.map((header, index) => Math.max(columnMinimum(index), header.getBoundingClientRect().width || header.offsetWidth || defaultColumnWidth))
      const columns = widths.map((width) => {
        const column = document.createElement('col')
        column.style.width = `${width}px`
        colgroup.append(column)
        return column
      })
      table.insertBefore(colgroup, table.firstChild)
      table.classList.add('column-resizable')
      setTableWidth(table, widths)

      const handles = (includeLastColumn ? headers : headers.slice(0, -1)).map((header, index) => {
        const handle = document.createElement('span')
        handle.className = 'table-column-resizer'
        handle.setAttribute('role', 'separator')
        handle.setAttribute('aria-orientation', 'vertical')
        handle.setAttribute('aria-label', 'Resize table column')
        handle.tabIndex = 0
        header.append(handle)

        const resize = (delta: number) => {
          widths[index] = Math.max(columnMinimum(index), widths[index] + delta)
          columns[index].style.width = `${widths[index]}px`
          setTableWidth(table, widths)
          window.dispatchEvent(new Event('resize'))
        }
        const onPointerDown = (event: PointerEvent) => {
          event.preventDefault()
          event.stopPropagation()
          const startX = event.clientX
          const startWidth = widths[index]
          const onPointerMove = (moveEvent: PointerEvent) => resize(startWidth + moveEvent.clientX - startX - widths[index])
          const onPointerUp = () => {
            document.removeEventListener('pointermove', onPointerMove)
            document.removeEventListener('pointerup', onPointerUp)
            document.body.classList.remove('column-resizing')
          }
          document.body.classList.add('column-resizing')
          document.addEventListener('pointermove', onPointerMove)
          document.addEventListener('pointerup', onPointerUp, { once: true })
        }
        const onKeyDown = (event: KeyboardEvent) => {
          if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
          event.preventDefault()
          resize(event.key === 'ArrowRight' ? 16 : -16)
        }
        handle.addEventListener('pointerdown', onPointerDown)
        handle.addEventListener('keydown', onKeyDown)
        return () => {
          handle.removeEventListener('pointerdown', onPointerDown)
          handle.removeEventListener('keydown', onKeyDown)
          handle.remove()
        }
      })

      states.set(table, {
        count: headers.length,
        cleanup: () => {
          handles.forEach((cleanup) => cleanup())
          colgroup.remove()
          table.classList.remove('column-resizable')
          table.style.tableLayout = oldStyle.tableLayout
          table.style.width = oldStyle.width
          table.style.minWidth = oldStyle.minWidth
        },
      })
    }
  }, [enabled, rootSelector, includeLastColumn, minimumWidths])

  return null
}

function setTableWidth(table: HTMLTableElement, widths: number[]) {
  const width = widths.reduce((total, value) => total + value, 0)
  table.style.tableLayout = 'fixed'
  table.style.width = `${width}px`
  table.style.minWidth = `${width}px`
}
