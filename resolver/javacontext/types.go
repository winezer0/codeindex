// Package javacontext projects declared Java types without compiler or runtime dependencies.
package javacontext

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	Wildcard      = "?"
	UpperBound    = "extends"
	LowerBound    = "super"
	maxTypeDepth  = 16
	maxTypeLength = 8192
)

// Type preserves a named type's generic arguments and wildcard bounds.
type Type struct {
	Name      string
	Arguments []Type
	Variance  string
}

// String returns the complete canonical type spelling.
func (t Type) String() string {
	if t.Variance != "" {
		return Wildcard + " " + t.Variance + " " + (Type{Name: t.Name, Arguments: t.Arguments}).String()
	}
	if len(t.Arguments) == 0 {
		return t.Name
	}
	args := make([]string, len(t.Arguments))
	for i, arg := range t.Arguments {
		args[i] = arg.String()
	}
	return t.Name + "<" + strings.Join(args, ",") + ">"
}

// Parse accepts bounded named generic types and wildcards, rejecting unsupported syntax.
func Parse(raw string) (Type, bool) {
	if len(raw) > maxTypeLength {
		return Type{}, false
	}
	p := typeParser{raw: strings.TrimSpace(raw)}
	typ, ok := p.read(0)
	p.space()
	return typ, ok && p.at == len(p.raw)
}

type typeParser struct {
	raw string
	at  int
}

// space skips source whitespace without changing name boundaries.
func (p *typeParser) space() {
	for p.at < len(p.raw) && unicode.IsSpace(rune(p.raw[p.at])) {
		p.at++
	}
}

// read parses one recursive type within the explicit depth budget.
func (p *typeParser) read(depth int) (Type, bool) {
	if depth >= maxTypeDepth {
		return Type{}, false
	}
	p.space()
	start := p.at
	for p.at < len(p.raw) && (p.raw[p.at] == '.' || p.raw[p.at] == '$' || p.raw[p.at] == '_' || p.raw[p.at] >= 128 || p.raw[p.at] >= 'a' && p.raw[p.at] <= 'z' || p.raw[p.at] >= 'A' && p.raw[p.at] <= 'Z' || p.raw[p.at] >= '0' && p.raw[p.at] <= '9') {
		p.at++
	}
	if start == p.at {
		if p.at >= len(p.raw) || p.raw[p.at] != '?' {
			return Type{}, false
		}
		p.at++
		p.space()
		for _, variance := range []string{UpperBound, LowerBound} {
			if strings.HasPrefix(p.raw[p.at:], variance) && p.at+len(variance) < len(p.raw) && unicode.IsSpace(rune(p.raw[p.at+len(variance)])) {
				p.at += len(variance)
				bound, ok := p.read(depth + 1)
				bound.Variance = variance
				return bound, ok && bound.Name != Wildcard
			}
		}
		return Type{Name: Wildcard}, true
	}
	typ := Type{Name: p.raw[start:p.at]}
	if !validName(typ.Name) {
		return Type{}, false
	}
	p.space()
	if p.at >= len(p.raw) || p.raw[p.at] != '<' {
		return typ, true
	}
	p.at++
	for {
		arg, ok := p.read(depth + 1)
		if !ok {
			return Type{}, false
		}
		typ.Arguments = append(typ.Arguments, arg)
		p.space()
		if p.at >= len(p.raw) {
			return Type{}, false
		}
		ch := p.raw[p.at]
		p.at++
		if ch == '>' {
			return typ, true
		}
		if ch != ',' {
			return Type{}, false
		}
	}
}

// Substitute replaces exact type variables while retaining all unresolved bounds.
func Substitute(t Type, bindings map[string]Type) Type {
	if replacement, ok := bindings[t.Name]; ok && len(t.Arguments) == 0 {
		if t.Variance != "" {
			replacement.Variance = t.Variance
		}
		return replacement
	}
	args := make([]Type, len(t.Arguments))
	for i, arg := range t.Arguments {
		args[i] = Substitute(arg, bindings)
	}
	t.Arguments = args
	return t
}

// validName rejects empty qualified segments and nonidentifier characters.
func validName(name string) bool {
	if !utf8.ValidString(name) {
		return false
	}
	for _, part := range strings.Split(name, ".") {
		if part == "" {
			return false
		}
		for index, r := range part {
			if r != '_' && r != '$' && !unicode.IsLetter(r) && !(index > 0 && unicode.IsDigit(r)) {
				return false
			}
		}
	}
	return true
}
