package entrypoints

import (
	"path"

	"github.com/winezer0/parser/basetypes"
)

type nextJSDetector struct{}

var nextAppSpecialFiles = map[string]bool{
	"page": true, "layout": true, "route": true, "loading": true,
	"error": true, "not-found": true, "template": true,
	"default": true, "global-error": true,
}

var nextEntrySymbols = map[string]bool{
	"getServerSideProps":   true,
	"getStaticProps":       true,
	"getStaticPaths":       true,
	"generateStaticParams": true,
	"generateMetadata":     true,
	"middleware":           true,
}

func (nextJSDetector) Supports(lang string) bool {
	return supportsLang(lang, "typescript", "javascript")
}

func (nextJSDetector) Detect(input Input) int {
	kind := nextKind(input.RelPath)
	if kind == "" {
		return 0
	}

	count := 0
	for _, n := range input.Result.Nodes {
		switch {
		case n.Kind == basetypes.KindFile:
			if addEntryPoint(input, n, kind) {
				count++
			}
		case isFnOrMethod(n.Kind) && nextEntrySymbols[n.Name]:
			if addEntryPoint(input, n, kind) {
				count++
			}
		}
	}
	return count
}

func nextKind(relPath string) string {
	ext := path.Ext(relPath)
	switch ext {
	case ".js", ".jsx", ".ts", ".tsx":
	default:
		return ""
	}
	segs := pathSegments(relPath)
	base := path.Base(relPath[:len(relPath)-len(ext)])

	if segmentIndex(segs, "app") >= 0 && nextAppSpecialFiles[base] {
		if base == "route" {
			return "nextjs:route"
		}
		return "nextjs:page"
	}
	pagesIdx := segmentIndex(segs, "pages")
	if pagesIdx < 0 {
		return ""
	}
	if len(segs) > pagesIdx+1 && segs[pagesIdx+1] == "api" {
		return "nextjs:api"
	}
	return "nextjs:page"
}
