package tsmgr

import (
	"github.com/winezer0/codeindex/parser/languages"
)

// registerLanguages registers all languages for full build.
// This function is called by RegisterAll() in register.go.
func registerLanguages(reg *Registry) {
	registerFullLanguages(reg)
}

func registerFullLanguages(reg *Registry) {
	reg.Register(languages.NewGoExtractor())
	reg.Register(languages.NewTypeScriptExtractor())
	reg.Register(languages.NewJavaScriptExtractor())
	reg.Register(languages.NewPythonExtractor())
	reg.Register(languages.NewRustExtractor())
	reg.Register(languages.NewJavaExtractor())
	reg.Register(languages.NewRubyExtractor())
	reg.Register(languages.NewElixirExtractor())
	reg.Register(languages.NewCExtractor())
	reg.Register(languages.NewCppExtractor())
	reg.Register(languages.NewHTMLExtractor())
	// Vue single-file components — hand-written depth (carves <script>/<script
	// setup> and delegates to TS/JS). Registered before registerForestLanguages
	// so it claims .vue over the generic forest vue grammar.
	reg.Register(languages.NewVueExtractor())
	// Svelte and Astro components — same carve-and-delegate depth as Vue.
	// Registered before registerForestLanguages so they claim .svelte / .astro
	// over the generic forest grammars.
	reg.Register(languages.NewSvelteExtractor())
	reg.Register(languages.NewAstroExtractor())
	// Razor / Blazor — carve @code blocks to C# + directive type refs.
	// Registered before registerForestLanguages so it claims .razor / .cshtml.
	reg.Register(languages.NewRazorExtractor())
	// Delphi / FireMonkey form definitions (.dfm/.fmx) — object tree + component
	// type and event-handler references.
	reg.Register(languages.NewDFMExtractor())
	reg.Register(languages.NewCSSExtractor())
	reg.Register(languages.NewSQLExtractor())
	reg.Register(languages.NewKotlinExtractor())
	reg.Register(languages.NewSwiftExtractor())
	reg.Register(languages.NewPHPExtractor())
	reg.Register(languages.NewScalaExtractor())
	reg.Register(languages.NewBashExtractor())
	reg.Register(languages.NewProtobufExtractor())
	reg.Register(languages.NewYAMLExtractor())
	reg.Register(languages.NewTOMLExtractor())
	reg.Register(languages.NewHCLExtractor())
	reg.Register(languages.NewDockerfileExtractor())
	reg.Register(languages.NewCSharpExtractor())
	reg.Register(languages.NewXAMLExtractor())
	// .NET solution / project files — build-graph ingestion (.sln
	// project grouping, .csproj/.fsproj/.vbproj ProjectReference +
	// PackageReference). Registered before registerForestLanguages so
	// it owns .csproj/.sln over any generic forest XML grammar.
	reg.Register(languages.NewDotNetProjectExtractor())
	// MyBatis and Spring both share the .xml extension with the generic
	// XML extractor; they are registered before registerForestLanguages
	// (which re-claims .xml for "xml" as the default) and routed only for
	// their respective documents via the content sniff in detectlang package.
	reg.Register(languages.NewMyBatisExtractor())
	reg.Register(languages.NewSpringContextExtractor())
	reg.Register(languages.NewMarkdownExtractor())
	reg.Register(languages.NewQuartoExtractor())
	// Multimodal assets — image files and PDF documents become graph
	// nodes (DCA10). Registered before registerForestLanguages so they
	// claim their extensions over any generic forest grammar.
	reg.Register(languages.NewImageAssetExtractor())
	reg.Register(languages.NewPDFExtractor())
	reg.Register(languages.NewOrgModeExtractor())
	reg.Register(languages.NewDartExtractor())
	reg.Register(languages.NewOCamlExtractor())
	reg.Register(languages.NewLuaExtractor())
	// Luau (Roblox typed Lua) — hand-written depth (typed functions,
	// type aliases, generic params). Registered before
	// registerForestLanguages so it claims .luau over the generic forest
	// luau grammar (which is then skipped on the .luau collision).
	reg.Register(languages.NewLuauExtractor())
	reg.Register(languages.NewZigExtractor())
	reg.Register(languages.NewHaskellExtractor())
	reg.Register(languages.NewClojureExtractor())
	reg.Register(languages.NewErlangExtractor())
	reg.Register(languages.NewRExtractor())
	reg.Register(languages.NewVerseExtractor())
	reg.Register(languages.NewALExtractor())
	reg.Register(languages.NewAutoHotkeyExtractor())
	reg.Register(languages.NewAssemblyExtractor())
	reg.Register(languages.NewGDScriptExtractor())
	reg.Register(languages.NewNixExtractor())
	reg.Register(languages.NewFortranExtractor())
	reg.Register(languages.NewSolidityExtractor())
	reg.Register(languages.NewFSharpExtractor())
	reg.Register(languages.NewJuliaExtractor())
	reg.Register(languages.NewTclExtractor())
	reg.Register(languages.NewShaderExtractor())
	reg.Register(languages.NewPerlExtractor())
	reg.Register(languages.NewRakuExtractor())
	reg.Register(languages.NewCrystalExtractor())
	reg.Register(languages.NewNimExtractor())
	reg.Register(languages.NewPascalExtractor())
	reg.Register(languages.NewCobolExtractor())
	reg.Register(languages.NewJCLExtractor())
	reg.Register(languages.NewAdaExtractor())
	reg.Register(languages.NewPowerShellExtractor())
	reg.Register(languages.NewVimExtractor())
	reg.Register(languages.NewEmacsLispExtractor())
	reg.Register(languages.NewRacketExtractor())

	// Template engines
	reg.Register(languages.NewBladeExtractor())
	reg.Register(languages.NewEJSExtractor())
	reg.Register(languages.NewHandlebarsExtractor())
	reg.Register(languages.NewJinjaExtractor())
	reg.Register(languages.NewTwigExtractor())
	reg.Register(languages.NewERBExtractor())
	reg.Register(languages.NewLiquidExtractor())
	reg.Register(languages.NewPugExtractor())

	// Build / shell
	reg.Register(languages.NewMakefileExtractor())
	reg.Register(languages.NewCMakeExtractor())
	reg.Register(languages.NewBatchExtractor())

	// Blockchain / smart-contract
	reg.Register(languages.NewMoveExtractor())
	reg.Register(languages.NewCairoExtractor())
	reg.Register(languages.NewNoirExtractor())
	reg.Register(languages.NewTactExtractor())
	reg.Register(languages.NewBallerinaExtractor())

	// Scientific / enterprise
	reg.Register(languages.NewApexExtractor())
	reg.Register(languages.NewABAPExtractor())
	reg.Register(languages.NewMatlabExtractor())
	reg.Register(languages.NewMathematicaExtractor())
	reg.Register(languages.NewSASExtractor())
	reg.Register(languages.NewStataExtractor())

	// Emerging
	reg.Register(languages.NewMojoExtractor())
	reg.Register(languages.NewOdinExtractor())
	reg.Register(languages.NewVlangExtractor())
	reg.Register(languages.NewHareExtractor())
	reg.Register(languages.NewCarbonExtractor())
	reg.Register(languages.NewReScriptExtractor())
	reg.Register(languages.NewGleamExtractor())

	// Legacy / JVM / data
	reg.Register(languages.NewCoffeeScriptExtractor())
	reg.Register(languages.NewActionScriptExtractor())
	reg.Register(languages.NewDExtractor())
	reg.Register(languages.NewValaExtractor())
	reg.Register(languages.NewGroovyExtractor())
	// MCP server config files (.mcp.json / mcp.json /
	// claude_desktop_config.json) share the .json extension with the
	// generic JSON extractor. Registered before NewJSONExtractor so its
	// basename / compound-extension claims win; it never claims the bare
	// .json extension, so package.json / tsconfig.json still route to the
	// JSON extractor.
	reg.Register(languages.NewMCPConfigExtractor())
	reg.Register(languages.NewJSONExtractor())

	// Notebooks
	reg.Register(languages.NewJupyterExtractor())

	// Forest-backed (alexaandru/go-sitter-forest) — signature-only.
	// Each registration adds a brand-new language not covered by the
	// hand-written extractors above. The forest framework reads the
	// grammar's bundled tags.scm when present and falls back to a
	// generic node-kind walker otherwise.
	reg.Register(languages.NewElmExtractor())
	// Helm semantic layer (named templates, include/template calls,
	// Chart.yaml chart + dependency graph). Registered before
	// registerForestLanguages so the hand-written extractor claims
	// `.tpl` / `.gotmpl` over the generic forest gotmpl grammar (which
	// is then skipped on those extensions). `Chart.yaml` is a basename
	// claim that wins over the YAML extractor's `.yaml` extension since
	// basenames are resolved first.
	reg.Register(languages.NewHelmExtractor())
	registerForestLanguages(reg)

	// ObjC registered last so it wins the `.m` extension over Matlab.
	reg.Register(languages.NewObjCExtractor())
}
