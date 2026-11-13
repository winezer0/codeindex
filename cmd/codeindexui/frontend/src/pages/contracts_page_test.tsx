// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { loadContractRelations } from '../api'
import type { ContractRelations } from '../features/graph/types'
import { I18nProvider, messages } from '../i18n'
import { ContractsPage } from './contracts_page'

vi.mock('../api', () => ({ loadContractRelations: vi.fn() }))

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

const data: ContractRelations = {
  relations: Array.from({ length: 101 }, (_, index) => ({
    edge: { from: `from-${index}`, to: `to-${index}`, kind: 'provides', file_path: `routes/${index}.go` },
  })),
}

describe('ContractsPage pagination', () => {
  it('pages filtered contract relations without changing aggregate rows', async () => {
    vi.mocked(loadContractRelations).mockResolvedValue(data)
    render(<I18nProvider><ContractsPage ready packageFilter="" /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('from-0')).toBeTruthy())
    expect(screen.getByText('1 / 5')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: messages['zh-CN'].nextPage }))

    expect(screen.queryByText('from-0')).toBeNull()
    expect(screen.getByText('from-25')).toBeTruthy()
    expect(screen.getByText('2 / 5')).toBeTruthy()
  })
})
