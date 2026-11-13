export const ResolutionStates = {
  Resolved: "resolved",
  Candidate: "potential",
  Unresolved: "unresolved",
} as const;

export const DiagnosticNatures = {
  Filtered: 'normal_filter',
  Missing: 'evidence_missing',
  Budget: 'budget_truncated',
} as const;

export const FlowPairStates = {
  NoPath: 'no_path',
  Failed: 'failed',
} as const;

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

export const PathClassifications = {
  Verified: "verified",
  Candidate: "candidate",
  ExecutionOnly: "execution_only",
} as const;

export type PathClassification =
  (typeof PathClassifications)[keyof typeof PathClassifications];
