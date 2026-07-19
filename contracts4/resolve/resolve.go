// Package resolve contains graph-wide contract resolution passes.
package resolve

import (
	"github.com/winezer0/codeindex/contracts4/matching"
	"github.com/winezer0/codeindex/contracts4/matching/bind"
	"github.com/winezer0/codeindex/contracts4/matching/prefix"
	"github.com/winezer0/codeindex/contracts4/matching/wrapper"
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/codeindex/contracts4/synthesis"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// Options 瀹氫箟濂戠害瑙ｆ瀽闃舵闇€瑕佺殑鍥惧鍥炶皟銆?
type Options struct {
	RepoPrefix        string
	ReadSourceForNode func(*basetypes.Node) ([]byte, bool)
	ReadSourceForPath func(string) []byte
}

// Resolve 鎵ц鍏ㄥ浘濂戠害瑙ｆ瀽骞跺皢鎺ㄥ杈瑰啓鍏?graph銆?// 杩斿洖鍊兼槸鍖归厤缁撴灉锛屼緵娴嬭瘯鍜岃皟鐢ㄦ柟瑙傚療銆?
func Resolve(g memstore.Store, opts Options) matching.MatchResult {
	if g == nil {
		return matching.MatchResult{}
	}
	synthesis.EnrichFromDataflow(g)
	reg := BuildRegistry(g, opts.RepoPrefix)
	result := matching.Match(reg)
	commitMatchedEdges(g, result)
	bindOrphans(g, result)
	inlineWrappers(g, reg, opts)
	joinPrefixes(g, reg, opts)
	return result
}

// BuildRegistry 浠?graph 涓殑 KindContract 鑺傜偣閲嶅缓涓存椂 Registry銆?// 杩斿洖鍊煎彧鐢ㄤ簬褰撳墠瑙ｆ瀽杞锛屼笉浣滀负闀挎湡鐘舵€佹簮銆?
func BuildRegistry(g memstore.Store, repoPrefix string) *model.Registry {
	reg := model.NewRegistry()
	if g == nil {
		return reg
	}
	for _, n := range contractNodes(g, repoPrefix) {
		if n == nil || n.Kind != basetypes.KindContract {
			continue
		}
		if c := contractFromNode(n); c.ID != "" {
			attachSymbolFromEdges(g, n.ID, &c)
			reg.Add(c)
		}
	}
	return reg
}

func contractNodes(g memstore.Store, repoPrefix string) []*basetypes.Node {
	if repoPrefix == "" {
		return g.AllNodes()
	}
	return g.GetRepoNodes(repoPrefix)
}

func contractFromNode(n *basetypes.Node) model.Contract {
	c := model.Contract{ID: n.ID, FilePath: n.FilePath, RepoPrefix: n.RepoPrefix}
	if n.Meta == nil {
		return c
	}
	if id, ok := n.Meta[basetypes.MetaContractID].(string); ok && id != "" {
		c.ID = id
	}
	if v, ok := n.Meta[basetypes.MetaType].(string); ok {
		c.Type = model.ContractType(v)
	}
	if v, ok := n.Meta[basetypes.MetaRole].(string); ok {
		c.Role = model.Role(v)
	}
	if v, ok := n.Meta[basetypes.MetaSymbolID].(string); ok {
		c.SymbolID = v
	}
	if v, ok := n.Meta[basetypes.MetaLine].(int); ok {
		c.Line = v
	}
	if v, ok := n.Meta[basetypes.MetaConfidence].(float64); ok {
		c.Confidence = v
	}
	if v, ok := n.Meta[basetypes.MetaContractMeta].(map[string]any); ok {
		c.Meta = v
	}
	c.WorkspaceID = n.WorkspaceID
	c.ProjectID = n.ProjectID
	c.PkgName = n.PkgName
	return c
}

func attachSymbolFromEdges(g memstore.Store, contractNodeID string, c *model.Contract) {
	for _, e := range g.GetInEdges(contractNodeID) {
		if e == nil {
			continue
		}
		switch e.Kind {
		case basetypes.EdgeProvides:
			c.SymbolID = e.From
			c.Role = model.RoleProvider
		case basetypes.EdgeConsumes:
			c.SymbolID = e.From
			c.Role = model.RoleConsumer
		}
	}
}

func commitMatchedEdges(g memstore.Store, result matching.MatchResult) {
	for _, link := range result.Matched {
		if link.Provider.SymbolID == "" || link.Consumer.SymbolID == "" {
			continue
		}
		if link.Provider.SymbolID == link.Consumer.SymbolID {
			continue
		}
		g.AddEdge(&basetypes.Edge{
			From:       link.Provider.SymbolID,
			To:         link.Consumer.SymbolID,
			Kind:       basetypes.EdgeProvides,
			SourceFile: link.Provider.FilePath,
			Line:       link.Provider.Line,
			Confidence: 0.85,
			Origin:     basetypes.OriginASTInferred,
			Meta: map[string]any{
				basetypes.MetaContractID: link.ContractID,
				basetypes.MetaCrossRepo:  link.CrossRepo,
			},
		})
	}
}

func bindOrphans(g memstore.Store, result matching.MatchResult) {
	candidates := nodeCandidates(g)
	for _, orphan := range result.OrphanConsumers {
		if orphan.SymbolID != "" {
			continue
		}
		bind.ResolveContract(orphan, candidates, []bind.Resolver{bind.NameBasedResolver{}})
	}
}

func nodeCandidates(g memstore.Store) []bind.NodeInfo {

	var candidates []bind.NodeInfo
	for _, n := range g.AllNodes() {
		if n == nil || n.Kind == basetypes.KindFile || n.Kind == basetypes.KindContract {
			continue
		}
		candidates = append(candidates, bind.NodeInfo{
			ID: n.ID, Name: n.Name, Kind: string(n.Kind),
			FilePath: n.FilePath, Line: n.StartLine, Meta: n.Meta,
		})
	}
	return candidates
}

func inlineWrappers(g memstore.Store, reg *model.Registry, opts Options) {
	if opts.ReadSourceForNode == nil {
		return
	}
	reverseEdges := make(map[string][]*basetypes.Edge)
	for _, e := range g.AllEdges() {
		reverseEdges[e.To] = append(reverseEdges[e.To], e)
	}
	inlined := wrapper.InlineWrappers(
		reg.All(),
		func(id string) []*basetypes.Edge { return reverseEdges[id] },
		func(id string) *basetypes.Node { return g.GetNode(id) },
		opts.ReadSourceForNode,
	)
	for _, c := range inlined {
		reg.Add(c)
	}
}

func joinPrefixes(g memstore.Store, reg *model.Registry, opts Options) {
	if opts.ReadSourceForPath == nil {
		return
	}
	prefix.JoinRouterPrefixes(reg, scanFilePaths(g, opts.RepoPrefix), opts.ReadSourceForPath)
}

func scanFilePaths(g memstore.Store, repoPrefix string) []string {
	seen := make(map[string]struct{})

	var paths []string
	for _, n := range contractNodes(g, repoPrefix) {
		if n == nil || n.FilePath == "" {
			continue
		}
		if _, ok := seen[n.FilePath]; ok {
			continue
		}
		seen[n.FilePath] = struct{}{}
		paths = append(paths, n.FilePath)
	}
	return paths
}
