package entrypoints

import (
	"bytes"
	"path"

	"github.com/winezer0/parser/basetypes"
)

type aspNetDetector struct{}

var aspNetContentHints = [][]byte{
	[]byte("WebApplication"),
	[]byte("CreateBuilder"),
	[]byte("IHostBuilder"),
	[]byte("CreateHostBuilder"),
	[]byte("ConfigureServices"),
	[]byte("IApplicationBuilder"),
	[]byte("UseRouting"),
}

func (aspNetDetector) Supports(lang string) bool {
	return supportsLang(lang, "csharp")
}

func (aspNetDetector) Detect(input Input) int {
	switch path.Base(input.RelPath) {
	case "Program.cs", "Startup.cs":
	default:
		return 0
	}
	if len(input.Src) > 0 && !hasASPNetContentHint(input.Src) {
		return 0
	}

	count := 0
	for _, n := range input.Result.Nodes {
		switch {
		case n.Kind == basetypes.KindFile:
			if addEntryPoint(input, n, "aspnet:host") {
				count++
			}
		case isASPNetHostFunction(n):
			if addEntryPoint(input, n, "aspnet:host") {
				count++
			}
		}
	}
	return count
}

func hasASPNetContentHint(src []byte) bool {
	for _, hint := range aspNetContentHints {
		if bytes.Contains(src, hint) {
			return true
		}
	}
	return false
}

func isASPNetHostFunction(n *basetypes.Node) bool {
	return n != nil && isFnOrMethod(n.Kind) &&
		(n.Name == "Main" || n.Name == "ConfigureServices" || n.Name == "Configure")
}
