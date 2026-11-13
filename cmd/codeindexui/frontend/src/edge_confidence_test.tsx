// @vitest-environment jsdom

import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import { EdgeConfidence, confidenceBand, confidenceClass, edgeConfidenceLabel, formatConfidence } from './edge_confidence'

afterEach(cleanup)

describe('edge confidence formatting', () => {
  it('maps confidence to stable visual bands', () => {
    expect(confidenceBand(0.9)).toBe('high')
    expect(confidenceBand(0.85)).toBe('high')
    expect(confidenceBand(0.7)).toBe('medium')
    expect(confidenceBand(0.6)).toBe('medium')
    expect(confidenceBand(0.2)).toBe('low')
    expect(confidenceBand(undefined)).toBe('unknown')
    expect(confidenceClass(0)).toBe('confidence-unknown')
  })

  it('uses one percentage format for graph and detail views', () => {
    expect(formatConfidence(0.876, 'unknown')).toBe('88%')
    expect(edgeConfidenceLabel({ confidence: 0.7 }, 'Calls', 'unknown')).toBe('Calls · 70%')
		render(<EdgeConfidence confidence={0.4} state="potential" />)
		expect(screen.getByText('40%').getAttribute('data-state')).toBe('potential')
  })

  it('does not represent missing or invalid confidence as zero', () => {
    expect(formatConfidence(undefined, 'unknown')).toBe('unknown')
    expect(formatConfidence(0, 'unknown')).toBe('unknown')
    expect(formatConfidence(Number.NaN, 'unknown')).toBe('unknown')
  })
})
