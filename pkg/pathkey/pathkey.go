// Package pathkey applies unified Unicode normalization to filesystem paths,
// guaranteeing that path hashing, comparison, and deduplication across the entire
// system use identical byte sequences, eliminating encoding inconsistencies from
// paths originating from different sources.
//
// Core problem: each platform applies different Unicode normalization rules to
// filenames, so the same file can produce two distinct byte streams:
//  1. macOS APFS/HFS+: filenames are automatically converted to NFD decomposed
//     form (e.g. é = e + combining acute accent); directory traversal and
//     FSEvents monitoring return NFD bytes.
//  2. Linux filesystems: preserve written characters as-is; files created by
//     Git or local editors default to NFC precomposed form.
//  3. Git itself performs no normalization: git diff outputs the original NFC
//     path as committed, even when running on macOS.
//
// Consequence: the same file ends up with two different byte identifiers. The
// graph stores nodes using one encoding but queries using the other encoding
// fail to match entirely, causing lost symbols, missed watcher events, and
// snapshot-cache invalidation that triggers a full re-index.
//
// Unified solution: all paths are converted to NFC precomposed form at every
// keying/indexing boundary. NFC is chosen as the baseline because it matches
// Git's storage format, is the industry-recommended interoperability standard,
// and is the native default on Linux — no extra conversion cost on Linux, and
// only macOS decomposed characters need fixing.
package pathkey

import "golang.org/x/text/unicode/norm"

// Normalize converts a path string to Unicode NFC standard form.
// In the vast majority of cases a path contains only ASCII characters and is
// returned as-is without invoking normalization logic, so frequently-indexed
// paths incur no performance cost.
// If the string is already in NFC form, norm.NFC.String also returns the
// original string directly with no memory allocation.
//
// This function only handles Unicode character composition normalization. It
// does not clean paths, resolve symlinks, or modify path separator formatting.
// If filepath.Clean or slash-separated normalization is also needed, the caller
// must handle it separately.
// The two concerns are intentionally kept separate to decouple character
// normalization from path formatting responsibilities.
func Normalize(p string) string {
	if isASCII(p) {
		return p
	}
	return norm.NFC.String(p)
}

// Equal reports whether two paths refer to the same file location, first
// converting both to NFC before comparison.
// When paths originate across operating systems or come from Git history rather
// than local filesystem traversal, this method must be used in place of the
// built-in == operator.
func Equal(a, b string) bool {
	if a == b {
		return true
	}
	return Normalize(a) == Normalize(b)
}

// isASCII reports whether a string is composed entirely of ASCII characters
// (every byte is below 0x80).
// ASCII text behaves identically under all Unicode normalization forms, so
// normalization can be skipped entirely.
// The implementation uses a tight byte loop rather than iterating over runes,
// avoiding UTF-8 decoding overhead on frequently-indexed paths and making it
// a good candidate for inlining.
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}
