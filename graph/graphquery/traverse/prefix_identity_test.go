package traverse

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestQueryPrefixIdentityMatchesOriginal pins byte identity across decimal boundaries and delimiter content.
func TestQueryPrefixIdentityMatchesOriginal(t *testing.T) {
	inputs := [][]string{nil, {}, {""}, {"a", "bc"}, {"a\x00b", "c:d"}, {"路径", "callback"}}
	for _, length := range []int{9, 10, 99, 100, 999, 1000, 9999, 10000} {
		inputs = append(inputs, []string{strings.Repeat("n", length), "last"})
	}
	for _, ids := range inputs {
		var original strings.Builder
		for _, id := range ids {
			original.WriteString(strconv.Itoa(len(id)))
			original.WriteByte(':')
			original.WriteString(id)
		}
		require.Equal(t, original.String(), queryPrefixIdentity(ids))
	}
}

// FuzzQueryPrefixIdentity checks the frozen original encoding independently of input character restrictions.
func FuzzQueryPrefixIdentity(f *testing.F) {
	f.Add("source", "owner")
	f.Add("", "")
	f.Add("a\x00b", "c:d")
	f.Fuzz(func(t *testing.T, first, second string) {
		ids := []string{first, second}
		var original strings.Builder
		for _, id := range ids {
			original.WriteString(strconv.Itoa(len(id)))
			original.WriteByte(':')
			original.WriteString(id)
		}
		require.Equal(t, original.String(), queryPrefixIdentity(ids))
	})
}
