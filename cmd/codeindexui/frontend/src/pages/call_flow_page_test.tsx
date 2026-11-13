// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { CallFlowPage } from './call_flow_page'

vi.mock('./call_tree_search_panel', () => ({
  CallTreeSearchPanel: ({ title }: { title: string }) => <div>{title}</div>,
}))
vi.mock('./flow_search_page', () => ({
  FlowSearchPage: () => <div>flow search panel</div>,
}))

afterEach(() => {
  cleanup()
  history.replaceState({}, '', '/')
})

describe('Call flow page', () => {
  it('restores the selected caller tab and switches tabs', () => {
    history.replaceState({}, '', '?view=flow&flow_tab=callers')
    render(<CallFlowPage ready />)

    expect(screen.getByRole('tab', { name: 'Caller Query' }).getAttribute('aria-selected')).toBe('true')
    expect(screen.getByRole('tabpanel').textContent).toContain('Caller Query')

    fireEvent.click(screen.getByRole('tab', { name: 'Callee Query' }))

    expect(new URL(location.href).search).toBe('?view=flow&flow_tab=callees')
    expect(screen.getByRole('tab', { name: 'Callee Query' }).getAttribute('aria-selected')).toBe('true')
  })

  it('renders the flow search tab by default', () => {
    render(<CallFlowPage ready />)

    expect(screen.getByRole('tab', { name: 'Flow Search' }).getAttribute('aria-selected')).toBe('true')
    expect(screen.getByText('flow search panel')).toBeTruthy()
  })
})
