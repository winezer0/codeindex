import { describe, expect, it } from 'vitest'

import {
  EdgeOrigins,
  ResolutionStates,
  edgeOriginValues,
  isEdgeOrigin,
  isResolutionState,
  resolutionStateValues,
} from './graph_contract'

describe('graph query contract', () => {
  it('publishes the complete state contract', () => {
    expect(resolutionStateValues).toEqual([
      ResolutionStates.Resolved,
      ResolutionStates.Candidate,
      ResolutionStates.Unresolved,
    ])
    expect(isResolutionState(ResolutionStates.Resolved)).toBe(true)
    expect(isResolutionState('unsupported')).toBe(false)
  })

  it('publishes and validates every evidence origin', () => {
    expect(edgeOriginValues).toEqual([
      EdgeOrigins.LSPResolved,
      EdgeOrigins.LSPDispatch,
      EdgeOrigins.ASTResolved,
      EdgeOrigins.ASTInferred,
      EdgeOrigins.TextMatched,
      EdgeOrigins.ASTInferredFallback,
      EdgeOrigins.Speculative,
      EdgeOrigins.Unknown,
    ])
    expect(edgeOriginValues.every(isEdgeOrigin)).toBe(true)
    expect(isEdgeOrigin('unsupported')).toBe(false)
  })
})
