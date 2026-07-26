# MCP Query Contract

> Contract version: `codeindex-query-v1`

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

- `origin` describes how the edge was resolved.
- `tier` is derived confidence classification, not vulnerability severity.
- `via` describes an intermediate binding or resolution mechanism when available.
- Edge and node kinds use parser `basetypes` values; consumers must not invent aliases.

## Bounded Queries

Non-positive budget parameters use server defaults. Bounded traversal results return:

| Field | Meaning |
|---|---|
| `scanned_nodes` | Distinct traversal nodes observed by the query. |
| `scanned_edges` | Adjacency records inspected, including records rejected by filters. |
| `truncated` | Whether additional evidence may exist beyond a configured bound. |
| `truncation_reason` | `limit`, `max_depth`, or `scan_budget`. |

Truncation is not an empty-result conclusion. Consumers must propagate it as incomplete
evidence. When several bounds are encountered, `scan_budget` takes precedence over
`limit`, and `limit` takes precedence over `max_depth`.

## Data-flow Query

`find_dataflow_paths` accepts explicit `source_ids` and `target_ids`, plus optional
`max_depth`, `limit`, `scan_budget`, and `min_tier`. It returns paths only; it does not
classify sources, sinks, sanitizers, findings, or vulnerabilities.

```json
{
  "source_ids": ["node-id-from-search"],
  "target_ids": ["node-id-from-search"],
  "max_depth": 8,
  "limit": 20,
  "scan_budget": 5000,
  "min_tier": "heuristic"
}
```

Consumers should first match rule semantics in mgsast, resolve candidate nodes through
codeindex search/context tools, and then submit exact IDs. Path confidence and resolver
evidence remain audit inputs; they are not confirmed security conclusions.

## Stability

Within `codeindex-query-v1`, field meanings, truncation reasons, path ordering, and
basetypes values are stable. Optional fields may be absent when evidence is unavailable.
Adding a new optional tool does not change this contract version.
