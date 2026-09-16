# MCP Query Contract

> Contract version: `codeindex-query-v3`

This contract defines the rule-neutral evidence returned by codeindex. Audit rules,
source/sink/sanitizer semantics, findings, and SARIF remain mgsast concerns.

## Version and identity

Consumers must read `query_contract_version` from `codeindex_status` and reject an
unknown major version. Node `id` is the only traversal identity; consumers must pass it
back unchanged and must not construct IDs by concatenating strings.

Import facts and resolver evidence may expose candidates, but a missing target never
creates a synthetic self path.

## Edge evidence

Each returned edge contains `from`, `to`, `kind`, and optional source location and
resolver evidence.

- `origin` is the evidence source; `confidence` is derived from
  `parser/basetypes.OriginScore(origin)` and is for ordering/display.
- `resolution_state` uses `resolved`, `potential`, or `unresolved`.
- `vias` is an optional list of intermediate binding or resolution mechanisms.
- `candidate_node_ids` contains explicit candidate targets and never the unresolved
  endpoint itself.
- Edge and node kinds use parser `basetypes` values; consumers must not invent aliases.

## Bounded queries

Non-positive budget parameters use server defaults. Bounded results expose:

| Field | Meaning |
|---|---|
| `scanned_nodes` | Distinct traversal nodes observed. |
| `scanned_edges` | Adjacency records inspected, including filtered records. |
| `truncated` | More evidence may exist beyond a configured bound. |
| `truncation_reason` | `limit`, `max_depth`, or `scan_budget`. |

## Call paths

`TraceCallPath` accepts `source`, `target`, optional scope/package/language filters,
`edge_kinds`, `confidence`, `include_potential_candidates`,
`include_dynamic_candidates`, `include_evidence_edges`, `max_depth`, `limit`,
`scan_budget`, and `max_candidate_branches`.

The query-time method-dispatch projection is always considered; there is no
`include_method_dispatch` request field. References and matches may be returned as
explanatory evidence, but only allowed call or projected-dispatch edges become path
hops.

The result contains ordered `paths`, bounded `potential_paths`, `gaps`, scan counters,
`truncated`, `lower_bound`, and `truncation_reason`. A potential path is evidence that
depends on unresolved or candidate branches and must not be reported as a confirmed
path.

Gaps such as `source_not_found`, `filtered_edge`, `dynamic_dispatch_boundary`,
`external_boundary`, `max_depth`, `scan_budget`, `result_limit`, and
`no_path_within_bounds` describe incomplete evidence. A gap is not proof of
unreachability or safety. `lower_bound` is null when no path length is established.
Truncation remains incomplete evidence even when `paths` is empty.

## Data flow

`find_dataflow_paths` accepts explicit `source_ids` and `target_ids`, plus bounded
depth, result, scan, and confidence filters. It returns paths and evidence only; it
does not classify vulnerabilities or findings.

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

Consumers should resolve candidate nodes through codeindex search/context tools before
submitting exact IDs. Resolver evidence and path confidence are audit inputs, not
security conclusions.

## Stability

Within `codeindex-query-v3`, field meanings, resolution states, truncation reasons,
path ordering, and basetypes values are stable. Optional fields may be absent when
evidence is unavailable. Adding an optional tool does not change this contract version.
