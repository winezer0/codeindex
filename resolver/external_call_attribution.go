package resolver

import (
	"path"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// attributeGoExternalCalls materialises a KindFunction node for every
// unique `std::<importPath>::<symbol>` / `dep::<importPath>::<symbol>`
// / `ext::<importPath>::<symbol>` edge target, plus a KindModule
// parent for each owning import path. Without this pass the targets
// are stubs in storage backends that enforce rel-table FK (the on-disk backend)
// and invisible nodes in the in-memory backend, so a query like
// `find_usages(std::encoding/json::Marshal)`
// can't surface "every function in this codebase that calls
// json.Marshal" — the destination doesn't exist as a graph node.
//
// Mirrors the Python / Dart attributeNonGoModuleImports pass for Go.
// Runs after resolveExtern (which classifies extern targets into the
// three prefix buckets) so we materialise the post-classification
// state rather than the pre-classification `UNRS::extern::*`
// shape.
//
// ID conventions:
//   - Module node:    `module::go:<importPath>` — shared across every
//     repo that imports the same path. Carries
//     Meta["ecosystem"]="go" and Meta["import_path"]=<path>.
//     Meta["role"]="stdlib" for stdlib paths.
//   - Symbol node:    the original `std::*` / `dep::*` /
//     `ext::*` ID stays the symbol's ID so existing edges land
//     on it without rewriting. Carries Meta["is_external"]=true and
//     Meta["module_path"]=<importPath>.
//   - EdgeMemberOf:   symbol → module so `get_callers` on the module
//     surfaces every symbol used from that package.
//
// All AddNode / AddEdge calls are idempotent on ID, so a second run
// of this pass (incremental ResolveFile re-invocation) is a no-op.
func (r *Resolver) attributeGoExternalCalls() {
	// Go-only pass: skip the external-prefix edge scan when the graph has
	// no Go nodes.
	if !r.graphHasLanguage("go") {
		return
	}
	// Scan every edge whose target sits in one of the three external
	// prefixes. Collect unique (repoPrefix, prefix, importPath, symbol)
	// tuples so we materialise each one once even when many edges
	// reference the same target. repoPrefix is included because
	// stdlib stubs are per-repo (see internal/graph/stub.go) — two
	// repos on different Go SDK versions emit semantically distinct
	// `<repoA>::std::fmt::Errorf` and `<repoB>::std::fmt::Errorf`
	// stubs that MUST round-trip through this attribution pass as
	// distinct nodes, not collide into one.
	type extKey struct {
		repoPrefix, prefix, importPath, symbol string
	}
	seen := map[extKey]struct{}{}
	depEdgesScan := func(kind basetypes.EdgeKind) {
		for e := range r.graph.EdgesByKind(kind) {
			if e.To == "" {
				continue
			}
			prefix, importPath, symbol := splitGoExternalTarget(e.To)
			if prefix == "" {
				continue
			}
			seen[extKey{basetypes.GetPkgName(e.To), prefix, importPath, symbol}] = struct{}{}
		}
	}
	// Same edge-kind set as attributeGoBuiltins — anywhere an
	// extern-prefixed target can show up.
	for _, k := range []basetypes.EdgeKind{
		basetypes.EdgeCalls,
		basetypes.EdgeReferences,
		basetypes.EdgeReads,
		basetypes.EdgeArgOf,
		basetypes.EdgeValueFlow,
		basetypes.EdgeReturnsTo,
		basetypes.EdgeTypedAs,
		basetypes.EdgeReturns,
		basetypes.EdgeInstantiates,
		basetypes.EdgeCaptures,
		basetypes.EdgeThrows,
	} {
		depEdgesScan(k)
	}
	if len(seen) == 0 {
		return
	}

	// Materialise the parent KindModule for each unique import path,
	// then the per-symbol KindFunction. Module-side dedupe is via
	// the `modules` map; the per-symbol nodes are unique by (prefix,
	// path, symbol) by construction.
	// Module IDs are also per-repo now — a module node carries the
	// same SDK-version sensitivity its symbols do. Key includes the
	// repo prefix so two repos importing the same path get distinct
	// module nodes.
	type modKey struct{ repoPrefix, importPath string }
	modules := map[modKey]string{}
	for k := range seen {
		key := modKey{repoPrefix: k.repoPrefix, importPath: k.importPath}
		moduleID, ok := modules[key]
		if !ok {
			// Ecosystem + path are ONE stub segment joined by a single
			// colon (`go:<importPath>`), matching the npm convention
			// (`module::npm:<pkg>`) and every module-id consumer
			// (tools_analyze_external_calls). Passing them as two
			// StubID parts would emit `module::go::<path>` (double
			// colon) — the form that broke the attribution tests.
			moduleID = basetypes.MakeToNodeMODULE("go", lastImportSegment(k.importPath), k.importPath, "").ToString()
			modules[key] = moduleID
			role := "external"
			switch k.prefix {
			case "std::":
				role = "stdlib"
			case "dep::":
				role = "dep"
			}
			r.graph.AddNode(&basetypes.Node{
				ID:       moduleID,
				Kind:     basetypes.KindModule,
				Name:     lastImportSegment(k.importPath),
				Language: "go",
				Meta: map[string]any{
					"ecosystem":   "go",
					"role":        role,
					"import_path": k.importPath,
				},
			})
		}
		var symbolID string
		switch k.prefix {
		case "std::":
			symbolID = basetypes.MakeToNodeBASE("go", k.symbol, k.importPath).ToString()
		default:
			// All external (dep / ext) symbols use unified format.
			symbolID = basetypes.ToNode{
				NodeKind:   basetypes.KindFunction,
				Name:       k.symbol,
				PkgName:    k.importPath,
				Source:     basetypes.SourceExt,
				Language:   "go",
				IsResolved: true,
			}.ToString()
		}
		r.graph.AddNode(&basetypes.Node{
			ID:       symbolID,
			Kind:     basetypes.KindFunction,
			Name:     k.symbol,
			Language: "go",
			Meta: map[string]any{
				"is_external": true,
				"module_path": k.importPath,
				"module_role": map[string]string{
					"std::": "stdlib",
					"dep::": "dep",
					"ext::": "external",
				}[k.prefix],
			},
		})
		// EdgeMemberOf: symbol → module. AddEdge is idempotent on the
		// edge-key tuple so a re-run doesn't duplicate.
		r.graph.AddEdge(&basetypes.Edge{
			From:   symbolID,
			To:     moduleID,
			Kind:   basetypes.EdgeMemberOf,
			Origin: basetypes.OriginASTResolved,
		})
	}
}

// splitGoExternalTarget recognises the three external-target prefixes
// the resolver emits after resolveExtern, plus unified-format targets.
// Returns the prefix (`std::` / `dep::` / `ext::`), the import path, and
// the symbol name. Returns ("", "", "") for any other shape so the pass
// can skip it cleanly.
//
// The stdlib case is matched via graph.IsStdlibOrigin so both the
// legacy `std::fmt::Errorf` shape and the per-repo-prefixed
// `<repo>::std::fmt::Errorf` shape (see internal/graph/stub.go)
// route the same way. The returned bucket label stays `std::` for
// downstream `k.prefix == "std::"` comparisons.
func splitGoExternalTarget(target string) (prefix, importPath, symbol string) {
	var body string
	switch {
	case basetypes.IsStdlibSource(target):
		prefix = "std::"
		body = basetypes.GetPkgName(target)
	case basetypes.IsExternalSource(target):
		// Unified format with OriginExt: parse via GetPkgName.
		prefix = "ext::"
		body = basetypes.GetPkgName(target)
	case strings.HasPrefix(target, "dep::"):
		prefix = "dep::"
		body = strings.TrimPrefix(target, prefix)
	case strings.HasPrefix(target, "ext::"):
		prefix = "ext::"
		body = strings.TrimPrefix(target, prefix)
	default:
		return "", "", ""
	}
	// The body shape produced by resolveExtern is
	// `<importPath>::<symbol>`. Split on the LAST `::` because import
	// paths can include slashes but not `::`, so the rightmost
	// separator is always between path and symbol.
	sep := strings.LastIndex(body, "::")
	if sep < 0 {
		// `ext::os` style (just the package, no symbol —
		// the resolveImport path). Treat the whole body as the path
		// and leave symbol empty so we still materialise the module
		// node but skip the symbol.
		return prefix, body, ""
	}
	return prefix, body[:sep], body[sep+2:]
}

// lastImportSegment returns the rightmost path component, used as
// the human-readable Name on the KindModule node. For
// `github.com/stretchr/testify/assert` the segment is `assert`; for
// `encoding/json` it's `json`; for `fmt` it's `fmt`.
func lastImportSegment(importPath string) string {
	if importPath == "" {
		return ""
	}
	return path.Base(importPath)
}
