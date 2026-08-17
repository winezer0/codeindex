# Seed-based fuzzy query implementation plan

## Goal

Allow source/sink queries to accept an exact node ID, qualified name, or an incomplete call expression such as `db.QueryContext`, while avoiding a global name-only match against unrelated project code.

## Final architecture

```text
SeedQuery
    |
    v
SeedResolver
    |  exact symbol, caller context, import binding, receiver/type evidence
    v
SeedCandidate[]
    |
    v
GraphView + query-time route/dispatch projections
    |
    v
QueryEngine
    |
    v
QueryResult / SeedQueryResult
```

`graph_store.ContextQueryReader` is the graph query read boundary. Import data is consumed through the optional `graph_store.ContextImportBindingReader` capability.

## Seed resolution order

1. Explicit node ID.
2. Exact qualified name.
3. Exact method/function name with package/type constraints.
4. Caller-context resolution for unresolved call edges.
5. File-scoped import binding and receiver/package evidence.
6. Same-project name fallback.

Global short-name matching is only a low-confidence fallback and is disabled unless the query explicitly enables fuzzy matching.

## Caller-context rules

For a call such as `db.QueryContext`, the resolver first examines the caller node and its outgoing `EdgeCalls` edges. The caller file is used to load import bindings:

```text
caller.FilePath + RepoPrefix + ProjectID
    -> ListImportBindings
    -> import alias/path evidence
```

An import binding alone does not prove the receiver type. A `goanalysis`/resolver-confirmed target or an explicit receiver/type match receives high confidence. An import-only method candidate remains ambiguous and is not promoted to a high-confidence sink.

For `local.QueryContext`, a local/project type is preferred. The standard-library `database/sql.DB.QueryContext` candidate is rejected unless the file context provides compatible import/type evidence or the query explicitly requests that canonical target.

## Candidate and confidence model

Every candidate contains the matched node, score, reason, and ambiguity state. Recommended score order:

```text
exact node / exact QualName             1.00
semantic or resolver-confirmed target   1.00
receiver type + package + method        0.95
import path + type + method             0.90
same project type + method              0.70
name-only fallback                      0.35
```

The caller may reject candidates below a policy threshold. A path's effective confidence is the minimum of its edge confidence and its source/sink candidate scores.

## Exact location constraints

`SeedQuery` keeps `FilePath` and `Line` as context fields because they are used to load imports and infer receiver declarations. Strict location matching uses separate optional fields:

```go
ExactFilePath string
ExactLine     int
ExactEndLine  int
ExactSymbol   string
```

When `ContextNodeID` is set, exact file and line fields match the caller's `EdgeCalls` source location. Without a caller context, they match the candidate node definition. Empty exact fields do not constrain matching. This supports precise source and sink queries through the same resolver without introducing a sink-specific query type.

## Query integration

The implementation exposes three entry points:

```go
QueryForwardSeeds(ctx, sources, policy) (SeedQueryResult, error)
QueryReverseSeeds(ctx, sinks, policy) (SeedQueryResult, error)
QueryBetweenSeeds(ctx, sources, sinks, policy) (SeedQueryResult, error)
```

They resolve seeds first, then execute the existing graph traversal. `ReturnBestPairs`, `ReturnShortestPair`, and `ReturnTopPaths` apply after candidate pairs are formed. `SeedQueryResult` returns both the ranked candidates and the graph paths, so callers can display why a fuzzy endpoint was selected.

Each endpoint pair is isolated during traversal. A shared graph node must not cause one source to suppress another source's path.

Forward and reverse traversal now use a per-root visited set. This preserves paths from multiple sources to a shared endpoint and paths from multiple predecessors to a shared sink. Bidirectional traversal already isolates each source/target pair.

## Safety and budgets

- Keep `MaxDepth`, `MaxFanout`, `MaxStates`, and `MaxPaths` limits.
- Never mutate persisted graph edges during seed resolution.
- Keep `EdgeOverrides`/dispatch relations query-time only.
- Return ambiguity and truncation information to callers.

## Required tests

- Exact `database/sql.DB.QueryContext` resolution.
- `sql.DB.QueryContext` resolved through an import alias.
- `db.QueryContext` resolved only when caller context supports the SQL package.
- `local.QueryContext` does not resolve to the SQL standard-library method.
- Unresolved `UNRS::QueryContext` call edge uses caller file/import context.
- Multiple source/sink endpoint pairs remain independent.
- All three return modes work through seed query entry points.
- SQLite and in-memory readers expose equivalent import-binding behavior.

## Implementation status

Completed in `graph/graphquery`:

- `SeedResolver` is independent of parser and semantic packages; it consumes only the context graph read ports and the optional `ContextImportBindingReader` capability.
- Canonical `UNRS` targets are parsed with `basetypes.ParseUnifiedNodeID`, so unresolved call edges do not depend on legacy string splitting.
- High-confidence resolved call edges are trusted as semantic evidence. Import aliases, typed receivers, factory-return evidence, and same-project fallback remain separately scored.
- `local.QueryContext` cannot select `database/sql.DB.QueryContext` without compatible import, receiver, or resolved-call evidence.
- `QueryForwardSeeds`, `QueryReverseSeeds`, and `QueryBetweenSeeds` are implemented, including endpoint confidence on returned paths.
- Forward/reverse root isolation prevents a shared intermediate node from suppressing another source or predecessor path.
- In-memory and SQLite import-binding tests, exact/alias/typed/local/UNRS resolution tests, cancellation tests, endpoint-pair tests, and all return-mode tests are included.

The resolver does not mutate unresolved edges or persist derived edges. It only supplies concrete seed node IDs to the query engine; route and dispatch relations continue to be query-time projections.

## Deliberate boundaries

- Fuzzy matching is opt-in through `Policy.AllowFuzzySeeds` or `SeedResolvePolicy.AllowFuzzy`.
- A missing caller context limits `db.QueryContext` to explicit package/type information; the resolver does not guess from a global method-name index at high confidence.
- Package-name fallback is lower confidence than an exact import-path match and remains subject to language/repository/project scope.
- `SeedQuery.Exact*` fields add strict call-site or definition filtering after semantic candidate resolution; legacy `FilePath`/`Line` context behavior remains unchanged.
- Candidate and traversal budgets remain mandatory: `MaxSeedCandidates`, `MaxDepth`, `MaxFanout`, `MaxStates`, and `MaxPaths` bound work on incomplete graphs.
