package crossrepo

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// identifierFromTarget 从未解析的边 target 中提取符号名。
func identifierFromTarget(target string) string {
	switch {
	case strings.HasPrefix(target, "*."):
		return strings.TrimPrefix(target, "*.")
	case strings.HasPrefix(target, "extern::"):
		spec := strings.TrimPrefix(target, "extern::")
		sep := strings.LastIndex(spec, "::")
		if sep < 0 {
			return ""
		}
		return spec[sep+2:]
	case strings.HasPrefix(target, "import::"),
		strings.HasPrefix(target, "pyrel::"),
		strings.HasPrefix(target, "grpc::"):
		return ""
	default:
		return target
	}
}

// edgeReceiverType 从 Edge.Meta 提取 receiver_type。
func edgeReceiverType(e *basetypes.Edge) string {
	if e.Meta == nil {
		return ""
	}
	if rt, ok := e.Meta["receiver_type"].(string); ok {
		return rt
	}
	return ""
}

// nodeReceiverType 从方法 Node 提取接收器类型。优先读 TypeName，其次读 Meta。
func nodeReceiverType(n *basetypes.Node) string {
	if n.TypeName != "" {
		return n.TypeName
	}
	if n.Meta == nil {
		return ""
	}
	if rt, ok := n.Meta[basetypes.MetaReceiver].(string); ok {
		return rt
	}
	return ""
}

// lastPathComponent 返回路径的最后一段。
func lastPathComponent(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

// dirMatchesImport 检查目录路径是否匹配导入路径（精确或后缀匹配）。
func dirMatchesImport(dir, importPath string) bool {
	if dir == "" || importPath == "" {
		return false
	}
	return dir == importPath || strings.HasSuffix(importPath, "/"+dir)
}

// rewriteNpmAliasImport 对有 npm-alias 的 import specifier 进行重写。
func rewriteNpmAliasImport(fn NpmAliasResolver, callerFile, importPath string) (string, bool) {
	if fn == nil || callerFile == "" || importPath == "" {
		return importPath, false
	}
	if real := fn(callerFile, importPath); real != "" && real != importPath {
		return real, true
	}
	return importPath, false
}

// npmPackagePrefix 返回 npm import specifier 中包名部分。
func npmPackagePrefix(specifier string) string {
	if strings.HasPrefix(specifier, "@") {
		first := strings.IndexByte(specifier, '/')
		if first < 0 {
			return ""
		}
		second := strings.IndexByte(specifier[first+1:], '/')
		if second < 0 {
			return ""
		}
		return specifier[:first+1+second]
	}
	if i := strings.IndexByte(specifier, '/'); i >= 0 {
		return specifier[:i]
	}
	return ""
}

// extractModulePath 从节点 ID 提取模块路径（用于 dep:: contract 节点）。
func extractModulePath(id string) string {
	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.PkgName != "" && tn.Source == basetypes.SourceExt {
		return tn.PkgName
	}
	return ""
}

// IsBareNameCallTarget 检查 target 是否仅为裸名调用占位符。
func IsBareNameCallTarget(target string) bool {
	rest, ok := strings.CutPrefix(target, unresolvedPrefix)
	if !ok || rest == "" {
		return false
	}
	rest = strings.TrimPrefix(rest, "*.")
	if rest == "" {
		return false
	}
	return !strings.Contains(rest, "::")
}

// IsCallLikeEdge 检查边类型是否为需要跨包保护的调用/引用。
func IsCallLikeEdge(k basetypes.EdgeKind) bool {
	return k == basetypes.EdgeCalls || k == basetypes.EdgeReferences
}
