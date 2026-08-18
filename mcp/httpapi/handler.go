// Package httpapi adapts transport-neutral MCP tools to a JSON HTTP API.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/winezer0/codeindex/mcp/toolapi"
	contract "github.com/winezer0/codeindex/tools/contract"
)

const defaultMaxBodyBytes int64 = 1 << 20

// Option 配置 HTTP API handler 的行为。
type Option func(*Server)

// Server 是 MCP 工具的 HTTP API transport 适配器。
type Server struct {
	registry     *toolapi.Registry
	maxBodyBytes int64
}

// Response 是 HTTP API 的统一响应 envelope。
type Response struct {
	OK     bool         `json:"ok"`
	Result any          `json:"result,omitempty"`
	Error  *ErrorDetail `json:"error,omitempty"`
}

// ErrorDetail 是 HTTP API 的稳定错误结构。
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// WithMaxBodyBytes 设置单次请求体最大字节数。
//
// 入参：
//   - max：请求体最大字节数，非正数会恢复默认值。
//
// 返回值：
//   - Option：可传给 NewHandler 的配置项。
func WithMaxBodyBytes(max int64) Option {
	return func(server *Server) {
		if max <= 0 {
			server.maxBodyBytes = defaultMaxBodyBytes
			return
		}
		server.maxBodyBytes = max
	}
}

// NewHandler 创建 MCP HTTP API handler。
//
// 入参：
//   - registry：transport-neutral 工具注册表。
//   - opts：可选 handler 配置。
//
// 返回值：
//   - http.Handler：可直接挂载到 http.Server。
func NewHandler(registry *toolapi.Registry, opts ...Option) http.Handler {
	server := &Server{
		registry:     registry,
		maxBodyBytes: defaultMaxBodyBytes,
	}
	for _, opt := range opts {
		opt(server)
	}
	return server
}

// ServeHTTP 按 HTTP 路由分发 MCP 工具调用。
//
// 入参：
//   - w：HTTP 响应写入器。
//   - r：HTTP 请求。
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/health":
		s.handleHealth(w, r)
	case r.URL.Path == "/v1/tools":
		s.handleTools(w, r)
	case strings.HasPrefix(r.URL.Path, "/v1/tools/"):
		s.handleToolCall(w, r, strings.TrimPrefix(r.URL.Path, "/v1/tools/"))
	default:
		s.handleEndpointCall(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, "GET")
		return
	}
	writeJSON(w, http.StatusOK, Response{OK: true, Result: map[string]string{"state": "ok"}})
}

func (s *Server) handleTools(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, "GET")
		return
	}
	writeJSON(w, http.StatusOK, Response{OK: true, Result: s.registry.List()})
}

func (s *Server) handleToolCall(w http.ResponseWriter, r *http.Request, name string) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, "POST")
		return
	}
	if name == "" {
		writeError(w, toolapi.ErrUnknownTool)
		return
	}
	s.callTool(w, r, name)
}

func (s *Server) handleEndpointCall(w http.ResponseWriter, r *http.Request) {
	name, ok := endpointToolName(r.URL.Path)
	if !ok {
		writeError(w, toolapi.ErrUnknownTool)
		return
	}
	if name == "codeindex_status" && r.Method == http.MethodGet {
		s.callRegistry(w, r, name, nil)
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, "POST")
		return
	}
	s.callTool(w, r, name)
}

func (s *Server) callTool(w http.ResponseWriter, r *http.Request, name string) {
	payload, ok := s.readPayload(w, r)
	if !ok {
		return
	}
	s.callRegistry(w, r, name, payload)
}

func (s *Server) readPayload(w http.ResponseWriter, r *http.Request) (json.RawMessage, bool) {
	if r.Body == nil {
		return nil, true
	}
	defer r.Body.Close()
	reader := http.MaxBytesReader(w, r.Body, s.maxBodyBytes)
	body, err := io.ReadAll(reader)
	if err != nil {
		writeError(w, err)
		return nil, false
	}
	return json.RawMessage(body), true
}

func (s *Server) callRegistry(w http.ResponseWriter, r *http.Request, name string, payload json.RawMessage) {
	result, err := s.registry.CallContext(r.Context(), name, payload)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, Response{OK: true, Result: result})
}

func endpointToolName(path string) (string, bool) {
	if path == "/v1/status" {
		return "codeindex_status", true
	}
	if !strings.HasPrefix(path, "/v1/") {
		return "", false
	}
	name := strings.TrimPrefix(path, "/v1/")
	if name == "" || strings.Contains(name, "/") {
		return "", false
	}
	return name, true
}

func writeMethodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	writeJSON(w, http.StatusMethodNotAllowed, Response{
		OK: false,
		Error: &ErrorDetail{
			Code:    "method_not_allowed",
			Message: "method not allowed",
		},
	})
}

func writeError(w http.ResponseWriter, err error) {
	writeJSON(w, statusForError(err), Response{
		OK: false,
		Error: &ErrorDetail{
			Code:    codeForError(err),
			Message: err.Error(),
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, resp Response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func statusForError(err error) int {
	switch {
	case errors.Is(err, context.Canceled):
		return 499
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusRequestTimeout
	case errors.Is(err, contract.ErrBackendUnavailable):
		return http.StatusServiceUnavailable
	case errors.Is(err, contract.ErrEmptyQuery), errors.Is(err, toolapi.ErrInvalidRequest):
		return http.StatusBadRequest
	case errors.Is(err, contract.ErrNodeNotFound), errors.Is(err, toolapi.ErrUnknownTool):
		return http.StatusNotFound
	case isMaxBytesError(err):
		return http.StatusRequestEntityTooLarge
	default:
		return http.StatusInternalServerError
	}
}

func codeForError(err error) string {
	switch {
	case errors.Is(err, toolapi.ErrInvalidRequest):
		return "bad_request"
	case errors.Is(err, toolapi.ErrUnknownTool):
		return "unknown_tool"
	case isMaxBytesError(err):
		return "request_too_large"
	default:
		return contract.ErrorCode(err)
	}
}

func isMaxBytesError(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}
