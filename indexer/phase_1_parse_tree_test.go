package indexer

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/parser/basetypes"
)

type trackingTree struct {
	releases int
}

func (t *trackingTree) Source() []byte        { return nil }
func (t *trackingTree) Lang() string          { return "go" }
func (t *trackingTree) HasParseErrors() bool  { return false }
func (t *trackingTree) CountParseErrors() int { return 0 }
func (t *trackingTree) Acquire()              {}
func (t *trackingTree) Release()              { t.releases++ }
func (t *trackingTree) Close()                { t.Release() }
func TestReleaseResultTree(t *testing.T) {
	parsedTree := &trackingTree{}
	result := &basetypes.ExtractionResult{Tree: parsedTree}
	releaseResultTree(result)
	// Early release and deferred error-path cleanup must release native storage once.
	releaseResultTree(result)
	assert.Equal(t, 1, parsedTree.releases)
	assert.Nil(t, result.Tree)
}
