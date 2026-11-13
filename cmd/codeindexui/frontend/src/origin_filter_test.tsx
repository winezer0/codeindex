// @vitest-environment jsdom

import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { EdgeOrigins, edgeOriginValues } from './graph_contract'
import { OriginFilter } from './origin_filter'

describe('OriginFilter', () => {
  it('renders the complete contract and emits selected origins', () => {
    const onChange = vi.fn()
    render(<OriginFilter label="Allowed origins" value={[]} onChange={onChange} />)
    const filter = screen.getByRole('group')
    expect(filter.textContent).toContain('Allowed origins')
    fireEvent.click(filter)
    expect(screen.getAllByRole('checkbox')).toHaveLength(edgeOriginValues.length)

    fireEvent.click(screen.getByRole('checkbox', { name: 'AST resolved' }))
    fireEvent.click(screen.getByRole('checkbox', { name: 'AST inferred' }))
    expect(onChange).toHaveBeenNthCalledWith(1, [EdgeOrigins.ASTResolved])
    expect(onChange).toHaveBeenNthCalledWith(2, [EdgeOrigins.ASTInferred])
  })
})
