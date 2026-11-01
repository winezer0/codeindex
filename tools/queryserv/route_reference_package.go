package queryserv

import (
	"path/filepath"

	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

type routeReferencePackage struct {
	scope    scope.CodeScope
	identity lexical.PackageKey
}

// routePackageKey preserves the complete query scope around the shared lexical package identity.
func routePackageKey(node *basetypes.Node) routeReferencePackage {
	return routeReferencePackage{routeReferenceKey(node, node.FilePath).scope,
		lexical.PackageIdentity(node.ScopeID, node.FilePath, node.PkgName, node.Language)}
}

// addPackageFile delegates declaration aggregation to the same authority used by call resolution.
func (index *routeReferenceIndex) addPackageFile(node *basetypes.Node, file *lexical.Index) {
	if node.Language != basetypes.LanguageGo {
		return
	}
	key := routePackageKey(node)
	pkg := index.packages[key]
	if pkg == nil {
		pkg = lexical.NewPackage()
		index.packages[key] = pkg
	}
	pkg.AddFile(node.FilePath, file)
}

// packageTarget projects a unique Go package declaration without overriding local shadowing.
func (index *routeReferenceIndex) packageTarget(key routeReferenceFile, name string, local basetypes.LexicalLookup) *basetypes.Node {
	file := index.fileNodes[key]
	if file == nil || file.Language != basetypes.LanguageGo {
		return nil
	}
	pkgKey := routePackageKey(file)
	pkg := index.packages[pkgKey]
	selected := pkg.Lookup(name, file.Language, local)
	if selected.State != basetypes.LexicalBound || selected.Binding.Kind != basetypes.LexicalFunction || selected.Dynamic {
		return nil
	}
	var target *basetypes.Node
	for _, node := range index.nodes {
		if !routeReferenceNodeAllowed(key, node) || node.Kind != basetypes.KindFunction || node.TypeName != "" || node.Name != name || routePackageKey(node) != pkgKey {
			continue
		}
		if _, allowed := index.paths[filepath.ToSlash(node.FilePath)]; !allowed || !lexical.ContainsDeclaration(node, pkg.Declarations(name, node.FilePath)) {
			continue
		}
		if target != nil && target.ID != node.ID {
			return nil
		}
		target = node
	}
	return target
}
