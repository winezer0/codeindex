package crossrepo

import (
	"strings"

	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// WarmLookupCache 批量填充每条边的 GetNode / FindNodesByName 查询——作为镜像，避免
// 跨仓库 worker 循环串行发起这些查询。包含权威否定记录：已查询但无节点的名字记录为
// 空结果，以便 200k+ 外部调用桩从缓存返回而非逐一扫描未索引的名字列。
func WarmLookupCache(cr *CrossRepoResolver, pending []*basetypes.Edge) {
	if len(pending) == 0 {
		return
	}
	idSet := make(map[string]struct{}, len(pending))
	nameSet := make(map[string]struct{}, len(pending))
	qualNameSet := make(map[string]struct{})
	for _, e := range pending {
		if e == nil {
			continue
		}
		if e.From != "" {
			idSet[e.From] = struct{}{}
		}
		bare := repoutils.UnresolvedName(e.To)
		if name := identifierFromTarget(bare); name != "" {
			nameSet[name] = struct{}{}
		}
		// 同时预填充原始未解析名称——使外部/不可解析的残留项命中缓存
		// 而非落入逐条 FindNodesByName 扫描。
		if bare != "" {
			nameSet[bare] = struct{}{}
		}
		if t := strings.TrimPrefix(e.To, unresolvedPrefix); strings.HasPrefix(t, "import::") {
			if qn := strings.TrimPrefix(t, "import::"); qn != "" {
				qualNameSet[qn] = struct{}{}
			}
		}
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	names := make([]string, 0, len(nameSet))
	for n := range nameSet {
		names = append(names, n)
	}
	cr.nodeByID = cr.Graph.GetNodesByIDs(ids)
	cr.nodesByName = cr.Graph.FindNodesByNames(names)
	if cr.nodesByName == nil {
		cr.nodesByName = make(map[string][]*basetypes.Node, len(nameSet))
	}
	for n := range nameSet {
		if _, ok := cr.nodesByName[n]; !ok {
			cr.nodesByName[n] = nil
		}
	}
	if cr.nodeByID == nil && len(cr.nodesByName) > 0 {
		cr.nodeByID = make(map[string]*basetypes.Node, len(cr.nodesByName))
	}
	for _, hits := range cr.nodesByName {
		for _, n := range hits {
			if n == nil || n.ID == "" {
				continue
			}
			if _, ok := cr.nodeByID[n.ID]; !ok {
				cr.nodeByID[n.ID] = n
			}
		}
	}
	cr.nodesByNameRepo = make(map[string]map[string][]*basetypes.Node, len(cr.nodesByName))
	for name, hits := range cr.nodesByName {
		byRepo := make(map[string][]*basetypes.Node)
		for _, n := range hits {
			if n == nil {
				continue
			}
			byRepo[n.PkgName] = append(byRepo[n.PkgName], n)
		}
		cr.nodesByNameRepo[name] = byRepo
	}
	if len(qualNameSet) > 0 {
		qns := make([]string, 0, len(qualNameSet))
		for q := range qualNameSet {
			qns = append(qns, q)
		}
		cr.nodesByQualName = cr.Graph.GetNodesByQualNames(qns)
		if cr.nodesByQualName == nil {
			cr.nodesByQualName = make(map[string]*basetypes.Node, len(qualNameSet))
		}
		for q := range qualNameSet {
			if _, ok := cr.nodesByQualName[q]; !ok {
				cr.nodesByQualName[q] = nil
			}
		}
	}
}

// ClearLookupCache 清空每趟查找缓存。
func ClearLookupCache(cr *CrossRepoResolver) {
	cr.nodeByID = nil
	cr.nodesByName = nil
	cr.nodesByNameRepo = nil
	cr.nodesByQualName = nil
}

// ScopedCandidates 返回调用方可能解析到的、以 name 命名的候选节点：位于调用方自
// 身仓库中的、被其文件导入的仓库中的或无仓库（合成）节点——且语言与调用方一致。
func ScopedCandidates(cr *CrossRepoResolver, e *basetypes.Edge, name string) []*basetypes.Node {
	byRepo, ok := cr.nodesByNameRepo[name]
	if !ok {
		return cachedFindNodesByName(cr, name)
	}
	if len(byRepo) == 0 {
		return nil
	}
	caller := CachedGetNode(cr, e.From)
	callerRepo, callerLang, callerFile := "", "", e.SourceFile
	if caller != nil {
		callerRepo = caller.PkgName
		callerLang = caller.Language
		if caller.Kind == basetypes.KindFile {
			callerFile = caller.ID
		} else if caller.FilePath != "" {
			callerFile = caller.FilePath
		}
	}
	reachableRepos := cr.reachableReposByFile[callerFile]
	var out []*basetypes.Node
	keep := func(repo string) {
		for _, n := range byRepo[repo] {
			if callerLang == "" || n.Language == "" || n.Language == callerLang {
				out = append(out, n)
			}
		}
	}
	keep(callerRepo)
	if callerRepo != "" {
		keep("")
	}
	for r := range reachableRepos {
		if r != callerRepo && r != "" {
			keep(r)
		}
	}
	return out
}

// CachedGetNode 先查每趟 ID 缓存，未命中则走 store（仅正向：缺失表示"未预填充"）。
func CachedGetNode(cr *CrossRepoResolver, id string) *basetypes.Node {
	if id == "" {
		return nil
	}
	if cr.nodeByID != nil {
		if n, ok := cr.nodeByID[id]; ok {
			return n
		}
	}
	return cr.Graph.GetNode(id)
}

// cachedFindNodesByName 先查每趟名字缓存，预填充过但无节点的名字返回空（权威否定）；
// 缓存中不存在的名字穿透到 store。
func cachedFindNodesByName(cr *CrossRepoResolver, name string) []*basetypes.Node {
	if name == "" {
		return nil
	}
	if cr.nodesByName != nil {
		if hits, ok := cr.nodesByName[name]; ok {
			return hits
		}
	}
	return cr.Graph.FindNodesByName(name)
}

// CachedGetNodeByQualName 从每趟缓存中查找 qual-name，供 resolveImport 使用。
func CachedGetNodeByQualName(cr *CrossRepoResolver, qualName string) *basetypes.Node {
	if qualName == "" {
		return nil
	}
	if cr.nodesByQualName != nil {
		if n, ok := cr.nodesByQualName[qualName]; ok {
			return n
		}
	}
	return cr.Graph.GetNodeByQualName(qualName)
}
