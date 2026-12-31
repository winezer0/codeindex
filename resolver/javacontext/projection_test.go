package javacontext

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeSyntaxAndSubstitution preserves nested shapes and rejects malformed or oversized syntax.
func TestTypeSyntaxAndSubstitution(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"String", "String"}, {" java.util.Map < K , List<V> > ", "java.util.Map<K,List<V>>"},
		{"?", "?"}, {"? extends List<T>", "? extends List<T>"}, {"? super T", "? super T"}, {"? extends\nT", "? extends T"}, {"\u7c7b\u578b<\u5b57\u7b26>", "\u7c7b\u578b<\u5b57\u7b26>"},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			typ, ok := Parse(tc.raw)
			require.True(t, ok)
			require.Equal(t, tc.want, typ.String())
		})
	}
	for _, raw := range []string{"", "A<>", "A<T", "A<T;>", "A<T>junk", "A<T,>", "A[]", "1T", "T..U", "T.", ".T", string([]byte{255}), "? extends ?", "? unknown T", strings.Repeat("A<", 20) + "T" + strings.Repeat(">", 20), strings.Repeat("A", 9000)} {
		t.Run(raw[:min(len(raw), 30)], func(t *testing.T) { _, ok := Parse(raw); require.False(t, ok) })
	}
	typ, ok := Parse("Map<T,? super List<T>>")
	require.True(t, ok)
	require.Equal(t, "Map<String,? super List<String>>", Substitute(typ, map[string]Type{"T": {Name: "String"}}).String())
	typ, ok = Parse("? extends T")
	require.True(t, ok)
	require.Equal(t, "? extends String", Substitute(typ, map[string]Type{"T": {Name: "String"}}).String())
}

type testSource struct{ missing, unknown bool }

// Declared decodes known fixture types without consulting an environment.
func (s testSource) Declared(raw string, variables []string) (Type, bool) { return Parse(raw) }

// Binding supplies a single exact parameter fixture.
func (s testSource) Binding(at basetypes.LexicalPosition) (Type, bool) {
	return Type{Name: "String"}, at.Line == 1
}

// Method supplies one receiver signature or a deliberate unresolved result.
func (s testSource) Method(receiver Type, name string, arity int) (Signature, bool) {
	if s.missing {
		return Signature{}, false
	}
	result := Type{Name: "String"}
	if s.unknown {
		result = Type{Name: Wildcard}
	}
	return Signature{TypeParameters: []string{"E"}, Parameters: []Type{{Name: "Fn", Arguments: []Type{{Name: "E"}}}}, Result: result}, name == "map" && arity == 1
}

// Field supplies a generic member result for exact receiver substitution.
func (s testSource) Field(receiver Type, name string) (Signature, bool) {
	return Signature{TypeParameters: []string{"E"}, Result: Type{Name: "E"}}, !s.missing && name == "value"
}

// Functional supplies the fixture's one declared abstract signature.
func (s testSource) Functional(target Type) (Signature, bool) {
	return Signature{TypeParameters: []string{"T"}, Parameters: []Type{{Name: "T", Variance: LowerBound}}}, target.Name == "Fn"
}

// TestContextProjection exercises argument targets, bounds and every conservative projection boundary.
func TestContextProjection(t *testing.T) {
	p := Projection{Source: testSource{}}
	call := &basetypes.JavaTypeExpression{Receiver: &basetypes.JavaTypeExpression{RawType: "List<String>"}, Method: "map", ArgCount: 1}
	params, ok := p.LambdaParameters(basetypes.JavaLambdaContext{Target: call, Argument: 1}, 0)
	require.True(t, ok)
	require.Equal(t, []Type{{Name: "String"}}, params)
	params, ok = p.LambdaParameters(basetypes.JavaLambdaContext{Target: &basetypes.JavaTypeExpression{RawType: "Fn<String>"}}, 0)
	require.True(t, ok)
	require.Equal(t, []Type{{Name: "String"}}, params)
	typ, ok := p.Expression(call, 0)
	require.True(t, ok)
	require.Equal(t, "String", typ.String())
	typ, ok = p.Expression(&basetypes.JavaTypeExpression{Declaration: basetypes.LexicalPosition{Line: 1}}, 0)
	require.True(t, ok)
	require.Equal(t, "String", typ.String())
	for _, expr := range []*basetypes.JavaTypeExpression{nil, {RawType: "A<>"}, {}, {Method: "map", ArgCount: 1}, {Receiver: &basetypes.JavaTypeExpression{RawType: "List<String>"}, Method: "missing"}, {Receiver: &basetypes.JavaTypeExpression{RawType: "List"}, Method: "map", ArgCount: 1}} {
		_, ok := p.Expression(expr, 0)
		require.False(t, ok)
	}
	_, ok = (Projection{}).Expression(call, 0)
	require.False(t, ok)
	_, ok = p.Expression(call, basetypes.JavaTypeContextMaxDepth)
	require.False(t, ok)
	_, ok = (Projection{Source: testSource{missing: true}}).Expression(call, 0)
	require.False(t, ok)
	_, ok = (Projection{Source: testSource{unknown: true}}).Expression(call, 0)
	require.False(t, ok)
	for _, context := range []basetypes.JavaLambdaContext{{}, {Target: call, Argument: -1}, {Target: call, Argument: 2}, {Target: &basetypes.JavaTypeExpression{RawType: "Fn"}}, {Target: &basetypes.JavaTypeExpression{RawType: "Fn<?>"}}, {Target: &basetypes.JavaTypeExpression{RawType: "Other<String>"}}, {Target: &basetypes.JavaTypeExpression{RawType: "Fn<String>"}, Argument: 1}} {
		_, ok := p.LambdaParameters(context, 0)
		require.False(t, ok)
	}
	_, ok = (Projection{}).LambdaParameters(basetypes.JavaLambdaContext{}, 0)
	require.False(t, ok)
	_, ok = p.LambdaParameters(basetypes.JavaLambdaContext{}, basetypes.JavaTypeContextMaxDepth)
	require.False(t, ok)
	_, ok = (Projection{Source: testSource{missing: true}}).LambdaParameters(basetypes.JavaLambdaContext{Target: call, Argument: 1}, 0)
	require.False(t, ok)
}

// TestSignatureInstantiation does not invent method generic arguments or accept conflicting slots.
func TestSignatureInstantiation(t *testing.T) {
	sig, ok := instantiate(Type{Name: "List", Arguments: []Type{{Name: "String"}}}, Signature{TypeParameters: []string{"E"}, MethodParameters: []string{"R"}, Parameters: []Type{{Name: "E"}}, Result: Type{Name: "R"}})
	require.True(t, ok)
	require.Equal(t, []Type{{Name: "String"}}, sig.Parameters)
	require.Equal(t, Wildcard, sig.Result.Name)
	for _, signature := range []Signature{{TypeParameters: []string{""}}, {TypeParameters: []string{"T", "T"}}, {TypeParameters: []string{"T"}, MethodParameters: []string{"T"}}, {MethodParameters: []string{""}}} {
		args := make([]Type, len(signature.TypeParameters))
		_, ok := instantiate(Type{Arguments: args}, signature)
		require.False(t, ok)
	}
}

// TestFieldProjection substitutes the owning generic type and preserves missing or malformed boundaries.
func TestFieldProjection(t *testing.T) {
	expr := &basetypes.JavaTypeExpression{Receiver: &basetypes.JavaTypeExpression{RawType: "Box<String>"}, Field: "value"}
	value, ok := (Projection{Source: testSource{}}).Expression(expr, 0)
	require.True(t, ok)
	require.Equal(t, "String", value.String())
	_, ok = (Projection{Source: testSource{missing: true}}).Expression(expr, 0)
	require.False(t, ok)
	expr.Method = "map"
	_, ok = (Projection{Source: testSource{}}).Expression(expr, 0)
	require.False(t, ok)
	expr.Method = ""
	expr.Receiver.RawType = "Box"
	_, ok = (Projection{Source: testSource{}}).Expression(expr, 0)
	require.False(t, ok)
}
