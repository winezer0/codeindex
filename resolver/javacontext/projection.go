package javacontext

import "github.com/winezer0/parser/basetypes"

// Signature contains declaration types before receiver-generic substitution.
type Signature struct {
	TypeParameters   []string
	MethodParameters []string
	Parameters       []Type
	Result           Type
}

// Source supplies scoped, unique declarations; false includes missing and ambiguous facts.
type Source interface {
	Declared(string, []string) (Type, bool)
	Binding(basetypes.LexicalPosition) (Type, bool)
	Method(Type, string, int) (Signature, bool)
	Field(Type, string) (Signature, bool)
	Functional(Type) (Signature, bool)
}

// Projection evaluates only static types, independently of callback execution and value flow.
type Projection struct{ Source Source }

// Expression follows bounded receiver syntax through uniquely declared method signatures.
func (p Projection) Expression(expr *basetypes.JavaTypeExpression, depth int) (Type, bool) {
	if p.Source == nil || expr == nil || depth >= basetypes.JavaTypeContextMaxDepth {
		return Type{}, false
	}
	if expr.RawType != "" {
		return p.Source.Declared(expr.RawType, expr.TypeVariables)
	}
	if expr.Method == "" && expr.Field == "" {
		return p.Source.Binding(expr.Declaration)
	}
	receiver, ok := p.Expression(expr.Receiver, depth+1)
	if !ok {
		return Type{}, false
	}
	var signature Signature
	if expr.Field != "" {
		if expr.Method != "" {
			return Type{}, false
		}
		signature, ok = p.Source.Field(receiver, expr.Field)
	} else {
		signature, ok = p.Source.Method(receiver, expr.Method, expr.ArgCount)
	}
	if !ok {
		return Type{}, false
	}
	bound, ok := instantiate(receiver, signature)
	if !ok || bound.Result.Name == "" || bound.Result.Name == Wildcard {
		return Type{}, false
	}
	return bound.Result, true
}

// LambdaParameters grounds one explicit functional target or an exact invocation parameter slot.
func (p Projection) LambdaParameters(context basetypes.JavaLambdaContext, depth int) ([]Type, bool) {
	if depth >= basetypes.JavaTypeContextMaxDepth || p.Source == nil {
		return nil, false
	}
	var target Type
	var ok bool
	if context.Argument == 0 {
		target, ok = p.Expression(context.Target, depth+1)
	} else {
		target, ok = p.argumentTarget(context, depth+1)
	}
	if !ok {
		return nil, false
	}
	signature, ok := p.Source.Functional(target)
	if !ok {
		return nil, false
	}
	bound, ok := instantiate(target, signature)
	if !ok {
		return nil, false
	}
	for i := range bound.Parameters {
		// Java's ground target parameterization uses the supplied wildcard bound.
		bound.Parameters[i].Variance = ""
		if bound.Parameters[i].Name == "" || bound.Parameters[i].Name == Wildcard {
			return nil, false
		}
	}
	return bound.Parameters, true
}

// argumentTarget selects a declaration slot without inferring from the lambda body.
func (p Projection) argumentTarget(context basetypes.JavaLambdaContext, depth int) (Type, bool) {
	call := context.Target
	if call == nil || call.Method == "" || context.Argument < 1 || context.Argument > call.ArgCount {
		return Type{}, false
	}
	receiver, ok := p.Expression(call.Receiver, depth+1)
	if !ok {
		return Type{}, false
	}
	signature, ok := p.Source.Method(receiver, call.Method, call.ArgCount)
	if !ok {
		return Type{}, false
	}
	bound, ok := instantiate(receiver, signature)
	if !ok || context.Argument > len(bound.Parameters) {
		return Type{}, false
	}
	return bound.Parameters[context.Argument-1], true
}

// instantiate substitutes receiver arguments by declaration order, rejecting raw/mismatched generics.
func instantiate(receiver Type, signature Signature) (Signature, bool) {
	if len(receiver.Arguments) != len(signature.TypeParameters) {
		return Signature{}, false
	}
	bindings := make(map[string]Type, len(receiver.Arguments))
	for i, name := range signature.TypeParameters {
		if name == "" {
			return Signature{}, false
		}
		if _, exists := bindings[name]; exists {
			return Signature{}, false
		}
		bindings[name] = receiver.Arguments[i]
	}
	for _, name := range signature.MethodParameters {
		if name == "" {
			return Signature{}, false
		}
		if _, exists := bindings[name]; exists {
			return Signature{}, false
		}
		bindings[name] = Type{Name: Wildcard}
	}
	params := make([]Type, len(signature.Parameters))
	for i, param := range signature.Parameters {
		params[i] = Substitute(param, bindings)
	}
	signature.Parameters = params
	signature.Result = Substitute(signature.Result, bindings)
	return signature, true
}
