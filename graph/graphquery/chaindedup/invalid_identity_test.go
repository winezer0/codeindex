package chaindedup

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestInvalidRelationsCannotEstablishCoverage keeps evidence with missing or misaligned identities.
func TestInvalidRelationsCannotEstablishCoverage(t *testing.T) {
	for _, relations := range [][]Relation{
		{{Identity: ""}},
		{{Identity: "first"}, {Identity: "extra"}},
	} {
		for _, policy := range []RetentionPolicy{RetentionSemanticDedup, RetentionCoveredPathDedup} {
			candidates := []Candidate{
				{Nodes: []string{"a", "b"}, Relations: relations},
				{Nodes: []string{"a", "b"}, Relations: relations},
			}
			indexes, err := Retain(candidates, policy)
			require.NoError(t, err)
			require.Len(t, indexes, 2)
		}
	}
}
