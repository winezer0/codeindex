package passes

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// cppArithmetic is the set of normalized arithmetic base types eligible for
// standard arithmetic conversions (rank 2).
var cppArithmetic = map[string]bool{
	"int": true, "double": true, "char": true, "bool": true,
	"long": true, "short": true, "float": true, "unsigned": true,
}

// cppIntegralPromotion maps a small integral type to its promoted form.
var cppIntegralPromotion = map[string]string{
	"char": "int", "bool": "int", "short": "int",
}

// cppShape is the decoded per-parameter indirection sidecar.
type cppShape struct {
	isPointer bool
	isLRef    bool
	isRRef    bool
	isConst   bool
}

// decodeCppShape reads the extractor's bounded indirection sidecar.
func decodeCppShape(code string) cppShape {
	s := cppShape{}
	if strings.HasPrefix(code, "c") {
		s.isConst = true
		code = code[1:]
	}
	switch code {
	case "p":
		s.isPointer = true
	case "l":
		s.isLRef = true
	case "r":
		s.isRRef = true
	}
	return s
}

// cppConversionRank ranks only supported standard conversions, preserving indirection.
func cppConversionRank(argType, paramType string, arg, param cppShape) int {
	if paramType == "..." {
		return 5
	}
	if param.isLRef && arg.isRRef && !param.isConst || param.isRRef && arg.isLRef {
		return 1 << 30
	}
	if argType == paramType {
		if exactShapeCompatible(arg, param) {
			return 0
		}
		return 1 << 30
	}
	if !arg.isPointer && !param.isPointer && cppIntegralPromotion[argType] == paramType && paramType != "" && !param.isLRef {
		return 1
	}
	if !arg.isPointer && !param.isPointer && cppArithmetic[argType] && cppArithmetic[paramType] && !param.isLRef {
		return 2
	}
	if argType == "null" && param.isPointer {
		return 2
	}
	if argType == "null" && paramType == "bool" && !param.isPointer {
		return 3
	}
	if arg.isPointer && paramType == "bool" && !param.isPointer {
		return 2
	}
	if arg.isPointer && param.isPointer && paramType == "void" && (!arg.isConst || param.isConst) {
		return 2
	}
	return 1 << 30
}

// exactShapeCompatible excludes pointer changes and known const-removing bindings.
func exactShapeCompatible(a, p cppShape) bool {
	return a.isPointer == p.isPointer && !(a.isConst && !p.isConst && (p.isPointer || p.isLRef || p.isRRef))
}

type cppCandSig struct {
	node       *basetypes.Node
	paramTypes []string
	shapes     []cppShape
	reqParams  int
	variadic   bool
}

func parseCppCandidate(n *basetypes.Node) (cppCandSig, bool) {
	if n == nil || n.Meta == nil {
		return cppCandSig{}, false
	}
	if _, ok := n.Meta[basetypes.MetaCPPSig]; !ok {
		return cppCandSig{}, false
	}
	c := cppCandSig{node: n}
	if pt, _ := n.Meta[basetypes.MetaCPPParamTypes].(string); pt != "" {
		c.paramTypes = strings.Split(pt, ",")
	}
	if ps, _ := n.Meta[basetypes.MetaCPPParamShapes].(string); ps != "" {
		for _, code := range strings.Split(ps, ",") {
			c.shapes = append(c.shapes, decodeCppShape(code))
		}
	}
	c.reqParams = cppMetaInt(n.Meta, basetypes.MetaCPPReqParams)
	if _, ok := n.Meta[basetypes.MetaCPPVariadic]; ok {
		c.variadic = true
	}
	return c, true
}
func cppMetaInt(m map[string]any, k string) int {
	switch v := m[k].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

// ResolveCppOverload picks the best-matching C++ overload from same-named
// candidates using a bounded subset of standard conversions. Unknown types,
// unsupported indirection and ambiguous rankings do not establish a unique match.
func ResolveCppOverload(argHints []string, candidates []*basetypes.Node) *basetypes.Node {
	var sigs []cppCandSig
	for _, c := range candidates {
		if c == nil || (c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod) {
			continue
		}
		s, ok := parseCppCandidate(c)
		if !ok {
			continue
		}
		if !cppArityCompatible(s, len(argHints)) {
			continue
		}
		sigs = append(sigs, s)
	}
	if len(sigs) == 0 {
		return nil
	}
	normArgs := make([]string, len(argHints))
	argShapes := make([]cppShape, len(argHints))
	for i, a := range argHints {
		if strings.TrimSpace(a) == "" || strings.Count(a, "*") > 1 {
			return nil
		}
		normArgs[i] = NormalizeCppType(a)
		argShapes[i] = cppArgumentShape(a)
	}
	type ranked struct {
		node *basetypes.Node
		vec  []int
	}
	var viable []ranked
	for _, s := range sigs {
		vec := make([]int, len(normArgs))
		bad := false
		for j := range normArgs {
			if normArgs[j] == "" {
				vec[j] = 0
				continue
			}
			pt, psh := cppParamAt(s, j)
			r := cppConversionRank(normArgs[j], pt, argShapes[j], psh)
			if r >= 1<<30 {
				bad = true
				break
			}
			vec[j] = r
		}
		if !bad {
			viable = append(viable, ranked{s.node, vec})
		}
	}
	switch len(viable) {
	case 0:
		return nil
	case 1:
		return viable[0].node
	}
	var nondom []ranked
	for i := range viable {
		dominated := false
		for k := range viable {
			if i != k && cppDominates(viable[k].vec, viable[i].vec) {
				dominated = true
				break
			}
		}
		if !dominated {
			nondom = append(nondom, viable[i])
		}
	}
	if len(nondom) == 1 {
		return nondom[0].node
	}
	return nil
}

// cppArgumentShape preserves explicit pointer, reference and pointee qualification facts.
func cppArgumentShape(raw string) cppShape {
	shape := cppShape{isPointer: strings.Contains(raw, "*"), isRRef: strings.Contains(raw, "&&")}
	shape.isLRef = !shape.isRRef && strings.Contains(raw, "&")
	qualified := raw
	if position := strings.Index(raw, "*"); position >= 0 {
		qualified = raw[:position]
	}
	for _, word := range strings.Fields(qualified) {
		shape.isConst = shape.isConst || word == "const"
	}
	return shape
}
func cppParamAt(s cppCandSig, j int) (string, cppShape) {
	if j < len(s.paramTypes) {
		sh := cppShape{}
		if j < len(s.shapes) {
			sh = s.shapes[j]
		}
		return s.paramTypes[j], sh
	}
	if s.variadic {
		return "...", cppShape{}
	}
	return "", cppShape{}
}
func cppArityCompatible(s cppCandSig, argCount int) bool {
	if s.variadic {
		return argCount >= s.reqParams
	}
	return argCount >= s.reqParams && argCount <= len(s.paramTypes)
}
func cppDominates(a, b []int) bool {
	better := false
	for i := range a {
		if a[i] > b[i] {
			return false
		}
		if a[i] < b[i] {
			better = true
		}
	}
	return better
}

// NormalizeCppType normalizes a C++ type string for comparison.
func NormalizeCppType(raw string) string {
	s := stripCppTemplateArgs(raw)
	s = strings.ReplaceAll(s, "&&", " ")
	s = strings.ReplaceAll(s, "&", " ")
	s = strings.ReplaceAll(s, "*", " ")
	fields := strings.Fields(s)
	kept := fields[:0]
	for _, f := range fields {
		if f == "const" || f == "volatile" {
			continue
		}
		kept = append(kept, f)
	}
	s = strings.Join(kept, " ")
	if i := strings.LastIndex(s, "::"); i >= 0 {
		s = s[i+2:]
	}
	s = strings.TrimSpace(s)
	switch s {
	case "string", "basic_string", "string_view":
		return "string"
	case "unsigned", "unsigned int", "uint", "size_t", "uint32_t", "uint64_t":
		return "unsigned"
	}
	return s
}
func stripCppTemplateArgs(s string) string {
	depth := 0
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}
