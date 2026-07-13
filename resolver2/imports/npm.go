package imports

import "strings"

// NpmAliasResolver rewrites JS/TS import specifiers resolved through npm
// aliases. npm allows a package.json dependency declaration such as
// `"shared": "npm:@acme/shared-lib@1.4.0"`; at that point
// `import x from 'shared'` actually targets package `@acme/shared-lib`.
// Without rewriting, the resolver treats the bare specifier as an
// external dependency and cross-package edges pointing at the local
// vendored `@acme/shared-lib` are lost.
//
// Given the importing file's repo-prefixed graph path and the verbatim
// import specifier, an implementation looks up the nearest ancestor
// package.json, checks whether dependencies / devDependencies contain
// an npm-alias entry keyed by the specifier's package portion, and
// returns the specifier with that portion replaced by the alias's real
// package name (a sub-path like `shared/util` keeps its `/util` tail).
// Returns "" when the specifier is not an npm alias — callers then
// resolve using the original specifier.
type NpmAliasResolver func(callerFile, specifier string) string

// RewriteNpmAliasImport applies the installed NpmAliasResolver to an
// import specifier. It returns the (possibly rewritten) specifier and
// whether a rewrite happened. When no resolver is installed or the
// specifier is not an npm alias the specifier is returned unchanged
// with rewritten=false. Shared by Resolver.resolveImport and
// CrossRepoResolver.resolveImport so both resolution passes treat
// npm-aliased imports identically.
func RewriteNpmAliasImport(fn NpmAliasResolver, callerFile, importPath string) (string, bool) {
	if fn == nil || callerFile == "" || importPath == "" {
		return importPath, false
	}
	if real := fn(callerFile, importPath); real != "" && real != importPath {
		return real, true
	}
	return importPath, false
}

// NpmPackagePrefix returns the package portion of an npm import
// specifier — the part addressing the package itself, with any
// in-package sub-path dropped. A scoped package keeps its
// `@scope/name`. Returns "" when the specifier carries no sub-path
// (the whole specifier is already the package) so callers can skip a
// redundant lookup:
//
//	"@acme/shared-lib/util" → "@acme/shared-lib"
//	"lodash/get"            → "lodash"
//	"@acme/shared-lib"      → ""   (no sub-path)
//	"lodash"                → ""   (no sub-path)
func NpmPackagePrefix(specifier string) string {
	if strings.HasPrefix(specifier, "@") {
		// Scoped: package portion is the first two segments.
		first := strings.IndexByte(specifier, '/')
		if first < 0 {
			return ""
		}
		second := strings.IndexByte(specifier[first+1:], '/')
		if second < 0 {
			return "" // exactly `@scope/name`, no sub-path
		}
		return specifier[:first+1+second]
	}
	if i := strings.IndexByte(specifier, '/'); i >= 0 {
		return specifier[:i]
	}
	return ""
}
