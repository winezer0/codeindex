package passes

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// InferImplements detects interface implementations from method sets.
// For each type node, compare its method set against known interfaces.
func InferImplements(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	index, err := newRelationshipIndex(ctx, g)
	if err != nil {
		return 0, err
	}
	count := 0

	// Collect existing implements edges to avoid duplicates.
	existing := map[basetypes.EdgeKey]bool{}
	existingByNames := map[edgeNameKey]bool{}
	for _, e := range index.edges {
		if e.Kind == basetypes.EdgeImplements {
			existing[basetypes.EdgeKey{From: e.From, To: e.To, Kind: e.Kind}] = true
			key, err := edgeNames(ctx, g, e)
			if err != nil {
				return count, err
			}
			if key.from != "" && key.to != "" {
				existingByNames[key] = true
			}
		}
	}

	for _, impl := range index.types {
		methods := index.methodSet(impl.ID)
		for _, iface := range index.interfaces {
			ifaceM := index.methodSet(iface.ID)
			if len(ifaceM) == 0 {
				continue
			}
			if implementsAll(methods, ifaceM) {
				from := impl.ID
				to := iface.ID
				if from != "" && to != "" {
					key := basetypes.EdgeKey{From: from, To: to, Kind: basetypes.EdgeImplements}
					nameKey := edgeNameKey{from: impl.Name, to: iface.Name}
					if existing[key] || existingByNames[nameKey] {
						continue
					}
					if err := g.AddEdgeContext(ctx, &basetypes.Edge{
						From: from, To: to, Kind: basetypes.EdgeImplements,
						Origin: basetypes.OriginASTInferred,
						Meta:   basetypes.RelationSubtypeMeta(basetypes.RelationSubtypeInferredMethodSet),
					}); err != nil {
						return count, err
					}
					existing[key] = true
					existingByNames[nameKey] = true
					count++
				}
			}
		}
	}
	return count, nil
}

type edgeNameKey struct {
	from string
	to   string
}

func edgeNames(ctx context.Context, g graph_store.ContextReader, edge *basetypes.Edge) (edgeNameKey, error) {
	if edge == nil {
		return edgeNameKey{}, nil
	}
	fromNode, err := graph_store.ReadNodeStrict(ctx, g, edge.From)
	if err != nil {
		return edgeNameKey{}, err
	}
	fromName := ""
	if fromNode != nil {
		fromName = fromNode.Name
	}
	return edgeNameKey{from: fromName, to: edgeTargetName(edge.To)}, nil
}

func edgeTargetName(to string) string {
	target := basetypes.ParseUnifiedNodeID(to)
	if target.Name != "" {
		return target.Name
	}
	if target.TypeName != "" {
		return target.TypeName
	}
	if target.PkgName != "" {
		return trailingPackageName(target.PkgName)
	}
	return ""
}

func trailingPackageName(pkg string) string {
	if idx := strings.LastIndex(pkg, "."); idx >= 0 {
		pkg = pkg[idx+1:]
	}
	if idx := strings.LastIndex(pkg, "/"); idx >= 0 {
		pkg = pkg[idx+1:]
	}
	return pkg
}

// InferOverrides detects method overrides from parent types.
// For each method, find its owning type, resolve the parent type via EdgeExtends,
// then check if the parent type has a method with the same name.
func InferOverrides(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	index, err := newRelationshipIndex(ctx, g)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, method := range index.methods {
		owner := index.methodOwners[method.ID]
		for _, parent := range index.parents[owner] {
			if sibling := index.methodsByOwner[parent][method.Name]; sibling != nil && sibling.ID != method.ID {
				if err := g.AddEdgeContext(ctx, &basetypes.Edge{
					From: method.ID, To: sibling.ID, Kind: basetypes.EdgeOverrides,
					Origin: basetypes.OriginASTInferred,
				}); err != nil {
					return count, err
				}
				count++
			}
		}
	}
	return count, nil
}

type relationshipIndex struct {
	edges          []*basetypes.Edge
	types          []*basetypes.Node
	interfaces     []*basetypes.Node
	methods        []*basetypes.Node
	nodesByID      map[string]*basetypes.Node
	methodOwners   map[string]string
	methodsByOwner map[string]map[string]*basetypes.Node
	parents        map[string][]string
}

// newRelationshipIndex snapshots graph facts required by type relationship passes.
func newRelationshipIndex(ctx context.Context, g graph_store.ContextReader) (relationshipIndex, error) {
	index := relationshipIndex{methodOwners: map[string]string{}, methodsByOwner: map[string]map[string]*basetypes.Node{}, nodesByID: map[string]*basetypes.Node{}, parents: map[string][]string{}}
	byName := map[string][]*basetypes.Node{}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, g)
	if err != nil {
		return index, err
	}
	for _, node := range nodes {
		if node == nil {
			continue
		}
		index.nodesByID[node.ID] = node
		switch node.Kind {
		case basetypes.KindType:
			index.types = append(index.types, node)
			byName[node.Name] = append(byName[node.Name], node)
		case basetypes.KindInterface:
			index.interfaces = append(index.interfaces, node)
			byName[node.Name] = append(byName[node.Name], node)
		case basetypes.KindMethod:
			index.methods = append(index.methods, node)
		}
	}
	sort.SliceStable(index.types, func(i, j int) bool { return index.types[i].ID < index.types[j].ID })
	sort.SliceStable(index.interfaces, func(i, j int) bool { return index.interfaces[i].ID < index.interfaces[j].ID })
	sort.SliceStable(index.methods, func(i, j int) bool { return index.methods[i].ID < index.methods[j].ID })
	for name := range byName {
		sort.SliceStable(byName[name], func(i, j int) bool { return byName[name][i].ID < byName[name][j].ID })
	}
	index.edges, err = graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return index, err
	}
	sort.SliceStable(index.edges, func(i, j int) bool { return relationshipEdgeKey(index.edges[i]) < relationshipEdgeKey(index.edges[j]) })
	for _, edge := range index.edges {
		if edge != nil && edge.Kind == basetypes.EdgeExtends {
			index.parents[edge.From] = append(index.parents[edge.From], edge.To)
		}
	}
	for _, method := range index.methods {
		owner := indexedMethodOwner(method, byName)
		if owner == "" {
			continue
		}
		index.methodOwners[method.ID] = owner
		if index.methodsByOwner[owner] == nil {
			index.methodsByOwner[owner] = map[string]*basetypes.Node{}
		}
		current := index.methodsByOwner[owner][method.Name]
		if current == nil || method.ID < current.ID {
			index.methodsByOwner[owner][method.Name] = method
		}
	}
	return index, nil
}

func indexedMethodOwner(method *basetypes.Node, byName map[string][]*basetypes.Node) string {
	if method == nil {
		return ""
	}
	for _, candidate := range byName[method.TypeName] {
		if candidate.FilePath == method.FilePath {
			return candidate.ID
		}
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		candidates := byName[name]
		if strings.HasSuffix(method.ID, "::"+name) && len(candidates) > 0 {
			return candidates[0].ID
		}
	}
	return ""
}

// relationshipEdgeKey returns a stable ordering key for relation snapshots.
func relationshipEdgeKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.SourceFile + "\x00" + strconv.Itoa(edge.Line)
}

func (index relationshipIndex) methodSet(typeID string) map[string]bool {
	methods := map[string]bool{}
	index.addMethodSet(typeID, methods, map[string]struct{}{})
	return methods
}

func (index relationshipIndex) addMethodSet(typeID string, methods map[string]bool, seen map[string]struct{}) {
	if _, exists := seen[typeID]; exists {
		return
	}
	seen[typeID] = struct{}{}
	for name := range methodSetFromMeta(index.nodesByID[typeID]) {
		methods[name] = true
	}
	for name := range index.methodsByOwner[typeID] {
		methods[name] = true
	}
	for _, parent := range index.parents[typeID] {
		index.addMethodSet(parent, methods, seen)
	}
}

// findMethodOwner returns the ID of the type node that owns the method n.
func findMethodOwner(n *basetypes.Node, all []*basetypes.Node) string {
	for _, c := range all {
		if c == nil || c.Kind != basetypes.KindType {
			continue
		}
		if strings.HasSuffix(n.ID, "::"+c.Name) {
			return c.ID
		}
		if n.FilePath != "" && c.FilePath == n.FilePath && sameReceiver(n, c) {
			return c.ID
		}
	}
	return ""
}

func extractMethodSetWithInheritance(ctx context.Context, n *basetypes.Node, all []*basetypes.Node, g graph_store.ContextReader) (map[string]bool, error) {
	methods := extractMethodSet(n, all)
	// Traverse EdgeExtends to collect inherited methods from parent types.
	if err := collectInheritedMethods(ctx, n, all, g, methods); err != nil {
		return nil, err
	}
	return methods, nil
}

// collectInheritedMethods recursively collects methods from parent types via EdgeExtends.
func collectInheritedMethods(ctx context.Context, n *basetypes.Node, all []*basetypes.Node, g graph_store.ContextReader, methods map[string]bool) error {
	edges, err := graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return err
	}
	for _, e := range edges {
		if e.Kind != basetypes.EdgeExtends || e.From != n.ID {
			continue
		}
		parent, err := graph_store.ReadNodeStrict(ctx, g, e.To)
		if err != nil {
			return err
		}
		if parent == nil {
			continue
		}
		for m := range extractMethodSet(parent, all) {
			methods[m] = true
		}
		// Recurse into grandparent types.
		if err := collectInheritedMethods(ctx, parent, all, g, methods); err != nil {
			return err
		}
	}
	return nil
}

func extractMethodSet(n *basetypes.Node, all []*basetypes.Node) map[string]bool {
	methods := methodSetFromMeta(n)
	for _, c := range all {
		if c != nil && c.Kind == basetypes.KindMethod {
			if strings.HasSuffix(c.ID, "::"+n.Name) ||
				c.TypeName == n.Name ||
				(n.FilePath != "" && c.FilePath == n.FilePath && sameReceiver(c, n)) {
				methods[c.Name] = true
			}
		}
	}
	return methods
}

func methodSetFromMeta(n *basetypes.Node) map[string]bool {
	methods := map[string]bool{}
	if n == nil || n.Meta == nil {
		return methods
	}
	switch values := n.Meta[basetypes.MetaMethods].(type) {
	case []string:
		for _, name := range values {
			if name != "" {
				methods[name] = true
			}
		}
	case []any:
		for _, value := range values {
			if name, ok := value.(string); ok && name != "" {
				methods[name] = true
			}
		}
	}
	return methods
}

func sameReceiver(a, b *basetypes.Node) bool {
	ra, _ := a.Meta[basetypes.MetaReceiver].(string)
	rb, _ := b.Meta[basetypes.MetaReceiver].(string)
	return ra != "" && ra == rb
}

func implementsAll(impl, iface map[string]bool) bool {
	if len(impl) < len(iface) {
		return false
	}
	for m := range iface {
		if !impl[m] {
			return false
		}
	}
	return true
}

// findNodeID searches for a type node by name, preferring nodes in the same
// package path (matching by ID suffix or FilePath).

func findNodeID(ctx context.Context, g graph_store.ContextReader, name string) (string, error) {
	var fallback *basetypes.Node
	nodes, err := graph_store.ReadAllNodesStrict(ctx, g)
	if err != nil {
		return "", err
	}
	for _, n := range nodes {
		if n == nil || n.Name != name {
			continue
		}
		if n.Kind == basetypes.KindType || n.Kind == basetypes.KindInterface {
			if fallback == nil {
				fallback = n
			}
			// Prefer nodes that look like they're in the same package
			// (ID suffix matches or has a FilePath).
			if n.FilePath != "" || strings.Contains(n.ID, "::") {
				return n.ID, nil
			}
		}
	}
	if fallback != nil {
		return fallback.ID, nil
	}
	return "", nil
}

func childrenOf(ctx context.Context, g graph_store.ContextReader, parent *basetypes.Node) ([]*basetypes.Node, error) {
	var children []*basetypes.Node
	nodes, err := graph_store.ReadAllNodesStrict(ctx, g)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n != nil && n.ID != parent.ID && n.FilePath == parent.FilePath {
			children = append(children, n)
		}
	}
	return children, nil
}
