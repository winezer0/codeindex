package contracts

import (
	"regexp"
	"strings"
)

// csPropertyRe 正则匹配C#自动属性声明，示例匹配格式：
//
//	public string Id { get; set; }
//	public string? Nickname { get; init; }
//	[JsonPropertyName("id")]
//	public required Guid Id { get; set; }
//	public List<User> Friends { get; set; } = new();
//
// 会消耗可见性修饰符 + 可选前缀修饰符 required / readonly / static / virtual / override / abstract；
// 分组1捕获字段类型，分组2捕获属性名称
var csPropertyRe = regexp.MustCompile(
	`^\s*(?:public|internal|protected|private)\s+(?:(?:required|readonly|static|virtual|override|abstract)\s+)*([A-Za-z_][\w<>,.?\s]*?)\s+([A-Za-z_]\w*)\s*(?:\{|=>)`,
)

// csJsonPropertyRe 提取序列化传输名称，
// 匹配 System.Text.Json [JsonPropertyName("x")]、旧Newtonsoft库 [JsonProperty("x")] 注解
var csJsonPropertyRe = regexp.MustCompile(`\[(?:JsonPropertyName|JsonProperty)\(\s*"([^"]+)"`)

// csJsonIgnoreRe 匹配Json忽略注解，标记该属性不参与序列化输出
var csJsonIgnoreRe = regexp.MustCompile(`\[JsonIgnore`)

// extractCSharpShape 解析C#类/记录体源码，提取对外序列化属性集合；
// 普通字段不会被提取（System.Text.Json默认不序列化字段，仅处理属性）；
// 带位置参数的record记录类型会识别编译器自动生成的属性，现代DTO普遍使用该写法
func extractCSharpShape(src []byte, startLine, endLine int) *Shape {
	body := sliceBody(src, startLine, endLine)
	if body == "" {
		body = braceBody(src, startLine, 400)
	}
	// Positional records: `public record UserResp(string Id, string Email);`
	// Detected separately — no `{` body, all props in the paren group.
	if recShape := extractCSharpPositionalRecord(body); recShape != nil {
		return recShape
	}

	openIdx := strings.Index(body, "{")
	if openIdx < 0 {
		return nil
	}
	depth := 0
	closeIdx := -1
	for i := openIdx; i < len(body); i++ {
		switch body[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				closeIdx = i
			}
		}
		if closeIdx >= 0 {
			break
		}
	}
	if closeIdx < 0 {
		return nil
	}
	inner := body[openIdx+1 : closeIdx]

	lines := strings.Split(inner, "\n")
	shape := &Shape{Kind: "class"} //TODO "class" 硬编码修复
	var pendingAttrs []string
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "///") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			pendingAttrs = append(pendingAttrs, line)
			continue
		}
		m := csPropertyRe.FindStringSubmatch(line)
		if m == nil {
			pendingAttrs = nil
			continue
		}
		typeExpr := strings.TrimSpace(m[1])
		name := m[2]

		// Parse attributes.
		var jsonTag string
		ignored := false
		for _, ann := range pendingAttrs {
			if jm := csJsonPropertyRe.FindStringSubmatch(ann); len(jm) > 1 {
				jsonTag = jm[1]
			}
			if csJsonIgnoreRe.MatchString(ann) {
				ignored = true
			}
		}
		pendingAttrs = nil
		if ignored {
			continue
		}

		nullable := strings.HasSuffix(typeExpr, "?")
		typeExpr = strings.TrimSuffix(typeExpr, "?")
		repeated := strings.HasPrefix(typeExpr, "List<") ||
			strings.HasPrefix(typeExpr, "IEnumerable<") ||
			strings.HasPrefix(typeExpr, "ICollection<") ||
			strings.HasPrefix(typeExpr, "IReadOnlyList<") ||
			strings.HasSuffix(typeExpr, "[]")

		wireName := name
		if jsonTag != "" {
			wireName = jsonTag
		}
		shape.Fields = append(shape.Fields, ShapeField{
			Name:     wireName,
			Type:     stripGenericsCSharp(typeExpr),
			JSONTag:  jsonTag,
			Required: !nullable,
			Repeated: repeated,
		})
	}
	if len(shape.Fields) == 0 {
		return nil
	}
	return shape
}

// csRecordHeadRe 匹配带位置参数的record声明，示例：public record UserResp(string Id, string Email);
// 分组1捕获括号内全部参数列表
var csRecordHeadRe = regexp.MustCompile(
	`\brecord\s+(?:struct\s+)?\w+\s*\(\s*([^)]+)\s*\)`,
)

// extractCSharpPositionalRecord 单独解析位置参数式record，提取参数列表生成字段结构Shape
func extractCSharpPositionalRecord(body string) *Shape {
	m := csRecordHeadRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return nil
	}
	shape := &Shape{Kind: "class"} //TODO "class" 硬编码修复
	for _, p := range splitTopLevelArgsCS(m[1]) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		fields := strings.Fields(p)
		if len(fields) < 2 {
			continue
		}
		typeExpr := fields[len(fields)-2]
		name := fields[len(fields)-1]
		nullable := strings.HasSuffix(typeExpr, "?")
		typeExpr = strings.TrimSuffix(typeExpr, "?")
		repeated := strings.HasPrefix(typeExpr, "List<") || strings.HasSuffix(typeExpr, "[]")
		shape.Fields = append(shape.Fields, ShapeField{
			Name:     name,
			Type:     stripGenericsCSharp(typeExpr),
			Required: !nullable,
			Repeated: repeated,
		})
	}
	if len(shape.Fields) == 0 {
		return nil
	}
	return shape
}

// splitTopLevelArgsCS C#参数拆分工具，与Go参数分割逻辑同源；
// 泛型<>、括号()、数组[]内部的逗号不会作为参数分隔符，仅顶层逗号切割参数
func splitTopLevelArgsCS(s string) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '<', '(', '[':
			depth++
		case '>', ')', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	if last := strings.TrimSpace(s[start:]); last != "" {
		out = append(out, last)
	}
	return out
}
