// @vitest-environment jsdom

import '@testing-library/jest-dom/vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { CheckboxFilter, ErrorBanner } from './components'

afterEach(cleanup)

describe('ErrorBanner', () => {
  it('shows an error in a dismissible modal dialog', () => {
    render(<ErrorBanner message="Failed to fetch" />)

    expect(screen.getByRole('alertdialog')).toHaveTextContent('Failed to fetch')
    fireEvent.click(screen.getByRole('button', { name: 'OK' }))
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  })

  it('shows the dialog again when the message changes', () => {
    const view = render(<ErrorBanner message="First error" />)
    fireEvent.click(screen.getByRole('button', { name: 'OK' }))

    view.rerender(<ErrorBanner message="Second error" />)
    expect(screen.getByRole('alertdialog')).toHaveTextContent('Second error')
  })
})

describe('CheckboxFilter', () => {
  it('adds preset values to the current selection', () => {
    const onChange = vi.fn()
    render(<CheckboxFilter label="Filter by type" options={['calls', 'method_dispatch_to', 'arg_of']} selected={['calls']} presets={[{ label: 'Control flow', values: ['calls', 'method_dispatch_to'] }]} onChange={onChange} />)

    fireEvent.click(screen.getByRole('button', { name: 'Control flow' }))
    expect(onChange).toHaveBeenCalledWith(['calls', 'method_dispatch_to'])
  })

  it('keeps an empty preset clickable', () => {
    const onChange = vi.fn()
    render(<CheckboxFilter label="Filter by type" options={['calls']} selected={[]} presets={[{ label: 'Data flow', values: [] }]} onChange={onChange} />)

    const preset = screen.getByRole('button', { name: 'Data flow' })
    expect(preset).not.toBeDisabled()
    fireEvent.click(preset)
    expect(onChange).toHaveBeenCalledWith([])
  })

  it('restores the configured default values', () => {
    const onChange = vi.fn()
    render(<CheckboxFilter label="Filter by type" options={['calls', 'method_dispatch_to']} selected={[]} defaultValues={['calls']} onChange={onChange} />)

    fireEvent.click(screen.getByRole('button', { name: 'Default' }))
    expect(onChange).toHaveBeenCalledWith(['calls'])
  })

  it('closes when clicking outside the filter', () => {
    render(<CheckboxFilter label="Filter by type" options={['calls']} selected={[]} onChange={vi.fn()} />)
    const filter = screen.getByRole('group') as HTMLDetailsElement

    fireEvent.click(filter.querySelector('summary') as HTMLElement)
    expect(filter.open).toBe(true)
    fireEvent.click(document.body)
    expect(filter.open).toBe(false)
  })
})
