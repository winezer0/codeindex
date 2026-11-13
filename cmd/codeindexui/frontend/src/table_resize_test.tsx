// @vitest-environment jsdom

import { cleanup, fireEvent, render } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import { TableColumnResizeManager } from './table_resize'

afterEach(cleanup)

function TableFixture() {
  return <div className="codegraph-main"><TableColumnResizeManager enabled /><div className="table-wrap"><table><thead><tr><th>From</th><th>Kind</th><th>To</th></tr></thead><tbody><tr><td>a</td><td>calls</td><td>b</td></tr></tbody></table></div></div>
}

function RuleTableFixture() {
  return <div className="rule-management-page"><TableColumnResizeManager enabled rootSelector=".rule-management-page" includeLastColumn minimumWidths={[48, 130, 160, 110, 215]} /><div className="table-wrap"><table><thead><tr><th>No.</th><th>Name</th><th>Description</th><th>Severity</th><th>Actions</th></tr></thead><tbody><tr><td>1</td><td>Rule</td><td>Test</td><td>High</td><td>View</td></tr></tbody></table></div></div>
}

describe('TableColumnResizeManager', () => {
  it('adds a resize handle to every resizable column boundary', () => {
    const view = render(<TableFixture />)
    expect(view.container.querySelectorAll('.table-column-resizer')).toHaveLength(2)
    expect(view.container.querySelector('table')?.classList.contains('column-resizable')).toBe(true)
  })

  it('supports keyboard column resizing', () => {
    const view = render(<TableFixture />)
    const handle = view.container.querySelector<HTMLElement>('.table-column-resizer')
    handle?.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
    expect(view.container.querySelector('col')?.style.width).toBe('136px')
  })

  it('lets every rule column resize by dragging and resets widths after remount', () => {
    const first = render(<RuleTableFixture />)
    const handles = first.container.querySelectorAll<HTMLElement>('.table-column-resizer')
    expect(handles).toHaveLength(5)
    const lastColumn = first.container.querySelectorAll<HTMLTableColElement>('col')[4]
    expect(lastColumn.style.width).toBe('215px')
    fireEvent.pointerDown(handles[4], { clientX: 100 })
    fireEvent.pointerMove(document, { clientX: 140 })
    fireEvent.pointerUp(document)
    expect(lastColumn.style.width).toBe('255px')
    first.unmount()
    const second = render(<RuleTableFixture />)
    expect(second.container.querySelectorAll<HTMLTableColElement>('col')[4].style.width).toBe('215px')
  })
})
