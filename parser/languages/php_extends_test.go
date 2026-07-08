package languages

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// TestPHPExtends_BasicInheritance tests basic extends relationship extraction
func TestPHPExtends_BasicInheritance(t *testing.T) {
	src := []byte(`<?php
class VulnParent {
    public function exec() {}
}

class VulnChild extends VulnParent {
    public function run() {}
}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("test.php", src)
	require.NoError(t, err)

	// 验证extends边
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 1, len(extendsEdges), "应该有一个extends边")
	assert.Equal(t, "test.php::VulnChild", extendsEdges[0].From)
	assert.Equal(t, "test.php::VulnParent", extendsEdges[0].To)
	assert.Equal(t, basetypes.EdgeExtends, extendsEdges[0].Kind)
}

// TestPHPExtends_CrossFileParent tests extends to unresolved parent class
func TestPHPExtends_CrossFileParent(t *testing.T) {
	src := []byte(`<?php
class VulnChild extends VulnParent {
    public function run() {}
}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("test.php", src)
	require.NoError(t, err)

	// 验证extends边指向unresolved
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 1, len(extendsEdges), "应该有一个extends边")
	assert.Equal(t, "test.php::VulnChild", extendsEdges[0].From)
	assert.True(t, strings.HasPrefix(extendsEdges[0].To, "unresolved::"),
		"父类不在当前文件时应该指向unresolved")
	assert.Contains(t, extendsEdges[0].To, "VulnParent")
}

// TestPHPImplements_Interface tests implements relationship extraction
func TestPHPImplements_Interface(t *testing.T) {
	src := []byte(`<?php
interface IVulnInterface {
    public function execute();
}

class CmdExecImpl implements IVulnInterface {
    public function execute() {}
}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("test.php", src)
	require.NoError(t, err)

	// 验证implements边
	var implEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeImplements {
			implEdges = append(implEdges, edge)
		}
	}

	require.Equal(t, 1, len(implEdges), "应该有一个implements边")
	assert.Equal(t, "test.php::CmdExecImpl", implEdges[0].From)
	assert.Equal(t, "test.php::IVulnInterface", implEdges[0].To)
	assert.Equal(t, basetypes.EdgeImplements, implEdges[0].Kind)
}

// TestPHPImplements_MultipleInterfaces tests implementing multiple interfaces
func TestPHPImplements_MultipleInterfaces(t *testing.T) {
	src := []byte(`<?php
interface InterfaceA {
    public function methodA();
}

interface InterfaceB {
    public function methodB();
}

class MultiImpl implements InterfaceA, InterfaceB {
    public function methodA() {}
    public function methodB() {}
}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("test.php", src)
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
	assert.Contains(t, targets, "test.php::InterfaceA")
	assert.Contains(t, targets, "test.php::InterfaceB")
}

// TestPHPImplements_CrossFileInterface tests implements to unresolved interface
func TestPHPImplements_CrossFileInterface(t *testing.T) {
	src := []byte(`<?php
class CmdExecImpl implements IVulnInterface {
    public function execute() {}
}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("test.php", src)
	require.NoError(t, err)

	// 验证implements边指向unresolved
	var implEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeImplements {
			implEdges = append(implEdges, edge)
		}
	}

	require.Equal(t, 1, len(implEdges), "应该有一个implements边")
	assert.Equal(t, "test.php::CmdExecImpl", implEdges[0].From)
	assert.True(t, strings.HasPrefix(implEdges[0].To, "unresolved::"),
		"接口不在当前文件时应该指向unresolved")
	assert.Contains(t, implEdges[0].To, "IVulnInterface")
}

// TestPHPExtendsAndImplements_Combined tests extends + implements combination
func TestPHPExtendsAndImplements_Combined(t *testing.T) {
	src := []byte(`<?php
class BaseClass {
    public function baseMethod() {}
}

interface SomeInterface {
    public function interfaceMethod();
}

class ChildClass extends BaseClass implements SomeInterface {
    public function interfaceMethod() {}
}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("test.php", src)
	require.NoError(t, err)

	// 验证extends边
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 1, len(extendsEdges), "应该有一个extends边")
	assert.Equal(t, "test.php::ChildClass", extendsEdges[0].From)
	assert.Equal(t, "test.php::BaseClass", extendsEdges[0].To)

	// 验证implements边
	var implEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeImplements {
			implEdges = append(implEdges, edge)
		}
	}

	require.Equal(t, 1, len(implEdges), "应该有一个implements边")
	assert.Equal(t, "test.php::ChildClass", implEdges[0].From)
	assert.Equal(t, "test.php::SomeInterface", implEdges[0].To)
}

// TestPHPExtends_VulnDemoRealFiles tests with real vulndemo PHP files
func TestPHPExtends_VulnDemoRealFiles(t *testing.T) {
	// 测试 vulndemo/phpvulnweb/common/VulnChild.php 类似结构
	src := []byte(`<?php
require_once __DIR__ . '/VulnParent.php';

class VulnChild extends VulnParent {
    /**
     * 执行命令
     * @param string $cmd
     * @return string
     */
    public function runCommand($cmd) {
        return $this->executeCommand($cmd);
    }
}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("VulnChild.php", src)
	require.NoError(t, err)

	// 验证extends边
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 1, len(extendsEdges), "VulnChild应该有一个extends边")
	assert.Equal(t, "VulnChild.php::VulnChild", extendsEdges[0].From)
	// VulnParent不在当前文件定义，应该指向unresolved
	assert.Contains(t, extendsEdges[0].To, "VulnParent")
}

// TestPHPExtends_InterfaceImpl tests interface implementation in vulndemo style
func TestPHPExtends_InterfaceImpl(t *testing.T) {
	// 测试 vulndemo/phpvulnweb/cmd_exec/InterfaceImpl.php 类似结构
	src := []byte(`<?php
require_once __DIR__ . '/../interface/VulnInterface.php';

class CmdExecImpl implements VulnInterface {
    public function execute($input) {
        // 实现接口方法
        return $this->processInput($input);
    }
    
    private function processInput($input) {
        return $input;
    }
}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("InterfaceImpl.php", src)
	require.NoError(t, err)

	// 验证implements边
	var implEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeImplements {
			implEdges = append(implEdges, edge)
		}
	}

	require.Equal(t, 1, len(implEdges), "CmdExecImpl应该有一个implements边")
	assert.Equal(t, "InterfaceImpl.php::CmdExecImpl", implEdges[0].From)
	// VulnInterface不在当前文件定义，应该指向unresolved
	assert.Contains(t, implEdges[0].To, "VulnInterface")
}

// TestPHPExtends_NoExtends tests class without extends clause
func TestPHPExtends_NoExtends(t *testing.T) {
	src := []byte(`<?php
class SimpleClass {
    public function doSomething() {}
}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("test.php", src)
	require.NoError(t, err)

	// 验证没有extends边
	for _, edge := range result.Edges {
		assert.NotEqual(t, basetypes.EdgeExtends, edge.Kind,
			"SimpleClass不应该有extends边")
	}
}

// TestPHPExtends_MetaPreserved tests that scope_parent meta is still preserved
func TestPHPExtends_MetaPreserved(t *testing.T) {
	src := []byte(`<?php
class VulnChild extends VulnParent {
    public function run() {}
}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("test.php", src)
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

// TestPHPExtends_NamespaceHandling tests extends with namespace prefix
func TestPHPExtends_NamespaceHandling(t *testing.T) {
	src := []byte(`<?php
namespace App\Services;

class ChildService extends \App\Base\BaseService {
    public function run() {}
}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("test.php", src)
	require.NoError(t, err)

	// 验证extends边使用短名（去掉命名空间前缀）
	var extendsEdges []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge.Kind == basetypes.EdgeExtends {
			extendsEdges = append(extendsEdges, edge)
		}
	}

	require.Equal(t, 1, len(extendsEdges), "应该有一个extends边")
	// 应该使用短名BaseService而不是完整命名空间
	assert.Contains(t, extendsEdges[0].To, "BaseService")
	assert.NotContains(t, extendsEdges[0].To, `\`, "不应该包含命名空间分隔符")
}

// TestPHPExtends_MultipleClasses tests multiple classes with different inheritance
func TestPHPExtends_MultipleClasses(t *testing.T) {
	src := []byte(`<?php
class BaseA {}
class BaseB {}

class ChildA extends BaseA {}
class ChildB extends BaseB {}
class ChildC extends BaseA {}
`)

	extractor := NewPHPExtractor()
	result, err := extractor.Extract("test.php", src)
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

	assert.Equal(t, "test.php::BaseA", edgeMap["test.php::ChildA"])
	assert.Equal(t, "test.php::BaseB", edgeMap["test.php::ChildB"])
	assert.Equal(t, "test.php::BaseA", edgeMap["test.php::ChildC"])
}
