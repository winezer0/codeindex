// @vitest-environment jsdom

import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import { I18nProvider, storageKey, translate, type Locale } from './i18n'
import { NodeEnumBadge, declarationOriginMessageKeys, formatLocalizedEnum, moduleClassMessageKeys, resolutionStateMessageKeys } from './node_classification'

afterEach(() => { cleanup(); localStorage.removeItem(storageKey) })

describe('module classification display', () => {
  it.each<Locale>(['en-US', 'zh-CN'])('restores omitted module zero in %s', (locale) => {
    localStorage.setItem(storageKey, locale)
    const expected = translate(locale, 'moduleClassUnknown')
    const { rerender } = render(<I18nProvider><NodeEnumBadge keys={moduleClassMessageKeys} /></I18nProvider>)
    expect(screen.getByText(expected).textContent).toBe(expected)
    rerender(<I18nProvider><NodeEnumBadge value={0} keys={moduleClassMessageKeys} /></I18nProvider>)
    expect(screen.getByText(expected).textContent).toBe(expected)
    expect(screen.getByText(expected).className.trim()).toBe('badge')
    expect(formatLocalizedEnum(undefined, moduleClassMessageKeys, (key) => translate(locale, key))).toBe(`0 (${expected})`)
  })

  it('preserves unrelated empty fields and unrecognized values', () => {
    const t = (key: Parameters<typeof translate>[1]) => translate('en-US', key)
    expect(formatLocalizedEnum(undefined, resolutionStateMessageKeys, t)).toBeUndefined()
    expect(formatLocalizedEnum(undefined, declarationOriginMessageKeys, t)).toBeUndefined()
    expect(formatLocalizedEnum(99, moduleClassMessageKeys, t)).toBe(99)
    expect(formatLocalizedEnum('', moduleClassMessageKeys, t)).toBe('')
    expect(formatLocalizedEnum('custom', moduleClassMessageKeys, t)).toBe('custom')
    render(<NodeEnumBadge keys={resolutionStateMessageKeys} />)
    expect(screen.getByText('Empty').textContent).toBe('Empty')
  })

  it('preserves explicit classifications and their badge tone', () => {
    render(<NodeEnumBadge value={5} keys={moduleClassMessageKeys} />)
    expect(screen.getByText('Third-party dependency').className).toBe('badge medium')
  })
})
