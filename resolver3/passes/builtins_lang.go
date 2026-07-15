package passes

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// languageBuiltins maps language → builtin function names → canonical IDs.
// These are language-specific dangerous/security-relevant builtins that should
// be resolvable to canonical nodes even without source indexing.
var languageBuiltins = map[string]map[string]string{
	"python": {
		"eval":     "builtin:python:eval",
		"exec":     "builtin:python:exec",
		"__import__": "builtin:python:__import__",
		"open":     "builtin:python:open",
		"input":    "builtin:python:input",
	},
	"javascript": {
		"eval":       "builtin:javascript:eval",
		"Function":   "builtin:javascript:Function",
		"setTimeout": "builtin:javascript:setTimeout",
		"setInterval": "builtin:javascript:setInterval",
	},
	"typescript": {
		"eval":       "builtin:typescript:eval",
		"Function":   "builtin:typescript:Function",
		"setTimeout": "builtin:typescript:setTimeout",
		"setInterval": "builtin:typescript:setInterval",
	},
	"php": {
		"eval":     "builtin:php:eval",
		"exec":     "builtin:php:exec",
		"system":   "builtin:php:system",
		"shell_exec": "builtin:php:shell_exec",
		"passthru": "builtin:php:passthru",
		"file_get_contents": "builtin:php:file_get_contents",
	},
	"java": {
		"Runtime.exec": "builtin:java:Runtime.exec",
		"ProcessBuilder": "builtin:java:ProcessBuilder",
	},
	"csharp": {
		"Diagnostics.Process.Start": "builtin:csharp:Process.Start",
	},
	"ruby": {
		"eval":   "builtin:ruby:eval",
		"exec":   "builtin:ruby:exec",
		"system": "builtin:ruby:system",
		"`":      "builtin:ruby:backtick",
	},
}

// ResolveLanguageBuiltins resolves language-specific builtin identifiers to canonical nodes.
// Returns the number of edges resolved.
func ResolveLanguageBuiltins(g graph_store.Store) int {
	count := 0
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil {
			continue
		}
		target := e.To
		if !strings.HasPrefix(target, "UNRS::") {
			continue
		}
		name := strings.TrimPrefix(target, "UNRS::")
		name = strings.TrimPrefix(name, "*.")

		// Detect caller language.
		callerLang := callerLanguage(g, e.From)
		if callerLang == "" {
			continue
		}
		builtins, ok := languageBuiltins[callerLang]
		if !ok {
			continue
		}
		canonID, ok := builtins[name]
		if !ok {
			continue
		}
		// Ensure builtin node exists.
		if g.GetNode(canonID) == nil {
			g.AddNode(&basetypes.Node{
				ID:       canonID,
				Kind:     basetypes.KindBuiltin,
				Name:     name,
				Language: callerLang,
				Meta: map[string]any{
					"builtin": true,
				},
			})
		}
		oldTo := e.To
		e.To = canonID
		e.Confidence = 0.95
		e.Origin = basetypes.OriginASTResolved
		g.ReindexEdge(e, oldTo)
		count++
	}
	return count
}

func callerLanguage(g graph_store.Store, nodeID string) string {
	n := g.GetNode(nodeID)
	if n == nil {
		return ""
	}
	if n.Language != "" {
		return n.Language
	}
	// Fallback: try meta.
	if n.Meta != nil {
		if lang, ok := n.Meta["language"].(string); ok {
			return lang
		}
	}
	return ""
}
