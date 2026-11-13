export const ResolutionStates = {
  Resolved: "resolved",
  Candidate: "potential",
  Unresolved: "unresolved",
} as const;

export { DiagnosticNatures } from './rules/graph_contract'

export const FlowProfiles = {
  Call: 'call',
  Taint: 'taint',
} as const;

export type FlowProfile = (typeof FlowProfiles)[keyof typeof FlowProfiles];

export type ResolutionState =
  (typeof ResolutionStates)[keyof typeof ResolutionStates];

export const EdgeOrigins = {
  LSPResolved: "lsp_resolved",
  LSPDispatch: "lsp_dispatch",
  ASTResolved: "ast_resolved",
  ASTInferred: "ast_inferred",
  TextMatched: "text_matched",
  ASTInferredFallback: "ast_inferred_fallback",
  Speculative: "speculative",
  Unknown: "unknown",
} as const;

export type EdgeOrigin = (typeof EdgeOrigins)[keyof typeof EdgeOrigins];

export const PathClassifications = {
  Verified: "verified",
  Candidate: "candidate",
  ExecutionOnly: "execution_only",
} as const;

export type PathClassification =
  (typeof PathClassifications)[keyof typeof PathClassifications];


export const resolutionStateValues = Object.values(ResolutionStates);
export const edgeOriginValues = Object.values(EdgeOrigins);

export function isResolutionState(value: string): value is ResolutionState {
  return resolutionStateValues.some((state) => state === value);
}

export function isEdgeOrigin(value: string): value is EdgeOrigin {
  return edgeOriginValues.some((origin) => origin === value);
}
