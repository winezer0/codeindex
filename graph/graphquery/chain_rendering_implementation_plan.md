# Vulnerability chain expansion and source rendering plan

## Goal

Keep graph traversal results lossless while allowing callers to obtain:

1. raw source/sink candidates, node IDs, edges, confidence, and truncation diagnostics;
2. hydrated function, method, route, and unresolved-node metadata;
3. human-readable and machine-readable chains with optional source snippets.

## Layered design

```text
QueryEngine
    |
    v
RawVulnerabilityResult
    | paths + SeedCandidate evidence + diagnostics
    v
PathHydrator(graph_store.ContextQueryReader, SourceProvider)
    | NodeSnapshot + ChainHop + unresolved ToNode metadata
    v
VulnerabilityChain
    |
    +--> graphquery/chainrender
             |
             +--> RenderText / RenderMarkdown / RenderJSON
```

The graph reader remains a read-only graph abstraction. Source files are read by a separate `SourceProvider`; source
text is never persisted in graph nodes or edges.

## Raw result contract

`RawVulnerabilityResult` embeds the existing `QueryResult` and adds `Sources` and `Targets`. Callers construct it
explicitly when seed evidence is available; ordinary ID-based queries use `RawVulnerabilityResult{QueryResult: result}`.

The `Nodes` map contains the original `*basetypes.Node` values for every path and endpoint node when the result was
produced by a seed query or by `RawContext`. This makes the raw result self-contained for later hydration;
`PathHydrator` prefers these captured nodes before consulting its current reader.

The raw layer remains suitable for database/API transport because it preserves:

- original `Path.Nodes` IDs;
- original `Path.Edges` and provenance fields;
- endpoint candidate score, reason, ambiguity, and evidence;
- `Visited` and `Truncated` diagnostics.

Typical usage is:

```go
seedResult, err := engine.QueryBetweenSeeds(ctx, sources, sinks, policy)
if err != nil {
    return err
}
raw := RawVulnerabilityResult{
    QueryResult: seedResult.QueryResult,
    Sources: seedResult.Sources,
    Targets: seedResult.Targets,
    Nodes: seedResult.Nodes,
}
chains, err := NewPathHydrator(reader, sourceProvider).HydrateResult(ctx, raw)
if err != nil {
    return err
}
markdown, err := chainrender.RenderChains(chains, chainrender.RenderMarkdown)
if err != nil {
    return err
}
_ = markdown
```

`raw` can be returned directly to an API, while `chains` and `markdown` are derived views of the same result.

## Hydrated chain contract

`PathHydrator` resolves each path ID through `graph_store.ContextQueryReader.GetNodeContext`. Resolved nodes become
immutable `NodeSnapshot` values containing package, type, language, file, source position, and method information.
Missing nodes are parsed through `basetypes.ParseUnifiedNodeID`; canonical `UNRS` targets remain visible with
`Resolved=false` instead of being discarded.

Each `ChainHop` keeps the original edge and adds:

- hydrated `From` and `To` snapshots;
- an optional call-site snippet from `Edge.SourceFile` and `Edge.Line`.

Node definition snippets use `Node.FilePath` and `Node.StartLine/EndLine`. Source errors are represented inside
`SourceSnippet` and do not discard an otherwise valid graph chain; cancellation and deadline errors are returned to the
caller.

## Source provider contract

```go
type SourceProvider interface {
    ReadSpan(context.Context, SourceFile, SourceSpan) (SourceSnippet, error)
}
```

`graphquery/source.FileSourceProvider` is rooted at one existing directory. It rejects paths outside the root, checks symlink escape where
the target exists, limits context lines and total returned lines, and reports unavailable files in the snippet object.

## Rendering contract

- `RenderText`: compact chain with edge locations and numbered source lines.
- `RenderMarkdown`: endpoint summary, hop list, and `~~~text` source blocks.
- `RenderJSON`: complete hydrated chain including raw path, snapshots, provenance, confidence, and snippets.

The `graphquery/chainrender` package owns pure rendering and does not access the graph or filesystem. The caller can therefore choose raw JSON, metadata-only
text, or source-rich Markdown after the same hydration step.

## Safety and compatibility decisions

- No changes to `graph_store.ContextQueryReader` or graph schema.
- No mutation of unresolved edges during hydration.
- Missing source files are visible as `available=false` with an error message; they do not hide the vulnerability path.
- Source paths are constrained to the configured root to prevent path traversal and ordinary symlink escape.
- `HydrateOptions` can disable definition or call-site loading for metadata-only responses.

## Test coverage

Tests cover resolved function metadata, edge call-site locations, definition snippets, canonical unresolved nodes, seed
candidate evidence, source-root traversal rejection, context/line limits, missing files, cancellation,
text/Markdown/JSON rendering, and metadata-only rendering.
