package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	"github.com/winezer0/codeindex/parser/tsitter/css"
)

// qCssAll is a single tree-sitter query alternating over every pattern
// the CSS extractor needs — @import rules, class selectors, id
// selectors, and custom-property (`--name`) declarations. One cursor
// walk per file replaces the three EachMatch passes plus the separate
// recursive declaration walk the previous design made. Capture names
// are disjoint across patterns so the dispatch in Extract branches on
// which one is set.
const qCssAll = `
[
  (import_statement) @import.def

  (class_selector
    (class_name) @class.name) @class.def

  (id_selector
    (id_name) @id.name) @id.def

  (declaration
    (property_name) @prop.name) @prop.def
]
`

// CSSExtractor extracts CSS files into graph nodes and edges. A single
// precompiled alternation query drives one cursor walk per file.
type CSSExtractor struct {
	lang *sitter.Language
	qAll *prequery.PreparedQuery
}

func NewCSSExtractor() *CSSExtractor {
	lang := css.GetLanguage()
	return &CSSExtractor{
		lang: lang,
		qAll: prequery.MustPreparedQuery(qCssAll, lang),
	}
}

func (e *CSSExtractor) Language() string     { return "css" }
func (e *CSSExtractor) Extensions() []string { return []string{".css"} }

func (e *CSSExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	tree, err := prequery.ParseFile(src, e.lang)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	result := &basetypes.ExtractionResult{}

	fileNode := &basetypes.Node{
		ID: filePath, Kind: basetypes.KindFile, Name: filePath,
		FilePath: filePath, StartLine: 1, EndLine: int(root.EndPoint().Row) + 1,
		Language: "css",
	}
	fileID := fileNode.ID
	result.Nodes = append(result.Nodes, fileNode)

	seen := make(map[string]bool)

	prequery.EachMatch(e.qAll, root, src, func(m prequery.QueryResult) {
		switch {

		case m.Captures["import.def"] != nil:
			def := m.Captures["import.def"]
			// Extract the path from @import url("...") or @import "...".
			importPath := extractCSSImportPath(def.Text)
			if importPath == "" {
				return
			}
			result.Edges = append(result.Edges, &basetypes.Edge{
				From:     fileID,
				To:       "unresolved::import::" + importPath,
				Kind:     basetypes.EdgeImports,
				FilePath: filePath,
				Line:     def.StartLine + 1,
			})

		case m.Captures["class.def"] != nil:
			name := m.Captures["class.name"].Text
			def := m.Captures["class.def"]
			id := filePath + "::." + name
			if seen[id] {
				return
			}
			seen[id] = true
			result.Nodes = append(result.Nodes, &basetypes.Node{
				ID: id, Kind: basetypes.KindType, Name: "." + name,
				FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
				Language: "css",
			})
			result.Edges = append(result.Edges, &basetypes.Edge{
				From: fileID, To: id, Kind: basetypes.EdgeDefines,
				FilePath: filePath, Line: def.StartLine + 1,
			})

		case m.Captures["id.def"] != nil:
			name := m.Captures["id.name"].Text
			def := m.Captures["id.def"]
			id := filePath + "::#" + name
			if seen[id] {
				return
			}
			seen[id] = true
			result.Nodes = append(result.Nodes, &basetypes.Node{
				ID: id, Kind: basetypes.KindVariable, Name: "#" + name,
				FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
				Language: "css",
			})
			result.Edges = append(result.Edges, &basetypes.Edge{
				From: fileID, To: id, Kind: basetypes.EdgeDefines,
				FilePath: filePath, Line: def.StartLine + 1,
			})

		case m.Captures["prop.def"] != nil:
			// CSS custom properties — declarations whose property
			// name starts with "--".
			name := m.Captures["prop.name"].Text
			if !strings.HasPrefix(name, "--") {
				return
			}
			def := m.Captures["prop.def"]
			id := filePath + "::" + name
			if seen[id] {
				return
			}
			seen[id] = true
			result.Nodes = append(result.Nodes, &basetypes.Node{
				ID: id, Kind: basetypes.KindVariable, Name: name,
				FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
				Language: "css", Meta: map[string]any{
					"custom_property": true,
				},
			})
			result.Edges = append(result.Edges, &basetypes.Edge{
				From: fileID, To: id, Kind: basetypes.EdgeDefines,
				FilePath: filePath, Line: def.StartLine + 1,
			})
		}
	})

	return result, nil
}

// extractCSSImportPath extracts the path from an @import statement.
// Handles: @import url("path"); @import url('path'); @import "path"; @import 'path';
func extractCSSImportPath(text string) string {
	text = strings.TrimPrefix(text, "@import")
	text = strings.TrimSpace(text)
	text = strings.TrimSuffix(text, ";")
	text = strings.TrimSpace(text)

	// Handle url("...") or url('...')
	if strings.HasPrefix(text, "url(") {
		text = strings.TrimPrefix(text, "url(")
		text = strings.TrimSuffix(text, ")")
		text = strings.TrimSpace(text)
	}

	text = strings.Trim(text, `"'`)
	return text
}
