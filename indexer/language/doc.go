// Package language resolves language-specific identities that require index-stage context.
//
// Declaration visibility mapping belongs to parser/languages/langutils. This
// package must not reconstruct access-boundary facts from parser metadata. It
// currently owns Rust code-unit, crate identity, and module-root resolution
// because those operations require scoped file-path information from Indexer.
package language
