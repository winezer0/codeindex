// @vitest-environment jsdom

import '@testing-library/jest-dom/vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import { ResizableDetailLayout } from './resizable_detail_layout'

afterEach(() => {
  cleanup()
  localStorage.clear()
})

describe('ResizableDetailLayout', () => {
  it('collapses and restores its state from local storage', () => {
    const first = render(<ResizableDetailLayout className="graph-info-layout" main="main" detail="detail" />)
    fireEvent.click(screen.getByRole('button', { name: /Collapse detail panel|收起辅助面板/ }))

    expect(first.container.firstChild).toHaveClass('detail-panel-collapsed')
    expect(localStorage.getItem('codeindexui.codegraph.detail-panel')).toContain('"collapsed":true')

    first.unmount()
    const second = render(<ResizableDetailLayout className="graph-info-layout" main="main" detail="detail" />)
    expect(second.container.firstChild).toHaveClass('detail-panel-collapsed')
    expect(screen.getByRole('button', { name: /Expand detail panel|展开辅助面板/ })).toBeInTheDocument()
  })

  it('supports keyboard resizing and persists the width', () => {
    const view = render(<ResizableDetailLayout className="graph-info-layout" main="main" detail="detail" />)
    fireEvent.keyDown(screen.getByRole('separator'), { key: 'ArrowLeft' })

    expect(view.container.firstChild).toHaveStyle('--detail-panel-width: 350px')
    expect(localStorage.getItem('codeindexui.codegraph.detail-panel')).toContain('"width":350')
  })

  it('uses an overlay by default and supports pinning the detail panel', () => {
    const view = render(<ResizableDetailLayout className="graph-info-layout" main="main" detail="detail" />)
    expect(view.container.firstChild).not.toHaveClass('detail-panel-pinned')
    fireEvent.click(screen.getByRole('button', { name: /Pin detail panel|固定详情栏/ }))
    expect(view.container.firstChild).toHaveClass('detail-panel-pinned')
    expect(localStorage.getItem('codeindexui.codegraph.detail-panel')).toContain('"pinned":true')
    expect(screen.getByRole('button', { name: /Unpin detail panel|取消固定详情栏/ })).toBeInTheDocument()
  })

  it('keeps the expand control reachable when a pinned panel is collapsed', () => {
    const view = render(<ResizableDetailLayout className="graph-info-layout" main="main" detail="detail" />)
    fireEvent.click(screen.getByRole('button', { name: /Pin detail panel|固定详情栏/ }))
    fireEvent.click(screen.getByRole('button', { name: /Collapse detail panel|收起辅助面板/ }))

    expect(view.container.firstChild).toHaveClass('detail-panel-pinned', 'detail-panel-collapsed')
    expect(screen.getByRole('button', { name: /Expand detail panel|展开辅助面板/ })).toBeInTheDocument()
    expect(localStorage.getItem('codeindexui.codegraph.detail-panel')).toContain('"collapsed":true')
  })

  it('keeps a rule panel pinned by default without changing the graph panel setting', () => {
    const view = render(<ResizableDetailLayout className="graph-info-layout" storageKey="codeindexui.rules.detail-panel" defaultPinned main="rules" detail="rule detail" />)
    expect(view.container.firstChild).toHaveClass('detail-panel-pinned')
    expect(localStorage.getItem('codeindexui.rules.detail-panel')).toContain('"pinned":true')
    expect(localStorage.getItem('codeindexui.codegraph.detail-panel')).toBeNull()
  })
})
