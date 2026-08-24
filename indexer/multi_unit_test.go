package indexer

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// TestMultiIndexer_WorkspaceForRepo verifies reverse lookup.
func TestMultiIndexer_WorkspaceForRepo(t *testing.T) {
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	mi := NewMultiIndexer(g, reg, zap.NewNop())

	// Registered via RegisterWorkspace
	mi.RegisterWorkspace("myapp", []string{"frontend", "backend"})

	ws := mi.workspaceForRepo("frontend")
	assert.Equal(t, "myapp", ws)

	ws = mi.workspaceForRepo("unknown")
	assert.Empty(t, ws)
}
