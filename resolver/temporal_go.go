package resolver

import (
	"unicode"
	"unicode/utf8"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// pickGoTemporalTarget selects the Go function or method that a
// `worker.Register*(F)` call refers to from a name-matched candidate
// set. The register call lives at `caller`; the function `F` is
// either declared in the same file or imported. The search order is:
//
//  1. Same-file function whose name matches.
//  2. Same-repo function whose name matches.
//  3. Unique workspace-wide function whose name matches.
//
// Returns nil when no unambiguous match exists. The candidate list
// MUST be pre-filtered to Name == registered name (FindNodesByNames
// already does that); this helper applies the Go-kind and language
// gates plus the locality tie-break.
func pickGoTemporalTarget(candidates []*basetypes.Node, caller *basetypes.Node) *basetypes.Node {
	if caller == nil {
		return nil
	}
	var sameFile, sameRepo, all []*basetypes.Node
	for _, n := range candidates {
		if n == nil {
			continue
		}
		if n.Language != "go" {
			continue
		}
		if n.Kind != basetypes.KindFunction && n.Kind != basetypes.KindMethod {
			continue
		}
		all = append(all, n)
		if caller.RepoPrefix != "" && n.RepoPrefix == caller.RepoPrefix {
			sameRepo = append(sameRepo, n)
		}
		if n.FilePath == caller.FilePath {
			sameFile = append(sameFile, n)
		}
	}
	if len(sameFile) == 1 {
		return sameFile[0]
	}
	if len(sameRepo) == 1 {
		return sameRepo[0]
	}
	if len(all) == 1 {
		return all[0]
	}
	return nil
}

// pickGoTypeNode selects the Go type/interface node a plural
// RegisterActivities(&Struct{}) call refers to from a name-matched
// candidate set, applying the same locality tie-break as
// pickGoTemporalTarget.
func pickGoTypeNode(candidates []*basetypes.Node, caller *basetypes.Node) *basetypes.Node {
	if caller == nil {
		return nil
	}
	var sameFile, sameRepo, all []*basetypes.Node
	for _, n := range candidates {
		if n == nil || n.Language != "go" {
			continue
		}
		if n.Kind != basetypes.KindType && n.Kind != basetypes.KindInterface {
			continue
		}
		all = append(all, n)
		if caller.RepoPrefix != "" && n.RepoPrefix == caller.RepoPrefix {
			sameRepo = append(sameRepo, n)
		}
		if n.FilePath == caller.FilePath {
			sameFile = append(sameFile, n)
		}
	}
	if len(sameFile) == 1 {
		return sameFile[0]
	}
	if len(sameRepo) == 1 {
		return sameRepo[0]
	}
	if len(all) == 1 {
		return all[0]
	}
	return nil
}

// exportedGoMethodsOfType returns the exported Go method nodes of a type,
// found via the EdgeMemberOf in-edges the Go extractor emits from each
// method to its receiver type. Used to promote every method of a
// RegisterActivities(&Struct{}) registration to a temporal activity.
func exportedGoMethodsOfType(g graph_store.Store, typeNode *basetypes.Node) []*basetypes.Node {
	if typeNode == nil {
		return nil
	}
	var memberIDs []string
	for _, ie := range g.GetInEdges(typeNode.ID) {
		if ie == nil || ie.Kind != basetypes.EdgeMemberOf || ie.From == "" {
			continue
		}
		memberIDs = append(memberIDs, ie.From)
	}
	if len(memberIDs) == 0 {
		return nil
	}
	members := g.GetNodesByIDs(memberIDs)
	var out []*basetypes.Node
	for _, id := range memberIDs {
		m := members[id]
		if m == nil || m.Language != "go" || m.Kind != basetypes.KindMethod {
			continue
		}
		if !isExportedGoName(m.Name) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// isExportedGoName reports whether a Go identifier is exported (its first
// rune is an uppercase letter) — Temporal registers only exported methods
// of a struct passed to RegisterActivities.
func isExportedGoName(name string) bool {
	if name == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}

// buildConstDerefMap resolves the names of string constants used as
// Temporal dispatch identifiers to their literal values, read from the
// queryable constant_values sidecar. Returns name → value for every name
// that is a string const with a single unambiguous value across the
// workspace; a name with conflicting values in different files (e.g. the
// same const name defined twice with different literals) is dropped so a
// dereference is never a wrong guess. Returns nil when the backend does
// not implement ConstantValueReader.
//
// Const-to-const aliases (Cat 3, `const ALIAS = RealName`) are followed: a
// requested name whose const node carries no literal but a Meta["const_ref"]
// is chased to the referenced const's literal value by a bounded fixpoint,
// so an ALL_CAPS dispatch name that is itself an alias (ALIAS = REAL =
// "lit") still dereferences. Cycles never progress and are dropped at the cap.
func buildConstDerefMap(g graph_store.Store, names []string) map[string]string {
	if len(names) == 0 {
		return nil
	}
	reader, _ := g.(graph_store.ConstantValueReader)
	nameSet := make(map[string]struct{}, len(names))
	for _, n := range names {
		nameSet[n] = struct{}{}
	}
	// Expand the lookup set with every const_ref hop reachable from the
	// requested names so an alias chain's terminal literal is fetched too.
	// Bounded passes keep a malicious / cyclic graph from looping. The same
	// sweep collects Java string-constant fields (see javaFieldVals).
	idToName := map[string]string{}
	aliasRef := map[string]string{} // name → referenced const name
	// javaFieldVals collects Java string constants (`static final String`),
	// which the Java extractor emits as KindField nodes carrying the literal
	// on Meta["value"] rather than through the queryable constant sidecar.
	// Ingesting them lets a Java invoker const-ref dispatch
	// (`invoker.invokeAsync(Constants.X, …)`) deref X cross-language to the
	// registered Go workflow / activity.
	javaFieldVals := map[string]string{}
	resolveNames := func(want map[string]struct{}) {
		uniq := make([]string, 0, len(want))
		for n := range want {
			uniq = append(uniq, n)
		}
		for name, cands := range g.FindNodesByNames(uniq) {
			for _, n := range cands {
				if n == nil {
					continue
				}
				switch {
				case n.Kind == basetypes.KindConstant || n.Kind == basetypes.KindFunction || n.Kind == basetypes.KindMethod:
					idToName[n.ID] = name
					if ref, ok := n.Meta["const_ref"].(string); ok && ref != "" {
						aliasRef[name] = ref
					}
				case n.Kind == basetypes.KindField && n.Language == "java":
					if v, ok := n.Meta["value"].(string); ok && v != "" {
						javaFieldVals[name] = v
					}
				}
			}
		}
	}
	resolveNames(nameSet)
	for pass := 0; pass < 8; pass++ {
		pending := map[string]struct{}{}
		for _, ref := range aliasRef {
			if _, known := nameSet[ref]; !known {
				pending[ref] = struct{}{}
			}
		}
		if len(pending) == 0 {
			break
		}
		for n := range pending {
			nameSet[n] = struct{}{}
		}
		resolveNames(pending)
	}
	var constIDs []string
	for id := range idToName {
		constIDs = append(constIDs, id)
	}

	out := make(map[string]string)
	ambiguous := map[string]struct{}{}
	ingest := func(name, v string) {
		if name == "" || v == "" {
			return
		}
		if _, dropped := ambiguous[name]; dropped {
			return
		}
		if existing, seen := out[name]; seen && existing != v {
			delete(out, name)
			ambiguous[name] = struct{}{}
			return
		}
		out[name] = v
	}

	if reader != nil && len(constIDs) > 0 {
		if vals, err := reader.ConstantValuesByNodeIDs(constIDs); err == nil {
			for id, v := range vals {
				ingest(idToName[id], v)
			}
		}
	}
	// Java string-constant fields share the SAME dereference index, with the
	// same workspace-wide ambiguity rule as Go string constants.
	for name, v := range javaFieldVals {
		ingest(name, v)
	}

	// Collapse alias chains against the literal map by a bounded fixpoint: an
	// alias name with no literal of its own inherits its referent's resolved
	// literal. Cycles never progress and are dropped at the cap.
	for pass := 0; pass < 8; pass++ {
		progressed := false
		for name, ref := range aliasRef {
			if _, has := out[name]; has {
				continue
			}
			if v, ok := out[ref]; ok && v != "" {
				out[name] = v
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}

	if len(out) == 0 {
		return nil
	}
	return out
}
