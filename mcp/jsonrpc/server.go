package jsonrpc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/winezer0/codeindex/mcp/toolapi"
)

var (
	// ErrNilRegistry 表示 JSON-RPC server 缺少工具注册表。
	ErrNilRegistry = errors.New("nil tool registry")
	// ErrWriteResponse 表示响应写入失败。
	ErrWriteResponse = errors.New("write response")
)

// Server 处理 MCP JSON-RPC 请求并调用工具注册表。
type Server struct {
	registry   *toolapi.Registry
	serverInfo serverInfo
}

// Option 配置 JSON-RPC server 行为。
type Option func(*Server)

// WithServerInfo 设置 MCP serverInfo 元数据。
//
// 入参：
//   - name：服务名称。
//   - version：服务版本。
//
// 返回值：
//   - Option：可传给 NewServer 的配置项。
func WithServerInfo(name, version string) Option {
	return func(server *Server) {
		if name != "" {
			server.serverInfo.Name = name
		}
		if version != "" {
			server.serverInfo.Version = version
		}
	}
}

// NewServer 创建 MCP JSON-RPC server。
//
// 入参：
//   - registry：transport-neutral 工具注册表。
//   - opts：可选 server 配置。
//
// 返回值：
//   - *Server：JSON-RPC server。
//   - error：registry 为空时返回 ErrNilRegistry。
func NewServer(registry *toolapi.Registry, opts ...Option) (*Server, error) {
	if registry == nil {
		return nil, ErrNilRegistry
	}
	server := &Server{
		registry: registry,
		serverInfo: serverInfo{
			Name:    "codeindex",
			Version: "0.1.0",
		},
	}
	for _, opt := range opts {
		opt(server)
	}
	return server, nil
}

// ServeStdio 从输入读取换行分隔 JSON-RPC 消息并向输出写回响应。
//
// 入参：
//   - ctx：退出控制上下文。
//   - in：JSON-RPC 输入流。
//   - out：JSON-RPC 输出流。
//
// 返回值：
//   - error：读取或写入失败时返回错误。
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 1024), 8*1024*1024)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw := bytes.TrimSpace(scanner.Bytes())
		if len(raw) == 0 {
			continue
		}
		resp, ok := s.Handle(raw)
		if !ok {
			continue
		}
		if err := writeLine(out, resp); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read request: %w", err)
	}
	return ctx.Err()
}

// Handle 处理单条 JSON-RPC 消息。
//
// 入参：
//   - raw：单条 JSON-RPC 请求 JSON。
//
// 返回值：
//   - []byte：响应 JSON。
//   - bool：通知消息无需响应时返回 false。
func (s *Server) Handle(raw []byte) ([]byte, bool) {
	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		return encodeResponse(responseError(nil, codeParseError, "Parse error", err.Error())), true
	}
	if err := validateRequest(req); err != nil {
		return encodeResponse(responseError(req.ID, codeInvalidRequest, "Invalid Request", err.Error())), true
	}
	if len(req.ID) == 0 {
		s.handleNotification(req)
		return nil, false
	}
	return encodeResponse(s.handleRequest(req)), true
}

func (s *Server) handleRequest(req request) response {
	switch req.Method {
	case "initialize":
		return responseResult(req.ID, s.initializeResult())
	case "ping":
		return responseResult(req.ID, map[string]any{})
	case "tools/list":
		return responseResult(req.ID, toolsListResult{Tools: s.registry.List()})
	case "tools/call":
		return s.handleToolsCall(req)
	default:
		return responseError(req.ID, codeMethodNotFound, "Method not found", req.Method)
	}
}

func (s *Server) handleNotification(req request) {
	switch req.Method {
	case "notifications/initialized", "notifications/cancelled":
	default:
	}
}

func (s *Server) handleToolsCall(req request) response {
	var params toolsCallParams
	if err := decodeParams(req.Params, &params); err != nil {
		return responseError(req.ID, codeInvalidParams, "Invalid params", err.Error())
	}
	if params.Name == "" {
		return responseError(req.ID, codeInvalidParams, "Invalid params", "missing tool name")
	}
	result, err := s.registry.Call(params.Name, params.Arguments)
	if err != nil {
		return responseResult(req.ID, toolErrorResult(err))
	}
	return responseResult(req.ID, toolSuccessResult(result))
}

func (s *Server) initializeResult() initializeResult {
	return initializeResult{
		ProtocolVersion: protocolVersion,
		Capabilities: map[string]any{
			"tools": map[string]any{},
		},
		ServerInfo: s.serverInfo,
	}
}

func validateRequest(req request) error {
	if req.JSONRPC != "2.0" {
		return errors.New("jsonrpc must be 2.0")
	}
	if req.Method == "" {
		return errors.New("method must not be empty")
	}
	return nil
}

func decodeParams(payload json.RawMessage, out any) error {
	if len(bytes.TrimSpace(payload)) == 0 {
		payload = []byte("{}")
	}
	return json.Unmarshal(payload, out)
}

func toolSuccessResult(result any) toolCallResult {
	text, err := marshalToolText(result)
	if err != nil {
		return toolErrorResult(err)
	}
	return toolTextResult(text, false)
}

func toolErrorResult(err error) toolCallResult {
	return toolTextResult(err.Error(), true)
}

func toolTextResult(text string, isError bool) toolCallResult {
	return toolCallResult{
		Content: []contentBlock{{Type: "text", Text: text}},
		IsError: isError,
	}
}

func marshalToolText(result any) (string, error) {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal tool result: %w", err)
	}
	return string(data), nil
}

func responseResult(id json.RawMessage, result any) response {
	return response{JSONRPC: "2.0", ID: id, Result: result}
}

func responseError(id json.RawMessage, code int, message string, data any) response {
	return response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message, Data: data}}
}

func encodeResponse(resp response) []byte {
	data, err := json.Marshal(resp)
	if err != nil {
		fallback := responseError(resp.ID, codeInternalError, "Internal error", err.Error())
		data, _ = json.Marshal(fallback)
	}
	return data
}

func writeLine(out io.Writer, data []byte) error {
	if _, err := out.Write(data); err != nil {
		return fmt.Errorf("%w: %v", ErrWriteResponse, err)
	}
	if _, err := out.Write([]byte("\n")); err != nil {
		return fmt.Errorf("%w: %v", ErrWriteResponse, err)
	}
	return nil
}
