package languages

import (
	"regexp"
	"strings"

	groovyforest "github.com/alexaandru/go-sitter-forest/groovy"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/forest"
)

// Groovy migration: forest's walker handles class_definition /
// function_definition via generic suffix matching. Enhanced with
// regex-based extraction for: imports, calls, extends, implements, member_of.
var groovyImportRe = regexp.MustCompile(`(?m)^\s*import\s+(?:static\s+)?([\w.\*]+)`)

// Extract class inheritance: class Foo extends Bar (可能后面还有implements)
var groovyExtendsRe = regexp.MustCompile(`(?m)^\s*class\s+(\w+)\s+extends\s+(\w+)(?:\s+implements\s+[\w,\s]+)?`)

// Extract trait implementation: class Foo implements Bar1, Bar2 (可能在extends之后)
// 捕获组1: traits列表
var groovyImplementsRe = regexp.MustCompile(`(?m)^\s*class\s+(\w+)(?:\s+extends\s+\w+)?\s+implements\s+([\w,\s]+)`)

// Extract method calls: methodName() or methodName(args)
// Excludes: keywords (if/else/for/while/return/new/def/println)
var groovyCallRe = regexp.MustCompile(`\b([a-zA-Z_]\w*)\s*\(`)

// Groovy keywords to exclude from call detection
var groovyKeywords = map[string]bool{
	"if": true, "else": true, "for": true, "while": true,
	"do": true, "switch": true, "case": true, "break": true,
	"continue": true, "return": true, "throw": true, "try": true,
	"catch": true, "finally": true, "new": true, "def": true,
	"class": true, "trait": true, "interface": true, "enum": true,
	"extends": true, "implements": true, "package": true, "import": true,
	"println": true, "print": true, "assert": true, "super": true,
	"this": true, "true": true, "false": true, "null": true,
}

type GroovyExtractor struct {
	forest *forest.Extractor
}

func NewGroovyExtractor() *GroovyExtractor {
	return &GroovyExtractor{
		forest: forest.New("groovy",
			[]string{".groovy", ".gvy", ".gy", ".gradle"},
			groovyforest.GetLanguage, groovyforest.GetQuery),
	}
}

func (e *GroovyExtractor) Language() string { return "groovy" }
func (e *GroovyExtractor) Extensions() []string {
	return []string{".groovy", ".gvy", ".gy", ".gradle"}
}

func (e *GroovyExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	res, err := e.forest.Extract(filePath, src)
	if err != nil {
		return nil, err
	}

	// 1. Extract import edges (existing)
	for _, m := range groovyImportRe.FindAllSubmatchIndex(src, -1) {
		mod := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		res.Edges = append(res.Edges, &basetypes.Edge{
			From: filePath, To: "unresolved::import::" + mod,
			Kind: basetypes.EdgeImports, FilePath: filePath, Line: line,
		})
	}

	// 2. Extract extends edges (class inheritance)
	e.extractExtends(filePath, src, res)

	// 3. Extract implements edges (trait implementation)
	e.extractImplements(filePath, src, res)

	// 4. Extract member_of edges (method belongs to class)
	e.extractMemberOf(filePath, src, res)

	// 5. Extract calls edges (method/function calls)
	e.extractCalls(filePath, src, res)

	return res, nil
}

// extractExtends 提取类继承关系: class Child extends Parent
func (e *GroovyExtractor) extractExtends(filePath string, src []byte, res *basetypes.ExtractionResult) {
	for _, m := range groovyExtendsRe.FindAllSubmatchIndex(src, -1) {
		childClass := string(src[m[2]:m[3]])
		parentClass := string(src[m[4]:m[5]])
		line := lineAt(src, m[0])

		childID := filePath + "::" + childClass
		parentID := filePath + "::" + parentClass

		// Check if parent is in another file (has import)
		if !hasNode(res, parentID) {
			parentID = "unresolved::" + parentClass
		}

		res.Edges = append(res.Edges, &basetypes.Edge{
			From: childID, To: parentID,
			Kind: basetypes.EdgeExtends, FilePath: filePath, Line: line,
		})
	}
}

// extractImplements 提取Trait实现关系: class Foo implements Bar1, Bar2
func (e *GroovyExtractor) extractImplements(filePath string, src []byte, res *basetypes.ExtractionResult) {
	for _, m := range groovyImplementsRe.FindAllSubmatchIndex(src, -1) {
		className := string(src[m[2]:m[3]])
		traitsStr := string(src[m[4]:m[5]])
		line := lineAt(src, m[0])

		// Split multiple traits: "Bar1, Bar2" -> ["Bar1", "Bar2"]
		traits := regexp.MustCompile(`\s*,\s*`).Split(traitsStr, -1)
		for _, trait := range traits {
			trait = regexp.MustCompile(`^\s+|\s+$`).ReplaceAllString(trait, "")
			if trait == "" {
				continue
			}

			classID := filePath + "::" + className
			traitID := filePath + "::" + trait

			// Check if trait is in another file (has import)
			if !hasNode(res, traitID) {
				traitID = "unresolved::" + trait
			}

			res.Edges = append(res.Edges, &basetypes.Edge{
				From: classID, To: traitID,
				Kind: basetypes.EdgeImplements, FilePath: filePath, Line: line,
			})
		}
	}
}

// extractMemberOf 提取方法归属关系: methods inside class/trait
func (e *GroovyExtractor) extractMemberOf(filePath string, src []byte, res *basetypes.ExtractionResult) {
	// Find all class/trait definitions with their line ranges
	type classRange struct {
		name      string
		startLine int
		endLine   int
		nodeID    string
	}

	var classRanges []classRange
	for _, node := range res.Nodes {
		if node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface {
			classRanges = append(classRanges, classRange{
				name:      node.Name,
				startLine: node.StartLine,
				endLine:   node.EndLine,
				nodeID:    node.ID,
			})
		}
	}

	// Find all methods and check which class they belong to
	for _, node := range res.Nodes {
		if node.Kind != basetypes.KindFunction {
			continue
		}

		// Find enclosing class
		for _, cr := range classRanges {
			if node.StartLine >= cr.startLine && node.EndLine <= cr.endLine {
				// Method belongs to this class
				// Create a proper method ID: filePath::ClassName.methodName
				oldName := node.Name // 保存原始名称
				methodID := filePath + "::" + cr.name + "." + node.Name

				// Update node ID and create member_of edge
				node.ID = methodID
				node.Name = cr.name + "." + node.Name

				res.Edges = append(res.Edges, &basetypes.Edge{
					From: methodID, To: cr.nodeID,
					Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: node.StartLine,
				})

				// Update defines edge to use new method ID
				for _, edge := range res.Edges {
					if edge.Kind == basetypes.EdgeDefines && edge.To == filePath+"::"+oldName {
						edge.To = methodID
						break
					}
				}

				break
			}
		}
	}
}

// extractCalls 提取方法调用关系: methodName() or methodName(args)
func (e *GroovyExtractor) extractCalls(filePath string, src []byte, res *basetypes.ExtractionResult) {
	// Build function/method line ranges
	type funcRange struct {
		id        string
		startLine int
		endLine   int
	}

	var funcRanges []funcRange
	for _, node := range res.Nodes {
		if node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod {
			funcRanges = append(funcRanges, funcRange{
				id:        node.ID,
				startLine: node.StartLine,
				endLine:   node.EndLine,
			})
		}
	}

	// Find all function calls
	seen := make(map[string]bool) // Deduplicate calls
	for _, m := range groovyCallRe.FindAllSubmatchIndex(src, -1) {
		callName := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])

		// Skip Groovy keywords
		if groovyKeywords[callName] {
			continue
		}

		// Skip constructors (capitalized names after 'new')
		if len(callName) > 0 && callName[0] >= 'A' && callName[0] <= 'Z' {
			continue
		}

		// Find enclosing function
		callerID := ""
		for _, fr := range funcRanges {
			if line >= fr.startLine && line <= fr.endLine {
				callerID = fr.id
				break
			}
		}

		// If not in any function, use file as caller
		if callerID == "" {
			callerID = filePath
		}

		// Skip self-calls (recursive)
		// 检查1: 直接自调用 (old format: ::methodName)
		if strings.HasSuffix(callerID, "::"+callName) {
			continue
		}
		// 检查2: 方法自调用 (new format: ::ClassName.methodName)
		if strings.Contains(callerID, ".") {
			// 提取方法名: ::ClassName.methodName -> methodName
			parts := strings.Split(callerID, ".")
			callerMethodName := parts[len(parts)-1]
			if callerMethodName == callName {
				continue
			}
		}

		// Deduplicate
		callKey := callerID + "->" + callName + "@" + string(rune(line))
		if seen[callKey] {
			continue
		}
		seen[callKey] = true

		// Check if callee exists in nodes
		calleeID := "unresolved::" + callName
		for _, node := range res.Nodes {
			if (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod) &&
				(node.Name == callName || strings.HasSuffix(node.Name, "."+callName)) {
				calleeID = node.ID
				break
			}
		}

		res.Edges = append(res.Edges, &basetypes.Edge{
			From: callerID, To: calleeID,
			Kind: basetypes.EdgeCalls, FilePath: filePath, Line: line,
		})
	}
}

// hasNode 检查结果中是否存在指定ID的节点
func hasNode(res *basetypes.ExtractionResult, nodeID string) bool {
	for _, node := range res.Nodes {
		if node.ID == nodeID {
			return true
		}
	}
	return false
}

var _ basetypes.Extractor = (*GroovyExtractor)(nil)
