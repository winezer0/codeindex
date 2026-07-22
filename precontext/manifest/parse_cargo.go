package manifest

import (
	"sort"

	"github.com/pelletier/go-toml/v2"
)

// ParseCargoToml parses the dependency sections of a Rust project's
// Cargo.toml configuration file, converting each declared library package
// into a Spec struct.
// Recognizes three dependency blocks: [dependencies] for production deps,
// [dev-dependencies] / [dev_dependencies] for test-only dev deps, and
// [build-dependencies] for build-script deps.
// The latter two follow the unified NPM/Python convention: Replace is set
// to "dev" / "build" respectively, and Indirect is set to true.
//
// Dependency values support two forms: a bare version string (e.g. 1.0,
// ^1.0, ~1.0, =1.0) or an inline table with config entries, e.g.
// serde = { version = "1.0", features = [...] }.
// Dependencies sourced from Git, local paths, or private registries without
// an explicit version field are skipped — they come from the project's own
// workspace rather than versioned crates.io releases, and fall outside the
// scope of this dependency graph.
func ParseCargoToml(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var manifest struct {
		Dependencies      map[string]any `toml:"dependencies"`
		DevDependencies   map[string]any `toml:"dev-dependencies"`
		DevDependenciesU  map[string]any `toml:"dev_dependencies"`
		BuildDependencies map[string]any `toml:"build-dependencies"`
	}
	if err := toml.Unmarshal(source, &manifest); err != nil {
		return nil
	}
	var specs []Spec
	specs = append(specs, cargoBlock(manifest.Dependencies, "")...)
	// Cargo's standard node name is dev-dependencies; some legacy configs use
	// the underscore form. Both are recognized and marked Replace="dev".
	specs = append(specs, cargoBlock(manifest.DevDependencies, "dev")...)
	specs = append(specs, cargoBlock(manifest.DevDependenciesU, "dev")...)
	specs = append(specs, cargoBlock(manifest.BuildDependencies, "build")...)
	return specs
}

// cargoBlock parses a single Cargo.toml dependency block and converts it
// into a unified Spec dependency list.
// deps: mapping of package name to raw dependency config.
// kind: dependency type identifier — empty string for production deps,
//       "dev" / "build" for dev / build deps.
// Supports two formats: bare version string, or inline table with a
// version field. Git deps and local-path deps without a version are skipped;
// only versioned library packages are kept.
// Results are sorted by package name for stable output order.
func cargoBlock(deps map[string]any, kind string) []Spec {
	if len(deps) == 0 {
		return nil
	}
	out := make([]Spec, 0, len(deps))
	for name, raw := range deps {
		var version string
		switch v := raw.(type) {
		case string:
			version = v
		case map[string]any:
			if s, ok := v["version"].(string); ok {
				version = s
			}
			// Git deps and local-path deps without a version are intra-repo
			// dependencies and are skipped.
			if version == "" {
				continue
			}
		default:
			continue
		}
		out = append(out, Spec{
			Ecosystem: "cargo",
			Path:      name,
			Version:   version,
			Indirect:  kind != "",
			Replace:   kind,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}
