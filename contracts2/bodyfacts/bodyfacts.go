// bodyfacts 提供基于 AST 的请求/响应体分析（Go tree-sitter 路径）。
// 内部语义分类与 parser/languages/golang/http_semantics.go 保持一致。
package bodyfacts

import (
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
	sitter "github.com/winezer0/parser/tsitter"
)

func init() {
	RegisterBodyFactsFactory("go", newGoBodyFacts)
}

// Binding 表示变量绑定信息。
type Binding struct {
	Kind string
	Type string
}

// ResponseCall 表示一个响应函数调用。
type ResponseCall struct {
	Func      string
	Arguments []string
	Status    int
}

// RequestBinding 表示请求体绑定。
type RequestBinding struct {
	Func string
	Type string
}

// BodyFacts 定义单个处理器函数体的事实接口。
type BodyFacts interface {
	VarBinding(name string) Binding
	ResponseCalls() []ResponseCall
	StatusWrites() []int
	QueryReads() []string
	RequestBindings() []RequestBinding
}

// EnrichHTTPContract 使用 BodyFacts 增强契约的 Meta 字段。
func EnrichHTTPContract(c *contracts2.Contract, bf BodyFacts) {
	if c == nil || bf == nil {
		return
	}
	if c.Meta == nil {
		c.Meta = map[string]any{}
	}
	if calls := bf.ResponseCalls(); len(calls) > 0 {
		for _, rc := range calls {
			if rc.Func == "JSON" && len(rc.Arguments) >= 2 {
				c.Meta["response_type"] = rc.Arguments[1]
				c.Meta["schema_source"] = "extracted"
			}
		}
	}
	if codes := bf.StatusWrites(); len(codes) > 0 {
		c.Meta["status_codes"] = codes
	}
	if queries := bf.QueryReads(); len(queries) > 0 {
		c.Meta["query_params"] = queries
	}
	if bindings := bf.RequestBindings(); len(bindings) > 0 {
		for _, b := range bindings {
			if b.Type != "" {
				c.Meta["request_type"] = b.Type
				c.Meta["schema_source"] = "extracted"
				break
			}
		}
	}
}

// ParseTreeHandle 定义解析树接口。
type ParseTreeHandle interface {
	Source() []byte
	Lang() string
}

// treeRooter 用于获取 tree-sitter 根节点。
type treeRooter interface {
	Tree() *sitter.Tree
}

// factoryByLang 存储各语言的工厂函数。
var factoryByLang = map[string]func(tree ParseTreeHandle, handler *basetypes.Node) BodyFacts{
	"go": newGoBodyFacts,
}

// RegisterBodyFactsFactory 注册语言的 BodyFacts 工厂。
func RegisterBodyFactsFactory(lang string, factory func(tree ParseTreeHandle, handler *basetypes.Node) BodyFacts) {
	factoryByLang[lang] = factory
}

// MakeBodyFacts 创建 BodyFacts 实例。
func MakeBodyFacts(tree ParseTreeHandle, handler *basetypes.Node) BodyFacts {
	if tree == nil || handler == nil {
		return nopBodyFacts{}
	}
	lang := tree.Lang()
	if factory, ok := factoryByLang[lang]; ok {
		return factory(tree, handler)
	}
	return nopBodyFacts{}
}

// goBodyFacts 是 Go 语言的 BodyFacts 实现。
type goBodyFacts struct {
	src             []byte
	handler         *basetypes.Node
	bindings        map[string]Binding
	responseCalls   []ResponseCall
	statusWrites    []int
	queryReads      []string
	requestBindings []RequestBinding
}

func newGoBodyFacts(tree ParseTreeHandle, handler *basetypes.Node) BodyFacts {
	if tree == nil || handler == nil {
		return nopBodyFacts{}
	}
	bf := &goBodyFacts{
		src:      tree.Source(),
		handler:  handler,
		bindings: map[string]Binding{},
	}
	bf.analyze(tree)
	return bf
}

func (bf *goBodyFacts) VarBinding(name string) Binding  { return bf.bindings[name] }
func (bf *goBodyFacts) ResponseCalls() []ResponseCall   { return bf.responseCalls }
func (bf *goBodyFacts) StatusWrites() []int             { return bf.statusWrites }
func (bf *goBodyFacts) QueryReads() []string            { return bf.queryReads }
func (bf *goBodyFacts) RequestBindings() []RequestBinding { return bf.requestBindings }

func (bf *goBodyFacts) analyze(tree ParseTreeHandle) {
	root := bf.treeRoot(tree)
	if root == nil {
		return
	}
	body := bf.findHandlerBody(root)
	if body == nil {
		return
	}
	bf.walk(body)
}

func (bf *goBodyFacts) treeRoot(tree ParseTreeHandle) *sitter.Node {
	if t, ok := tree.(treeRooter); ok && t.Tree() != nil {
		return t.Tree().RootNode()
	}
	return nil
}

func (bf *goBodyFacts) findHandlerBody(root *sitter.Node) *sitter.Node {
	target := bf.handler.StartLine - 1
	if body := findFuncBodyAt(root, target); body != nil {
		return body
	}
	return nil
}

func (bf *goBodyFacts) walk(node *sitter.Node) {
	if node == nil {
		return
	}
	switch node.Type() {
	case "short_var_declaration":
		bf.recordShortVarDecl(node)
	case "assignment_statement":
		bf.recordAssignment(node)
	case "var_spec":
		bf.recordVarSpec(node)
	case "call_expression":
		bf.recordCall(node)
	case "selector_expression":
		bf.recordSelectorExpr(node)
	}
	for i := 0; i < int(node.NamedChildCount()); i++ {
		bf.walk(node.NamedChild(i))
	}
}

func (bf *goBodyFacts) recordShortVarDecl(node *sitter.Node) {
	left := node.ChildByFieldName("left")
	right := node.ChildByFieldName("right")
	if left == nil || right == nil {
		return
	}
	names := extractIdentifierNames(left, bf.src)
	types := extractExprTypes(right, bf.src)
	for i, name := range names {
		if name == "_" || name == "" {
			continue
		}
		b := Binding{Kind: "short"}
		if i < len(types) {
			b.Type = types[i]
		}
		bf.bindings[name] = b
	}
}

func (bf *goBodyFacts) recordAssignment(node *sitter.Node) {
	left := node.ChildByFieldName("left")
	right := node.ChildByFieldName("right")
	if left == nil || right == nil {
		return
	}
	names := extractIdentifierNames(left, bf.src)
	types := extractExprTypes(right, bf.src)
	for i, name := range names {
		if name == "_" || name == "" {
			continue
		}
		bf.bindings[name] = Binding{Kind: "assign", Type: ""}
		if i < len(types) {
			bf.bindings[name] = Binding{Kind: "assign", Type: types[i]}
		}
	}
}

func (bf *goBodyFacts) recordVarSpec(node *sitter.Node) {
	nameNode := node.ChildByFieldName("name")
	typeNode := node.ChildByFieldName("type")
	if nameNode == nil {
		return
	}
	name := nameNode.Content(bf.src)
	b := Binding{Kind: "var"}
	if typeNode != nil {
		b.Type = typeNode.Content(bf.src)
	}
	bf.bindings[name] = b
}

func (bf *goBodyFacts) recordCall(node *sitter.Node) {
	funcNode := node.ChildByFieldName("function")
	if funcNode == nil {
		return
	}
	funcName := funcNode.Content(bf.src)
	args := node.ChildByFieldName("arguments")

	// 检测响应调用
	if isRespHelper(funcName) {
		rc := ResponseCall{Func: funcName}
		if args != nil {
			for i := 0; i < int(args.NamedChildCount()); i++ {
				if arg := args.NamedChild(i); arg != nil {
					rc.Arguments = append(rc.Arguments, arg.Content(bf.src))
				}
			}
		}
		if code, err := strconv.Atoi(strings.Trim(firstArg(rc.Arguments), ` '"`+"\t")); err == nil {
			rc.Status = code
			bf.statusWrites = append(bf.statusWrites, code)
		}
		bf.responseCalls = append(bf.responseCalls, rc)
	}

	// 检测请求绑定
	if isReqBinder(funcName) {
		rb := RequestBinding{Func: funcName}
		if args != nil && args.NamedChildCount() > 0 {
			if arg := args.NamedChild(0); arg != nil {
				rb.Type = strings.Trim(arg.Content(bf.src), `& '"`)
			}
		}
		bf.requestBindings = append(bf.requestBindings, rb)
	}
}

func (bf *goBodyFacts) recordSelectorExpr(node *sitter.Node) {
	field := node.ChildByFieldName("field")
	if field == nil {
		return
	}
	fieldName := field.Content(bf.src)
	if fieldName == "Get" || fieldName == "Query" {
		if arg := firstStringArg(node); arg != "" {
			bf.queryReads = append(bf.queryReads, arg)
		}
	}
}

// --- 辅助函数 ---

func isRespHelper(name string) bool {
	return strings.Contains(name, "JSON") || strings.Contains(name, "WriteHeader") ||
		strings.Contains(name, "Write") || strings.Contains(name, "String") ||
		strings.Contains(name, "HTML") || strings.Contains(name, "Data")
}

func isReqBinder(name string) bool {
	return strings.Contains(name, "Bind") || strings.Contains(name, "Decode") ||
		strings.Contains(name, "Unmarshal") || strings.Contains(name, "ShouldBind")
}

func firstArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

func extractIdentifierNames(node *sitter.Node, src []byte) []string {
	if node.Type() == "identifier" {
		return []string{node.Content(src)}
	}
	var names []string
	for i := 0; i < int(node.ChildCount()); i++ {
		if child := node.Child(i); child != nil && child.Type() == "identifier" {
			names = append(names, child.Content(src))
		}
	}
	return names
}

func extractExprTypes(node *sitter.Node, src []byte) []string {
	switch node.Type() {
	case "composite_literal", "call_expression":
		if first := node.NamedChild(0); first != nil {
			return []string{first.Content(src)}
		}
	case "identifier":
		return []string{node.Content(src)}
	case "interpreted_string_literal", "raw_string_literal":
		return []string{"string"}
	case "int_literal":
		return []string{"int"}
	case "float_literal":
		return []string{"float64"}
	case "true", "false":
		return []string{"bool"}
	}
	return nil
}

func findFuncBodyAt(node *sitter.Node, targetRow int) *sitter.Node {
	if node == nil {
		return nil
	}
	switch node.Type() {
	case "function_declaration", "method_declaration", "func_literal":
		if int(node.StartPoint().Row) == targetRow {
			return node.ChildByFieldName("body")
		}
	}
	for i := 0; i < int(node.NamedChildCount()); i++ {
		ch := node.NamedChild(i)
		if ch == nil {
			continue
		}
		if int(ch.StartPoint().Row) <= targetRow && int(ch.EndPoint().Row) >= targetRow {
			if found := findFuncBodyAt(ch, targetRow); found != nil {
				return found
			}
		}
	}
	return nil
}

func firstStringArg(node *sitter.Node) string {
	if node == nil {
		return ""
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child != nil && strings.HasPrefix(child.Type(), "string") {
			return strings.Trim(child.Content(nil), `'"`+"`")
		}
		if found := firstStringArg(child); found != "" {
			return found
		}
	}
	return ""
}

// nopBodyFacts 空实现。
type nopBodyFacts struct{}

func (nopBodyFacts) VarBinding(string) Binding         { return Binding{} }
func (nopBodyFacts) ResponseCalls() []ResponseCall      { return nil }
func (nopBodyFacts) StatusWrites() []int                { return nil }
func (nopBodyFacts) QueryReads() []string               { return nil }
func (nopBodyFacts) RequestBindings() []RequestBinding  { return nil }

// Ensure imports are used
var _ = basetypes.KindContract
