package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/codeindex/resolver/candidatepipeline"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/codeindex/resolver/resolutionmetrics"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
)

func normalizeCallableAccessTest(nodes ...*basetypes.Node) {
	for _, node := range nodes {
		boundaries := callable.AccessBoundaries(node)
		for index := range boundaries {
			switch boundaries[index].Scope {
			case basetypes.AccessScopeFile:
				boundaries[index].Identity = node.FilePath
			case basetypes.AccessScopePackage:
				boundaries[index].Identity = callablepolicy.Package(node)
			case basetypes.AccessScopeModule:
				boundaries[index].Identity = callablepolicy.Module(node)
			case basetypes.AccessScopeProject, basetypes.AccessScopeCrate, basetypes.AccessScopeDirectorySubtree:
				boundaries[index].Identity = callablepolicy.InternalUnit(node)
			case basetypes.AccessScopeCompilationModule:
				boundaries[index].Identity, _ = node.Meta[basetypes.MetaCompilationID].(string)
			case basetypes.AccessScopeAssembly:
				boundaries[index].Identity, _ = node.Meta[basetypes.MetaAssemblyID].(string)
			}
		}
		callable.SetAccessBoundaries(node, boundaries)
		node.AccessBoundaryState = basetypes.AccessBoundaryStateComplete
	}
}

func TestFilterCallCandidatesRejectsProvenVisibilityConflict(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindMethod, TypeName: "Client", Language: basetypes.LanguageCSharp}
	privateMethod := &basetypes.Node{
		ID: "server.run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Server", Language: basetypes.LanguageCSharp,
		Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate},
	}
	publicMethod := &basetypes.Node{
		ID: "api.run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "API", Language: basetypes.LanguageCSharp,
		Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPublic},
	}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, callCandidateCache: make(map[string]candidatepipeline.Evaluation)}
	edge := &basetypes.Edge{From: caller.ID, To: "unresolved.Run", Kind: basetypes.EdgeCalls}

	got := filterCallCandidates(ctx, edge, []*basetypes.Node{privateMethod, publicMethod}, basetypes.LanguageCSharp)
	if len(got) != 1 || got[0].ID != publicMethod.ID {
		t.Fatalf("filtered candidates = %#v, want only public method", got)
	}
}

func TestResolveAllHonorsSameAndCrossPackageVisibility(t *testing.T) {
	tests := []struct {
		name       string
		language   string
		visibility string
		callerPkg  string
		targetPkg  string
		resolved   bool
	}{
		{name: "go same package", language: basetypes.LanguageGo, visibility: basetypes.VisibilityPrivate, callerPkg: "app", targetPkg: "app", resolved: true},
		{name: "go cross package", language: basetypes.LanguageGo, visibility: basetypes.VisibilityPrivate, callerPkg: "client", targetPkg: "service"},
		{name: "java same package", language: basetypes.LanguageJava, visibility: basetypes.VisibilityPackage, callerPkg: "app", targetPkg: "app", resolved: true},
		{name: "java cross package", language: basetypes.LanguageJava, visibility: basetypes.VisibilityPackage, callerPkg: "client", targetPkg: "service"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore()
			caller := makeNode("caller", basetypes.KindFunction, "Caller", tt.callerPkg+"/main", tt.callerPkg)
			caller.Language = tt.language
			target := makeNode("target", basetypes.KindFunction, "PackageTarget", tt.targetPkg+"/target", tt.targetPkg)
			target.Language = tt.language
			target.Meta = map[string]any{basetypes.MetaVisibility: tt.visibility}
			appendCallableBoundary(target, basetypes.AccessScopePackage)
			normalizeCallableAccessTest(target)
			edge := &basetypes.Edge{From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: target.Name, Language: tt.language, IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionUnresolved}
			if err := store.AddBatchContext(context.Background(), []*basetypes.Node{caller, target}, []*basetypes.Edge{edge}); err != nil {
				t.Fatal(err)
			}
			mustResolveAll(t, New(store))
			got := findCallEdge(store, caller.ID)
			if got == nil {
				t.Fatal("call edge missing")
			}
			if resolved := got.ResolutionState == basetypes.ResolutionResolved && got.To == target.ID; resolved != tt.resolved {
				t.Fatalf("resolved = %t, want %t; edge=%#v", resolved, tt.resolved, got)
			}
		})
	}
}

func TestFilterCallCandidatesKeepsPythonAdvisoryVisibility(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguagePython}
	candidate := &basetypes.Node{
		ID: "module._run", Kind: basetypes.KindFunction, Name: "_run", Language: basetypes.LanguagePython,
		Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate},
	}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
	edge := &basetypes.Edge{From: caller.ID, To: "unresolved._run", Kind: basetypes.EdgeCalls}

	got := filterCallCandidates(ctx, edge, []*basetypes.Node{candidate}, basetypes.LanguagePython)
	if len(got) != 1 {
		t.Fatalf("python advisory visibility removed candidate: %#v", got)
	}
}

func TestFilterCallCandidatesRejectsStaticDispatchConflict(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindMethod, Language: basetypes.LanguageJava}
	candidate := &basetypes.Node{
		ID: "service.run", Kind: basetypes.KindMethod, Name: "run", Language: basetypes.LanguageJava,
		Meta: map[string]any{basetypes.MetaIsStatic: false},
	}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
	edge := &basetypes.Edge{From: caller.ID, To: "unresolved.run", Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaIsStaticAccess: true}}

	if got := filterCallCandidates(ctx, edge, []*basetypes.Node{candidate}, basetypes.LanguageJava); len(got) != 0 {
		t.Fatalf("static conflict was not rejected: %#v", got)
	}
}

func TestFilterCallCandidatesPackageBoundaries(t *testing.T) {
	tests := []struct {
		name          string
		language      string
		visibility    string
		scope         basetypes.AccessBoundaryScope
		callerUnit    string
		candidateUnit string
		want          int
	}{
		{name: "go same package", language: basetypes.LanguageGo, visibility: basetypes.VisibilityPrivate, scope: basetypes.AccessScopePackage, callerUnit: "go:service", candidateUnit: "go:service", want: 1},
		{name: "go cross package", language: basetypes.LanguageGo, visibility: basetypes.VisibilityPrivate, scope: basetypes.AccessScopePackage, callerUnit: "go:client", candidateUnit: "go:service", want: 0},
		{name: "java same package", language: basetypes.LanguageJava, visibility: basetypes.VisibilityPackage, scope: basetypes.AccessScopePackage, callerUnit: "java:example.service", candidateUnit: "java:example.service", want: 1},
		{name: "java cross package", language: basetypes.LanguageJava, visibility: basetypes.VisibilityPackage, scope: basetypes.AccessScopePackage, callerUnit: "java:example.client", candidateUnit: "java:example.service", want: 0},
		{name: "kotlin same module", language: basetypes.LanguageKotlin, visibility: basetypes.VisibilityInternal, scope: basetypes.AccessScopeCompilationModule, callerUnit: "module:app", candidateUnit: "module:app", want: 1},
		{name: "kotlin cross module", language: basetypes.LanguageKotlin, visibility: basetypes.VisibilityInternal, scope: basetypes.AccessScopeCompilationModule, callerUnit: "module:client", candidateUnit: "module:app", want: 0},
		{name: "csharp same assembly", language: basetypes.LanguageCSharp, visibility: basetypes.VisibilityInternal, scope: basetypes.AccessScopeAssembly, callerUnit: "assembly:app", candidateUnit: "assembly:app", want: 1},
		{name: "csharp cross assembly", language: basetypes.LanguageCSharp, visibility: basetypes.VisibilityInternal, scope: basetypes.AccessScopeAssembly, callerUnit: "assembly:client", candidateUnit: "assembly:app", want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: tt.language, UnitID: tt.callerUnit, Meta: map[string]any{}}
			candidate := &basetypes.Node{ID: "candidate", Kind: basetypes.KindFunction, Name: "run", Language: tt.language, UnitID: tt.candidateUnit, Meta: map[string]any{basetypes.MetaVisibility: tt.visibility}}
			if tt.language == basetypes.LanguageKotlin {
				caller.Meta[basetypes.MetaCompilationID] = tt.callerUnit
				candidate.Meta[basetypes.MetaCompilationID] = tt.candidateUnit
			}
			if tt.language == basetypes.LanguageCSharp {
				caller.Meta[basetypes.MetaAssemblyID] = tt.callerUnit
				candidate.Meta[basetypes.MetaAssemblyID] = tt.candidateUnit
			}
			appendCallableBoundary(candidate, tt.scope)
			normalizeCallableAccessTest(candidate)
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
			edge := &basetypes.Edge{From: caller.ID, To: "unresolved.run", Kind: basetypes.EdgeCalls}
			if got := len(filterCallCandidates(ctx, edge, []*basetypes.Node{candidate}, tt.language)); got != tt.want {
				t.Fatalf("candidate count = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestFilterCallCandidatesProtectedSubtype(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindMethod, TypeName: "Client", Language: basetypes.LanguageJava, UnitID: "client"}
	candidate := &basetypes.Node{ID: "base.run", Kind: basetypes.KindMethod, Name: "run", TypeName: "Base", Language: basetypes.LanguageJava, UnitID: "service", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityProtected}}
	edge := &basetypes.Edge{From: caller.ID, To: "unresolved.run", Kind: basetypes.EdgeCalls}

	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, typeParents: map[string]map[string]struct{}{"Client": {"Base": {}}}}
	if got := filterCallCandidates(ctx, edge, []*basetypes.Node{candidate}, basetypes.LanguageJava); len(got) != 1 {
		t.Fatalf("protected subtype candidate removed: %#v", got)
	}
	ctx.typeParents = map[string]map[string]struct{}{}
	if got := filterCallCandidates(ctx, edge, []*basetypes.Node{candidate}, basetypes.LanguageJava); len(got) != 0 {
		t.Fatalf("protected non-subtype candidate retained: %#v", got)
	}
}

func TestCallablePolicyCacheInvalidatesForNewSubtypeFact(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindMethod, TypeName: "Client", Language: basetypes.LanguageCSharp}
	candidate := &basetypes.Node{ID: "base.run", Kind: basetypes.KindMethod, Name: "run", TypeName: "Base", Language: basetypes.LanguageCSharp, Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityProtected}}
	edge := &basetypes.Edge{From: caller.ID, To: "unresolved.run", Kind: basetypes.EdgeCalls}
	ctx := &ResolverContext{
		nodeByID:           map[string]*basetypes.Node{caller.ID: caller},
		typeParents:        make(map[string]map[string]struct{}),
		callCandidateCache: make(map[string]candidatepipeline.Evaluation),
	}
	if got := filterCallCandidates(ctx, edge, []*basetypes.Node{candidate}, basetypes.LanguageCSharp); len(got) != 0 {
		t.Fatalf("non-subtype candidate retained: %#v", got)
	}
	ctx.addTypeParent("Client", "Base")
	if got := filterCallCandidates(ctx, edge, []*basetypes.Node{candidate}, basetypes.LanguageCSharp); len(got) != 1 {
		t.Fatalf("new subtype fact did not invalidate policy cache: %#v", got)
	}
}

func TestFilterCallCandidatesFileExportAndConstructor(t *testing.T) {
	tests := []struct {
		name      string
		language  string
		caller    *basetypes.Node
		candidate *basetypes.Node
		edgeMeta  map[string]any
		scope     basetypes.AccessBoundaryScope
		want      int
	}{
		{name: "kotlin private same file", language: basetypes.LanguageKotlin, caller: &basetypes.Node{FilePath: "src/a.kt"}, candidate: &basetypes.Node{FilePath: "src/a.kt", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate}}, scope: basetypes.AccessScopeFile, want: 1},
		{name: "kotlin private cross file", language: basetypes.LanguageKotlin, caller: &basetypes.Node{FilePath: "src/b.kt"}, candidate: &basetypes.Node{FilePath: "src/a.kt", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate}}, scope: basetypes.AccessScopeFile, want: 0},
		{name: "typescript unexported cross module", language: basetypes.LanguageTypeScript, caller: &basetypes.Node{FilePath: "client.ts", UnitID: "client"}, candidate: &basetypes.Node{FilePath: "service.ts", UnitID: "service", Meta: map[string]any{basetypes.MetaIsExported: false}}, scope: basetypes.AccessScopeModule, want: 0},
		{name: "typescript exported cross module", language: basetypes.LanguageTypeScript, caller: &basetypes.Node{FilePath: "client.ts", UnitID: "client"}, candidate: &basetypes.Node{FilePath: "service.ts", UnitID: "service", Meta: map[string]any{basetypes.MetaIsExported: true}}, want: 1},
		{name: "constructor rejects ordinary method", language: basetypes.LanguageJava, caller: &basetypes.Node{}, candidate: &basetypes.Node{TypeName: "Service"}, edgeMeta: map[string]any{basetypes.MetaIsConstructor: true}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.caller.ID, tt.caller.Kind, tt.caller.Language = "caller", basetypes.KindFunction, tt.language
			tt.candidate.ID, tt.candidate.Kind, tt.candidate.Name, tt.candidate.Language = "candidate", basetypes.KindMethod, "run", tt.language
			if tt.language == basetypes.LanguageTypeScript || tt.language == basetypes.LanguageKotlin {
				tt.candidate.Kind = basetypes.KindFunction
			}
			appendCallableBoundary(tt.candidate, tt.scope)
			normalizeCallableAccessTest(tt.candidate)
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{tt.caller.ID: tt.caller}, typeParents: make(map[string]map[string]struct{})}
			edge := &basetypes.Edge{From: tt.caller.ID, To: "unresolved.run", Kind: basetypes.EdgeCalls, Meta: tt.edgeMeta}
			if got := len(filterCallCandidates(ctx, edge, []*basetypes.Node{tt.candidate}, tt.language)); got != tt.want {
				t.Fatalf("candidate count = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCallableAccessFactsAcrossLanguages(t *testing.T) {
	tests := []struct {
		name, language, visibility, owner string
		scope                             basetypes.AccessBoundaryScope
	}{
		{name: "go package private", language: basetypes.LanguageGo, visibility: basetypes.VisibilityPrivate, scope: basetypes.AccessScopePackage},
		{name: "c file private", language: basetypes.LanguageC, visibility: basetypes.VisibilityPrivate, scope: basetypes.AccessScopeFile},
		{name: "cpp file private", language: basetypes.LanguageCpp, visibility: basetypes.VisibilityPrivate, scope: basetypes.AccessScopeFile},
		{name: "kotlin top level private", language: basetypes.LanguageKotlin, visibility: basetypes.VisibilityPrivate, scope: basetypes.AccessScopeFile},
		{name: "kotlin internal", language: basetypes.LanguageKotlin, visibility: basetypes.VisibilityInternal, scope: basetypes.AccessScopeCompilationModule},
		{name: "csharp internal", language: basetypes.LanguageCSharp, visibility: basetypes.VisibilityInternal, scope: basetypes.AccessScopeAssembly},
		{name: "rust crate", language: basetypes.LanguageRust, visibility: basetypes.VisibilityInternal, scope: basetypes.AccessScopeCrate},
		{name: "member private stays visibility", language: basetypes.LanguageCSharp, visibility: basetypes.VisibilityPrivate, owner: "Service"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := &basetypes.Node{Language: tt.language, TypeName: tt.owner, FilePath: "service.ext", UnitID: "unit", ProjectID: "project", Meta: map[string]any{basetypes.MetaVisibility: tt.visibility}}
			appendCallableBoundary(node, tt.scope)
			normalizeCallableAccessTest(node)
			facts := callablepolicy.FactsFromNode(node, nil)
			if tt.scope == "" {
				if facts.Visibility != tt.visibility || len(facts.AccessBoundaries) != 0 {
					t.Fatalf("facts = %#v", facts)
				}
				return
			}
			if facts.Visibility != basetypes.VisibilityPublic || len(facts.AccessBoundaries) != 1 || facts.AccessBoundaries[0].Scope != tt.scope {
				t.Fatalf("facts = %#v, want public/%s", facts, tt.scope)
			}
		})
	}
}

func TestCallablePolicyChecksOwnerTypeVisibility(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, UnitID: "client"}
	method := &basetypes.Node{ID: "hidden.run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "hidden", Language: basetypes.LanguageGo, UnitID: "service", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPublic}}
	owner := &basetypes.Node{ID: "hidden", Kind: basetypes.KindType, Name: "hidden", Language: basetypes.LanguageGo, UnitID: "service", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate}}
	appendCallableBoundary(owner, basetypes.AccessScopePackage)
	normalizeCallableAccessTest(owner)
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller, method.ID: method, owner.ID: owner}, nodesByName: map[string][]*basetypes.Node{"hidden": {owner}}}
	edge := &basetypes.Edge{From: caller.ID, To: "unresolved.Run", Kind: basetypes.EdgeCalls}
	if got := filterCallCandidates(ctx, edge, []*basetypes.Node{method}, basetypes.LanguageGo); len(got) != 0 {
		t.Fatalf("public method on package-private type remained callable: %#v", got)
	}
}

func TestResolvedDecisionCannotBypassIndeterminatePolicy(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageKotlin, FilePath: "client.kt"}
	candidate := &basetypes.Node{ID: "candidate", Kind: basetypes.KindFunction, Name: "run", Language: basetypes.LanguageKotlin, Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate}}
	appendCallableBoundary(candidate, basetypes.AccessScopeFile)
	normalizeCallableAccessTest(candidate)
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller, candidate.ID: candidate}}
	edge := &basetypes.Edge{From: caller.ID, To: "unresolved.run", Kind: basetypes.EdgeCalls}

	if queueResolverRetarget(ctx, edge, candidate.ID) {
		t.Fatal("indeterminate candidate bypassed retarget guard")
	}
	if applyResolvedDecision(ctx, edge, candidate, basetypes.EvidenceHeuristic, basetypes.OriginASTInferred, "test") {
		t.Fatal("indeterminate candidate bypassed decision guard")
	}
	if edge.ResolutionState == basetypes.ResolutionResolved || edge.To == candidate.ID {
		t.Fatalf("edge resolved despite indeterminate policy: %#v", edge)
	}
}

func TestRejectedCandidateIsNotPersistedAsActiveEvidence(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindMethod, TypeName: "Client", Language: basetypes.LanguageCSharp}
	candidate := &basetypes.Node{ID: "candidate", Kind: basetypes.KindMethod, Name: "run", TypeName: "Service", Language: basetypes.LanguageCSharp, Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate}}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller, candidate.ID: candidate}}
	edge := &basetypes.Edge{From: caller.ID, To: "unresolved.run", Kind: basetypes.EdgeCalls}

	if applyResolvedDecision(ctx, edge, candidate, basetypes.EvidenceHeuristic, basetypes.OriginASTInferred, "test") {
		t.Fatal("rejected candidate resolved")
	}
	if ids := resolution.ExistingCandidateIDs(edge); len(ids) != 0 {
		t.Fatalf("rejected candidate persisted as evidence: %v", ids)
	}
	if edge.Meta[basetypes.MetaResolverReason] != callablepolicy.ReasonPrivateOwnerConflict {
		t.Fatalf("resolver reason = %#v", edge.Meta[basetypes.MetaResolverReason])
	}
}

func TestCallablePolicyCacheKeyIncludesScopeAndExportFacts(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", UnitID: "client", FilePath: "client.ts"}
	candidate := &basetypes.Node{ID: "candidate", UnitID: "service", Language: basetypes.LanguageTypeScript, Meta: map[string]any{basetypes.MetaIsExported: false}}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls}
	first := callablePolicyCacheKey(ctx, edge, candidate, basetypes.LanguageTypeScript)
	candidate.Meta[basetypes.MetaIsExported] = true
	second := callablePolicyCacheKey(ctx, edge, candidate, basetypes.LanguageTypeScript)
	candidate.FilePath = "service-v2.ts"
	fourth := callablePolicyCacheKey(ctx, edge, candidate, basetypes.LanguageTypeScript)
	callable.AppendAccessBoundary(candidate, basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeProject, Identity: "project", Origin: basetypes.AccessBoundaryOriginDeclaration})
	fifth := callablePolicyCacheKey(ctx, edge, candidate, basetypes.LanguageTypeScript)
	caller.UnitID = "service"
	third := callablePolicyCacheKey(ctx, edge, candidate, basetypes.LanguageTypeScript)
	if first == second || second == fourth || fourth == fifth || fifth == third {
		t.Fatalf("cache key did not isolate facts: %q %q %q %q %q", first, second, fourth, fifth, third)
	}
}

// TestCallablePolicyCacheKeyIncludesOwnerFacts verifies container policy changes invalidate candidates.
func TestCallablePolicyCacheKeyIncludesOwnerFacts(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", UnitID: "client"}
	candidate := &basetypes.Node{ID: "method", Kind: basetypes.KindMethod, TypeName: "Service", UnitID: "service"}
	owner := &basetypes.Node{ID: "owner", Kind: basetypes.KindType, Name: "Service", UnitID: "service", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPublic}}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, nodesByName: map[string][]*basetypes.Node{"Service": {owner}}}
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls}
	first := callablePolicyCacheKey(ctx, edge, candidate, basetypes.LanguageGo)
	owner.Meta[basetypes.MetaVisibility] = basetypes.VisibilityPrivate
	second := callablePolicyCacheKey(ctx, edge, candidate, basetypes.LanguageGo)
	if first == second {
		t.Fatal("owner visibility did not invalidate policy cache key")
	}
}

func TestCallablePolicyMetrics(t *testing.T) {
	rejected := &basetypes.Edge{Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionUnresolved, Meta: map[string]any{
		basetypes.MetaCallablePolicyRejectedReasons: []string{callablepolicy.ReasonConstructorConflict},
		basetypes.MetaCallablePolicyRejectedCount:   1,
	}}
	indeterminate := &basetypes.Edge{Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionUnresolved, Meta: map[string]any{
		basetypes.MetaCandidateEvidence:                  testCandidateEvidence("candidate"),
		basetypes.MetaCallablePolicyIndeterminateReasons: []string{callablepolicy.ReasonVisibilityContextUnknown},
		basetypes.MetaCallablePolicyIndeterminateCount:   1,
	}}
	metrics := resolutionmetrics.Summarize([]*basetypes.Edge{rejected, indeterminate}, 0)
	if metrics.CallablePolicyRejected != 1 || metrics.CallablePolicyIndeterminate != 1 {
		t.Fatalf("policy metrics = %#v", metrics)
	}
	if metrics.CallablePolicyReasons[callablepolicy.ReasonConstructorConflict] != 1 {
		t.Fatalf("policy reason metrics = %#v", metrics.CallablePolicyReasons)
	}
}

// TestCallablePolicyFriendUnitAllowsInternalAccess verifies the shared friend-unit contract.
func TestCallablePolicyFriendUnitAllowsInternalAccess(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", ProjectID: "tests", WorkspaceID: "workspace", RepoPrefix: "repo", Meta: map[string]any{basetypes.MetaAssemblyID: "assembly:tests"}}
	candidate := &basetypes.Node{
		ID: "candidate", Kind: basetypes.KindFunction, Name: "run", Language: basetypes.LanguageCSharp,
		ProjectID: "service", WorkspaceID: "workspace", RepoPrefix: "repo",
		Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityInternal, basetypes.MetaAssemblyID: "assembly:service"},
	}
	appendCallableBoundary(candidate, basetypes.AccessScopeAssembly)
	normalizeCallableAccessTest(candidate)
	boundaries := callable.AccessBoundaries(candidate)
	boundaries[0].Identity = "assembly:service"
	boundaries[0].Grants = []basetypes.AccessGrant{{Identity: "assembly:tests", Origin: basetypes.AccessGrantOriginConfiguration}}
	callable.SetAccessBoundaries(candidate, boundaries)
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls}
	if got := callablePolicyDecision(ctx, edge, candidate, basetypes.LanguageCSharp); got.Compatibility != callablepolicy.Compatible {
		t.Fatalf("callablePolicyDecision() = %#v", got)
	}
}

// TestGoUnexportedMethodUsesPackageVisibility verifies receiver ownership does not narrow Go package access.
func TestGoUnexportedMethodUsesPackageVisibility(t *testing.T) {
	tests := []struct {
		name, callerUnit, callerType string
		want                         int
	}{
		{name: "same package function", callerUnit: "service", want: 1},
		{name: "same package other type", callerUnit: "service", callerType: "Caller", want: 1},
		{name: "cross package", callerUnit: "client"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, TypeName: test.callerType, Language: basetypes.LanguageGo, UnitID: test.callerUnit}
			if test.callerType != "" {
				caller.Kind = basetypes.KindMethod
			}
			candidate := &basetypes.Node{ID: "service.run", Kind: basetypes.KindMethod, Name: "run", TypeName: "Service", Language: basetypes.LanguageGo, UnitID: "service", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate}}
			appendCallableBoundary(candidate, basetypes.AccessScopePackage)
			normalizeCallableAccessTest(candidate)
			edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls}
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
			if got := len(filterCallCandidates(ctx, edge, []*basetypes.Node{candidate}, basetypes.LanguageGo)); got != test.want {
				t.Fatalf("candidate count = %d, want %d", got, test.want)
			}
		})
	}
}

// appendCallableBoundary adds an explicit parser fact to a call-target fixture.
func appendCallableBoundary(node *basetypes.Node, scope basetypes.AccessBoundaryScope) {
	if node == nil || scope == "" {
		return
	}
	callable.AppendAccessBoundary(node, basetypes.AccessBoundaryFact{Scope: scope, Origin: basetypes.AccessBoundaryOriginDeclaration})
}

// TestFilterCallCandidatesPersistsPolicyDiagnosticsAcrossCacheHits verifies complete evaluation caching.
func TestFilterCallCandidatesPersistsPolicyDiagnosticsAcrossCacheHits(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindMethod, TypeName: "Caller", Language: basetypes.LanguageCSharp}
	rejected := &basetypes.Node{ID: "private", Kind: basetypes.KindMethod, TypeName: "Other", Language: basetypes.LanguageCSharp, Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate}}
	unknown := &basetypes.Node{ID: "unknown", Kind: basetypes.KindMethod, TypeName: "Base", Language: basetypes.LanguageCSharp, Meta: map[string]any{basetypes.MetaVisibility: "future_visibility"}}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, callCandidateCache: make(map[string]candidatepipeline.Evaluation)}
	for iteration := 0; iteration < 2; iteration++ {
		edge := &basetypes.Edge{From: caller.ID, To: "unresolved.run", Kind: basetypes.EdgeCalls}
		if got := filterCallCandidates(ctx, edge, []*basetypes.Node{rejected, unknown}, basetypes.LanguageCSharp); len(got) != 1 || got[0] != unknown {
			t.Fatalf("filtered candidates = %#v", got)
		}
		if len(edge.Meta[basetypes.MetaCallablePolicyRejectedReasons].([]string)) != 1 || len(edge.Meta[basetypes.MetaCallablePolicyIndeterminateReasons].([]string)) != 1 {
			t.Fatalf("policy diagnostics = %#v", edge.Meta)
		}
	}
}

// TestMergeResolverEdgeEvidenceUnionsPolicyReasons verifies duplicate-edge diagnostics are lossless.
func TestMergeResolverEdgeEvidenceUnionsPolicyReasons(t *testing.T) {
	existing := &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaCallablePolicyRejectedReasons: []string{"a"},
		basetypes.MetaCandidateExclusions:           []basetypes.CandidateExclusion{{CandidateID: "x", Reason: basetypes.CandidateExclusionVisibilityConflict}},
	}}
	incoming := &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaCallablePolicyRejectedReasons: []any{"a", "b"}, basetypes.MetaCallablePolicyIndeterminateReasons: []string{"c"},
		basetypes.MetaCandidateExclusions: []basetypes.CandidateExclusion{{CandidateID: "y", Reason: basetypes.CandidateExclusionScopeConflict}},
	}}
	mergeResolverEdgeEvidence(existing, incoming)
	if got := existing.Meta[basetypes.MetaCallablePolicyRejectedReasons].([]string); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("rejected reasons = %#v", got)
	}
	if got := existing.Meta[basetypes.MetaCallablePolicyIndeterminateReasons].([]string); len(got) != 1 || got[0] != "c" {
		t.Fatalf("indeterminate reasons = %#v", got)
	}
	exclusions, err := basetypes.DecodeCandidateExclusions(existing.Meta[basetypes.MetaCandidateExclusions])
	if err != nil || len(exclusions) != 2 {
		t.Fatalf("candidate exclusions = %#v, err = %v", exclusions, err)
	}
}
