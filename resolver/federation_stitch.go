package resolver

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
	"go.uber.org/zap"
)

// RemoteDeclarationProber 由 daemon 的 Federator 实现。它询问每个已启用的远端是否
// 拥有匹配 name 的声明，并传入调用方的 import/module 提示，从而绝不发起裸名探测。
// 返回首个正命中或 ok=false。实现位于 internal/daemon（保持 internal/resolver 纯净
// ——此处无 HTTP）；它自行约束每个远端的截止时间（ProxyToolCtx）。
type RemoteDeclarationProber interface {
	ProbeDeclaration(ctx context.Context, name, importHint string) (RemoteDecl, bool)
}

// RemoteDecl 是远端 daemon 对某个符号的已确认声明。
type RemoteDecl struct {
	Slug        string // owning remote roster slug
	RemoteID    string // <prefix>/<file>::<sym> on the remote
	Kind        basetypes.NodeKind
	RepoPrefix  string
	WorkspaceID string
	File        string
	Line        int
}

// EnableRemoteStitch 接通代理边铸造路径：一个 prober 与代理节点堆配额。仅当
// federation.edges.enabled 时由 daemon 入口调用。nil prober（或在无 prober 时
// budget <= 0）使 resolver 保持默认的只读扇出行为。
func (cr *CrossRepoResolver) EnableRemoteStitch(prober RemoteDeclarationProber, proxyBudget int) {
	cr.prober = prober
	cr.proxyBudget = proxyBudget
	cr.edgesEnabled = prober != nil
}

// tryRemoteStitch is the gated proxy-edge mint. It runs only after local
// resolution fails (the caller checks e.To == oldTo). On a confirmed
// remote declaration it mints an origin-namespaced proxy node and
// rewrites the edge to it with honest provenance (text_matched, never
// lsp_resolved). Returns true when it stitched.
func (cr *CrossRepoResolver) tryRemoteStitch(e *basetypes.Edge, name string, stats *CrossRepoStats) bool {
	// 1. EVIDENCE GATE: never mint on a bare name. The caller
	// file must import something for a remote target to be plausible.
	importHint := cr.importHintFor(e)
	if importHint == "" {
		return false
	}
	decl, ok := cr.prober.ProbeDeclaration(context.Background(), name, importHint)
	if !ok {
		return false
	}

	// 2. MINT the proxy node (origin-namespaced so it can never alias a
	// local id), bounded by the heap budget.
	pid := basetypes.ProxyNodeID(decl.Slug, decl.RemoteID)
	if cr.graph.GetNode(pid) == nil {
		if cr.proxyBudgetExceeded() {
			if cr.logger != nil {
				cr.logger.Warn("federation: proxy-node budget exceeded; mint refused",
					zap.Int("budget", cr.proxyBudget), zap.String("name", name))
			}
			return false
		}
		cr.graph.AddNode(&basetypes.Node{
			ID:          pid,
			Kind:        decl.Kind,
			Name:        name,
			FilePath:    decl.File,
			StartLine:   decl.Line,
			RepoPrefix:  decl.RepoPrefix,
			WorkspaceID: decl.WorkspaceID,
			Origin:      "remote:" + decl.Slug,
			Stub:        true,
			FetchedAt:   time.Now(),
		})
	}

	// 3. REWRITE the edge to the proxy with honest provenance.
	e.To = pid
	e.CrossRepo = true
	e.Origin = basetypes.OriginTextMatched
	// resolveFunctionCall counted this edge as Unresolved; it is now a
	// cross-repo edge to the proxy.
	if stats.Unresolved > 0 {
		stats.Unresolved--
	}
	stats.CrossRepoEdges++
	return true
}

// importHintFor returns a comma-joined list of the caller file's import
// targets, or "" when the file imports nothing. A non-empty hint is the
// positive evidence the mint path requires; "" disables the probe.
func (cr *CrossRepoResolver) importHintFor(e *basetypes.Edge) string {
	fileID := cr.callerFileID(e)
	if fileID == "" {
		return ""
	}
	var hints []string
	seen := map[string]struct{}{}
	for _, ie := range cr.graph.GetOutEdges(fileID) {
		if ie.Kind != basetypes.EdgeImports {
			continue
		}
		h := importHintName(ie.To)
		if h == "" {
			continue
		}
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		hints = append(hints, h)
	}
	if len(hints) == 0 {
		return ""
	}
	sort.Strings(hints)
	return strings.Join(hints, ",")
}

// importHintName normalises an import edge's target into a module/path
// hint, stripping the unresolved + import:: markers.
func importHintName(to string) string {
	n := repoutils.UnresolvedName(to)
	if n == "" {
		n = to
	}
	return strings.TrimPrefix(n, "import::")
}

// proxyBudgetExceeded reports whether the graph already holds the maximum
// number of proxy nodes. Counts on demand; mints are rare
// (gated behind the evidence rule + the off-by-default flag).
func (cr *CrossRepoResolver) proxyBudgetExceeded() bool {
	if cr.proxyBudget <= 0 {
		return false
	}
	count := 0
	for _, n := range cr.graph.AllNodes() {
		if basetypes.IsProxyNode(n) {
			count++
			if count >= cr.proxyBudget {
				return true
			}
		}
	}
	return false
}
