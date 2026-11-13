// @vitest-environment jsdom

import { beforeEach, describe, expect, it } from 'vitest'

import { storedFlowBoolean, storedFlowDepth, storedFlowNodeKinds, storeFlowBoolean, storeFlowDepth, storeFlowNodeKinds } from './flow_preferences'

describe('flow preferences', () => {
  beforeEach(() => window.localStorage.clear())

  it('persists capped depth and node-kind preferences', () => {
    storeFlowDepth(999)
    storeFlowNodeKinds(['function', 'method', 'function'])
    expect(storedFlowDepth()).toBe(500)
    expect(storedFlowNodeKinds()).toEqual(['function', 'method'])
  })

  it('persists boolean display preferences', () => {
    expect(storedFlowBoolean('security-only', false)).toBe(false)
    storeFlowBoolean('security-only', true)
    expect(storedFlowBoolean('security-only', false)).toBe(true)
  })

  it('falls back safely when stored data is invalid', () => {
    window.localStorage.setItem('codeindexui.flow.node-kinds', '{')
    expect(storedFlowNodeKinds()).toEqual([])
  })
})
