package enrichment

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

// regexEnricher 基于正则的 schema hint 增强器。
type regexEnricher struct {
	framework string
	lang      string
}

func (r *regexEnricher) SupportedFrameworks() []string {
	return []string{r.framework}
}

// Enrich 从源码中正则匹配响应构造、请求绑定、状态码、查询参数模式。
func (r *regexEnricher) Enrich(c *contracts2.Contract, src []byte, handlerNode *basetypes.Node) []SchemaHint {
	if c == nil || len(src) == 0 {
		return nil
	}
	text := string(src)
	var hints []SchemaHint

	switch r.framework {
	case "gin":
		hints = extractGinHints(text)
	case "echo":
		hints = extractEchoHints(text)
	case "chi", "fiber":
		hints = extractGenericGoHints(text)
	case "express":
		hints = extractExpressHints(text)
	case "nestjs":
		hints = extractNestJSHints(text)
	case "fastapi":
		hints = extractFastAPIHints(text)
	case "flask":
		hints = extractFlaskHints(text)
	case "spring":
		hints = extractSpringHints(text)
	}
	return hints
}

// 预编译正则全局变量。
var (
	// Status code patterns: match numeric status codes in HTTP responses.
	reStatusCode = regexp.MustCompile(`\b(200|201|204|400|401|403|404|500)\b`)

	// Gin: c.JSON(http.StatusOK, xxx) or c.JSON(200, xxx)
	reGinJSON = regexp.MustCompile(`c\.JSON\([\s]*(\d+|http\.Status\w+)[\s]*,[\s]*([^)]+)\)`)
	// Gin: c.ShouldBindJSON(&obj) / c.Bind(&obj)
	reGinBind = regexp.MustCompile(`c\.(?:ShouldBindJSON|Bind)\(&(\w+)\)`)

	// Echo: c.JSON(200, xxx) / c.Bind(&obj)
	reEchoJSON = regexp.MustCompile(`c\.JSON\([\s]*(\d+)[\s]*,[\s]*([^)]+)\)`)
	reEchoBind = regexp.MustCompile(`c\.Bind\(&(\w+)\)`)

	// Generic Go: w.Write / json.NewEncoder(w).Encode
	reGenericJSON = regexp.MustCompile(`json\.NewEncoder\(w\)\.Encode\(([^)]+)\)`)
	reGenericBind = regexp.MustCompile(`json\.NewDecoder\(r\.Body\)\.Decode\(&(\w+)\)`)

	// Express: res.json(xxx) / res.status(200).send(xxx)
	reExpressJSON  = regexp.MustCompile(`res\.json\(([^)]+)\)`)
	reExpressSend  = regexp.MustCompile(`res\.status\((\d+)\)\.send\(([^)]+)\)`)
	reExpressBind  = regexp.MustCompile(`(?:req\.body|req\.query)\.(\w+)`)

	// NestJS: @Body() body: TypeName / @Param('id') id: Type / @Query('name') name: Type
	reNestBody  = regexp.MustCompile(`@Body\(\)\s+(\w+)\s*:\s*(\w+)`)
	reNestParam = regexp.MustCompile(`@Param\(['"](\w+)['"]\)\s+(\w+)\s*:\s*(\w+)`)
	reNestQuery = regexp.MustCompile(`@Query\(['"](\w+)['"]\)\s+(\w+)\s*:\s*(\w+)`)

	// FastAPI: return { ... } / return jsonify(...) / response_model=TypeName
	reFastAPIReturn = regexp.MustCompile(`return\s+jsonify\(([^)]+)\)`)
	reFastAPIModel  = regexp.MustCompile(`response_model\s*=\s*(\w+)`)
	reFastAPIRetObj = regexp.MustCompile(`return\s+(\w+)`)

	// Flask: return jsonify(...) / return { / return make_response
	reFlaskReturn = regexp.MustCompile(`return\s+jsonify\(([^)]+)\)`)
	reFlaskRetObj = regexp.MustCompile(`return\s+(\w+)`)

	// Spring: @RequestBody TypeName / @ResponseBody / @PathVariable
	reSpringBody   = regexp.MustCompile(`@RequestBody\s+(\w+)`)
	reSpringResponse = regexp.MustCompile(`@ResponseBody`)
	reSpringPath   = regexp.MustCompile(`@PathVariable\s+\w+\s+(\w+)`)
)

// extractGinHints 提取 Gin 框架 schema hint。
func extractGinHints(text string) []SchemaHint {
	var hints []SchemaHint
	hints = append(hints, extractStatusCodes(text)...)
	for _, m := range reGinJSON.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[2]),
			Type:      "response_json",
			Source:    "response_json",
		})
	}
	for _, m := range reGinBind.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      "request_body",
			Source:    "request_binding",
		})
	}
	return hints
}

// extractEchoHints 提取 Echo 框架 schema hint。
func extractEchoHints(text string) []SchemaHint {
	var hints []SchemaHint
	hints = append(hints, extractStatusCodes(text)...)
	for _, m := range reEchoJSON.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[2]),
			Type:      "response_json",
			Source:    "response_json",
		})
	}
	for _, m := range reEchoBind.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      "request_body",
			Source:    "request_binding",
		})
	}
	return hints
}

// extractGenericGoHints 提取 Chi/Fiber 等通用 Go HTTP 框架 schema hint。
func extractGenericGoHints(text string) []SchemaHint {
	var hints []SchemaHint
	hints = append(hints, extractStatusCodes(text)...)
	for _, m := range reGenericJSON.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      "response_json",
			Source:    "response_json",
		})
	}
	for _, m := range reGenericBind.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      "request_body",
			Source:    "request_binding",
		})
	}
	return hints
}

// extractExpressHints 提取 Express 框架 schema hint。
func extractExpressHints(text string) []SchemaHint {
	var hints []SchemaHint
	hints = append(hints, extractStatusCodes(text)...)
	for _, m := range reExpressJSON.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      "response_json",
			Source:    "response_json",
		})
	}
	for _, m := range reExpressSend.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[2]),
			Type:      "response_json",
			Source:    "response_json",
		})
	}
	for _, m := range reExpressBind.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      "inferred",
			Source:    "request_binding",
		})
	}
	return hints
}

// extractNestJSHints 提取 NestJS 框架 schema hint。
func extractNestJSHints(text string) []SchemaHint {
	var hints []SchemaHint
	hints = append(hints, extractStatusCodes(text)...)
	for _, m := range reNestBody.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      strings.TrimSpace(m[2]),
			Source:    "request_binding",
		})
	}
	for _, m := range reNestParam.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[2]),
			Type:      strings.TrimSpace(m[3]),
			Source:    "query_param",
		})
	}
	for _, m := range reNestQuery.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[2]),
			Type:      strings.TrimSpace(m[3]),
			Source:    "query_param",
		})
	}
	return hints
}

// extractFastAPIHints 提取 FastAPI 框架 schema hint。
func extractFastAPIHints(text string) []SchemaHint {
	var hints []SchemaHint
	hints = append(hints, extractStatusCodes(text)...)
	for _, m := range reFastAPIReturn.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      "response_json",
			Source:    "response_json",
		})
	}
	for _, m := range reFastAPIModel.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      "response_model",
			Source:    "response_json",
		})
	}
	for _, m := range reFastAPIRetObj.FindAllStringSubmatch(text, -1) {
		val := strings.TrimSpace(m[1])
		if strings.HasPrefix(val, "jsonify") {
			continue
		}
		hints = append(hints, SchemaHint{
			FieldName: val,
			Type:      "response_json",
			Source:    "response_json",
		})
	}
	return hints
}

// extractFlaskHints 提取 Flask 框架 schema hint。
func extractFlaskHints(text string) []SchemaHint {
	var hints []SchemaHint
	hints = append(hints, extractStatusCodes(text)...)
	for _, m := range reFlaskReturn.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      "response_json",
			Source:    "response_json",
		})
	}
	for _, m := range reFlaskRetObj.FindAllStringSubmatch(text, -1) {
		val := strings.TrimSpace(m[1])
		if strings.HasPrefix(val, "jsonify") {
			continue
		}
		hints = append(hints, SchemaHint{
			FieldName: val,
			Type:      "response_json",
			Source:    "response_json",
		})
	}
	return hints
}

// extractSpringHints 提取 Spring Boot 框架 schema hint。
func extractSpringHints(text string) []SchemaHint {
	var hints []SchemaHint
	hints = append(hints, extractStatusCodes(text)...)
	for _, m := range reSpringBody.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      "request_body",
			Source:    "request_binding",
		})
	}
	for range reSpringResponse.FindAllString(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: "response",
			Type:      "response_body",
			Source:    "response_json",
		})
	}
	for _, m := range reSpringPath.FindAllStringSubmatch(text, -1) {
		hints = append(hints, SchemaHint{
			FieldName: strings.TrimSpace(m[1]),
			Type:      "path_variable",
			Source:    "query_param",
		})
	}
	return hints
}

// extractStatusCodes 从文本中提取 HTTP 状态码。
func extractStatusCodes(text string) []SchemaHint {
	var hints []SchemaHint
	seen := map[int]bool{}
	for _, m := range reStatusCode.FindAllString(text, -1) {
		code, err := strconv.Atoi(m)
		if err != nil {
			continue
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		hints = append(hints, SchemaHint{
			FieldName: m,
			Type:      "status_code",
			Source:    "status_code",
		})
	}
	return hints
}
