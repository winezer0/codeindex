# Indexer Scope Model

> This document is the single design baseline for Node and Edge identity scope. Any change involving `WorkspaceID`, `ProjectID`, `RepoPrefix`, `Node.ID`, `Edge.From`, or `Edge.To` must follow these rules. Do not use string-prefix concatenation or legacy ID compatibility.

## 1. Final Scope Model

```text
WorkspaceID
    -> RepoPrefix
          -> ProjectID
                -> FilePath
                      -> NodeKind + Name + Position
```

| Field | Scope | Meaning | Source |
|---|---|---|---|
| `WorkspaceID` | Workspace | Stable identifier of the complete workspace and cross-repository matching boundary. | `--workspace` or a stable workspace-root slug. |
| `RepoPrefix` | Logical repository namespace | Repository or logical namespace inside a workspace. | Explicit CLI value, git remote, module name, or directory name. |
| `ProjectID` | Physical project | Physical project root inside a repository. A repository can contain multiple projects. | Per-file upward detection from `go.mod`, `package.json`, `composer.json`, `Cargo.toml`, `pyproject.toml`, `pom.xml`, and similar markers. |
| `FilePath` | File | Repository-relative source file path. | Parser input. |
| `NodeKind`, name, position | Symbol | Symbol identity inside a file. | Parser AST extraction. |

`RepoPrefix` and `ProjectID` are different dimensions. A single repository can contain several physical projects.

```text
workspace-a
??? platform-repo                 (RepoPrefix = platform-repo)
    ??? services/order-api        (ProjectID = order-api)
    ??? services/payment-api      (ProjectID = payment-api)
    ??? tools/migrate             (ProjectID = migrate)
```

## 2. Parser and Indexer Boundary

### Parser: local canonical identity

The parser only owns information that can be reliably extracted from source code:

```text
FilePath, NodeKind, Name, QualName, PkgName, TypeName, Method,
StartLine, StartCol, Language, Ecosys, and ArgCount.
```

The parser may emit scope-less canonical IDs, for example:

```text
NODE::[function]::[run]::[src/main.go]::[10]::[1]::[Language:go]
UNRS::[method]::[run]::[]::[-1]::[-1]::[Language:go]
```

The parser must not guess `WorkspaceID`, `ProjectID`, or `RepoPrefix`. It must not manually concatenate `NODE::`, `UNRS::`, or legacy closure suffixes. All Node IDs and Edge.To values must be created through `Node.InitID`, `Node.NodeID`, `ToNode.ToNodeID`, NodeEmitter, or MakeEdge.

### Indexer: final graph identity

The indexer is the only scope injection boundary. After Parser returns an `ExtractionResult` and before `graph.AddBatch`, the indexer must:

1. Determine WorkspaceID, RepoPrefix, and ProjectID.
2. Rebuild every Node.ID.
3. Build an `oldID -> newID` mapping.
4. Rewrite Edge.From and Edge.To.
5. Rewrite auxiliary IDs such as `ConstValues[].NodeID`.
6. Persist the result only after all IDs are canonical and scope-complete.

Do not repair IDs after they enter graph storage.

## 3. Canonical ToNode Rules

`ToNode` must support these scope fields:

```go
WorkspaceID string
ProjectID   string
RepoPrefix  string
```

When scope is available, the canonical ID includes it:

```text
NODE::[function]::[run]::[src/main.go]::[10]::[1]::[WorkspaceID:workspace-a]::[RepoPrefix:platform-repo]::[ProjectID:order-api]
```

A canonical unresolved target uses the same scope:

```text
UNRS::[method]::[run]::[]::[-1]::[-1]::[WorkspaceID:workspace-a]::[RepoPrefix:platform-repo]::[ProjectID:order-api]
```

Every new field must be implemented in all of these locations:

```text
ToNode struct
Node.InitID and Node.NodeID
ToNode encoding
ToNode parsing
Strict canonical validation
Round-trip tests
```

## 4. Identity Scope Injection

Replace the existing string-prefix implementation in `applyRepoPrefix` with a structured identity scope injector.

### Rebuild Node.ID

```go
oldID := node.ID
node.WorkspaceID = scope.WorkspaceID
node.ProjectID = detectProjectID(node.FilePath)
node.RepoPrefix = scope.RepoPrefix
node.InitID()
oldToNew[oldID] = node.ID
```

### Rewrite Edge.From

```go
if newID, ok := oldToNew[edge.From]; ok {
    edge.From = newID
}
```

### Rewrite Edge.To

Use this order:

1. If Edge.To matches `oldID -> newID`, replace it directly.
2. If Edge.To is a canonical resolved ToNode, parse it, inject missing scope, and call `ToNodeID`.
3. If Edge.To is a canonical unresolved ToNode, preserve unresolved fields, inject caller scope, and call `ToNodeID`.
4. Handle external, builtin, and dependency targets according to the external-node policy.
5. Do not concatenate strings for legacy or malformed targets. Normalize once at the indexer boundary or reject the input.

The following patterns are prohibited:

```go
node.ID = prefix + node.ID
edge.To = prefix + edge.To
strings.TrimPrefix(id, "UNRS::")
strings.Contains(id, "::UNRS::")
```

## 5. ProjectID Resolution

ProjectID is a file and Node-level value, not a mandatory RepoConfig value.

Resolution order:

```text
1. Preserve a pre-existing Node.ProjectID.
2. Detect the physical project root from Node.FilePath.
3. Use the detected project root name or a workspace-relative stable slug.
4. For a target without FilePath, inherit the current file or caller ProjectID.
5. If no value can be determined, use a documented stable fallback and log it. Never use a machine-specific absolute path.
```

Project markers include:

```text
go.mod
package.json
composer.json
Cargo.toml
pyproject.toml
pom.xml
```

## 6. Nodes Without FilePath

### Local synthetic and unresolved nodes

Examples include unresolved functions or methods, file-level modules, routes, configs, contracts, and local events. They inherit the scope of the caller or current parsed file:

```text
WorkspaceID = current workspace
ProjectID   = caller or current-file project
RepoPrefix  = current repository
```

### External dependencies and builtins

Examples include standard-library symbols, npm packages, Maven modules, Composer packages, and builtin functions. They must not be converted into local resolved nodes.

Use ToNode external fields instead:

```text
Ecosys, PkgName, Version, ImportType, Language
```

WorkspaceID may be used for graph query isolation. ProjectID and local RepoPrefix should normally not be fabricated for an external definition.

## 7. Legacy Format Policy

The following are legacy or invalid formats and are not compatible with the normal path:

```text
UNRS::<name>
<repo>::UNRS::<name>
import::<path>
ext::<target>
dep::<target>
external-call::<ecosystem>::<path>
owner#closure@+<offset>
repo/NODE::...
repo/UNRS::...
```

A migration input may be normalized once in the indexer scope injector. Do not spread fallback compatibility through graph storage, resolver passes, or semantic providers.

## 8. Required Test Matrix

| Case | Required assertion |
|---|---|
| Single repository and single project | Node ID is rebuilt correctly. |
| Multiple repositories in one workspace | Different RepoPrefix values produce different IDs. |
| Multiple physical projects in one repository | Different ProjectID values produce different IDs. |
| Different workspaces | Different WorkspaceID values produce different IDs. |
| Unresolved target without FilePath | Caller scope is inherited. |
| Resolved Edge.To in current batch | oldID -> newID mapping is used. |
| External or builtin target | External semantics remain intact; no local resolved identity is fabricated. |
| Legacy ID | Input is rejected or normalized only at the injection boundary. |
| Round-trip | ToNode -> ID -> ToNode preserves all scope fields. |

Tests must use hard-coded data and compare complete canonical strings, not only counts or prefixes.

## 9. Implementation Order

```text
1. Add WorkspaceID and ProjectID to ToNode.
2. Add encoding, parsing, strict validation, and round-trip tests.
3. Include the fields in Node.InitID and Node.NodeID.
4. Implement the indexer identity scope injector.
5. Remove string prefix concatenation for Node.ID and Edge.To.
6. Rewrite Node.ID, Edge.From, Edge.To, and ConstValue.NodeID atomically.
7. Migrate unresolved, import, and external legacy protocols.
8. Run parser, codeindex, and semantic ID-related test suites.
```

## 10. Invariants

```text
1. Every Node.ID and Edge.To is a canonical ToNode-generated ID.
2. Parser may omit scope; indexer must complete local scope before graph insertion.
3. RepoPrefix must never be added by string concatenation.
4. ProjectID must be derived from the physical project root, file, or caller context.
5. WorkspaceID is the cross-repository grouping and global scope boundary.
6. External and builtin targets must not be fabricated as local resolved nodes.
7. Legacy formats have no compatibility requirement.
```
