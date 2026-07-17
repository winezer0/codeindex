// Package query 提供基于 graph_store 的图遍历与查询引擎。
//
// Engine 是查询入口，持有 graph_store.Store 并在构造时一次性探测底层
// 实现的可选能力（SymbolSearcher/PageRanker/DeadCodeCandidator 等），
// 供 adapter 按需调用。能力探测遵循"接口断言 + 字段缓存"模式，
// 调用方检查字段非 nil 即可使用，否则降级为通用遍历路径。
package query

import (
	"io"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Engine 查询引擎：持有存储后端 + 已探测的可选能力。
type Engine struct {
	store graph_store.Store

	// 能力探测字段（构造时一次性断言填充，nil 表示后端未实现该能力）
	symbolSearcher   graph_store.SymbolSearcher
	pageRanker       graph_store.PageRanker
	deadCodeCand     graph_store.DeadCodeCandidator
	ifaceImplScanner graph_store.IfaceImplementsScanner
	classHierarchy   graph_store.ClassHierarchyTraverser
	reachableFwd     graph_store.ReachableForwardByKinds
	closer           io.Closer
}

// New 基于任意 graph_store.Store 构造引擎，并探测可选能力。
func New(s graph_store.Store) *Engine {
	e := &Engine{store: s}
	if ss, ok := s.(graph_store.SymbolSearcher); ok {
		e.symbolSearcher = ss
	}
	if pr, ok := s.(graph_store.PageRanker); ok {
		e.pageRanker = pr
	}
	if dc, ok := s.(graph_store.DeadCodeCandidator); ok {
		e.deadCodeCand = dc
	}
	if is, ok := s.(graph_store.IfaceImplementsScanner); ok {
		e.ifaceImplScanner = is
	}
	if ch, ok := s.(graph_store.ClassHierarchyTraverser); ok {
		e.classHierarchy = ch
	}
	if rf, ok := s.(graph_store.ReachableForwardByKinds); ok {
		e.reachableFwd = rf
	}
	if c, ok := s.(io.Closer); ok {
		e.closer = c
	}
	return e
}

// NewFromSQLite 从 SQLite 数据库文件构造引擎。
func NewFromSQLite(path string) (*Engine, error) {
	s, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	return New(s), nil
}

// Store 返回底层存储后端（读写接口）。
func (e *Engine) Store() graph_store.Store { return e.store }

// Close 释放底层资源（若后端实现 io.Closer）。
func (e *Engine) Close() error {
	if e.closer != nil {
		return e.closer.Close()
	}
	return nil
}

// 能力访问器：返回底层可选能力，nil 表示未实现。
// adapter 调用前检查非 nil，否则降级为通用遍历。

func (e *Engine) SymbolSearcher() graph_store.SymbolSearcher         { return e.symbolSearcher }
func (e *Engine) PageRanker() graph_store.PageRanker                 { return e.pageRanker }
func (e *Engine) DeadCodeCandidator() graph_store.DeadCodeCandidator { return e.deadCodeCand }
func (e *Engine) IfaceImplementsScanner() graph_store.IfaceImplementsScanner {
	return e.ifaceImplScanner
}
func (e *Engine) ClassHierarchyTraverser() graph_store.ClassHierarchyTraverser {
	return e.classHierarchy
}
func (e *Engine) ReachableForwardByKinds() graph_store.ReachableForwardByKinds {
	return e.reachableFwd
}

// stubNodeInfo ????????????????
type stubNodeInfo struct {
	pkgName string
	source  string
}

// parseStubNode ???ID????????????????
func parseStubNode(n *basetypes.Node) (stubNodeInfo, bool) {
	if n == nil {
		return stubNodeInfo{}, false
	}
	tn := basetypes.ParseUnifiedNodeID(n.ID)
	info := stubNodeInfo{
		pkgName: tn.PkgName,
		source:  stubNodeSource(n),
	}
	if info.pkgName == "" {
		info.pkgName = legacyStubPkgName(n.ID)
	}
	if info.pkgName == "" && info.source == "" {
		return stubNodeInfo{}, false
	}
	return info, true
}

func stubNodeSource(n *basetypes.Node) string {
	if n == nil {
		return ""
	}
	switch {
	case strings.HasPrefix(n.ID, "std::"), strings.Contains(n.ID, "::std::"), strings.HasPrefix(n.ID, "external-call::stdlib::"):
		return basetypes.SourceStd
	case strings.HasPrefix(n.ID, "dep::"), strings.HasPrefix(n.ID, "ext::"), strings.HasPrefix(n.ID, "external-call::dep::"), strings.HasPrefix(n.ID, "external-call::ext::"):
		return basetypes.SourceDep
	}
	// New format: external nodes have PkgName but no FilePath
	tn := basetypes.ParseUnifiedNodeID(n.ID)
	if tn.PkgName != "" && tn.FilePath == "" {
		return basetypes.SourceDep
	}
	if n.Meta != nil {
		if external, ok := n.Meta[basetypes.MetaIsExternal].(bool); ok && external {
			return basetypes.SourceDep
		}
	}
	return ""
}

func legacyStubPkgName(id string) string {
	switch {
	case strings.HasPrefix(id, "std::"):
		rest := strings.TrimPrefix(id, "std::")
		if idx := strings.LastIndex(rest, "::"); idx > 0 {
			return rest[:idx]
		}
	case strings.HasPrefix(id, "dep::"):
		rest := strings.TrimPrefix(id, "dep::")
		if idx := strings.LastIndex(rest, "::"); idx > 0 {
			return rest[:idx]
		}
	case strings.HasPrefix(id, "ext::"):
		rest := strings.TrimPrefix(id, "ext::")
		if idx := strings.LastIndex(rest, "::"); idx > 0 {
			return rest[:idx]
		}
	}
	return ""
}

// ResolveStub 按完整导入路径 + 符号短名精确解析外部包存根节点 ID（结构化入口）。
//
// 匹配规则：存根节点 ID 的 StubRest == packagePath + "::" + symbolName。
// 例：ResolveStub("os/exec", "Command") 匹配 "std::os/exec::Command"
//
//	（StubRest 截取后恰好为 "os/exec::Command"）。
//
// 这是消解同名歧义的关键：DangerousFunc 提供完整 Package（os/exec）+ Name（Command），
// 可精确定位唯一存根，不受项目内同名函数干扰，也不在多个同名存根间随机取首。
// 第三方包存根（dep::<path>::<sym>）当前不被 basetypes.IsExternalSource 识别，仅匹配
// stdlib/builtin/external_call/module 四类合法存根；dangerous 清单全为 stdlib，覆盖无虞。
//
// 找不到返回 NodeNotFoundError；调用方据此降级为字符串解析。
func (e *Engine) ResolveStub(packagePath, symbolName string) (string, error) {
	if packagePath == "" || symbolName == "" {
		return "", ErrEmptySymbol
	}
	want := packagePath + "::" + symbolName
	for _, n := range e.store.FindNodesByName(symbolName) {
		stub, ok := parseStubNode(n)
		if !ok || !basetypes.IsExternalSource(stub.source) || stub.pkgName == "" {
			continue
		}
		if stub.pkgName == packagePath {
			return n.ID, nil
		}
	}
	return "", &NodeNotFoundError{Query: want}
}

// resolveStubByAlias 按短包别名 + 符号名后缀匹配存根（字符串入口的降级匹配）。
//
// 用户/规则可能用导入别名形式查询，如 "exec.Command"（exec 是 import 别名，
// 而存根 ID 用完整路径 os/exec）。此时无法做 StubRest 精确等值，改用后缀匹配：
// 存根 StubRest 以 alias+"::"+symbolName 结尾。
// 例：exec.Command → 后缀 "exec::Command" → 命中 StubRest="os/exec::Command"。
//
// 短别名后缀仍可能多义（不同完整路径同尾缀，如 a/exec 与 os/exec），
// 但远优于"任意同名存根取首"：至少约束了符号名 + 包尾段。
// 欲彻底消歧应使用结构化字段走 ResolveStub 全路径精确匹配。
func (e *Engine) resolveStubByAlias(pkgAlias, symbolName string) (string, error) {
	if pkgAlias == "" || symbolName == "" {
		return "", ErrEmptySymbol
	}
	for _, n := range e.store.FindNodesByName(symbolName) {
		stub, ok := parseStubNode(n)
		if !ok || !basetypes.IsExternalSource(stub.source) || stub.pkgName == "" {
			continue
		}
		if strings.HasSuffix(stub.pkgName, pkgAlias) {
			return n.ID, nil
		}
	}
	return "", &NodeNotFoundError{Query: pkgAlias + "::" + symbolName}
}

// resolveNodeID 按名称或 ID 解析为节点 ID。
// 解析顺序（准确度优先，宁可多关联不可漏）：
//  1. 节点 ID 直查（最精确）
//  2. 完整限定名直查（QualName 精确）
//  3. 精确名称查询（Name 精确）
//  4. package.Func 形式：按短别名+符号后缀匹配存根（仅外部包，消解同名歧义）
//  5. 子串包含（最宽松，名称推断）
//
// 步骤4 是"外部包调用要排除"的精准实现：用户用 package.Func 形式查询时，
// 意图是查外部包函数，故只匹配存根节点，不关联项目内同名函数。
// 匹配按 StubRest 后缀（alias::symbol）而非任意同名存根，进一步消歧。
// 多义残留由调用方按 Tier/MinTier 过滤复核。
func (e *Engine) resolveNodeID(nameOrID string) (string, error) {
	if nameOrID == "" {
		return "", ErrEmptySymbol
	}
	if n := e.store.GetNode(nameOrID); n != nil {
		return n.ID, nil
	}
	if n := e.store.GetNodeByQualName(nameOrID); n != nil {
		return n.ID, nil
	}
	if ns := e.store.FindNodesByName(nameOrID); len(ns) > 0 {
		return ns[0].ID, nil
	}
	// package.Func 或 pkg.Type.Method 形式：按最后一段切出 短别名+符号名，
	// 后缀匹配存根节点（仅外部包/标准库），避免关联到项目内同名函数导致误报。
	// 例：exec.Command → alias="exec", symbol="Command" → 命中 std::os/exec::Command
	//   （StubRest "os/exec::Command" 以 "exec::Command" 结尾）。
	if idx := strings.LastIndex(nameOrID, "."); idx >= 0 && idx < len(nameOrID)-1 {
		if id, err := e.resolveStubByAlias(nameOrID[:idx], nameOrID[idx+1:]); err == nil {
			return id, nil
		}
	}
	if ns := e.store.FindNodesByNameContaining(nameOrID, 1); len(ns) > 0 {
		return ns[0].ID, nil
	}
	return "", &NodeNotFoundError{Query: nameOrID}
}

// nodeByID 取节点，不存在返回 nil。
func (e *Engine) nodeByID(id string) *basetypes.Node {
	return e.store.GetNode(id)
}
