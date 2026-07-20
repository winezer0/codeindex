// Package entrypoints identifies framework entry points in source files.
//
// Entry points are symbols/files that are only ever invoked by the framework
// runtime, never directly by business code (e.g. Alembic migrations, Next.js
// pages, ASP.NET hosts, Spring controllers). Without marking them, dead-code
// analysis would falsely flag this code as unreachable.
package entrypoints

import (
	"path"
	"strings"
	"sync"

	"github.com/winezer0/parser/basetypes"
)

// Input 表示一次单文件入口点检测所需的数据。
// 参数 RelPath 为仓库相对路径，Lang 为语言名，Src 为可选源码内容；
// 返回值由具体 Detector 写入 Nodes 的 Meta 字段。
type Input struct {
	RelPath string
	Lang    string
	Src     []byte
	Nodes   []*basetypes.Node
	Edges   []*basetypes.Edge
}

// Detector 定义可注册的框架入口点检测器。
// Supports 判断语言是否支持，Detect 返回新增入口点标记数量。
type Detector interface {
	Supports(lang string) bool
	Detect(input Input) int
}

// Meta tags written to node Meta maps.
const (
	MetaEntryKind  = "entry_point_kind"
	MetaEntryKinds = "entry_point_kinds"
)

var (
	registryMu sync.RWMutex
	registry   = defaultDetectors()
)

// Register 注册一个入口点检测器。
// 参数 d 为检测器实现；nil 检测器会被忽略。
func Register(d Detector) {
	if d == nil {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	registry = append(registry, d)
}

// Detect 运行单文件入口点检测。
// 参数 relPath 为仓库相对路径，lang 为语言名；返回值为新增入口点标记数量。
func Detect(relPath, lang string, nodes []*basetypes.Node, edges []*basetypes.Edge) int {
	return DetectWithSource(relPath, lang, nil, nodes, edges)
}

// DetectWithSource 使用可选源码运行单文件入口点检测。
// 参数 relPath 为仓库相对路径，lang 为语言名，src 为文件源码；
// 返回值为新增入口点标记数量。
func DetectWithSource(relPath, lang string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) int {
	input := Input{
		RelPath: normalizePath(relPath),
		Lang:    strings.ToLower(strings.TrimSpace(lang)),
		Src:     src,
		Nodes:   nodes,
		Edges:   edges,
	}

	total := 0
	for _, detector := range registeredDetectors() {
		if detector.Supports(input.Lang) {
			total += detector.Detect(input)
		}
	}
	return total
}

// IsEntryPoint 判断节点是否已被标记为框架入口点。
// 参数 n 为待检查节点；返回值表示 entry_point_kind 是否非空。
func IsEntryPoint(n *basetypes.Node) bool {
	return EntryPointKind(n) != ""
}

// EntryPointKind 返回节点的主入口点类型。
// 参数 n 为待检查节点；返回值为空表示不是入口点。
func EntryPointKind(n *basetypes.Node) string {
	if n == nil || n.Meta == nil {
		return ""
	}
	kind, _ := n.Meta[MetaEntryKind].(string)
	return kind
}

// EntryPointKinds 返回节点的全部入口点类型。
// 参数 n 为待检查节点；返回值按写入顺序排列。
func EntryPointKinds(n *basetypes.Node) []string {
	if n == nil || n.Meta == nil {
		return nil
	}
	return metaKinds(n.Meta[MetaEntryKinds], EntryPointKind(n))
}

func defaultDetectors() []Detector {
	return []Detector{
		alembicDetector{},
		nextJSDetector{},
		aspNetDetector{},
		javaDetector{},
	}
}

func registeredDetectors() []Detector {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]Detector, len(registry))
	copy(out, registry)
	return out
}

func normalizePath(relPath string) string {
	return path.Clean(strings.ReplaceAll(relPath, "\\", "/"))
}
