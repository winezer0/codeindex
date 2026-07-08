package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// meta is a tiny helper to build a single-key scope-meta map for the
// decoder tests below, keeping each case one line and hard-coded.
func meta(key string, val any) map[string]any {
	return map[string]any{key: val}
}

// TestScopeArgTypeHints_SplitsAndTrims pins the happy path: a comma-
// separated MetaScopeArgTypes payload splits on "," with each entry
// whitespace-trimmed, in order. ADL walks the resulting namespaces.
func TestScopeArgTypeHints_SplitsAndTrims(t *testing.T) {
	got := scopeArgTypeHints(meta(MetaScopeArgTypes, "std::string, MyNs::Widget"))
	assert.Equal(t, []string{"std::string", "MyNs::Widget"}, got,
		"comma-separated arg types must split + trim in order")
}

// TestScopeArgTypeHints_DropsEmpties pins the de-dup rule: empty
// segments (a stray "a, , b") are dropped, so ADL never consults a
// blank namespace. This is what distinguishes scopeArgTypeHints from
// scopePositionalArgHints, which preserves positions.
func TestScopeArgTypeHints_DropsEmpties(t *testing.T) {
	got := scopeArgTypeHints(meta(MetaScopeArgTypes, "a, , b"))
	assert.Equal(t, []string{"a", "b"}, got,
		"empty segments must be dropped for ADL")
}

// TestScopeArgTypeHints_MissingKeyReturnsNil pins the absent-payload
// path: a nil map or a missing key yields nil, so the caller (ADL) sees
// "no hints" and skips the ADL pass entirely.
func TestScopeArgTypeHints_MissingKeyReturnsNil(t *testing.T) {
	assert.Nil(t, scopeArgTypeHints(nil), "nil map must yield nil")
	assert.Nil(t, scopeArgTypeHints(map[string]any{}), "empty map must yield nil")
	assert.Nil(t, scopeArgTypeHints(meta(MetaScopeArgTypes, "")), "empty string must yield nil")
}

// TestScopePositionalArgHints_PreservesPositions pins the positional
// contract: slots are preserved in order so the overload ranker can
// match argument N to parameter N. A "?" placeholder (an argument the
// extractor couldn't type) decodes to "" — "unknown, compatible with
// any parameter" — NOT dropped, so positions after it stay aligned.
func TestScopePositionalArgHints_PreservesPositions(t *testing.T) {
	got := scopePositionalArgHints(meta(MetaScopeArgTypes, "int, ?, string"))
	assert.Equal(t, []string{"int", "", "string"}, got,
		"'?' must decode to '' while preserving surrounding positions")
}

// TestScopePositionalArgHints_TrimsEachSlot pins per-slot trimming: a
// payload with surrounding whitespace around each comma-separated entry
// is trimmed, so " a , b " decodes cleanly to ["a","b"].
func TestScopePositionalArgHints_TrimsEachSlot(t *testing.T) {
	got := scopePositionalArgHints(meta(MetaScopeArgTypes, " a , b "))
	assert.Equal(t, []string{"a", "b"}, got,
		"each positional slot must be trimmed")
}

// TestScopePositionalArgHints_MissingReturnsNil pins the absent-payload
// path mirroring scopeArgTypeHints.
func TestScopePositionalArgHints_MissingReturnsNil(t *testing.T) {
	assert.Nil(t, scopePositionalArgHints(nil), "nil map must yield nil")
	assert.Nil(t, scopePositionalArgHints(meta(MetaScopeArgTypes, "")), "empty string must yield nil")
}

// TestScopeUseAliases_ParsesPairs pins the alias payload format:
// semicolon-separated "alias=>target" pairs decode into a map keyed by
// the local alias. PHP `use function NS\foo as bar` stamps
// "bar=>NS\foo", and the resolver translates a call to `bar` into a
// search for `NS\foo`.
func TestScopeUseAliases_ParsesPairs(t *testing.T) {
	got := scopeUseAliases(meta(MetaScopeUseAliases, "bar=>NS\\foo; baz=>NS\\bar"))
	assert.Equal(t, map[string]string{"bar": "NS\\foo", "baz": "NS\\bar"}, got,
		"';'-separated alias=>target pairs must decode into the alias map")
}

// TestScopeUseAliases_SinglePair pins a payload with one pair (no
// trailing semicolon) — the common case where a file declares a single
// `use function` alias.
func TestScopeUseAliases_SinglePair(t *testing.T) {
	got := scopeUseAliases(meta(MetaScopeUseAliases, "bar=>NS\\foo"))
	assert.Equal(t, map[string]string{"bar": "NS\\foo"}, got,
		"a single alias pair with no trailing ';' must decode")
}

// TestScopeUseAliases_SkipsMalformed pins the parse guard: an entry
// missing the "=>" arrow (the eq+1=='>' check) is skipped rather than
// crashing or producing a bogus mapping. "bar=" has no '>' after '=',
// so it is dropped.
func TestScopeUseAliases_SkipsMalformed(t *testing.T) {
	got := scopeUseAliases(meta(MetaScopeUseAliases, "bar=; ok=>NS\\fine"))
	assert.Equal(t, map[string]string{"ok": "NS\\fine"}, got,
		"a malformed pair missing '=>' must be skipped, valid pairs kept")
}

// TestScopeUseAliases_MissingReturnsNil pins the absent-payload path.
func TestScopeUseAliases_MissingReturnsNil(t *testing.T) {
	assert.Nil(t, scopeUseAliases(nil), "nil map must yield nil")
	assert.Nil(t, scopeUseAliases(meta(MetaScopeUseAliases, "")), "empty string must yield nil")
}

// TestSplitNamespaceFromQualifiedName_CppSeparator pins the C++
// "::" separator: "std::string" splits to namespace "std".
func TestSplitNamespaceFromQualifiedName_CppSeparator(t *testing.T) {
	assert.Equal(t, "std", splitNamespaceFromQualifiedName("std::string"),
		"'::' must split std::string -> std")
}

// TestSplitNamespaceFromQualifiedName_PhpSeparator pins the PHP "\"
// separator: "App\Service\Foo" splits to namespace "App\Service".
func TestSplitNamespaceFromQualifiedName_PhpSeparator(t *testing.T) {
	assert.Equal(t, "App\\Service", splitNamespaceFromQualifiedName("App\\Service\\Foo"),
		"'\\' must split App\\Service\\Foo -> App\\Service")
}

// TestSplitNamespaceFromQualifiedName_DotSeparator pins the Java/dot
// separator: "com.example.foo" splits to namespace "com.example".
func TestSplitNamespaceFromQualifiedName_DotSeparator(t *testing.T) {
	assert.Equal(t, "com.example", splitNamespaceFromQualifiedName("com.example.foo"),
		"'.' must split com.example.foo -> com.example")
}

// TestSplitNamespaceFromQualifiedName_BareReturnsEmpty pins the no-
// separator case: a bare identifier has no namespace, so "" is
// returned (the caller then treats the whole name as the base).
func TestSplitNamespaceFromQualifiedName_BareReturnsEmpty(t *testing.T) {
	assert.Equal(t, "", splitNamespaceFromQualifiedName("bare"),
		"a bare identifier must yield empty namespace")
}

// TestSplitQualifiedFunctionName_CppSeparator pins the C++ "::"
// split returning BOTH parts: ("std", "detail::foo") — note only the
// LAST "::" splits, so a nested namespace keeps its inner "::".
func TestSplitQualifiedFunctionName_CppSeparator(t *testing.T) {
	ns, base := splitQualifiedFunctionName("std::detail::foo")
	assert.Equal(t, "std::detail", ns, "namespace part before the last '::'")
	assert.Equal(t, "foo", base, "base part after the last '::'")
}

// TestSplitQualifiedFunctionName_PhpSeparator pins the PHP "\" split:
// ("App\Service", "foo"). The trailing base has no leading backslash.
func TestSplitQualifiedFunctionName_PhpSeparator(t *testing.T) {
	ns, base := splitQualifiedFunctionName("App\\Service\\foo")
	assert.Equal(t, "App\\Service", ns, "PHP namespace before the last '\\'")
	assert.Equal(t, "foo", base, "PHP base after the last '\\'")
}

// TestSplitQualifiedFunctionName_BareReturnsName pins the no-separator
// case: a bare function name returns ("", name) — no namespace, the
// whole string is the base. This is the PHP global-namespace fallback.
func TestSplitQualifiedFunctionName_BareReturnsName(t *testing.T) {
	ns, base := splitQualifiedFunctionName("foo")
	assert.Equal(t, "", ns, "bare name has no namespace")
	assert.Equal(t, "foo", base, "bare name is its own base")
}
