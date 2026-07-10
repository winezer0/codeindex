package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestScope_CStaticPreference asserts that a C `static` function in
// the caller's file wins over a globally-linked function with the
// same name in another file. Without the scope rule, the generic
// locality cascade would still prefer the same-directory candidate;
// this test puts both candidates in the SAME directory so only the
// static-linkage stamp can disambiguate.
func TestScope_CStaticPreference(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkg/a.c", Kind: basetypes.KindFile, FilePath: "pkg/a.c", Language: "c"})
	g.AddNode(&basetypes.Node{ID: "pkg/b.c", Kind: basetypes.KindFile, FilePath: "pkg/b.c", Language: "c"})
	g.AddNode(&basetypes.Node{
		ID: "pkg/a.c::caller", Kind: basetypes.KindFunction, Name: "caller",
		FilePath: "pkg/a.c", Language: "c",
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/a.c::helper", Kind: basetypes.KindFunction, Name: "helper",
		FilePath: "pkg/a.c", Language: "c",
		Meta: map[string]any{MetaScopeStatic: true},
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/b.c::helper", Kind: basetypes.KindFunction, Name: "helper",
		FilePath: "pkg/b.c", Language: "c",
	})
	e := &basetypes.Edge{
		From: "pkg/a.c::caller", To: "UNRS::helper",
		Kind: basetypes.EdgeCalls, SourceFile: "pkg/a.c", Line: 5,
	}
	g.AddEdge(e)

	stats := New(g).ResolveAll()

	require.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "pkg/a.c::helper", e.To,
		"file-local static must win over a same-name candidate in another file")
}

// TestScope_CppSameNamespacePreference asserts a C++ function in the
// caller's namespace beats a same-named function in a different
// namespace, even when both live in the same directory.
func TestScope_CppSameNamespacePreference(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "src/a.cpp", Kind: basetypes.KindFile, FilePath: "src/a.cpp", Language: "cpp"})
	g.AddNode(&basetypes.Node{
		ID: "src/a.cpp::caller", Kind: basetypes.KindFunction, Name: "caller",
		FilePath: "src/a.cpp", Language: "cpp",
		Meta: map[string]any{MetaScopeNamespace: "app"},
	})
	g.AddNode(&basetypes.Node{
		ID: "src/a.cpp::helper#app", Kind: basetypes.KindFunction, Name: "helper",
		FilePath: "src/a.cpp", Language: "cpp",
		Meta: map[string]any{MetaScopeNamespace: "app"},
	})
	g.AddNode(&basetypes.Node{
		ID: "src/a.cpp::helper#util", Kind: basetypes.KindFunction, Name: "helper",
		FilePath: "src/a.cpp", Language: "cpp",
		Meta: map[string]any{MetaScopeNamespace: "util"},
	})
	e := &basetypes.Edge{
		From: "src/a.cpp::caller", To: "UNRS::helper",
		Kind: basetypes.EdgeCalls, SourceFile: "src/a.cpp", Line: 3,
	}
	g.AddEdge(e)

	stats := New(g).ResolveAll()

	require.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "src/a.cpp::helper#app", e.To,
		"same-namespace candidate must win over a same-directory cross-namespace one")
}

// TestScope_CppADLViaArgType asserts argument-dependent lookup: an
// unqualified call to `foo` whose argument hints at a type in
// namespace N must bind to a `foo` defined in namespace N, even when
// the caller's namespace has no such function.
func TestScope_CppADLViaArgType(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "src/a.cpp", Kind: basetypes.KindFile, FilePath: "src/a.cpp", Language: "cpp"})
	g.AddNode(&basetypes.Node{ID: "src/b.cpp", Kind: basetypes.KindFile, FilePath: "src/b.cpp", Language: "cpp"})
	g.AddNode(&basetypes.Node{
		ID: "src/a.cpp::caller", Kind: basetypes.KindFunction, Name: "caller",
		FilePath: "src/a.cpp", Language: "cpp",
		Meta: map[string]any{MetaScopeNamespace: "app"},
	})
	// The only "process" candidate is in namespace `util` — same-
	// namespace lookup would miss it; ADL via the arg-type hint
	// (`util::Widget`) is the only path that lands the bind.
	g.AddNode(&basetypes.Node{
		ID: "src/b.cpp::process#util", Kind: basetypes.KindFunction, Name: "process",
		FilePath: "src/b.cpp", Language: "cpp",
		Meta: map[string]any{MetaScopeNamespace: "util"},
	})
	e := &basetypes.Edge{
		From: "src/a.cpp::caller", To: "UNRS::process",
		Kind: basetypes.EdgeCalls, SourceFile: "src/a.cpp", Line: 4,
		Meta: map[string]any{MetaScopeArgTypes: "util::Widget"},
	}
	g.AddEdge(e)

	stats := New(g).ResolveAll()

	require.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "src/b.cpp::process#util", e.To,
		"ADL must walk arg-type namespaces when same-namespace lookup misses")
}

// TestScope_JavaEnclosingClassPreference asserts an unqualified call
// inside class X binds to X's method first, even when a same-named
// method exists on another class in the same package.
func TestScope_JavaEnclosingClassPreference(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "app/User.java", Kind: basetypes.KindFile, FilePath: "app/User.java", Language: "java"})
	g.AddNode(&basetypes.Node{
		ID: "app/User.java::User", Kind: basetypes.KindType, Name: "User",
		FilePath: "app/User.java", Language: "java",
	})
	g.AddNode(&basetypes.Node{
		ID: "app/User.java::User.save", Kind: basetypes.KindMethod, Name: "save",
		FilePath: "app/User.java", Language: "java",
		Meta: map[string]any{basetypes.MetaReceiver: "User", MetaScopeClass: "User"},
	})
	g.AddNode(&basetypes.Node{
		ID: "app/User.java::User.validate", Kind: basetypes.KindMethod, Name: "validate",
		FilePath: "app/User.java", Language: "java",
		Meta: map[string]any{basetypes.MetaReceiver: "User", MetaScopeClass: "User"},
	})
	g.AddNode(&basetypes.Node{
		ID: "app/Other.java::Other.validate", Kind: basetypes.KindMethod, Name: "validate",
		FilePath: "app/Other.java", Language: "java",
		Meta: map[string]any{basetypes.MetaReceiver: "Other", MetaScopeClass: "Other"},
	})
	// User.save() calls validate() unqualified — must bind to User.validate.
	e := &basetypes.Edge{
		From: "app/User.java::User.save", To: "UNRS::*.validate",
		Kind: basetypes.EdgeCalls, SourceFile: "app/User.java", Line: 12,
	}
	g.AddEdge(e)

	stats := New(g).ResolveAll()

	require.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "app/User.java::User.validate", e.To,
		"unqualified call in class X must bind to X's method, not a same-named one elsewhere")
}

// TestScope_JavaSuperChainWalk asserts the scope resolver walks the
// extends chain when the unqualified call doesn't bind to the
// enclosing class.
func TestScope_JavaSuperChainWalk(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "app/Base.java", Kind: basetypes.KindFile, FilePath: "app/Base.java", Language: "java"})
	g.AddNode(&basetypes.Node{ID: "app/Child.java", Kind: basetypes.KindFile, FilePath: "app/Child.java", Language: "java"})
	g.AddNode(&basetypes.Node{
		ID: "app/Base.java::Base", Kind: basetypes.KindType, Name: "Base",
		FilePath: "app/Base.java", Language: "java",
	})
	g.AddNode(&basetypes.Node{
		ID: "app/Child.java::Child", Kind: basetypes.KindType, Name: "Child",
		FilePath: "app/Child.java", Language: "java",
		Meta: map[string]any{MetaScopeParentClass: "Base"},
	})
	g.AddNode(&basetypes.Node{
		ID: "app/Base.java::Base.helper", Kind: basetypes.KindMethod, Name: "helper",
		FilePath: "app/Base.java", Language: "java",
		Meta: map[string]any{basetypes.MetaReceiver: "Base", MetaScopeClass: "Base"},
	})
	g.AddNode(&basetypes.Node{
		ID: "app/Child.java::Child.run", Kind: basetypes.KindMethod, Name: "run",
		FilePath: "app/Child.java", Language: "java",
		Meta: map[string]any{basetypes.MetaReceiver: "Child", MetaScopeClass: "Child"},
	})
	// Decoy: another class has a same-name `helper`.
	g.AddNode(&basetypes.Node{
		ID: "app/Other.java::Other.helper", Kind: basetypes.KindMethod, Name: "helper",
		FilePath: "app/Other.java", Language: "java",
		Meta: map[string]any{basetypes.MetaReceiver: "Other", MetaScopeClass: "Other"},
	})
	// Child.run() calls helper() — should walk to Base.helper.
	e := &basetypes.Edge{
		From: "app/Child.java::Child.run", To: "UNRS::*.helper",
		Kind: basetypes.EdgeCalls, SourceFile: "app/Child.java", Line: 4,
	}
	g.AddEdge(e)

	stats := New(g).ResolveAll()

	require.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "app/Base.java::Base.helper", e.To,
		"super-chain walk must land helper() on the parent class")
}

// TestScope_PhpParentCall asserts that `parent::foo()` in PHP binds
// to the parent class's foo, even with a same-name decoy elsewhere.
func TestScope_PhpParentCall(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "src/Base.php", Kind: basetypes.KindFile, FilePath: "src/Base.php", Language: "php"})
	g.AddNode(&basetypes.Node{ID: "src/Child.php", Kind: basetypes.KindFile, FilePath: "src/Child.php", Language: "php"})
	g.AddNode(&basetypes.Node{
		ID: "src/Base.php::Base", Kind: basetypes.KindType, Name: "Base",
		FilePath: "src/Base.php", Language: "php",
	})
	g.AddNode(&basetypes.Node{
		ID: "src/Child.php::Child", Kind: basetypes.KindType, Name: "Child",
		FilePath: "src/Child.php", Language: "php",
		Meta: map[string]any{MetaScopeParentClass: "Base"},
	})
	g.AddNode(&basetypes.Node{
		ID: "src/Base.php::Base.handle", Kind: basetypes.KindMethod, Name: "handle",
		FilePath: "src/Base.php", Language: "php",
		Meta: map[string]any{basetypes.MetaReceiver: "Base", MetaScopeClass: "Base"},
	})
	g.AddNode(&basetypes.Node{
		ID: "src/Child.php::Child.handle", Kind: basetypes.KindMethod, Name: "handle",
		FilePath: "src/Child.php", Language: "php",
		Meta: map[string]any{basetypes.MetaReceiver: "Child", MetaScopeClass: "Child"},
	})
	g.AddNode(&basetypes.Node{
		ID: "src/Other.php::Other.handle", Kind: basetypes.KindMethod, Name: "handle",
		FilePath: "src/Other.php", Language: "php",
		Meta: map[string]any{basetypes.MetaReceiver: "Other", MetaScopeClass: "Other"},
	})
	// Child.handle() calls parent::handle() — must bind to Base.handle.
	e := &basetypes.Edge{
		From: "src/Child.php::Child.handle", To: "UNRS::*.handle",
		Kind: basetypes.EdgeCalls, SourceFile: "src/Child.php", Line: 7,
		Meta: map[string]any{MetaScopeKind: ScopeKindParent},
	}
	g.AddEdge(e)

	stats := New(g).ResolveAll()

	require.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "src/Base.php::Base.handle", e.To,
		"parent:: must walk extends chain to Base.handle")
}

// TestScope_PhpSelfCall asserts `self::foo()` pins to the enclosing
// class's method, regardless of where the same-named decoy lives.
func TestScope_PhpSelfCall(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "src/Service.php", Kind: basetypes.KindFile, FilePath: "src/Service.php", Language: "php"})
	g.AddNode(&basetypes.Node{
		ID: "src/Service.php::Service.boot", Kind: basetypes.KindMethod, Name: "boot",
		FilePath: "src/Service.php", Language: "php",
		Meta: map[string]any{basetypes.MetaReceiver: "Service", MetaScopeClass: "Service"},
	})
	g.AddNode(&basetypes.Node{
		ID: "src/Service.php::Service.init", Kind: basetypes.KindMethod, Name: "init",
		FilePath: "src/Service.php", Language: "php",
		Meta: map[string]any{basetypes.MetaReceiver: "Service", MetaScopeClass: "Service"},
	})
	g.AddNode(&basetypes.Node{
		ID: "src/Other.php::Other.init", Kind: basetypes.KindMethod, Name: "init",
		FilePath: "src/Other.php", Language: "php",
		Meta: map[string]any{basetypes.MetaReceiver: "Other", MetaScopeClass: "Other"},
	})
	e := &basetypes.Edge{
		From: "src/Service.php::Service.boot", To: "UNRS::*.init",
		Kind: basetypes.EdgeCalls, SourceFile: "src/Service.php", Line: 3,
		Meta: map[string]any{MetaScopeKind: ScopeKindSelf},
	}
	g.AddEdge(e)

	stats := New(g).ResolveAll()

	require.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "src/Service.php::Service.init", e.To,
		"self:: must pin to the enclosing class's method")
}

// TestScope_StampedAsScopeResolution asserts the scope path stamps
// `resolution=scope` on the edge so the gain telemetry + agent
// observability can tell scope wins from generic-locality wins.
func TestScope_StampedAsScopeResolution(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkg/a.c", Kind: basetypes.KindFile, FilePath: "pkg/a.c", Language: "c"})
	g.AddNode(&basetypes.Node{
		ID: "pkg/a.c::caller", Kind: basetypes.KindFunction, Name: "caller",
		FilePath: "pkg/a.c", Language: "c",
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/a.c::helper", Kind: basetypes.KindFunction, Name: "helper",
		FilePath: "pkg/a.c", Language: "c",
		Meta: map[string]any{MetaScopeStatic: true},
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/b.c::helper", Kind: basetypes.KindFunction, Name: "helper",
		FilePath: "pkg/b.c", Language: "c",
	})
	e := &basetypes.Edge{
		From: "pkg/a.c::caller", To: "UNRS::helper",
		Kind: basetypes.EdgeCalls, SourceFile: "pkg/a.c", Line: 5,
	}
	g.AddEdge(e)

	New(g).ResolveAll()

	require.NotNil(t, e.Meta)
	assert.Equal(t, "scope", e.Meta["resolution"],
		"scope-resolved edge must carry resolution=scope so telemetry can distinguish it")
	assert.Equal(t, basetypes.OriginASTResolved, e.Origin,
		"scope-resolved edge must stamp OriginASTResolved")
}

// TestScope_FallthroughWhenNoEvidence asserts the scope resolver is a
// no-op when none of the language-specific evidence is present —
// behaviour stays identical to pre-N8 for unaffected call sites.
func TestScope_FallthroughWhenNoEvidence(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkg/a.c", Kind: basetypes.KindFile, FilePath: "pkg/a.c", Language: "c"})
	g.AddNode(&basetypes.Node{
		ID: "pkg/a.c::caller", Kind: basetypes.KindFunction, Name: "caller",
		FilePath: "pkg/a.c", Language: "c",
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/a.c::helper", Kind: basetypes.KindFunction, Name: "helper",
		FilePath: "pkg/a.c", Language: "c",
		// No scope_static, no scope_ns, no scope_class.
	})
	e := &basetypes.Edge{
		From: "pkg/a.c::caller", To: "UNRS::helper",
		Kind: basetypes.EdgeCalls, SourceFile: "pkg/a.c", Line: 5,
	}
	g.AddEdge(e)

	stats := New(g).ResolveAll()

	require.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "pkg/a.c::helper", e.To,
		"no-evidence edge must still resolve via the generic cascade")
	// Without scope evidence, resolution should NOT be tagged
	// "scope" — the generic locality path took over.
	if e.Meta != nil {
		assert.NotEqual(t, "scope", e.Meta["resolution"],
			"generic-locality resolution must not falsely claim scope evidence")
	}
}
