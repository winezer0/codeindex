package languages

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// TestJavaExtends_BasicInheritance tests basic extends relationship extraction
func TestJavaExtends_BasicInheritance(t *testing.T) {
	src := []byte(`package com.example;

public class VulnParent {
    public void exec() {}
}

class VulnChild extends VulnParent {
    public void run() {}
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("test.java", src)
	require.NoError(t, err)

	// 验证extends边
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 1, len(extendsEdges), "应该有一个extends边")
	assert.Equal(t, "test.java::VulnChild", extendsEdges[0].From)
	assert.Equal(t, "test.java::VulnParent", extendsEdges[0].To)
	assert.Equal(t, basetypes.EdgeExtends, extendsEdges[0].Kind)
}

// TestJavaExtends_CrossFileParent tests extends to unresolved parent class
func TestJavaExtends_CrossFileParent(t *testing.T) {
	src := []byte(`package com.example;

class VulnChild extends VulnParent {
    public void run() {}
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("test.java", src)
	require.NoError(t, err)

	// 验证extends边指向unresolved
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 1, len(extendsEdges), "应该有一个extends边")
	assert.Equal(t, "test.java::VulnChild", extendsEdges[0].From)
	assert.True(t, strings.HasPrefix(extendsEdges[0].To, "unresolved::"),
		"父类不在当前文件时应该指向unresolved")
	assert.Contains(t, extendsEdges[0].To, "VulnParent")
}

// TestJavaImplements_Interface tests implements relationship extraction
func TestJavaImplements_Interface(t *testing.T) {
	src := []byte(`package com.example;

interface IVulnInterface {
    void execute();
}

class CmdExecImpl implements IVulnInterface {
    public void execute() {}
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("test.java", src)
	require.NoError(t, err)

	// 验证implements边
	var implEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeImplements {
			implEdges = append(implEdges, edge)
		}
	}

	require.Equal(t, 1, len(implEdges), "应该有一个implements边")
	assert.Equal(t, "test.java::CmdExecImpl", implEdges[0].From)
	assert.Equal(t, "test.java::IVulnInterface", implEdges[0].To)
	assert.Equal(t, basetypes.EdgeImplements, implEdges[0].Kind)
}

// TestJavaImplements_MultipleInterfaces tests implementing multiple interfaces
func TestJavaImplements_MultipleInterfaces(t *testing.T) {
	src := []byte(`package com.example;

interface InterfaceA {
    void methodA();
}

interface InterfaceB {
    void methodB();
}

class MultiImpl implements InterfaceA, InterfaceB {
    public void methodA() {}
    public void methodB() {}
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("test.java", src)
	require.NoError(t, err)

	// 验证implements边
	var implEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeImplements {
			implEdges = append(implEdges, edge)
		}
	}

	require.Equal(t, 2, len(implEdges), "应该有两个implements边")

	// 验证两个接口都被正确引用
	var targets []string
	for _, edge := range implEdges {
		targets = append(targets, edge.To)
	}
	assert.Contains(t, targets, "test.java::InterfaceA")
	assert.Contains(t, targets, "test.java::InterfaceB")
}

// TestJavaImplements_CrossFileInterface tests implements to unresolved interface
func TestJavaImplements_CrossFileInterface(t *testing.T) {
	src := []byte(`package com.example;

class CmdExecImpl implements IVulnInterface {
    public void execute() {}
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("test.java", src)
	require.NoError(t, err)

	// 验证implements边指向unresolved
	var implEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeImplements {
			implEdges = append(implEdges, edge)
		}
	}

	require.Equal(t, 1, len(implEdges), "应该有一个implements边")
	assert.Equal(t, "test.java::CmdExecImpl", implEdges[0].From)
	assert.True(t, strings.HasPrefix(implEdges[0].To, "unresolved::"),
		"接口不在当前文件时应该指向unresolved")
	assert.Contains(t, implEdges[0].To, "IVulnInterface")
}

// TestJavaExtendsAndImplements_Combined tests extends + implements combination
func TestJavaExtendsAndImplements_Combined(t *testing.T) {
	src := []byte(`package com.example;

class BaseClass {
    public void baseMethod() {}
}

interface SomeInterface {
    void interfaceMethod();
}

class ChildClass extends BaseClass implements SomeInterface {
    public void interfaceMethod() {}
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("test.java", src)
	require.NoError(t, err)

	// 验证extends边
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 1, len(extendsEdges), "应该有一个extends边")
	assert.Equal(t, "test.java::ChildClass", extendsEdges[0].From)
	assert.Equal(t, "test.java::BaseClass", extendsEdges[0].To)

	// 验证implements边
	var implEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeImplements {
			implEdges = append(implEdges, edge)
		}
	}

	require.Equal(t, 1, len(implEdges), "应该有一个implements边")
	assert.Equal(t, "test.java::ChildClass", implEdges[0].From)
	assert.Equal(t, "test.java::SomeInterface", implEdges[0].To)
}

// TestJavaExtends_VulnDemoRealFiles tests with real vulndemo Java files structure
func TestJavaExtends_VulnDemoRealFiles(t *testing.T) {
	// 测试 vulndemo/javavulnweb/.../common/VulnChild.java 类似结构
	src := []byte(`package com.vulnweb.common;

/**
 * 独立子类，继承 VulnParent
 */
public class VulnChild extends VulnParent {
    public String executeCmd(String cmd) {
        return super.cmdExec(cmd);
    }
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("VulnChild.java", src)
	require.NoError(t, err)

	// 验证extends边
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 1, len(extendsEdges), "VulnChild应该有一个extends边")
	assert.Equal(t, "VulnChild.java::VulnChild", extendsEdges[0].From)
	// VulnParent不在当前文件定义，应该指向unresolved
	assert.Contains(t, extendsEdges[0].To, "VulnParent")
}

// TestJavaExtends_InterfaceImpl tests interface implementation in vulndemo style
func TestJavaExtends_InterfaceImpl(t *testing.T) {
	// 测试 vulndemo/javavulnweb/.../cmd_exec/InterfaceImpl.java 类似结构
	src := []byte(`package com.vulnweb.cmd_exec;

import com.vulnweb.common.VulnChild;
import com.vulnweb.api.VulnInterface;

public class InterfaceImpl extends VulnChild implements VulnInterface {
    @Override
    public String executeCmd(String cmd) {
        return super.executeCmd(cmd);
    }
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("InterfaceImpl.java", src)
	require.NoError(t, err)

	// 验证extends边
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 1, len(extendsEdges), "InterfaceImpl应该有一个extends边")
	assert.Equal(t, "InterfaceImpl.java::InterfaceImpl", extendsEdges[0].From)
	assert.Contains(t, extendsEdges[0].To, "VulnChild")

	// 验证implements边
	var implEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeImplements {
			implEdges = append(implEdges, edge)
		}
	}

	require.Equal(t, 1, len(implEdges), "InterfaceImpl应该有一个implements边")
	assert.Equal(t, "InterfaceImpl.java::InterfaceImpl", implEdges[0].From)
	assert.Contains(t, implEdges[0].To, "VulnInterface")
}

// TestJavaExtends_NoExtends tests class without extends clause
func TestJavaExtends_NoExtends(t *testing.T) {
	src := []byte(`package com.example;

class SimpleClass {
    public void doSomething() {}
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("test.java", src)
	require.NoError(t, err)

	// 验证没有extends边
	for _, edge := range result.Edges {
		assert.NotEqual(t, basetypes.EdgeExtends, edge.Kind,
			"SimpleClass不应该有extends边")
	}
}

// TestJavaExtends_MetaPreserved tests that scope_parent meta is still preserved
func TestJavaExtends_MetaPreserved(t *testing.T) {
	src := []byte(`package com.example;

class VulnChild extends VulnParent {
    public void run() {}
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("test.java", src)
	require.NoError(t, err)

	// 验证VulnChild节点的meta中仍然包含scope_parent
	var childNode *basetypes.Node
	for _, node := range result.Nodes {
		if node.Name == "VulnChild" && node.Kind == basetypes.KindType {
			childNode = node
			break
		}
	}

	require.NotNil(t, childNode, "应该找到VulnChild节点")
	assert.Equal(t, "VulnParent", childNode.Meta["scope_parent"],
		"scope_parent meta应该仍然保留")
}

// TestJavaExtends_PackageHandling tests extends with package prefix
func TestJavaExtends_PackageHandling(t *testing.T) {
	src := []byte(`package com.example;

class ChildService extends com.app.base.BaseService {
    public void run() {}
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("test.java", src)
	require.NoError(t, err)

	// 验证extends边使用短名（去掉包路径）
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 1, len(extendsEdges), "应该有一个extends边")
	// 应该使用短名BaseService而不是完整包路径
	assert.Contains(t, extendsEdges[0].To, "BaseService")
	assert.NotContains(t, extendsEdges[0].To, ".", "不应该包含包路径分隔符")
}

// TestJavaExtends_MultipleClasses tests multiple classes with different inheritance
func TestJavaExtends_MultipleClasses(t *testing.T) {
	src := []byte(`package com.example;

class BaseA {}
class BaseB {}

class ChildA extends BaseA {}
class ChildB extends BaseB {}
class ChildC extends BaseA {}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("test.java", src)
	require.NoError(t, err)

	// 验证extends边数量
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 3, len(extendsEdges), "应该有三个extends边")

	// 验证每个子类都有正确的extends边
	edgeMap := make(map[string]string)
	for _, edge := range extendsEdges {
		edgeMap[edge.From] = edge.To
	}

	assert.Equal(t, "test.java::BaseA", edgeMap["test.java::ChildA"])
	assert.Equal(t, "test.java::BaseB", edgeMap["test.java::ChildB"])
	assert.Equal(t, "test.java::BaseA", edgeMap["test.java::ChildC"])
}

// TestJavaImplements_GenericInterface tests implements with generic interface
func TestJavaImplements_GenericInterface(t *testing.T) {
	src := []byte(`package com.example;

interface Callback<T> {
    void onResult(T result);
}

class StringCallback implements Callback<String> {
    public void onResult(String result) {}
}
`)

	extractor := NewJavaExtractor()
	result, err := extractor.Extract("test.java", src)
	require.NoError(t, err)

	// 验证implements边
	var implEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeImplements {
			implEdges = append(implEdges, edge)
		}
	}

	require.Equal(t, 1, len(implEdges), "应该有一个implements边")
	// 应该去掉泛型参数
	assert.Contains(t, implEdges[0].To, "Callback")
	assert.NotContains(t, implEdges[0].To, "<", "不应该包含泛型参数")
}
