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
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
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

// ServeStdio reads newline-delimited JSON-RPC messages and writes responses.
//
// 入参：
//   - ctx：退出控制上下文。
//   - in：JSON-RPC 输入流。
//   - out：JSON-RPC 输出流。
//
// 返回值：
//   - error：读取或写入失败时返回错误。
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	reader := newFrameReader(in)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, err := reader.readFrame()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("read frame: %w", err)
		}
		if len(bytes.TrimSpace(raw)) == 0 {
			continue
		}
		resp := s.handleMessageContext(ctx, raw)
		if resp == nil {
			continue
		}
		if err := writeFrame(out, resp); err != nil {
			return err
		}
	}
}

// handleMessage processes a raw JSON message which may be a single request or a batch array.
func (s *Server) handleMessage(raw []byte) []byte {
	return s.handleMessageContext(context.Background(), raw)
}
func (s *Server) handleMessageContext(ctx context.Context, raw []byte) []byte {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	// Detect batch request (JSON array)
	if trimmed[0] == '[' {
		return s.handleBatchContext(ctx, trimmed)
	}
	resp, ok := s.HandleContext(ctx, trimmed)
	if !ok {
		return nil
	}
	return resp
}

// handleBatch processes a JSON-RPC batch request array.
func (s *Server) handleBatch(raw []byte) []byte {
	return s.handleBatchContext(context.Background(), raw)
}
func (s *Server) handleBatchContext(ctx context.Context, raw []byte) []byte {
	var messages []json.RawMessage
	if err := json.Unmarshal(raw, &messages); err != nil {
		resp := encodeResponse(responseError(nil, codeParseError, "Parse error", err.Error()))
		return resp
	}
	if len(messages) == 0 {
		resp := encodeResponse(responseError(nil, codeInvalidRequest, "Invalid Request", "empty batch"))
		return resp
	}
	responses := make([]json.RawMessage, 0, len(messages))
	for _, msg := range messages {
		if req, ok := initializeMessage(msg); ok {
			responses = append(responses, encodeResponse(responseError(requestErrorID(req), codeInvalidRequest, "Invalid Request", "initialize must not be part of a batch")))
			continue
		}
		resp, ok := s.HandleContext(ctx, msg)
		if ok {
			responses = append(responses, resp)
		}
	}
	if len(responses) == 0 {
		return nil
	}
	data, err := json.Marshal(responses)
	if err != nil {
		return encodeResponse(responseError(nil, codeInternalError, "Internal error", err.Error()))
	}
	return data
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
	return s.HandleContext(context.Background(), raw)
}

// HandleContext processes one JSON-RPC message with the caller's context.
func (s *Server) HandleContext(ctx context.Context, raw []byte) ([]byte, bool) {
	trimmed := bytes.TrimSpace(raw)
	if !json.Valid(trimmed) {
		return encodeResponse(responseError(nil, codeParseError, "Parse error", "invalid JSON")), true
	}
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return encodeResponse(responseError(nil, codeInvalidRequest, "Invalid Request", "request must be an object")), true
	}
	var req request
	if err := json.Unmarshal(trimmed, &req); err != nil {
		return encodeResponse(responseError(nil, codeInvalidRequest, "Invalid Request", err.Error())), true
	}
	if err := validateRequest(req); err != nil {
		return encodeResponse(responseError(requestErrorID(req), codeInvalidRequest, "Invalid Request", err.Error())), true
	}
	if len(req.ID) == 0 {
		s.handleNotification(req)
		return nil, false
	}
	return encodeResponse(s.handleRequestContext(ctx, req)), true
}
func (s *Server) handleRequest(req request) response {
	return s.handleRequestContext(context.Background(), req)
}
func (s *Server) handleRequestContext(ctx context.Context, req request) response {
	switch req.Method {
	case "initialize":
		return s.handleInitialize(req)
	case "ping":
		return responseResult(req.ID, map[string]any{})
	case "tools/list":
		return responseResult(req.ID, toolsListResult{Tools: s.registry.List()})
	case "tools/call":
		return s.handleToolsCallContext(ctx, req)
	default:
		return responseError(req.ID, codeMethodNotFound, "Method not found", req.Method)
	}
}
func (s *Server) handleInitialize(req request) response {
	var params initializeParams
	if err := decodeParams(req.Params, &params); err != nil || params.ProtocolVersion == "" {
		if err == nil {
			err = errors.New("missing protocolVersion")
		}
		return responseError(req.ID, codeInvalidParams, "Invalid params", err.Error())
	}
	return responseResult(req.ID, s.initializeResult())
}
func (s *Server) handleNotification(req request) {
	switch req.Method {
	case "notifications/initialized", "notifications/cancelled":
	default:
	}
}
func (s *Server) handleToolsCall(req request) response {
	return s.handleToolsCallContext(context.Background(), req)
}
func (s *Server) handleToolsCallContext(ctx context.Context, req request) response {
	var params toolsCallParams
	if err := decodeParams(req.Params, &params); err != nil {
		return responseError(req.ID, codeInvalidParams, "Invalid params", err.Error())
	}
	if params.Name == "" {
		return responseError(req.ID, codeInvalidParams, "Invalid params", "missing tool name")
	}
	result, err := s.registry.CallContext(ctx, params.Name, params.Arguments)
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
		Instructions: "Code graph query server. Use codeindex_status to check readiness, " +
			"search_symbols to locate nodes, then query tools with exact node IDs. " +
			"All bounded queries report scanned counts and truncation state.",
	}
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
	result := toolTextResult(err.Error(), true)
	result.StructuredContent = map[string]string{"code": toolscontract.ErrorCode(err), "message": err.Error()}
	return result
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

// writeFrame writes one newline-delimited JSON-RPC response.
func writeFrame(out io.Writer, data []byte) error {
	if _, err := out.Write(data); err != nil {
		return fmt.Errorf("%w: %v", ErrWriteResponse, err)
	}
	if _, err := io.WriteString(out, "\n"); err != nil {
		return fmt.Errorf("%w: %v", ErrWriteResponse, err)
	}
	return nil
}

const maxStdioMessageBytes = 16 << 20

// frameReader reads newline-delimited messages from an io.Reader.
type frameReader struct {
	reader *bufio.Reader
}

func newFrameReader(reader io.Reader) *frameReader {
	return &frameReader{reader: bufio.NewReader(reader)}
}

// readFrame reads one newline-delimited JSON-RPC message.
func (f *frameReader) readFrame() ([]byte, error) {
	var message bytes.Buffer
	for {
		chunk, err := f.reader.ReadSlice('\n')
		if message.Len()+len(chunk) > maxStdioMessageBytes {
			return nil, fmt.Errorf("stdio message exceeds %d bytes", maxStdioMessageBytes)
		}
		_, _ = message.Write(chunk)
		if err == nil {
			return bytes.TrimSpace(message.Bytes()), nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			if message.Len() == 0 {
				return nil, io.EOF
			}
			return bytes.TrimSpace(message.Bytes()), nil
		}
		return nil, fmt.Errorf("read stdio message: %w", err)
	}
}
