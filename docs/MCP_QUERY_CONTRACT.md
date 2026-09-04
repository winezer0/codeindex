# MCP Query Contract

> Contract version: `codeindex-query-v2`

This contract defines the rule-neutral evidence returned by codeindex. Audit rules,
source/sink/sanitizer semantics, vulnerability categories, findings, and SARIF belong
to mgsast and are not part of this contract.

## Version Discovery

Consumers must read `query_contract_version` from `codeindex_status` before issuing
queries. A consumer must reject an unknown major contract instead of guessing field
semantics.

## Node Identity

- Node `id` is the only traversal identity and must be passed back unchanged.
- `name`, `qual_name`, and `file_path` are display or matching evidence, not identity.
- Consumers must not construct node IDs by concatenating strings.
- Missing source or target IDs produce no path; they never produce a synthetic self path.

## Edge Evidence

Every returned path is ordered. Each edge records `from`, `to`, `kind`, and optional
location and resolver evidence. Consumers must preserve distinct paths when node IDs are
equal but edge evidence differs.

- `origin` describes the evidence source used to resolve the edge.
- `confidence` is `OriginScore(origin)` and is available only for display and ordering.
- `state` describes target shape: `resolved`, `candidate`, or `unresolved`.
- `via` describes an intermediate binding or resolution mechanism when available.
- Edge and node kinds use parser `basetypes` values; consumers must not invent aliases.

## Bounded Queries

Non-positive budget parameters use server defaults. Bounded traversal results return:

| Field           | Meaning                                                             |
|-----------------|---------------------------------------------------------------------|
| `scanned_nodes` | Distinct traversal nodes observed by the query.                     |
| `scanned_edges` | Adjacency records inspected, including records rejected by filters. |
| `truncated`     | Whether additional evidence may exist beyond a configured bound.    |

## Call-path gaps

`TraceCallPath` returns `gaps` whenever traversal evidence is incomplete or an
adjacent relation is intentionally filtered. A gap is not proof of
unreachability or safety. Each gap may include the boundary nodes, edge kind,
provenance (`origin`, `confidence`, `state`, `via`), dispatch reason, candidate node IDs,
related evidence edges, and a `truncated` marker.

Call-path requests may restrict `edge_kinds`, select `confidence.states` and
`confidence.origins`, and request `include_evidence_edges`.
Unknown state or Origin selectors produce diagnostics instead of being silently
ignored. Call paths always include the query-time method dispatch projection; it is not
an external request option.
Only allowed call or projected dispatch edges become path hops; references and
matches remain explanatory evidence.

The primary gap codes are `source_not_found`, `target_not_found`,
`source_no_out_edges`, `target_no_in_edges`, `filtered_edge`,
`dynamic_dispatch_boundary`, `low_confidence_filtered`, `external_boundary`,
`max_depth`, `scan_budget`, `result_limit`, and `no_path_within_bounds`.

`lower_bound` is the shortest path length found so far. It is `null` when no
path length has been established. A truncated result must be treated as
incomplete evidence even when `paths` is empty. For a scan-budget gap, the
value is the sum of the currently known forward and reverse frontier depths.
| `truncation_reason` | `limit`, `max_depth`, or `scan_budget`. |

Truncation is not an empty-result conclusion. Consumers must propagate it as incomplete
evidence. When several bounds are encountered, `scan_budget` takes precedence over
`limit`, and `limit` takes precedence over `max_depth`.

## Data-flow Query

`find_dataflow_paths` accepts explicit `source_ids` and `target_ids`, plus optional
`max_depth`, `limit`, `scan_budget`, and `confidence`. It returns paths only; it does not
classify sources, sinks, sanitizers, findings, or vulnerabilities.

```json
{
  "source_ids": ["node-id-from-search"],
  "target_ids": ["node-id-from-search"],
  "max_depth": 8,
  "limit": 20,
  "scan_budget": 5000,
  "confidence": {
    "states": ["resolved"],
    "origins": ["lsp_resolved", "ast_resolved"]
  }
}
```

Consumers should first match rule semantics in mgsast, resolve candidate nodes through
codeindex search/context tools, and then submit exact IDs. Path confidence and resolver
evidence remain audit inputs; they are not confirmed security conclusions.

## Stability

Within `codeindex-query-v2`, field meanings, truncation reasons, path ordering, and
basetypes values are stable. Optional fields may be absent when evidence is unavailable.
Adding a new optional tool does not change this contract version.
