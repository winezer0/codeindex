package entrypoints

import "github.com/winezer0/parser/basetypes"

type alembicDetector struct{}

func (alembicDetector) Supports(lang string) bool {
	return supportsLang(lang, "python")
}

func (alembicDetector) Detect(input Input) int {
	if !isAlembicPath(input.RelPath) {
		return 0
	}
	var hasUpgrade, hasDowngrade bool
	for _, n := range input.Result.Nodes {
		switch {
		case n.Kind == basetypes.KindFunction && n.Name == "upgrade":
			hasUpgrade = true
		case n.Kind == basetypes.KindFunction && n.Name == "downgrade":
			hasDowngrade = true
		}
	}
	if !hasUpgrade || !hasDowngrade {
		return 0
	}

	count := 0
	for _, n := range input.Result.Nodes {
		if isAlembicNode(n) && addEntryPoint(input, n, "alembic:migration") {
			count++
		}
	}
	return count
}

func isAlembicPath(relPath string) bool {
	segs := pathSegments(relPath)
	return segmentIndex(segs, "alembic") >= 0 || segmentIndex(segs, "migrations") >= 0
}

func isAlembicNode(n *basetypes.Node) bool {
	if n == nil {
		return false
	}
	if n.Kind == basetypes.KindFile {
		return true
	}
	return n.Kind == basetypes.KindFunction && (n.Name == "upgrade" || n.Name == "downgrade")
}
