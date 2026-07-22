package manifest

import (
	"encoding/json"
	"sort"
	"strings"
)

// ParsePackageJSON parses package.json files in the npm ecosystem.
// It reads dependency blocks in order: dependencies, devDependencies,
// peerDependencies, optionalDependencies, parsing each declared package into
// a Spec struct and returning them.
//
// Field reuse notes:
// The Indirect field distinguishes dependency types: dev, peer, and optional
// dependencies are all marked true, enabling unified "production-only"
// filtering without adding extra fields.
// The Replace field stores the dependency block name (as a label); production
// dependencies leave it empty, avoiding per-ecosystem struct expansion and
// keeping the structure simple.
//
// Version rules:
// Version strings are kept as-is; npm semantic version ranges (^, ~, >=, <,
// etc.) are not normalized. Reason: package.json only declares version
// ranges, while actual locked versions reside in lock files. Lock files
// (package-lock.json, pnpm-lock.yaml, etc.) can later be parsed separately
// to substitute the final resolved version.
func ParsePackageJSON(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var manifest struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		PeerDependencies     map[string]string `json:"peerDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if err := json.Unmarshal(source, &manifest); err != nil {
		return nil
	}
	var specs []Spec
	specs = append(specs, packageJSONBlock(manifest.Dependencies, "")...)
	specs = append(specs, packageJSONBlock(manifest.DevDependencies, "dev")...)
	specs = append(specs, packageJSONBlock(manifest.PeerDependencies, "peer")...)
	specs = append(specs, packageJSONBlock(manifest.OptionalDependencies, "optional")...)
	return specs
}

// ParseNpmAlias parses NPM alias dependencies and extracts the real package name.
// NPM supports aliasing a dependency via the npm: prefix, e.g.:
// "shared":  "npm:@acme/shared-lib@1.4.0"  → real name: @acme/shared-lib
// "lodash4": "npm:lodash@4.17.21"          → real name: lodash
// "left":    "npm:left-pad"                → real name: left-pad (no version)
//
// Rules:
// 1. The real package name supports scoped format @scope/name as well as plain names.
// 2. Returns ok = false when the string lacks the npm: prefix or the resolved name is empty.
func ParseNpmAlias(value string) (realName string, ok bool) {
	const prefix = "npm:"
	if !strings.HasPrefix(value, prefix) {
		return "", false
	}
	rest := value[len(prefix):]
	if rest == "" {
		return "", false
	}
	// Strip the trailing @version. A leading @ belongs to the package scope
	// (e.g. @acme/shared-lib), so the version separator @ is searched from the
	// second byte onward — index 0 is never treated as the version separator.
	name := rest
	if at := strings.Index(rest[1:], "@"); at >= 0 {
		name = rest[:at+1]
	}
	if name == "" {
		return "", false
	}
	return name, true
}

// packageJSONBlock parses a single dependency block and batch-generates
// dependency description structs.
// deps: package-name-to-version mapping for the current block.
// kind: dependency type identifier (devDependencies/peerDependencies/
//        optionalDependencies; empty for production dependencies).
// Returns the dependency list sorted by package name.
func packageJSONBlock(deps map[string]string, kind string) []Spec {
	if len(deps) == 0 {
		return nil
	}
	out := make([]Spec, 0, len(deps))
	for name, version := range deps {
		spec := Spec{
			Ecosystem: "npm",      // mark the ecosystem as npm
			Path:      name,       // declared name of the dependency package
			Version:   version,    // raw version string (preserves npm range syntax)
			Indirect:  kind != "", // non-production dependencies are marked indirect
			Replace:   kind,       // dev/peer/optional; production uses ""
		}
		// Parse npm alias dependency; extract real package name into the Alias field
		if alias, ok := ParseNpmAlias(version); ok {
			spec.Alias = alias
		}
		out = append(out, spec)
	}
	// Fixed output order: JSON map iteration is random, so we sort by
	// package name here. Business logic does not depend on order, but unit
	// tests require reproducible, stable results.
	// Stable ordering per block — JSON map iteration is random; downstream
	// consumers tolerate any order, but tests need determinism.
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

// ParsePackageLockJSON parses NPM v2/v3 package-lock.json lock files.
// It reads the packages map from the file, generates a dependency description
// struct for each package, and fills in the actual locked version.
// Lock files record the concrete version finalized at install time, making
// them more suitable than package.json's semantic version ranges for querying
// whether a specific version is still in use.
//
// v1 lock files are not yet supported: that version uses a top-level
// dependencies node with no packages node, is rarely used in the modern NPM
// ecosystem, and separate parsing would add significant logic redundancy.
// The lockfileVersion field distinguishes versions; a v1 branch can be added
// later if needed.
//
// An empty-string key under packages represents the root project itself and
// is skipped during parsing, consistent with ParsePackageJSON logic — no
// self-reference is generated.
// Production/dev dependency distinction follows the existing convention: dev
// dependencies set Replace="dev"; all others are treated as production.
func ParsePackageLockJSON(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var manifest struct {
		LockfileVersion int `json:"lockfileVersion"`
		Packages        map[string]struct {
			Version  string `json:"version"`
			Dev      bool   `json:"dev"`
			Optional bool   `json:"optional"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(source, &manifest); err != nil {
		return nil
	}
	if manifest.LockfileVersion < 2 {
		// v1 lockfiles use a different shape we don't handle yet.
		return nil
	}
	specs := make([]Spec, 0, len(manifest.Packages))
	for key, entry := range manifest.Packages {
		if key == "" {
			// The root project's own manifest entry — skip.
			continue
		}
		// Key format: node_modules/<name>; scoped: node_modules/@scope/<name>;
		// multi-level nesting: node_modules/foo/node_modules/bar.
		// The node_modules/ prefix is stripped; the remainder becomes the name.
		// The full nested path is preserved to distinguish different versions
		// and same-named packages at different paths.
		name := strings.TrimPrefix(key, "node_modules/")
		if name == "" || entry.Version == "" {
			continue
		}
		spec := Spec{
			Ecosystem: "npm",
			Path:      name,
			Version:   entry.Version,
		}
		switch {
		case entry.Dev:
			spec.Indirect = true
			spec.Replace = "dev"
		case entry.Optional:
			spec.Indirect = true
			spec.Replace = "optional"
		}
		specs = append(specs, spec)
	}
	sort.Slice(specs, func(i, j int) bool {
		return specs[i].Path < specs[j].Path
	})
	return specs
}
