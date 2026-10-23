package crossrepo

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestLexicalFallbackBoundary preserves lexical adjudication before cross-repository discovery.
func TestLexicalFallbackBoundary(t *testing.T) {
	for _, state := range []string{basetypes.LexicalBound, basetypes.LexicalUninitialized, basetypes.LexicalUnknown} {
		require.True(t, lexicalLookupBlocksFallback(&basetypes.Edge{Meta: map[string]any{basetypes.MetaLexicalState: state}}))
	}
	require.False(t, lexicalLookupBlocksFallback(&basetypes.Edge{}))
	require.False(t, lexicalLookupBlocksFallback(&basetypes.Edge{Meta: map[string]any{basetypes.MetaLexicalState: basetypes.LexicalAbsent}}))
}
