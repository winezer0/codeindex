// Package handlerbind 提供 Laravel/Rails Controller-Action 路由绑定契约提取功能。
package handlerbind

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
)

// HandlerBindExtractor 检测 Laravel/Rails 框架的路由绑定模式。
type HandlerBindExtractor struct{}

var _ contracts2.Extractor = (*HandlerBindExtractor)(nil)

// Laravel: [Controller::class, 'action']
var laravelActionRe = regexp.MustCompile(`\[(\w+)::class,\s*['"](\w+)['"]]`)

// Laravel 路由方法: Route::get('/path', ...)  Route::apiResource('name', ...)
var laravelRouteMethodRe = regexp.MustCompile(`Route::(get|post|put|delete|patch|options|any|resource|apiResource)\s*\(\s*['"]([^'"]+)['"]`)

// Laravel resource 默认动作映射 action→HTTP method
var laravelResourceActionMethods = map[string]string{
	"index":   "GET",
	"create":  "GET",
	"store":   "POST",
	"show":    "GET",
	"edit":    "GET",
	"update":  "PUT",
	"destroy": "DELETE",
}

// Laravel resource 路径后缀
var laravelResourcePaths = map[string]string{
	"index":   "",
	"create":  "/create",
	"store":   "",
	"show":    "/{id}",
	"edit":    "/{id}/edit",
	"update":  "/{id}",
	"destroy": "/{id}",
}

// Laravel resource 动作顺序
var laravelResourceActionOrder = []string{"index", "create", "store", "show", "edit", "update", "destroy"}

// Rails: to: 'controller#action'
var railsToRe = regexp.MustCompile(`to:\s*['"](\w+)#(\w+)['"]`)

// Rails resources
var railsResourcesRe = regexp.MustCompile(`resources\s*:(\w+)`)

// Rails 路由方法: get '/path'  post '/path'
var railsMethodRe = regexp.MustCompile(`(get|post|put|delete|patch)\s*['"]([^'"]+)['"]`)

// Rails match via 方法提取
var railsViaRe = regexp.MustCompile(`via:\s*:(\w+)`)

// Rails 路径参数标准化: :id → {id}
var railsParamRe = regexp.MustCompile(`:(\w+)`)

// railsResourceRoutes 定义 resources 展开的默认路由。
var railsResourceRoutes = []struct {
	action string
	method string
	suffix string
}{
	{"index", "GET", ""},
	{"create", "GET", "/new"},
	{"show", "GET", "/:id"},
	{"edit", "GET", "/:id/edit"},
	{"update", "PUT", "/:id"},
	{"destroy", "DELETE", "/:id"},
}

// SupportedLanguages 返回支持的语言列表。
func (e *HandlerBindExtractor) SupportedLanguages() []string {
	return []string{"php", "ruby"}
}

// Extract 扫描源码中的路由绑定模式并返回契约。
func (e *HandlerBindExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts2.Contract {
	if strings.HasSuffix(filePath, ".php") {
		return e.extractLaravel(filePath, src)
	}
	if strings.HasSuffix(filePath, ".rb") {
		return e.extractRails(filePath, src)
	}
	return nil
}

// extractLaravel 提取 Laravel 路由绑定契约。
func (e *HandlerBindExtractor) extractLaravel(filePath string, src []byte) []contracts2.Contract {
	lines := strings.Split(string(src), "\n")

	type routeInfo struct {
		method  string
		path    string
		lineNum int
	}
	var routes []routeInfo
	for i, line := range lines {
		if m := laravelRouteMethodRe.FindStringSubmatch(line); m != nil {
			routes = append(routes, routeInfo{method: strings.ToUpper(m[1]), path: m[2], lineNum: i + 1})
		}
	}

	var actions []actionInfo
	for i, line := range lines {
		if m := laravelActionRe.FindStringSubmatch(line); m != nil {
			actions = append(actions, actionInfo{controller: m[1], action: m[2], lineNum: i + 1})
		}
	}

	var out []contracts2.Contract
	for _, r := range routes {
		if r.method == "RESOURCE" || r.method == "APIRESOURCE" {
			ctrl := ""
			if len(actions) > 0 {
				ctrl = actions[0].controller
			}
			actionOrder := laravelResourceActionOrder
			if r.method == "APIRESOURCE" {
				actionOrder = []string{"index", "store", "show", "update", "destroy"}
			}
			for _, act := range actionOrder {
				suffix := laravelResourcePaths[act]
				httpMethod := laravelResourceActionMethods[act]
				normPath := contracts2.NormalizeHTTPPath(r.path + suffix)
				contractID := contracts2.MakeContractID(contracts2.ContractHTTP, httpMethod+" "+normPath, httpMethod, "", normPath)
				out = append(out, contracts2.Contract{
					ID:         contractID,
					Type:       contracts2.ContractHTTP,
					Role:       contracts2.RoleProvider,
					FilePath:   filePath,
					Line:       r.lineNum,
					Meta:       map[string]any{"path": normPath, "method": httpMethod, "controller": ctrl, "action": act, "framework": "laravel", "language": "php"},
					Confidence: 0.85,
				})
			}
			continue
		}

		ctrl := ""
		act := ""
		if idx := findClosestAction(actions, r.lineNum); idx >= 0 {
			ctrl = actions[idx].controller
			act = actions[idx].action
		}
		method := r.method
		if method == "ANY" {
			method = "GET"
		}
		normPath := contracts2.NormalizeHTTPPath(r.path)
		contractID := contracts2.MakeContractID(contracts2.ContractHTTP, method+" "+normPath, method, "", normPath)
		out = append(out, contracts2.Contract{
			ID:         contractID,
			Type:       contracts2.ContractHTTP,
			Role:       contracts2.RoleProvider,
			FilePath:   filePath,
			Line:       r.lineNum,
			Meta:       map[string]any{"path": normPath, "method": method, "controller": ctrl, "action": act, "framework": "laravel", "language": "php"},
			Confidence: 0.85,
		})
	}
	return out
}

// extractRails 提取 Rails 路由绑定契约。
func (e *HandlerBindExtractor) extractRails(filePath string, src []byte) []contracts2.Contract {
	lines := strings.Split(string(src), "\n")
	var out []contracts2.Contract

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		if m := railsResourcesRe.FindStringSubmatch(trimmed); m != nil {
			resourceName := m[1]
			for _, rr := range railsResourceRoutes {
				rawPath := "/" + resourceName + rr.suffix
				normPath := contracts2.NormalizeHTTPPath(railsParamRe.ReplaceAllString(rawPath, "{$1}"))
				contractID := contracts2.MakeContractID(contracts2.ContractHTTP, rr.method+" "+normPath, rr.method, "", normPath)
				out = append(out, contracts2.Contract{
					ID:         contractID,
					Type:       contracts2.ContractHTTP,
					Role:       contracts2.RoleProvider,
					FilePath:   filePath,
					Line:       i + 1,
					Meta:       map[string]any{"path": normPath, "method": rr.method, "controller": resourceName, "action": rr.action, "framework": "rails", "language": "ruby"},
					Confidence: 0.85,
				})
			}
			continue
		}

		if strings.HasPrefix(trimmed, "match") {
			toM := railsToRe.FindStringSubmatch(trimmed)
			if toM == nil {
				continue
			}
			path := extractMatchPath(trimmed)
			if path == "" {
				continue
			}
			method := "ANY"
			if viaM := railsViaRe.FindStringSubmatch(trimmed); viaM != nil {
				method = strings.ToUpper(viaM[1])
			}
			normPath := contracts2.NormalizeHTTPPath(railsParamRe.ReplaceAllString(path, "{$1}"))
			contractID := contracts2.MakeContractID(contracts2.ContractHTTP, method+" "+normPath, method, "", normPath)
			out = append(out, contracts2.Contract{
				ID:         contractID,
				Type:       contracts2.ContractHTTP,
				Role:       contracts2.RoleProvider,
				FilePath:   filePath,
				Line:       i + 1,
				Meta:       map[string]any{"path": normPath, "method": method, "controller": toM[1], "action": toM[2], "framework": "rails", "language": "ruby"},
				Confidence: 0.85,
			})
			continue
		}

		methodM := railsMethodRe.FindStringSubmatch(trimmed)
		if methodM == nil {
			continue
		}
		toM := railsToRe.FindStringSubmatch(trimmed)
		if toM == nil {
			continue
		}
		method := strings.ToUpper(methodM[1])
		normPath := contracts2.NormalizeHTTPPath(railsParamRe.ReplaceAllString(methodM[2], "{$1}"))
		contractID := contracts2.MakeContractID(contracts2.ContractHTTP, method+" "+normPath, method, "", normPath)
		out = append(out, contracts2.Contract{
			ID:         contractID,
			Type:       contracts2.ContractHTTP,
			Role:       contracts2.RoleProvider,
			FilePath:   filePath,
			Line:       i + 1,
			Meta:       map[string]any{"path": normPath, "method": method, "controller": toM[1], "action": toM[2], "framework": "rails", "language": "ruby"},
			Confidence: 0.85,
		})
	}
	return out
}

// actionInfo 存储 controller-action 配对信息。
type actionInfo struct {
	controller string
	action     string
	lineNum    int
}

// extractMatchPath 从 match 行提取路径字符串。
func extractMatchPath(line string) string {
	idx := strings.Index(line, "'")
	if idx < 0 {
		idx = strings.Index(line, "\"")
	}
	if idx < 0 {
		return ""
	}
	quote := line[idx]
	end := strings.IndexByte(line[idx+1:], quote)
	if end < 0 {
		return ""
	}
	return line[idx+1 : idx+1+end]
}

// findClosestAction 返回与 routeLine 距离最近的 action 索引。
func findClosestAction(actions []actionInfo, routeLine int) int {
	bestIdx := -1
	bestDist := int(^uint(0) >> 1)
	for i, a := range actions {
		dist := a.lineNum - routeLine
		if dist < 0 {
			dist = -dist
		}
		if dist < bestDist {
			bestDist = dist
			bestIdx = i
		}
	}
	return bestIdx
}


func init() {
	contracts2.RegisterExtractor(&HandlerBindExtractor{})
}
