// @vitest-environment jsdom

import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, beforeEach } from 'vitest'

import { I18nProvider, useI18n } from './index'

function Probe() {
  const { locale, setLocale, t } = useI18n()
  return <div><span>{locale}</span><strong>{t('projectOverview')}</strong><button onClick={() => setLocale('en-US')}>switch</button></div>
}

describe('I18nProvider', () => {
  beforeEach(() => window.localStorage.clear())

  it('switches locale and persists the selection', () => {
    render(<I18nProvider><Probe /></I18nProvider>)
    fireEvent.click(screen.getByRole('button', { name: 'switch' }))
    expect(screen.getByText('en-US')).toBeTruthy()
    expect(screen.getByText('Project Overview')).toBeTruthy()
    expect(window.localStorage.getItem('codeindexui.locale')).toBe('en-US')
  })
})
