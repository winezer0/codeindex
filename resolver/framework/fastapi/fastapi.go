// Package fastapi 提供 FastAPI 框架依赖注入和路由解析。
package fastapi

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/framework"
	"github.com/winezer0/parser/basetypes"
)

var (
	// depDirs FastAPI 依赖目录约定。
	depDirs = []string{"/dependencies/", "/deps/", "/core/"}
	// routerDirs FastAPI 路由器目录约定。
	routerDirs = []string{"/routers/", "/api/", "/routes/", "/endpoints/"}
)

// Resolver 实现 FastAPI 框架的依赖/路由解析。
type Resolver struct {
	framework.BaseResolver
}

// New 创建 FastAPI 框架解析器。
func New() *Resolver {
	return &Resolver{
		BaseResolver: framework.NewBaseResolver("fastapi-deps"),
	}
}

// Resolve 执行 FastAPI 依赖/路由解析，返回绑定边数量。
func (r *Resolver) Resolve(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	resolved := 0
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeReferences} {
		for e := range g.EdgesByKind(kind) {
			if e == nil || e.Meta != nil || !basetypes.IsUnresolvedTarget(e.To) {
				continue
			}

			var preferDirs []string
			switch via, _ := e.Meta["via"].(string); via {
			case "fastapi.Depends":
				preferDirs = depDirs
			case "fastapi.router":
				preferDirs = routerDirs
			default:
				continue
			}

			name := basetypes.UnresolvedName(e.To)
			if strings.ContainsRune(name, '.') {
				continue
			}

			fromFile := ""
			if n := g.GetNode(e.From); n != nil {
				fromFile = n.FilePath
			}
			if !strings.HasSuffix(fromFile, ".py") {
				continue
			}

			targetID, conf := r.resolveByConvention(g, name, preferDirs, fromFile)
			if targetID == "" {
				continue
			}

			e.To = targetID
			e.Confidence = conf
			e.ConfidenceLabel = "INFERRED"
			e.Origin = basetypes.OriginASTInferred
			if e.Meta == nil {
				e.Meta = map[string]any{}
			}
			e.Meta["resolution"] = "fastapi_convention"
			resolved++
		}
	}
	return resolved
}

// resolveByConvention 按目录约定解析符号。
func (r *Resolver) resolveByConvention(g graph_store.Store, name string, preferDirs []string, fromFile string) (string, float64) {
	bestID := ""
	bestConf := 0.0

	for n := range g.NodesByKind(basetypes.KindFunction) {
		if n == nil || n.Name != name {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(n.FilePath))
		for _, d := range preferDirs {
			if strings.Contains(dir, d) {
				conf := 0.6
				if strings.HasPrefix(dir, filepath.ToSlash(filepath.Dir(fromFile))) {
					conf = 0.75 // 同目录优先
				}
				if conf > bestConf {
					bestConf = conf
					bestID = n.ID
				}
				break
			}
		}
	}
	for n := range g.NodesByKind(basetypes.KindMethod) {
		if n == nil || n.Name != name {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(n.FilePath))
		for _, d := range preferDirs {
			if strings.Contains(dir, d) {
				conf := 0.6
				if strings.HasPrefix(dir, filepath.ToSlash(filepath.Dir(fromFile))) {
					conf = 0.75 // 同目录优先
				}
				if conf > bestConf {
					bestConf = conf
					bestID = n.ID
				}
				break
			}
		}
	}
	return bestID, bestConf
}
