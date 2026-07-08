package languages

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestJavaScriptExtends_SimpleInheritance(t *testing.T) {
	extractor := NewJavaScriptExtractor()

	src := []byte(`const VulnParent = require('./VulnParent');

class VulnChild extends VulnParent {
  execCmd(input) {
    return this.cmdExecExternal(input);
  }
}

module.exports = VulnChild;
`)

	res, err := extractor.Extract("common/VulnChild.js", src)
	assert.NoError(t, err)

	t.Logf("Nodes: %d, Edges: %d", len(res.Nodes), len(res.Edges))

	edgeKinds := make(map[string]int)
	for _, edge := range res.Edges {
		edgeKinds[string(edge.Kind)]++
		if string(edge.Kind) == "extends" {
			t.Logf("EXTENDS EDGE: %s -> %s (line %d)", edge.From, edge.To, edge.Line)
		}
	}

	t.Logf("Edge kinds: %+v", edgeKinds)

	assert.Contains(t, edgeKinds, "extends", "应该有extends边")
	assert.Equal(t, 1, edgeKinds["extends"], "应该有1个extends边")

	var foundExtends bool
	for _, edge := range res.Edges {
		if string(edge.Kind) == "extends" {
			assert.Equal(t, "common/VulnChild.js::VulnChild", edge.From)
			assert.Contains(t, edge.To, "VulnParent")
			assert.Equal(t, 3, edge.Line)
			foundExtends = true
		}
	}
	assert.True(t, foundExtends, "应该找到VulnChild extends VulnParent")
}

func TestJavaScriptExtends_SameFileInheritance(t *testing.T) {
	extractor := NewJavaScriptExtractor()

	src := []byte(`class Parent {
  parentMethod() {
    console.log("parent");
  }
}

class Child extends Parent {
  childMethod() {
    this.parentMethod();
  }
}

module.exports = Child;
`)

	res, err := extractor.Extract("test.js", src)
	assert.NoError(t, err)

	t.Logf("Nodes: %d, Edges: %d", len(res.Nodes), len(res.Edges))

	var foundExtends bool
	for _, edge := range res.Edges {
		if string(edge.Kind) == "extends" {
			assert.Equal(t, "test.js::Child", edge.From)
			assert.Equal(t, "test.js::Parent", edge.To)
			foundExtends = true
		}
	}
	assert.True(t, foundExtends, "应该找到Child extends Parent")
}

func TestJavaScriptExtends_MemberExpression(t *testing.T) {
	extractor := NewJavaScriptExtractor()

	src := []byte(`const Base = require('./base');

class Child extends Base.Parent {
  method() {
    // implementation
  }
}

module.exports = Child;
`)

	res, err := extractor.Extract("Child.js", src)
	assert.NoError(t, err)

	t.Logf("Nodes: %d, Edges: %d", len(res.Nodes), len(res.Edges))

	var foundExtends bool
	for _, edge := range res.Edges {
		if string(edge.Kind) == "extends" {
			assert.Equal(t, "Child.js::Child", edge.From)
			assert.Equal(t, "unresolved::Parent", edge.To)
			foundExtends = true
		}
	}
	assert.True(t, foundExtends, "应该找到extends边，且正确提取标识符")
}

func TestJavaScriptExtends_RealWorldVulnChild(t *testing.T) {
	extractor := NewJavaScriptExtractor()

	src := []byte(`const VulnParent = require('./VulnParent');

class VulnChild extends VulnParent {
  /**
   * Execute command externally
   */
  executeCommand(cmd) {
    return this.processCommand(cmd);
  }
}

module.exports = VulnChild;
`)

	res, err := extractor.Extract("VulnChild.js", src)
	assert.NoError(t, err)
	assert.NotNil(t, res)
}
