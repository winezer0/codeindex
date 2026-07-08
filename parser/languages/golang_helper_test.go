package languages

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// --- helpers ---

func nodesOfKind(nodes []*basetypes.Node, kind basetypes.NodeKind) []*basetypes.Node {
	var out []*basetypes.Node
	for _, n := range nodes {
		if n.Kind == kind {
			out = append(out, n)
		}
	}
	return out
}

func edgesOfKind(edges []*basetypes.Edge, kind basetypes.EdgeKind) []*basetypes.Edge {
	var out []*basetypes.Edge
	for _, e := range edges {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func TestGoExtractor_StructFieldNodes(t *testing.T) {
	src := []byte(`package main

// User holds the basics.
type User struct {
	// Name is the public name.
	Name string
	age  int
	*Base
	pkg.Embedded
}

type Base struct{}
`)
	e := NewGoExtractor()
	result, err := e.Extract("user.go", src)
	require.NoError(t, err)

	byID := map[string]*basetypes.Node{}
	for _, n := range result.Nodes {
		byID[n.ID] = n
	}

	name := byID["user.go::User.Name"]
	require.NotNil(t, name)
	assert.Equal(t, basetypes.KindField, name.Kind)
	assert.Equal(t, "public", name.Meta["visibility"])
	assert.Equal(t, "string", name.Meta["field_type"])
	assert.Equal(t, "Name is the public name.", name.Meta["doc"])

	age := byID["user.go::User.age"]
	require.NotNil(t, age)
	assert.Equal(t, "package", age.Meta["visibility"])
	assert.Equal(t, "int", age.Meta["field_type"])

	// Embedded pointer field — name is "Base".
	base := byID["user.go::User.Base"]
	require.NotNil(t, base, "embedded pointer field Base missing")

	// Qualified embedded field — name is "Embedded".
	emb := byID["user.go::User.Embedded"]
	require.NotNil(t, emb, "qualified embedded field Embedded missing")

	// MemberOf edges should hop field → owner type.
	memberOf := edgesOfKind(result.Edges, basetypes.EdgeMemberOf)
	hasNameToUser := false
	for _, edge := range memberOf {
		if edge.From == "user.go::User.Name" && edge.To == "user.go::User" {
			hasNameToUser = true
		}
	}
	if !hasNameToUser {
		t.Fatalf("missing MemberOf edge User.Name → User")
	}
}

func TestGoExtractor_FieldWrites(t *testing.T) {
	src := []byte(`package main

type Server struct {
	port int
	addr string
}

func (s *Server) SetPort(p int) {
	s.port = p
	s.addr += "x"
	s.port++
}
`)
	e := NewGoExtractor()
	result, err := e.Extract("server.go", src)
	require.NoError(t, err)

	writes := edgesOfKind(result.Edges, basetypes.EdgeWrites)
	if len(writes) < 3 {
		t.Fatalf("expected ≥3 EdgeWrites (one per LHS selector), got %d", len(writes))
	}
	// All writes should originate from SetPort.
	for _, w := range writes {
		if w.From != "server.go::Server.SetPort" {
			t.Errorf("unexpected EdgeWrites source %q (want SetPort)", w.From)
		}
	}
	// Writes target the unresolved field path; the resolver
	// post-pass lands them on the field node.
	hasPort, hasAddr := false, false
	for _, w := range writes {
		if w.To == "unresolved::*.port" {
			hasPort = true
		}
		if w.To == "unresolved::*.addr" {
			hasAddr = true
		}
	}
	if !hasPort {
		t.Fatalf("expected EdgeWrites → unresolved::*.port")
	}
	if !hasAddr {
		t.Fatalf("expected EdgeWrites → unresolved::*.addr")
	}
}

func TestGoExtractor_FieldReads_SelectorValue(t *testing.T) {
	// Selector used as a value (passed to a call, not on LHS) should
	// emit EdgeReads — schema reserves EdgeReferences for type refs.
	src := []byte(`package main

type Server struct {
	port int
	addr string
}

func (s *Server) Snapshot() (int, string) {
	return s.port, s.addr
}
`)
	e := NewGoExtractor()
	result, err := e.Extract("server.go", src)
	require.NoError(t, err)

	reads := edgesOfKind(result.Edges, basetypes.EdgeReads)
	hasPort, hasAddr := false, false
	for _, r := range reads {
		if r.To == "unresolved::*.port" {
			hasPort = true
		}
		if r.To == "unresolved::*.addr" {
			hasAddr = true
		}
	}
	if !hasPort {
		t.Errorf("expected EdgeReads → unresolved::*.port; got reads=%v",
			edgeTargets(reads))
	}
	if !hasAddr {
		t.Errorf("expected EdgeReads → unresolved::*.addr; got reads=%v",
			edgeTargets(reads))
	}

	// Same identifiers should NOT also have surfaced as EdgeReferences,
	// otherwise the resolver double-counts.
	for _, e := range result.Edges {
		if e.Kind == basetypes.EdgeReferences && (e.To == "unresolved::*.port" || e.To == "unresolved::*.addr") {
			t.Errorf("EdgeReferences leaked for value-side field %s — should be EdgeReads", e.To)
		}
	}
}

func TestGoExtractor_FieldReads_StructLiteralFieldValue(t *testing.T) {
	src := []byte(`package main

type Cfg struct {
	Handler func() string
}

func runClean() string { return "ok" }

func newCfg() *Cfg {
	return &Cfg{Handler: runClean}
}
`)
	e := NewGoExtractor()
	result, err := e.Extract("cfg.go", src)
	require.NoError(t, err)

	reads := edgesOfKind(result.Edges, basetypes.EdgeReads)
	found := false
	for _, r := range reads {
		if r.To == "cfg.go::runClean" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected EdgeReads → cfg.go::runClean for struct-literal field value; reads=%v",
			edgeTargets(reads))
	}
}

func edgeTargets(edges []*basetypes.Edge) []string {
	out := make([]string, 0, len(edges))
	for _, e := range edges {
		out = append(out, e.To)
	}
	return out
}

func TestGoExtractor_FieldWrites_TrackedReceiver(t *testing.T) {
	src := []byte(`package main

type Cfg struct{ port int }

func main() {
	c := Cfg{port: 8080}
	c.port = 9090
}
`)
	e := NewGoExtractor()
	result, err := e.Extract("main.go", src)
	require.NoError(t, err)

	writes := edgesOfKind(result.Edges, basetypes.EdgeWrites)
	require.GreaterOrEqual(t, len(writes), 1)
	hasReceiverType := false
	for _, w := range writes {
		if rt, _ := w.Meta["receiver_type"].(string); rt == "Cfg" {
			hasReceiverType = true
		}
	}
	if !hasReceiverType {
		t.Fatalf("expected EdgeWrites with receiver_type=Cfg when receiver is tenv-tracked")
	}
}

func TestGoExtractor_FieldWrites_ResolveAfterIndex(t *testing.T) {
	// Verifies the extractor + indexer + resolver chain: a write to
	// `c.port` lands on the field node when the receiver type is
	// known to the type env.
	src := []byte(`package main

type Cfg struct{ port int }

func main() {
	c := Cfg{port: 8080}
	c.port = 9090
}
`)
	e := NewGoExtractor()
	result, err := e.Extract("main.go", src)
	require.NoError(t, err)

	// Field node should exist.
	var fieldID string
	for _, n := range result.Nodes {
		if n.Kind == basetypes.KindField && n.Name == "port" {
			fieldID = n.ID
		}
	}
	if fieldID != "main.go::Cfg.port" {
		t.Fatalf("expected field node main.go::Cfg.port, got %q", fieldID)
	}

	// Write edge should be unresolved at extraction time and carry
	// receiver_type=Cfg (set from tenv).
	writes := edgesOfKind(result.Edges, basetypes.EdgeWrites)
	require.Len(t, writes, 1)
	if rt, _ := writes[0].Meta["receiver_type"].(string); rt != "Cfg" {
		t.Fatalf("expected receiver_type=Cfg, got %q", rt)
	}
	assert.Equal(t, "unresolved::*.port", writes[0].To)
}

func TestGoExtractor_GenericTypeParams(t *testing.T) {
	src := []byte(`package x

func Map[T any, R comparable](in []T, f func(T) R) []R { return nil }

func (m *Map[K, V]) Get(k K) V { var v V; return v }

type List[T any] struct {
	items []T
}
`)
	e := NewGoExtractor()
	result, err := e.Extract("x.go", src)
	require.NoError(t, err)

	byID := map[string]*basetypes.Node{}
	for _, n := range result.Nodes {
		byID[n.ID] = n
	}

	mapFn := byID["x.go::Map"]
	require.NotNil(t, mapFn)
	tp, _ := mapFn.Meta["type_params"].([]map[string]string)
	require.Len(t, tp, 2)
	assert.Equal(t, "T", tp[0]["name"])
	assert.Equal(t, "any", tp[0]["bound"])
	assert.Equal(t, "R", tp[1]["name"])
	assert.Equal(t, "comparable", tp[1]["bound"])
}

func TestGoExtractor_ThrowsErrorReturn(t *testing.T) {
	src := []byte(`package x

func DoWork() error { return nil }

func ParseInt(s string) (int, error) { return 0, nil }

func MakeUser(name string) (*User, *MyError) { return nil, nil }

func NoError() string { return "" }

type MyError struct{}
type User struct{}
`)
	e := NewGoExtractor()
	result, err := e.Extract("x.go", src)
	require.NoError(t, err)

	throws := edgesOfKind(result.Edges, basetypes.EdgeThrows)
	throwsFrom := map[string]string{}
	for _, e := range throws {
		throwsFrom[e.From] = e.To
	}
	assert.Equal(t, "external::error", throwsFrom["x.go::DoWork"], "DoWork should throw external::error")
	assert.Equal(t, "external::error", throwsFrom["x.go::ParseInt"], "ParseInt's last return is error")
	assert.Equal(t, "unresolved::MyError", throwsFrom["x.go::MakeUser"], "MakeUser throws *MyError")

	if _, ok := throwsFrom["x.go::NoError"]; ok {
		t.Fatalf("NoError shouldn't have an EdgeThrows")
	}
}

func TestGoExtractor_ImportNodes(t *testing.T) {
	src := []byte(`package x

import (
	"fmt"
	"context"
	"github.com/winezer0/codeindex/parser/basetypes"
	g "github.com/winezer0/codeindex/parser/basetypes"
)
`)
	e := NewGoExtractor()
	result, err := e.Extract("x.go", src)
	require.NoError(t, err)

	imports := nodesOfKind(result.Nodes, basetypes.KindImport)
	require.GreaterOrEqual(t, len(imports), 4)

	byID := map[string]*basetypes.Node{}
	for _, n := range imports {
		byID[n.ID] = n
	}

	fmtNode := byID["x.go::import::fmt"]
	require.NotNil(t, fmtNode, "fmt import node missing")
	assert.Equal(t, "fmt", fmtNode.Meta["path"])
	assert.Equal(t, false, fmtNode.Meta["is_external"], "fmt is stdlib, not external")

	graphNode := byID["x.go::import::github.com/winezer0/codeindex/parser/basetypes"]
	require.NotNil(t, graphNode, "module import node missing")
	assert.Equal(t, true, graphNode.Meta["is_external"], "github.com path should be external")

	// Aliased imports: the same path appears once with rawAlias != ""
	// (the second `g "..."` reuses the same ID since we key by path,
	// not by alias). The alias surfaces on the node Meta when
	// declared; for plain re-imports of the same path we keep the
	// last-write-wins behaviour the indexer expects.
	hasAlias := false
	for _, n := range imports {
		if a, _ := n.Meta["alias"].(string); a == "g" {
			hasAlias = true
		}
	}
	assert.True(t, hasAlias, "aliased import 'g' should surface in Meta")
}

func TestGoExtractor_Complexity(t *testing.T) {
	src := []byte(`package x

func Simple() int { return 1 }

func Branchy(x int) int {
	if x > 0 {
		return 1
	}
	for i := 0; i < x; i++ {
		switch i {
		case 0:
			return 0
		case 1:
			return 1
		}
	}
	return -1
}
`)
	e := NewGoExtractor()
	result, err := e.Extract("x.go", src)
	require.NoError(t, err)

	byID := map[string]*basetypes.Node{}
	for _, n := range result.Nodes {
		byID[n.ID] = n
	}

	// Simple has no branches → no complexity meta.
	simple := byID["x.go::Simple"]
	require.NotNil(t, simple)
	if _, ok := simple.Meta["complexity"]; ok {
		t.Fatalf("Simple should have no complexity meta, got %v", simple.Meta["complexity"])
	}

	// Branchy: 1 (base) + if + for + switch + 2 cases = 6.
	branchy := byID["x.go::Branchy"]
	require.NotNil(t, branchy)
	c, ok := branchy.Meta["complexity"].(int)
	require.True(t, ok, "Branchy should have integer complexity")
	if c < 4 {
		t.Fatalf("Branchy complexity = %d, expected >= 4", c)
	}
}

// TestGoExtractor_TypeEnv_FunctionParam covers the case `func F(reg
// *Registry) { reg.Register(...) }`. Before this test was wired the
// extractor only learned receiver types from `var` and `:=` decls, so
// parameter-bound receivers fell through to the resolver's name-only
// fallback and produced wrong edges (the original RegisterAll →
// OverlayManager.Register bug).
func TestGoExtractor_TypeEnv_FunctionParam(t *testing.T) {
	src := []byte(`package main

type Registry struct{}

func (r *Registry) Register(_ any) {}

func RegisterAll(reg *Registry) {
	reg.Register(nil)
}
`)
	e := NewGoExtractor()
	result, err := e.Extract("register.go", src)
	require.NoError(t, err)

	calls := edgesOfKind(result.Edges, basetypes.EdgeCalls)
	var registerCall *basetypes.Edge
	for _, c := range calls {
		if strings.HasSuffix(c.To, ".Register") || strings.HasSuffix(c.To, "*.Register") {
			registerCall = c
			break
		}
	}
	require.NotNil(t, registerCall, "expected a call edge to Register")
	require.NotNil(t, registerCall.Meta, "Register call should carry receiver_type Meta from the function parameter")
	assert.Equal(t, "Registry", registerCall.Meta["receiver_type"])
}

// TestGoExtractor_TypeEnv_FunctionParam_PerScope verifies that two
// functions in the same file with the same parameter name but
// different types each see the right type at their own call sites.
// File-wide tenv would have collapsed both to a single type, so this
// guards against accidental loss of per-function scoping.
func TestGoExtractor_TypeEnv_FunctionParam_PerScope(t *testing.T) {
	src := []byte(`package main

type Registry struct{}
type OverlayManager struct{}

func (r *Registry) Register(_ any) {}
func (m *OverlayManager) Register(_ string) string { return "" }

func RegisterAll(reg *Registry) {
	reg.Register(nil)
}

func WireOverlay(reg *OverlayManager) {
	reg.Register("ws")
}
`)
	e := NewGoExtractor()
	result, err := e.Extract("scopes.go", src)
	require.NoError(t, err)

	wantByCaller := map[string]string{
		"scopes.go::RegisterAll": "Registry",
		"scopes.go::WireOverlay": "OverlayManager",
	}

	got := map[string]string{}
	for _, e := range edgesOfKind(result.Edges, basetypes.EdgeCalls) {
		if !strings.Contains(e.To, "Register") {
			continue
		}
		if e.Meta == nil {
			continue
		}
		if rt, ok := e.Meta["receiver_type"].(string); ok {
			got[e.From] = rt
		}
	}

	for caller, want := range wantByCaller {
		assert.Equal(t, want, got[caller], "caller %s should have receiver_type=%s", caller, want)
	}
}

// TestGoExtractor_TypeEnv_MethodReceiver covers `(s *Server) Foo() {
// s.client.Do() }` — the method receiver `s` itself is parameter-
// bound, so its type must enter the per-function scope or chain walks
// fail. We also need to be sure the receiver name doesn't bleed into
// other functions (per-scope guarantee).
func TestGoExtractor_TypeEnv_MethodReceiver(t *testing.T) {
	src := []byte(`package main

type Inner struct{}
type Server struct{}

func (i *Inner) Bump() {}

func (s *Server) Process() {
	var x *Inner
	x.Bump()
	_ = s
}
`)
	e := NewGoExtractor()
	result, err := e.Extract("server.go", src)
	require.NoError(t, err)

	for _, c := range edgesOfKind(result.Edges, basetypes.EdgeCalls) {
		if !strings.Contains(c.To, "Bump") {
			continue
		}
		require.NotNil(t, c.Meta)
		assert.Equal(t, "Inner", c.Meta["receiver_type"])
	}
}

func TestGoExtractor_TypeAssertionReferences(t *testing.T) {
	src := []byte(`package main

type Doer interface{ Do() }

func run(x any) {
	if d, ok := x.(Doer); ok {
		d.Do()
	}
	_ = x.(other.Fooer)
}
`)
	e := NewGoExtractor()
	result, err := e.Extract("main.go", src)
	require.NoError(t, err)

	var targets []string
	for _, r := range edgesOfKind(result.Edges, basetypes.EdgeReferences) {
		targets = append(targets, r.To)
	}
	// Local type assertion x.(Doer) must reference the asserted type, so an
	// interface used only via an assertion is not seen as dead code.
	assert.Contains(t, targets, "unresolved::Doer")
	// Qualified assertion x.(other.Fooer): the package qualifier is dropped
	// and the type is resolved by bare name like every other type reference.
	assert.Contains(t, targets, "unresolved::Fooer")
}
