package languages

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGroovyRegexEnhancements(t *testing.T) {
	extractor := NewGroovyExtractor()

	src := []byte(`package test

import common.VulnParent
import traits.VulnTrait

class VulnChild extends VulnParent implements VulnTrait {
    
    void childMethod() {
        parentMethod()
        traitMethod()
        anotherCall("test")
    }
    
    void anotherMethod() {
        childMethod()
        someOtherCall()
    }
}

class AnotherClass {
    void standaloneFunc() {
        helper()
    }
}
`)

	res, err := extractor.Extract("test.groovy", src)
	assert.NoError(t, err)

	t.Logf("Nodes: %d, Edges: %d", len(res.Nodes), len(res.Edges))

	edgeKinds := make(map[string]int)
	for _, edge := range res.Edges {
		edgeKinds[string(edge.Kind)]++
		t.Logf("Edge: %s -> %s (%s, line %d)", edge.From, edge.To, edge.Kind, edge.Line)
	}

	t.Logf("Edge kinds: %+v", edgeKinds)

	assert.Contains(t, edgeKinds, "imports", "应该有imports边")
	assert.Equal(t, 2, edgeKinds["imports"], "应该有2个import")

	assert.Contains(t, edgeKinds, "extends", "应该有extends边")
	assert.Equal(t, 1, edgeKinds["extends"], "应该有1个extends")

	assert.Contains(t, edgeKinds, "implements", "应该有implements边")
	assert.Equal(t, 1, edgeKinds["implements"], "应该有1个implements")

	assert.Contains(t, edgeKinds, "member_of", "应该有member_of边")
	assert.GreaterOrEqual(t, edgeKinds["member_of"], 3, "应该有至少3个member_of")

	assert.Contains(t, edgeKinds, "calls", "应该有calls边")
	assert.GreaterOrEqual(t, edgeKinds["calls"], 5, "应该有至少5个calls")

	var foundExtends bool
	for _, edge := range res.Edges {
		if string(edge.Kind) == "extends" {
			assert.Equal(t, "test.groovy::VulnChild", edge.From)
			assert.Equal(t, "unresolved::VulnParent", edge.To)
			foundExtends = true
		}
	}
	assert.True(t, foundExtends, "应该找到VulnChild extends VulnParent")

	var foundMemberOf bool
	for _, edge := range res.Edges {
		if string(edge.Kind) == "member_of" && edge.From == "test.groovy::VulnChild.childMethod" {
			assert.Equal(t, "test.groovy::VulnChild", edge.To)
			foundMemberOf = true
		}
	}
	assert.True(t, foundMemberOf, "应该找到childMethod member_of VulnChild")

	var foundParentMethodCall bool
	for _, edge := range res.Edges {
		if string(edge.Kind) == "calls" && edge.From == "test.groovy::VulnChild.childMethod" && edge.To == "unresolved::parentMethod" {
			foundParentMethodCall = true
		}
	}
	assert.True(t, foundParentMethodCall, "应该找到childMethod调用parentMethod")
}

func TestGroovyKeywordExclusion(t *testing.T) {
	extractor := NewGroovyExtractor()

	src := []byte(`package test

class TestClass {
    void testMethod() {
        if (true) {
            println("test")
        }
        def x = new SomeClass()
        return x
    }
}
`)

	res, err := extractor.Extract("test.groovy", src)
	assert.NoError(t, err)

	for _, edge := range res.Edges {
		if string(edge.Kind) == "calls" {
			assert.NotContains(t, []string{"if", "println", "new", "def", "return"}, edge.To,
				"关键字不应被识别为调用")
		}
	}
}

func TestGroovyTraitDetection(t *testing.T) {
	extractor := NewGroovyExtractor()

	src := []byte(`package test

import traits.Trait1
import traits.Trait2
import traits.Trait3

class MultiTraitImpl implements Trait1, Trait2, Trait3 {
    void testMethod() {
        trait1Method()
        trait2Method()
        trait3Method()
    }
}
`)

	res, err := extractor.Extract("test.groovy", src)
	assert.NoError(t, err)

	implementsCount := 0
	for _, edge := range res.Edges {
		if string(edge.Kind) == "implements" {
			implementsCount++
			t.Logf("implements: %s -> %s", edge.From, edge.To)
		}
	}
	assert.Equal(t, 3, implementsCount, "应该有3个implements边（Trait1, Trait2, Trait3）")
}
