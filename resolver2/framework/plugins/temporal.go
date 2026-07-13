// Package plugins 提供 resolver2 框架的所有合成器插件实现。
//
// 本文件是将原 resolver 包中的 11 个 temporal_*.go 文件合并迁移而来：
//
//	temporal_constants.go  → 常量定义
//	temporal_helpers.go    → 辅助函数
//	temporal_go.go         → Go 侧逻辑
//	temporal_java.go       → Java 侧逻辑
//	temporal_index.go      → 查找索引
//	temporal_index_build.go → 索引构建
//	temporal_wrapper.go    → wrapper 跟随
//	temporal_dispatch.go   → 跨语言/executor 分发
//	temporal_calls.go      → ResolveTemporalCalls 主入口
//	temporal_verify.go     → LLM 校验
//	temporal_orphans.go    → 孤儿检测
package plugins

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// ────────────────────────── temporal_constants.go ──────────────────────────

// temporalStubPrefix is the placeholder namespace the Go extractor
// emits for a Temporal workflow → activity (or workflow → child
// workflow) dispatch it can't land locally
// (`UNRS::temporal::<kind>::<name>`).
const temporalStubPrefix = unresolvedPrefix + "temporal::"

// temporalEnvDefaultConfidence is stamped on a stub edge whose name was
// resolved through an env-var-with-literal-default variable (the parser
// tags it `temporal_name_origin=env_default`). It sits in the
// speculative band (< 0.5) so the edge lands at the AMBIGUOUS label and,
// together with MetaSpeculative, is hidden from default queries: the
// runtime env override may name a different handler than the default.
const temporalEnvDefaultConfidence = 0.4

// temporalCrossLangConfidence is stamped on a cross-language Temporal link
// (e.g. a Java service that starts a Go workflow, matched by canonical
// name across a type-system boundary with no compiler guarantee the names
// line up). It sits in the speculative band so the edge is hidden from
// default queries, consistent with the env-default tier.
const temporalCrossLangConfidence = 0.4

// temporalExactSigConfidence is stamped on an exact-name signature-gated
// resolution (Cat 4): a PascalCase dispatch landed on a same-named,
// unregistered, non-suffixed function whose signature matches the dispatch
// kind. The name match is exact and the signature is a strong positive
// gate, but the target is not register-confirmed — so it sits in the
// speculative band (hidden, AMBIGUOUS) like the other best-guess tiers.
const temporalExactSigConfidence = 0.45

// temporalEnvDefaultInferredConfidence is stamped instead when the env-default
// was recognised with high confidence — a provable os.Getenv read or a helper
// name in the configured allow-list (`temporal_env_source` = "os_getenv" /
// "allowlist"). It sits in the inferred band (≥ 0.5, visible by default): we
// trust that the dispatch DOES default to this name, leaving the residual
// "runtime may override" risk to the optional LLM cleaning pass.
const temporalEnvDefaultInferredConfidence = 0.6

// Temporal annotation node IDs the Java extractor emits via
// EmitAnnotationEdge. The resolver consumes these to discover
// temporal-tagged interfaces and methods.
const (
	javaActivityIfaceAnnoID = "annotation::java::ActivityInterface"
	javaWorkflowIfaceAnnoID = "annotation::java::WorkflowInterface"
	javaActivityMethodID    = "annotation::java::ActivityMethod"
	javaWorkflowMethodID    = "annotation::java::WorkflowMethod"
	javaSignalMethodID      = "annotation::java::SignalMethod"
	javaQueryMethodID       = "annotation::java::QueryMethod"
	javaUpdateMethodID      = "annotation::java::UpdateMethod"
)

// ────────────────────────── temporal_helpers.go ──────────────────────────

// argNameAt 读取调用边上记录的位置参数名。
func argNameAt(e *basetypes.Edge, pos int) string {
	if e == nil || e.Meta == nil || pos < 0 {
		return ""
	}
	switch a := e.Meta["arg_names"].(type) {
	case []string:
		if pos < len(a) {
			return a[pos]
		}
	case []any:
		if pos < len(a) {
			if s, ok := a[pos].(string); ok {
				return s
			}
		}
	}
	return ""
}

// metaIntValue 将任意数值型 meta 值强制转为 int。
func metaIntValue(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	case string:
		if n, err := strconv.Atoi(x); err == nil {
			return n, true
		}
	}
	return 0, false
}

// temporalWrapperStubExists 是 wrapper pass 的幂等守卫。
func temporalWrapperStubExists(g graph_store.Store, from, kind, name string) bool {
	for _, e := range g.GetOutEdges(from) {
		if e == nil || e.Meta == nil {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != basetypes.ViaTemporalStub {
			continue
		}
		if k, _ := e.Meta[basetypes.MetaTemporalKind].(string); k != kind {
			continue
		}
		if n, _ := e.Meta[basetypes.MetaTemporalName].(string); n == name {
			return true
		}
	}
	return false
}

// temporalStubPlaceholder 返回未解析 Temporal stub 调用的规范占位符目标。
func temporalStubPlaceholder(kind, name string) string {
	return temporalStubPrefix + kind + "::" + name
}

// ────────────────────────── temporal_go.go ──────────────────────────

// pickGoTemporalTarget 从候选列表中选出 worker.Register*(F) 引用的 Go 函数/方法。
func pickGoTemporalTarget(candidates []*basetypes.Node, caller *basetypes.Node) *basetypes.Node {
	if caller == nil {
		return nil
	}
	var sameFile, sameRepo, all []*basetypes.Node
	for _, n := range candidates {
		if n == nil {
			continue
		}
		if n.Language != "go" {
			continue
		}
		if n.Kind != basetypes.KindFunction && n.Kind != basetypes.KindMethod {
			continue
		}
		all = append(all, n)
		if caller.PkgName != "" && n.PkgName == caller.PkgName {
			sameRepo = append(sameRepo, n)
		}
		if n.FilePath == caller.FilePath {
			sameFile = append(sameFile, n)
		}
	}
	if len(sameFile) == 1 {
		return sameFile[0]
	}
	if len(sameRepo) == 1 {
		return sameRepo[0]
	}
	if len(all) == 1 {
		return all[0]
	}
	return nil
}

// pickGoTypeNode 从候选列表中选出 RegisterActivities(&Struct{}) 引用的 Go 类型/接口。
func pickGoTypeNode(candidates []*basetypes.Node, caller *basetypes.Node) *basetypes.Node {
	if caller == nil {
		return nil
	}
	var sameFile, sameRepo, all []*basetypes.Node
	for _, n := range candidates {
		if n == nil || n.Language != "go" {
			continue
		}
		if n.Kind != basetypes.KindType && n.Kind != basetypes.KindInterface {
			continue
		}
		all = append(all, n)
		if caller.PkgName != "" && n.PkgName == caller.PkgName {
			sameRepo = append(sameRepo, n)
		}
		if n.FilePath == caller.FilePath {
			sameFile = append(sameFile, n)
		}
	}
	if len(sameFile) == 1 {
		return sameFile[0]
	}
	if len(sameRepo) == 1 {
		return sameRepo[0]
	}
	if len(all) == 1 {
		return all[0]
	}
	return nil
}

// exportedGoMethodsOfType 返回一个类型的所有导出 Go 方法节点。
func exportedGoMethodsOfType(g graph_store.Store, typeNode *basetypes.Node) []*basetypes.Node {
	if typeNode == nil {
		return nil
	}
	var memberIDs []string
	for _, ie := range g.GetInEdges(typeNode.ID) {
		if ie == nil || ie.Kind != basetypes.EdgeMemberOf || ie.From == "" {
			continue
		}
		memberIDs = append(memberIDs, ie.From)
	}
	if len(memberIDs) == 0 {
		return nil
	}
	members := g.GetNodesByIDs(memberIDs)
	var out []*basetypes.Node
	for _, id := range memberIDs {
		m := members[id]
		if m == nil || m.Language != "go" || m.Kind != basetypes.KindMethod {
			continue
		}
		if !isExportedGoName(m.Name) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// isExportedGoName 判断 Go 标识符是否导出（首字符大写）。
func isExportedGoName(name string) bool {
	if name == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}

// buildConstDerefMap 解析用作 Temporal 分派标识符的字符串常量名到其字面值的映射。
func buildConstDerefMap(g graph_store.Store, names []string) map[string]string {
	if len(names) == 0 {
		return nil
	}
	reader, _ := g.(graph_store.ConstantValueReader)
	nameSet := make(map[string]struct{}, len(names))
	for _, n := range names {
		nameSet[n] = struct{}{}
	}
	// 通过 const_ref 跃点展开 lookup 集合。
	idToName := map[string]string{}
	aliasRef := map[string]string{} // name → referenced const name
	javaFieldVals := map[string]string{}
	resolveNames := func(want map[string]struct{}) {
		uniq := make([]string, 0, len(want))
		for n := range want {
			uniq = append(uniq, n)
		}
		for name, cands := range g.FindNodesByNames(uniq) {
			for _, n := range cands {
				if n == nil {
					continue
				}
				switch {
				case n.Kind == basetypes.KindConstant || n.Kind == basetypes.KindFunction || n.Kind == basetypes.KindMethod:
					idToName[n.ID] = name
					if ref, ok := n.Meta["const_ref"].(string); ok && ref != "" {
						aliasRef[name] = ref
					}
				case n.Kind == basetypes.KindField && n.Language == "java":
					if v, ok := n.Meta["value"].(string); ok && v != "" {
						javaFieldVals[name] = v
					}
				}
			}
		}
	}
	resolveNames(nameSet)
	for pass := 0; pass < 8; pass++ {
		pending := map[string]struct{}{}
		for _, ref := range aliasRef {
			if _, known := nameSet[ref]; !known {
				pending[ref] = struct{}{}
			}
		}
		if len(pending) == 0 {
			break
		}
		for n := range pending {
			nameSet[n] = struct{}{}
		}
		resolveNames(pending)
	}
	var constIDs []string
	for id := range idToName {
		constIDs = append(constIDs, id)
	}

	out := make(map[string]string)
	ambiguous := map[string]struct{}{}
	ingest := func(name, v string) {
		if name == "" || v == "" {
			return
		}
		if _, dropped := ambiguous[name]; dropped {
			return
		}
		if existing, seen := out[name]; seen && existing != v {
			delete(out, name)
			ambiguous[name] = struct{}{}
			return
		}
		out[name] = v
	}

	if reader != nil && len(constIDs) > 0 {
		if vals, err := reader.ConstantValuesByNodeIDs(constIDs); err == nil {
			for id, v := range vals {
				ingest(idToName[id], v)
			}
		}
	}
	for name, v := range javaFieldVals {
		ingest(name, v)
	}

	// 通过有界不动点压缩别名链。
	for pass := 0; pass < 8; pass++ {
		progressed := false
		for name, ref := range aliasRef {
			if _, has := out[name]; has {
				continue
			}
			if v, ok := out[ref]; ok && v != "" {
				out[name] = v
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}

	if len(out) == 0 {
		return nil
	}
	return out
}

// ────────────────────────── temporal_java.go ──────────────────────────

func temporalRoleForJavaAnnotation(annoID string) (ifaceRole, methodRole string) {
	switch annoID {
	case javaActivityIfaceAnnoID:
		return "activity_interface", ""
	case javaWorkflowIfaceAnnoID:
		return "workflow_interface", ""
	case javaActivityMethodID:
		return "", "activity"
	case javaWorkflowMethodID:
		return "", "workflow"
	case javaSignalMethodID:
		return "", "signal"
	case javaQueryMethodID:
		return "", "query"
	case javaUpdateMethodID:
		return "", "update"
	}
	return "", ""
}

// javaAnnotationStringArg 从注解原始括号内文本中提取某个 key 的值。
func javaAnnotationStringArg(args, key string) string {
	for i := 0; i+len(key) <= len(args); i++ {
		if args[i:i+len(key)] != key {
			continue
		}
		if i > 0 {
			if b := args[i-1]; b != ' ' && b != ',' && b != '(' {
				continue
			}
		}
		j := i + len(key)
		for j < len(args) && args[j] == ' ' {
			j++
		}
		if j >= len(args) || args[j] != '=' {
			continue
		}
		rest := args[j+1:]
		q := strings.IndexByte(rest, '"')
		if q < 0 {
			return ""
		}
		rest = rest[q+1:]
		end := strings.IndexByte(rest, '"')
		if end < 0 {
			return ""
		}
		return rest[:end]
	}
	return ""
}

// capitalizeASCII 将 s 的首字符转为大写。
func capitalizeASCII(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// javaMethodCanonicalName 计算 Java 方法级注解注册时的规范 Temporal 名称。
func javaMethodCanonicalName(role, methodName, args string) string {
	if explicit := javaAnnotationStringArg(args, "name"); explicit != "" {
		return explicit
	}
	if role == "activity" {
		return capitalizeASCII(methodName)
	}
	return methodName
}

// normaliseTemporalKind 将七种角色标签降维为两种用于 stub-call lookup 的类别。
func normaliseTemporalKind(role string) string {
	switch role {
	case "workflow", "signal", "query", "update":
		return "workflow"
	default:
		return "activity"
	}
}

// stampTemporalRole 将 temporal_role 和 temporal_name 写入节点 Meta。
func stampTemporalRole(g graph_store.Store, n *basetypes.Node, role, name string) {
	if n == nil || role == "" {
		return
	}
	if cur, _ := n.Meta["temporal_role"].(string); cur == role {
		if name == "" {
			return
		}
		if curName, _ := n.Meta[basetypes.MetaTemporalName].(string); curName == name {
			return
		}
	}
	if n.Meta == nil {
		n.Meta = map[string]any{}
	}
	n.Meta["temporal_role"] = role
	if name != "" {
		n.Meta[basetypes.MetaTemporalName] = name
	}
	g.AddNode(n)
}

// buildJavaMethodViews 为 Java 方法节点构建两个索引视图。
func buildJavaMethodViews(g graph_store.Store, ifaceCount int) (map[string][]*basetypes.Node, map[string][]*basetypes.Node) {
	if ifaceCount == 0 {
		return nil, nil
	}
	methodsByFile := map[string][]*basetypes.Node{}
	methodsByReceiver := map[string][]*basetypes.Node{}
	for n := range g.NodesByKind(basetypes.KindMethod) {
		if n == nil || n.Language != "java" {
			continue
		}
		recv, _ := n.Meta[basetypes.MetaReceiver].(string)
		if recv == "" {
			methodsByFile[n.FilePath] = append(methodsByFile[n.FilePath], n)
		} else {
			methodsByReceiver[recv] = append(methodsByReceiver[recv], n)
		}
	}
	return methodsByFile, methodsByReceiver
}

// collectJavaInterfaceMethodsFromIndex 从视图索引中收集接口方法节点。
func collectJavaInterfaceMethodsFromIndex(iface *basetypes.Node, methodsByFile map[string][]*basetypes.Node) []*basetypes.Node {
	if iface == nil {
		return nil
	}
	var out []*basetypes.Node
	for _, n := range methodsByFile[iface.FilePath] {
		if n.StartLine < iface.StartLine || (iface.EndLine > 0 && n.StartLine > iface.EndLine) {
			continue
		}
		out = append(out, n)
	}
	return out
}

// methodsOfJavaTypeFromIndex 从视图索引中返回与类型关联的方法。
func methodsOfJavaTypeFromIndex(t *basetypes.Node, methodsByReceiver map[string][]*basetypes.Node) []*basetypes.Node {
	if t == nil {
		return nil
	}
	out := methodsByReceiver[t.Name]
	for recv, candidates := range methodsByReceiver {
		if recv == t.Name {
			continue
		}
		if !strings.HasSuffix(t.ID, "::"+recv) {
			continue
		}
		out = append(out, candidates...)
	}
	return out
}

// ────────────────────────── temporal_index.go ──────────────────────────

// temporalIndex 映射 (kind, name) 到候选 handler 节点及应标记的置信度。
type temporalIndex struct {
	byKindName map[string][]*basetypes.Node
	funcExact  map[string][]*basetypes.Node
	funcByName map[string][]*basetypes.Node
}

// isCrossRepoTestStub 判断候选节点是否为跨仓库的 _test.go 桩函数。
func isCrossRepoTestStub(n *basetypes.Node, callerRepo string) bool {
	if n == nil || callerRepo == "" || n.PkgName == "" || n.PkgName == callerRepo {
		return false
	}
	return strings.HasSuffix(n.FilePath, "_test.go")
}

// eligibleTemporalCandidates 过滤跨仓库 _test.go 桩函数。
func eligibleTemporalCandidates(cands []*basetypes.Node, callerRepo string) []*basetypes.Node {
	if callerRepo == "" {
		return cands
	}
	var out []*basetypes.Node
	suppressed := false
	for _, n := range cands {
		if isCrossRepoTestStub(n, callerRepo) {
			suppressed = true
			continue
		}
		out = append(out, n)
	}
	if !suppressed {
		return cands
	}
	return out
}

func (idx *temporalIndex) lookup(kind, name, callerRepo, callerLang string) (id, origin string, confidence float64) {
	all := eligibleTemporalCandidates(idx.byKindName[kind+"::"+name], callerRepo)
	if len(all) == 0 {
		return "", "", 0
	}
	cands := all
	if callerLang != "" {
		cands = cands[:0:0]
		for _, n := range all {
			if n.Language == callerLang {
				cands = append(cands, n)
			}
		}
		if len(cands) == 0 {
			return "", "", 0
		}
	}
	var sameRepo []*basetypes.Node
	for _, n := range cands {
		if callerRepo != "" && n.PkgName == callerRepo {
			sameRepo = append(sameRepo, n)
		}
	}
	if len(sameRepo) == 1 {
		return sameRepo[0].ID, basetypes.OriginASTResolved, 0.9
	}
	if len(sameRepo) == 0 && len(cands) == 1 {
		return cands[0].ID, basetypes.OriginASTResolved, 0.9
	}
	return "", "", 0
}

// lookupConvention 按命名约定解析分派名到 Go 函数（后缀 Activity/Workflow）。
func (idx *temporalIndex) lookupConvention(kind, name, callerRepo, callerLang string) string {
	cands := eligibleTemporalCandidates(idx.funcByName[name], callerRepo)
	if len(cands) == 0 {
		return ""
	}
	suffix := "Activity"
	if kind == "workflow" {
		suffix = "Workflow"
	}
	var filtered, sameRepo []*basetypes.Node
	for _, n := range cands {
		if !strings.HasSuffix(n.Name, suffix) {
			continue
		}
		if callerLang != "" && n.Language != callerLang {
			continue
		}
		filtered = append(filtered, n)
		if callerRepo != "" && n.PkgName == callerRepo {
			sameRepo = append(sameRepo, n)
		}
	}
	if len(sameRepo) == 1 {
		return sameRepo[0].ID
	}
	if len(filtered) == 1 {
		return filtered[0].ID
	}
	return ""
}

// lookupCrossLang 是不同语言间的 Temporal 消费者 fallback。
func (idx *temporalIndex) lookupCrossLang(kind, name, callerLang string) (id string, ok bool) {
	all := idx.byKindName[kind+"::"+name]
	if len(all) == 0 || callerLang == "" {
		return "", false
	}
	var other []*basetypes.Node
	for _, n := range all {
		if n != nil && n.Language != callerLang {
			other = append(other, n)
		}
	}
	if len(other) == 1 {
		return other[0].ID, true
	}
	return "", false
}

// signatureMatchesKind 判断函数首参类型是否与 Temporal Go SDK 分派类别匹配。
func signatureMatchesKind(n *basetypes.Node, kind string) bool {
	if n == nil {
		return false
	}
	sig, _ := n.Meta["signature"].(string)
	if sig == "" {
		return false
	}
	want, other := "context.Context", "workflow.Context"
	if kind == "workflow" {
		want, other = "workflow.Context", "context.Context"
	}
	return strings.Contains(sig, want) && !strings.Contains(sig, other)
}

// lookupExactSig 是精确名称+签名门控的最后手段回退。
func (idx *temporalIndex) lookupExactSig(kind, name, callerRepo string) string {
	cands := idx.funcExact[name]
	if len(cands) == 0 {
		return ""
	}
	var filtered, sameRepo []*basetypes.Node
	for _, n := range cands {
		if n == nil {
			continue
		}
		if callerRepo != "" && n.PkgName != "" && n.PkgName != callerRepo &&
			strings.HasSuffix(n.FilePath, "_test.go") {
			continue
		}
		if !signatureMatchesKind(n, kind) {
			continue
		}
		filtered = append(filtered, n)
		if callerRepo != "" && n.PkgName == callerRepo {
			sameRepo = append(sameRepo, n)
		}
	}
	if len(sameRepo) == 1 {
		return sameRepo[0].ID
	}
	if len(filtered) == 1 {
		return filtered[0].ID
	}
	return ""
}

// ────────────────────────── temporal_index_build.go ──────────────────────────

// buildTemporalIndex 构建查找索引并打标所有 Temporal 节点角色。
func buildTemporalIndex(g graph_store.Store, registerEdges, annotatedEdges []*basetypes.Edge) *temporalIndex {
	idx := &temporalIndex{
		byKindName: map[string][]*basetypes.Node{},
		funcExact:  map[string][]*basetypes.Node{},
		funcByName: map[string][]*basetypes.Node{},
	}

	indexExactFunc := func(n *basetypes.Node) {
		if n == nil || n.Language != "go" || n.Name == "" {
			return
		}
		if c := n.Name[0]; c < 'A' || c > 'Z' {
			return
		}
		if sig, _ := n.Meta["signature"].(string); sig == "" {
			return
		}
		idx.funcExact[n.Name] = append(idx.funcExact[n.Name], n)
	}

	indexConventionFunc := func(n *basetypes.Node) {
		if n == nil || n.Language != "go" {
			return
		}
		if n.Kind != basetypes.KindFunction && n.Kind != basetypes.KindMethod {
			return
		}
		if strings.HasSuffix(n.Name, "Activity") || strings.HasSuffix(n.Name, "Workflow") {
			idx.funcByName[n.Name] = append(idx.funcByName[n.Name], n)
		}
	}

	indexFuncNode := func(n *basetypes.Node) {
		indexExactFunc(n)
		indexConventionFunc(n)
	}
	for n := range g.NodesByKind(basetypes.KindFunction) {
		indexFuncNode(n)
	}
	for n := range g.NodesByKind(basetypes.KindMethod) {
		indexFuncNode(n)
	}

	// Phase 1 — Go 侧
	type goRegister struct {
		edge     *basetypes.Edge
		kind     string
		name     string
		regName  string
		plural   bool
	}
	var goRegisters []goRegister
	registerCallerIDs := map[string]struct{}{}
	registerNames := map[string]struct{}{}
	for _, e := range registerEdges {
		if e == nil || e.Meta == nil {
			continue
		}
		kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
		name, _ := e.Meta[basetypes.MetaTemporalName].(string)
		if kind == "" || name == "" {
			continue
		}
		regName, _ := e.Meta["temporal_registered_name"].(string)
		if regName == "" {
			regName = name
		}
		plural, _ := e.Meta["temporal_register_plural"].(bool)
		goRegisters = append(goRegisters, goRegister{edge: e, kind: kind, name: name, regName: regName, plural: plural})
		if e.From != "" {
			registerCallerIDs[e.From] = struct{}{}
		}
		registerNames[name] = struct{}{}
	}
	callerList := make([]string, 0, len(registerCallerIDs))
	for id := range registerCallerIDs {
		callerList = append(callerList, id)
	}
	registerCallers := g.GetNodesByIDs(callerList)
	nameList := make([]string, 0, len(registerNames))
	for n := range registerNames {
		nameList = append(nameList, n)
	}
	candidatesByName := g.FindNodesByNames(nameList)

	for _, r := range goRegisters {
		caller := registerCallers[r.edge.From]
		if caller == nil {
			continue
		}
		if r.plural {
			typeNode := pickGoTypeNode(candidatesByName[r.name], caller)
			if typeNode == nil {
				continue
			}
			for _, m := range exportedGoMethodsOfType(g, typeNode) {
				stampTemporalRole(g, m, r.kind, m.Name)
				idx.byKindName[r.kind+"::"+m.Name] = append(idx.byKindName[r.kind+"::"+m.Name], m)
			}
			continue
		}
		target := pickGoTemporalTarget(candidatesByName[r.name], caller)
		if target == nil {
			continue
		}
		stampTemporalRole(g, target, r.kind, r.regName)
		idx.byKindName[r.kind+"::"+r.regName] = append(idx.byKindName[r.kind+"::"+r.regName], target)
	}

	// Phase 2 — Java 侧
	type javaAnno struct {
		fromID                string
		ifaceRole, methodRole string
		args                  string
	}
	var javaAnnos []javaAnno
	annoFromIDs := map[string]struct{}{}
	for _, e := range annotatedEdges {
		if e == nil {
			continue
		}
		role, methodRole := temporalRoleForJavaAnnotation(e.To)
		if role == "" && methodRole == "" {
			continue
		}
		args, _ := e.Meta["args"].(string)
		javaAnnos = append(javaAnnos, javaAnno{fromID: e.From, ifaceRole: role, methodRole: methodRole, args: args})
		if e.From != "" {
			annoFromIDs[e.From] = struct{}{}
		}
	}
	annoFromList := make([]string, 0, len(annoFromIDs))
	for id := range annoFromIDs {
		annoFromList = append(annoFromList, id)
	}
	annoFromNodes := g.GetNodesByIDs(annoFromList)

	type javaIfaceTag struct {
		ifaceID    string
		role       string
		namePrefix string
	}
	var javaIfaces []javaIfaceTag
	for _, a := range javaAnnos {
		from := annoFromNodes[a.fromID]
		if from == nil {
			continue
		}
		if a.methodRole != "" && (from.Kind == basetypes.KindMethod || from.Kind == basetypes.KindFunction) {
			canonical := javaMethodCanonicalName(a.methodRole, from.Name, a.args)
			stampTemporalRole(g, from, a.methodRole, canonical)
			key := normaliseTemporalKind(a.methodRole) + "::" + canonical
			idx.byKindName[key] = append(idx.byKindName[key], from)
			continue
		}
		if a.ifaceRole != "" && from.Kind == basetypes.KindInterface {
			stampTemporalRole(g, from, a.ifaceRole, from.Name)
			javaIfaces = append(javaIfaces, javaIfaceTag{
				ifaceID:    from.ID,
				role:       a.ifaceRole,
				namePrefix: javaAnnotationStringArg(a.args, "namePrefix"),
			})
		}
	}

	// Phase 3 — Java 传播
	javaMethodsByFile, javaMethodsByReceiver := buildJavaMethodViews(g, len(javaIfaces))

	ifaceIDs := make([]string, 0, len(javaIfaces))
	for _, t := range javaIfaces {
		ifaceIDs = append(ifaceIDs, t.ifaceID)
	}
	ifaceNodes := g.GetNodesByIDs(ifaceIDs)
	implTypeIDSet := map[string]struct{}{}
	implIDsByIface := map[string][]string{}
	for _, t := range javaIfaces {
		for _, ie := range g.GetInEdges(t.ifaceID) {
			if ie == nil || ie.Kind != basetypes.EdgeImplements {
				continue
			}
			implIDsByIface[t.ifaceID] = append(implIDsByIface[t.ifaceID], ie.From)
			if ie.From != "" {
				implTypeIDSet[ie.From] = struct{}{}
			}
		}
	}
	implTypeIDList := make([]string, 0, len(implTypeIDSet))
	for id := range implTypeIDSet {
		implTypeIDList = append(implTypeIDList, id)
	}
	implTypeNodes := g.GetNodesByIDs(implTypeIDList)

	for _, t := range javaIfaces {
		methodRole := "activity"
		if t.role == "workflow_interface" {
			methodRole = "workflow"
		}
		iface := ifaceNodes[t.ifaceID]
		if iface == nil {
			continue
		}
		canonicalFor := func(m *basetypes.Node) string {
			if t.role == "workflow_interface" {
				return iface.Name
			}
			return t.namePrefix + capitalizeASCII(m.Name)
		}
		ifaceMethods := collectJavaInterfaceMethodsFromIndex(iface, javaMethodsByFile)
		for _, m := range ifaceMethods {
			if r, _ := m.Meta["temporal_role"].(string); r != "" {
				continue
			}
			canonical := canonicalFor(m)
			stampTemporalRole(g, m, methodRole, canonical)
			idx.byKindName[methodRole+"::"+canonical] = append(idx.byKindName[methodRole+"::"+canonical], m)
		}
		implMethodNames := map[string]struct{}{}
		for _, m := range ifaceMethods {
			implMethodNames[m.Name] = struct{}{}
		}
		for _, implTypeID := range implIDsByIface[t.ifaceID] {
			implType := implTypeNodes[implTypeID]
			if implType == nil {
				continue
			}
			for _, m := range methodsOfJavaTypeFromIndex(implType, javaMethodsByReceiver) {
				if _, ok := implMethodNames[m.Name]; !ok {
					continue
				}
				canonical := canonicalFor(m)
				stampTemporalRole(g, m, methodRole, canonical)
				idx.byKindName[methodRole+"::"+canonical] = append(idx.byKindName[methodRole+"::"+canonical], m)
			}
		}
	}

	return idx
}

// ────────────────────────── temporal_wrapper.go ──────────────────────────

// resolveTemporalWrapperCalls 在分派 wrapper 的调用者处合成 temporal.stub 边。
func resolveTemporalWrapperCalls(g graph_store.Store) int {
	type wrapper struct {
		id, kind, name string
		pos            int
	}
	byID := map[string]wrapper{}
	byName := map[string][]wrapper{}

	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil || e.From == "" {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != basetypes.ViaTemporalStub {
			continue
		}
		param, _ := e.Meta["temporal_name_param"].(string)
		kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
		if param == "" || kind == "" {
			continue
		}
		if _, seen := byID[e.From]; seen {
			continue
		}
		pn := g.GetNode(e.From + "#param:" + param)
		if pn == nil {
			continue
		}
		pos, ok := metaIntValue(pn.Meta["position"])
		if !ok {
			continue
		}
		wname := ""
		if wnode := g.GetNode(e.From); wnode != nil {
			wname = wnode.Name
		}
		w := wrapper{id: e.From, kind: kind, name: wname, pos: pos}
		byID[e.From] = w
		if wname != "" {
			byName[wname] = append(byName[wname], w)
		}
	}
	if len(byID) == 0 {
		return 0
	}

	type pending struct {
		from, file, kind, name, wrapperName string
		line                                int
		fwdParam                            string
	}
	var out []pending
	emit := func(w wrapper, ce *basetypes.Edge) {
		if ce.From == w.id {
			return
		}
		name := argNameAt(ce, w.pos)
		if name == "" {
			return
		}
		fwd := ""
		if pn := g.GetNode(string(ce.From) + "#param:" + name); pn != nil && pn.Kind == basetypes.KindParam {
			if _, ok := metaIntValue(pn.Meta["position"]); ok {
				fwd = name
			}
		}
		out = append(out, pending{from: ce.From, file: ce.SourceFile, line: ce.Line,
			kind: w.kind, name: name, wrapperName: w.name, fwdParam: fwd})
	}

	for ce := range g.EdgesByKind(basetypes.EdgeCalls) {
		if ce == nil || ce.From == "" || ce.Meta == nil {
			continue
		}
		if _, ok := ce.Meta["arg_names"]; !ok {
			continue
		}
		if w, ok := byID[ce.To]; ok {
			emit(w, ce)
			continue
		}
		callee, _ := ce.Meta["callee"].(string)
		if callee == "" {
			continue
		}
		for _, w := range byName[callee] {
			emit(w, ce)
		}
	}

	added := 0
	for _, p := range out {
		if temporalWrapperStubExists(g, p.from, p.kind, p.name) {
			continue
		}
		meta := map[string]any{
			basetypes.MetaVia:          basetypes.ViaTemporalStub,
			basetypes.MetaTemporalKind: p.kind,
			basetypes.MetaTemporalName: p.name,
			"temporal_via_wrapper":     p.wrapperName,
		}
		if p.fwdParam != "" {
			meta["temporal_name_param"] = p.fwdParam
		}
		g.AddEdge(&basetypes.Edge{
			From: p.from, To: temporalStubPlaceholder(p.kind, p.name),
			Kind: basetypes.EdgeCalls, SourceFile: p.file, Line: p.line,
			Meta: meta,
		})
		added++
	}
	return added
}

// ────────────────────────── temporal_dispatch.go ──────────────────────────

// resolveTemporalCrossLanguage 创建 Java→Go 跨语言 Temporal 链接。
func resolveTemporalCrossLanguage(g graph_store.Store) {
	goWorkflow := map[string][]string{}
	goSignalWf := map[string][]string{}
	goQueryWf := map[string][]string{}
	addGoWorkflow := func(n *basetypes.Node) {
		if n == nil || n.Language != "go" {
			return
		}
		if r, _ := n.Meta["temporal_role"].(string); r != "workflow" {
			return
		}
		name := n.Name
		if tn, _ := n.Meta[basetypes.MetaTemporalName].(string); tn != "" {
			name = tn
		}
		goWorkflow[name] = append(goWorkflow[name], n.ID)
		if n.Name != name {
			goWorkflow[n.Name] = append(goWorkflow[n.Name], n.ID)
		}
	}
	for n := range g.NodesByKind(basetypes.KindFunction) {
		addGoWorkflow(n)
	}
	for n := range g.NodesByKind(basetypes.KindMethod) {
		addGoWorkflow(n)
	}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil || e.From == "" {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != "temporal.handler" {
			continue
		}
		from := g.GetNode(e.From)
		if from == nil || from.Language != "go" {
			continue
		}
		kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
		name, _ := e.Meta[basetypes.MetaTemporalName].(string)
		if name == "" {
			continue
		}
		switch kind {
		case "signal":
			goSignalWf[name] = append(goSignalWf[name], e.From)
		case "query":
			goQueryWf[name] = append(goQueryWf[name], e.From)
		}
	}
	if len(goWorkflow) == 0 && len(goSignalWf) == 0 && len(goQueryWf) == 0 {
		return
	}

	type link struct {
		from, to, via string
	}
	var out []link
	consume := func(n *basetypes.Node) {
		if n == nil || n.Language != "java" {
			return
		}
		role, _ := n.Meta["temporal_role"].(string)
		name, _ := n.Meta[basetypes.MetaTemporalName].(string)
		if name == "" {
			name = n.Name
		}
		var targets []string
		var via string
		switch role {
		case "workflow":
			targets, via = goWorkflow[name], "temporal.start-workflow"
		case "signal":
			targets, via = goSignalWf[name], "temporal.signal-link"
		case "query":
			targets, via = goQueryWf[name], "temporal.query-link"
		default:
			return
		}
		for _, to := range targets {
			if to != n.ID {
				out = append(out, link{from: n.ID, to: to, via: via})
			}
		}
	}
	for n := range g.NodesByKind(basetypes.KindMethod) {
		consume(n)
	}
	for n := range g.NodesByKind(basetypes.KindFunction) {
		consume(n)
	}
	for _, l := range out {
		g.AddEdge(&basetypes.Edge{
			From:   l.from,
			To:     l.to,
			Kind:   basetypes.EdgeCalls,
			Origin: basetypes.OriginASTInferred,
			Meta: map[string]any{
				basetypes.MetaVia: l.via,
				"cross_language":  true,
			},
		})
	}
}

// resolveTemporalExecutorFields 将 struct-field 分派桩改写为构造字面值。
func resolveTemporalExecutorFields(g graph_store.Store) {
	type dispatch struct {
		stubs []*basetypes.Edge
	}
	byField := map[string]*dispatch{}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != basetypes.ViaTemporalStub {
			continue
		}
		field, _ := e.Meta["temporal_name_field"].(string)
		rtype, _ := e.Meta["temporal_recv_type"].(string)
		kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
		if field == "" || rtype == "" || kind == "" {
			continue
		}
		key := rtype + "::" + field
		d := byField[key]
		if d == nil {
			d = &dispatch{}
			byField[key] = d
		}
		d.stubs = append(d.stubs, e)
	}
	if len(byField) == 0 {
		return
	}

	valByField := map[string]string{}
	ambiguous := map[string]struct{}{}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil || e.From == "" {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != "temporal.executor-field" {
			continue
		}
		rtype, _ := e.Meta["executor_type"].(string)
		field, _ := e.Meta["executor_field"].(string)
		value, _ := e.Meta["executor_value"].(string)
		if rtype == "" || field == "" || value == "" {
			continue
		}
		key := rtype + "::" + field
		if _, ok := byField[key]; !ok {
			continue
		}
		if existing, seen := valByField[key]; seen && existing != value {
			ambiguous[key] = struct{}{}
			continue
		}
		valByField[key] = value
	}
	for key := range ambiguous {
		delete(valByField, key)
	}

	for key, value := range valByField {
		d := byField[key]
		if d == nil {
			continue
		}
		for _, e := range d.stubs {
			e.Meta[basetypes.MetaTemporalName] = value
			e.Meta["temporal_via_executor"] = true
		}
	}
}

// ────────────────────────── temporal_calls.go ──────────────────────────

// ResolveTemporalCalls 是 Temporal workflow → activity 分派层（N35）的图级物化
// pass。它完成两项互补工作：
//
//  1. 角色打标。在每个被 SDK 视作 workflow / activity 的节点上打 `temporal_role`
//     （取值为 "workflow" / "activity" / "activity_interface" /
//     "workflow_interface" / "signal" / "query" / "update" 之一）。发现使用两个
//     信号：(a) Go 的 `worker.RegisterActivity(F)` / `RegisterWorkflow(F)` 调用，
//     由 Go 抽取器作为携带 `Meta[basetypes.MetaVia]="temporal.register"` 与
//     `Meta["temporal_name"]=<F>` 的 EdgeCalls 边发出；(b) Java 的
//     `@ActivityInterface` / `@WorkflowInterface` / `@SignalMethod` /
//     `@QueryMethod` / `@UpdateMethod` 注解，由 Java 抽取器作为指向一个已知合成
//     注解节点的 EdgeAnnotated 边发出。对 Java 接口注解，角色经由 EdgeImplements
//     + 名称匹配传播到每个实现者的对应方法——这使查询能以扁平视图看到"本代码库中
//     的每个 activity 方法"，而无需重新遍历接口链。
//
//  2. stub 调用解析。每个 Go `workflow.ExecuteActivity(ctx, F, ...)` 调用都被发出
//     为一条指向 `UNRS::temporal::<kind>::<name>` 占位符的 EdgeCalls 边，携带
//     `Meta[basetypes.MetaVia]="temporal.stub"`。本 pass 把每条这样的边改写为指向 worker 以该名
//     注册的函数。Java 侧已由常规接口分派解析（`stub.someMethod()` 是对
//     `@ActivityInterface` 类型的调用；既有 AST resolver 将其落到接口方法上，而
//     EdgeImplements 连接到 impl）；步骤 1 中的角色标签是 Java 仅需的额外信息面。
//
// 返回 pass 之后指向已解析 handler 的 temporal.stub 边数量。
func ResolveTemporalCalls(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	mu := g.ResolveMutex()
	mu.Lock()
	defer mu.Unlock()

	// Wrapper-following pre-pass
	for i := 0; i < 16; i++ {
		if resolveTemporalWrapperCalls(g) == 0 {
			break
		}
	}

	// Executor-field pre-pass
	resolveTemporalExecutorFields(g)

	// Single sweep over EdgeCalls
	type stubEdge struct {
		edge       *basetypes.Edge
		kind, name string
	}
	var stubs []stubEdge
	var registerEdges []*basetypes.Edge
	fromIDSet := map[string]struct{}{}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		switch v, _ := e.Meta[basetypes.MetaVia].(string); v {
		case basetypes.ViaTemporalRegister:
			registerEdges = append(registerEdges, e)
		case basetypes.ViaTemporalStub, basetypes.ViaTemporalStart:
			kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
			name, _ := e.Meta[basetypes.MetaTemporalName].(string)
			if kind == "" || name == "" {
				continue
			}
			stubs = append(stubs, stubEdge{edge: e, kind: kind, name: name})
			if e.From != "" {
				fromIDSet[e.From] = struct{}{}
			}
		}
	}

	var annotatedEdges []*basetypes.Edge
	for e := range g.EdgesByKind(basetypes.EdgeAnnotated) {
		if e == nil {
			continue
		}
		if r, m := temporalRoleForJavaAnnotation(e.To); r == "" && m == "" {
			continue
		}
		annotatedEdges = append(annotatedEdges, e)
	}

	if len(registerEdges) == 0 && len(stubs) == 0 && len(annotatedEdges) == 0 {
		return 0
	}

	idx := buildTemporalIndex(g, registerEdges, annotatedEdges)
	resolved := 0
	var reindexBatch []graph_store.EdgeReindex
	fromList := make([]string, 0, len(fromIDSet))
	for id := range fromIDSet {
		fromList = append(fromList, id)
	}
	callerNodes := g.GetNodesByIDs(fromList)

	stubNames := make([]string, 0, len(stubs))
	for _, s := range stubs {
		stubNames = append(stubNames, s.name)
		if cn, _ := s.edge.Meta["temporal_default_const"].(string); cn != "" {
			stubNames = append(stubNames, cn)
		}
	}
	derefByName := buildConstDerefMap(g, stubNames)

	for _, s := range stubs {
		e := s.edge
		callerRepo := ""
		callerLang := ""
		if from := callerNodes[e.From]; from != nil {
			callerRepo = from.PkgName
			callerLang = from.Language
		}
		handlerID, origin, conf := idx.lookup(s.kind, s.name, callerRepo, callerLang)

		constDeref := ""
		derefVal := ""
		if v, ok := derefByName[s.name]; ok && v != "" {
			derefVal = v
		}
		if handlerID == "" && derefVal != "" {
			if hID, o, c := idx.lookup(s.kind, derefVal, callerRepo, callerLang); hID != "" {
				handlerID, origin, conf = hID, o, c
				constDeref = derefVal
			}
		}

		if handlerID == "" {
			if cn, _ := e.Meta["temporal_default_const"].(string); cn != "" {
				if v, ok := derefByName[cn]; ok && v != "" {
					if id, o, c := idx.lookup(s.kind, v, callerRepo, callerLang); id != "" {
						handlerID, origin, conf = id, o, c
						e.Meta["temporal_const_value"] = v
					}
				}
			}
		}

		// Convention fallback
		convention := false
		if handlerID == "" {
			candNames := []string{s.name}
			if v, ok := derefByName[s.name]; ok && v != "" && v != s.name {
				candNames = append(candNames, v)
			}
			for _, nm := range candNames {
				if id := idx.lookupConvention(s.kind, nm, callerRepo, callerLang); id != "" {
					handlerID, origin, conf = id, basetypes.OriginASTInferred, 0.6
					convention = true
					if nm != s.name {
						constDeref = nm
					}
					break
				}
			}
		}

		// Cross-language join
		crossLang := false
		if handlerID == "" {
			matchName := s.name
			if derefVal != "" {
				matchName = derefVal
			}
			if hID, ok := idx.lookupCrossLang(s.kind, matchName, callerLang); ok {
				handlerID = hID
				origin = basetypes.OriginSpeculative
				conf = temporalCrossLangConfidence
				crossLang = true
				if derefVal != "" {
					constDeref = derefVal
				}
			}
		}

		// Exact-name signature-gated fallback (Cat 4)
		exactSig := false
		if handlerID == "" {
			matchName := s.name
			if constDeref != "" {
				matchName = constDeref
			}
			if id := idx.lookupExactSig(s.kind, matchName, callerRepo); id != "" {
				handlerID = id
				origin = basetypes.OriginSpeculative
				conf = temporalExactSigConfidence
				exactSig = true
			}
		}

		// Env-default confidence tier
		envDefault := false
		envSource := ""
		switch v, _ := e.Meta["temporal_name_origin"].(string); v {
		case "env_default", "var_trace":
			envDefault = true
			envSource, _ = e.Meta["temporal_env_source"].(string)
		}
		envSpeculative := envDefault && envSource != "allowlist" && envSource != "os_getenv" && envSource != "const_ref"
		if handlerID != "" && envDefault {
			if envSpeculative {
				origin = basetypes.OriginSpeculative
				conf = temporalEnvDefaultConfidence
			} else {
				origin = basetypes.OriginASTInferred
				conf = temporalEnvDefaultInferredConfidence
			}
		}

		want := handlerID
		if want == "" {
			want = temporalStubPlaceholder(s.kind, s.name)
		}
		if e.To == want {
			if handlerID != "" {
				resolved++
			}
			continue
		}

		oldTo := e.To
		e.To = want
		if handlerID != "" {
			e.Origin = origin
			e.Confidence = conf
			e.ConfidenceLabel = "EXTRACTED"
			e.Meta["temporal_resolution"] = origin
			if envSpeculative || crossLang || exactSig {
				e.Meta[basetypes.MetaSpeculative] = true
			}
			if crossLang {
				e.Meta["temporal_cross_lang"] = true
			} else {
				delete(e.Meta, "temporal_cross_lang")
			}
			if exactSig {
				e.Meta["temporal_resolution_via"] = "exact_sig"
			} else if convention {
				e.Meta["temporal_resolution_via"] = "convention"
			} else {
				delete(e.Meta, "temporal_resolution_via")
			}
			if constDeref != "" {
				e.Meta["temporal_const_deref"] = constDeref
			} else {
				delete(e.Meta, "temporal_const_deref")
			}
			synth.Stamp(e, synth.SynthTemporalStub)
			resolved++
		} else {
			e.Origin = ""
			e.Confidence = 0
			e.ConfidenceLabel = ""
			delete(e.Meta, "temporal_resolution")
			delete(e.Meta, basetypes.MetaSpeculative)
			delete(e.Meta, "temporal_const_deref")
			delete(e.Meta, "temporal_cross_lang")
			delete(e.Meta, "temporal_resolution_via")
			synth.Unstamp(e)
		}
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
	resolveTemporalCrossLanguage(g)
	return resolved
}

// ────────────────────────── temporal_verify.go ──────────────────────────

const temporalVerifyMaxConfidence = 0.65

const temporalVerifyConfirmedConfidence = 0.85

const temporalVerifyRejectedConfidence = 0.1

// TemporalVerdict 是 LLM 对单条候选 dispatch 边的判定结果。
type TemporalVerdict string

const (
	TemporalVerdictConfirmed TemporalVerdict = "confirmed"
	TemporalVerdictRejected  TemporalVerdict = "rejected"
	TemporalVerdictUncertain TemporalVerdict = "uncertain"
)

// TemporalVerifyRequest 是交给校验器的、针对单条候选边的落地上下文。
type TemporalVerifyRequest struct {
	DispatchName string
	Kind         string
	Source       string
	CallerName   string
	CallerSource string
	TargetName   string
	TargetSource string
}

// TemporalVerifyResult 是单个判定加上一段简短的人可读理由。
type TemporalVerifyResult struct {
	Verdict TemporalVerdict
	Reason  string
}

// TemporalVerifier 校验单条候选分派边。
type TemporalVerifier interface {
	Verify(ctx context.Context, req TemporalVerifyRequest) (TemporalVerifyResult, error)
}

// TemporalSourceProvider 返回某个图节点的源码文本。
type TemporalSourceProvider interface {
	NodeSource(n *basetypes.Node) (string, bool)
}

// TemporalVerifyDetail 记录单条边的结果。
type TemporalVerifyDetail struct {
	From    string
	To      string
	Name    string
	Kind    string
	Source  string
	Verdict TemporalVerdict
	Reason  string
}

// TemporalVerifyReport 汇总一次校验运行。
type TemporalVerifyReport struct {
	Checked   int
	Confirmed int
	Rejected  int
	Uncertain int
	Errors    int
	Details   []TemporalVerifyDetail
}

// temporalVerifiable 判断边是否为可校验候选。
func temporalVerifiable(e *basetypes.Edge) bool {
	if e == nil || e.Meta == nil {
		return false
	}
	via, _ := e.Meta[basetypes.MetaVia].(string)
	if !strings.HasPrefix(via, "temporal.") {
		return false
	}
	if e.To == "" || basetypes.IsUnresolvedTarget(e.To) {
		return false
	}
	return e.Confidence > 0 && e.Confidence <= temporalVerifyMaxConfidence
}

// temporalEdgeSource 恢复边的解析来源。
func temporalEdgeSource(e *basetypes.Edge) string {
	if v, _ := e.Meta["temporal_env_source"].(string); v != "" {
		return "env_default:" + v
	}
	if v, _ := e.Meta["temporal_resolution_via"].(string); v != "" {
		return v
	}
	return "exact"
}

// VerifyTemporalEdges 对图中每条可校验的 Temporal 边运行 LLM 清理 pass。
func VerifyTemporalEdges(ctx context.Context, g graph_store.Store, src TemporalSourceProvider, v TemporalVerifier) TemporalVerifyReport {
	var report TemporalVerifyReport
	if g == nil || src == nil || v == nil {
		return report
	}

	type candidate struct {
		edge           *basetypes.Edge
		caller, target *basetypes.Node
	}
	mu := g.ResolveMutex()
	mu.Lock()
	var candidates []candidate
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if !temporalVerifiable(e) {
			continue
		}
		caller := g.GetNode(e.From)
		target := g.GetNode(e.To)
		if caller == nil || target == nil {
			continue
		}
		candidates = append(candidates, candidate{edge: e, caller: caller, target: target})
	}
	mu.Unlock()

	type verdictResult struct {
		edge    *basetypes.Edge
		verdict TemporalVerdict
		reason  string
	}
	var results []verdictResult
	for _, c := range candidates {
		callerSrc, _ := src.NodeSource(c.caller)
		targetSrc, _ := src.NodeSource(c.target)
		name, _ := c.edge.Meta[basetypes.MetaTemporalName].(string)
		kind, _ := c.edge.Meta[basetypes.MetaTemporalKind].(string)
		source := temporalEdgeSource(c.edge)

		report.Checked++
		res, err := v.Verify(ctx, TemporalVerifyRequest{
			DispatchName: name,
			Kind:         kind,
			Source:       source,
			CallerName:   c.caller.Name,
			CallerSource: callerSrc,
			TargetName:   c.target.Name,
			TargetSource: targetSrc,
		})
		if err != nil {
			report.Errors++
			continue
		}
		switch res.Verdict {
		case TemporalVerdictConfirmed:
			report.Confirmed++
		case TemporalVerdictRejected:
			report.Rejected++
		default:
			report.Uncertain++
		}
		report.Details = append(report.Details, TemporalVerifyDetail{
			From: c.edge.From, To: c.edge.To, Name: name, Kind: kind,
			Source: source, Verdict: res.Verdict, Reason: res.Reason,
		})
		results = append(results, verdictResult{edge: c.edge, verdict: res.Verdict, reason: res.Reason})
	}
	if len(results) == 0 {
		return report
	}

	mu.Lock()
	defer mu.Unlock()
	batch := make([]graph_store.EdgeReindex, 0, len(results))
	for _, r := range results {
		e := r.edge
		if e.Meta == nil {
			e.Meta = map[string]any{}
		}
		e.Meta["temporal_llm_verdict"] = string(r.verdict)
		if r.reason != "" {
			e.Meta["temporal_llm_reason"] = r.reason
		}
		switch r.verdict {
		case TemporalVerdictConfirmed:
			e.Confidence = temporalVerifyConfirmedConfidence
			e.ConfidenceLabel = ""
			delete(e.Meta, basetypes.MetaSpeculative)
		case TemporalVerdictRejected:
			e.Confidence = temporalVerifyRejectedConfidence
			e.ConfidenceLabel = ""
			e.Meta[basetypes.MetaSpeculative] = true
		}
		batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
	}
	g.ReindexEdges(batch)
	return report
}

// ────────────────────────── temporal_orphans.go ──────────────────────────

// TemporalOrphan 命名 Temporal 契约中在图内没有对应方的一侧。
type TemporalOrphan struct {
	From string `json:"from"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
}

// TemporalOrphanReport 是 DetectTemporalOrphans 的结果。
type TemporalOrphanReport struct {
	BrokenDispatch  []TemporalOrphan `json:"broken_dispatch"`
	SignalNoHandler []TemporalOrphan `json:"signal_no_handler"`
	QueryNoHandler  []TemporalOrphan `json:"query_no_handler"`
	OrphanActivity  []string         `json:"orphan_activity"`
	OrphanWorkflow  []string         `json:"orphan_workflow"`
}

// DetectTemporalOrphans 遍历已解析的 Temporal 图并报告完整性缺口。
func DetectTemporalOrphans(g graph_store.Store) TemporalOrphanReport {
	var rep TemporalOrphanReport
	if g == nil {
		return rep
	}

	signalHandled := map[string]bool{}
	queryHandled := map[string]bool{}
	consumed := map[string]bool{}

	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		via, _ := e.Meta[basetypes.MetaVia].(string)
		kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
		name, _ := e.Meta[basetypes.MetaTemporalName].(string)
		switch via {
		case "temporal.handler":
			switch kind {
			case "signal":
				signalHandled[name] = true
			case "query":
				queryHandled[name] = true
			}
		case basetypes.ViaTemporalStub:
			if strings.HasPrefix(e.To, temporalStubPrefix) {
				if isTestFilePath(e.SourceFile) {
					continue
				}
				rep.BrokenDispatch = append(rep.BrokenDispatch, TemporalOrphan{
					From: e.From, Kind: kind, Name: name, File: e.SourceFile, Line: e.Line,
				})
			} else if e.To != "" {
				consumed[e.To] = true
			}
		}
	}

	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		via, _ := e.Meta[basetypes.MetaVia].(string)
		name, _ := e.Meta[basetypes.MetaTemporalName].(string)
		switch via {
		case basetypes.ViaTemporalSignalSend:
			if name != "" && !signalHandled[name] {
				rep.SignalNoHandler = append(rep.SignalNoHandler, TemporalOrphan{
					From: e.From, Kind: "signal", Name: name, File: e.SourceFile, Line: e.Line,
				})
			}
		case basetypes.ViaTemporalQueryCall:
			if name != "" && !queryHandled[name] {
				rep.QueryNoHandler = append(rep.QueryNoHandler, TemporalOrphan{
					From: e.From, Kind: "query", Name: name, File: e.SourceFile, Line: e.Line,
				})
			}
		}
	}

	checkOrphanRole := func(n *basetypes.Node) {
		if n == nil || n.Language != "go" {
			return
		}
		role, _ := n.Meta["temporal_role"].(string)
		switch role {
		case "activity":
			if !consumed[n.ID] {
				rep.OrphanActivity = append(rep.OrphanActivity, n.ID)
			}
		case "workflow":
			if !consumed[n.ID] {
				rep.OrphanWorkflow = append(rep.OrphanWorkflow, n.ID)
			}
		}
	}
	for n := range g.NodesByKind(basetypes.KindFunction) {
		checkOrphanRole(n)
	}
	for n := range g.NodesByKind(basetypes.KindMethod) {
		checkOrphanRole(n)
	}
	return rep
}

// ────────────────────────── testpath.go (本地副本) ──────────────────────────

// isTestFilePath 判断源文件路径是否遵循已知测试约定。
func isTestFilePath(path string) bool {
	if path == "" {
		return false
	}
	dir := filepath.ToSlash(path)
	for _, marker := range []string{"/__tests__/", "/tests/", "/test/", "/spec/"} {
		if strings.Contains(dir, marker) {
			return true
		}
	}
	if strings.HasPrefix(dir, "tests/") || strings.HasPrefix(dir, "test/") || strings.HasPrefix(dir, "spec/") {
		return true
	}

	base := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(base))
	stem := strings.TrimSuffix(base, ext)

	switch ext {
	case ".go":
		return strings.HasSuffix(stem, "_test")
	case ".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs":
		return strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec")
	case ".py":
		return strings.HasPrefix(stem, "test_") || strings.HasSuffix(stem, "_test")
	case ".dart":
		return strings.HasSuffix(stem, "_test")
	case ".rb":
		return strings.HasSuffix(stem, "_spec") || strings.HasSuffix(stem, "_test")
	case ".java", ".kt":
		return strings.HasSuffix(stem, "Test") || strings.HasSuffix(stem, "Tests")
	case ".cs":
		return strings.HasSuffix(stem, "Tests") || strings.HasSuffix(stem, "Test")
	case ".swift":
		return strings.HasSuffix(stem, "Tests")
	case ".php":
		return strings.HasSuffix(stem, "Test") || strings.HasSuffix(stem, "test")
	}
	return false
}

// ────────────────────────── 插件注册 ──────────────────────────

// TemporalStubResolver 是 Temporal workflow→activity 分派层（N35）的图级物化插件，
// 包装为 core.Resolver 接口，Name() 返回 synth.SynthTemporalStub。
var TemporalStubResolver = core.NewNamedResolver(synth.SynthTemporalStub, core.ResolverFunc(ResolveTemporalCalls))
