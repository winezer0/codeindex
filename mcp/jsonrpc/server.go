package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/mcp/toolapi"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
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

// ServeStdio 从输入读取 Content-Length 帧格式的 JSON-RPC 消息并向输出写回响应。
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
	return encodeResponse(s.handleRequestContext(ctx, req)), true
}

func (s *Server) handleRequest(req request) response {
	return s.handleRequestContext(context.Background(), req)
}

func (s *Server) handleRequestContext(ctx context.Context, req request) response {
	switch req.Method {
	case "initialize":
		return responseResult(req.ID, s.initializeResult())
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

// writeFrame writes a JSON-RPC response using Content-Length header framing.
func writeFrame(out io.Writer, data []byte) error {
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(data))
	if _, err := io.WriteString(out, header); err != nil {
		return fmt.Errorf("%w: %v", ErrWriteResponse, err)
	}
	if _, err := out.Write(data); err != nil {
		return fmt.Errorf("%w: %v", ErrWriteResponse, err)
	}
	return nil
}

// frameReader reads Content-Length framed messages from an io.Reader.
type frameReader struct {
	reader io.Reader
	buf    bytes.Buffer
}

func newFrameReader(reader io.Reader) *frameReader {
	return &frameReader{reader: reader}
}

// readFrame reads one Content-Length framed message.
func (f *frameReader) readFrame() ([]byte, error) {
	contentLength, err := f.readHeaders()
	if err != nil {
		return nil, err
	}
	body := make([]byte, contentLength)
	if _, err := io.ReadFull(f.reader, body); err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	return body, nil
}

// readHeaders parses headers until empty line and returns Content-Length value.
func (f *frameReader) readHeaders() (int, error) {
	contentLength := -1
	for {
		line, err := f.readLine()
		if err != nil {
			return 0, err
		}
		if line == "" {
			break
		}
		if strings.HasPrefix(line, "Content-Length:") {
			value := strings.TrimSpace(strings.TrimPrefix(line, "Content-Length:"))
			n, parseErr := strconv.Atoi(value)
			if parseErr != nil {
				return 0, fmt.Errorf("invalid Content-Length %q: %w", value, parseErr)
			}
			contentLength = n
		}
	}
	if contentLength < 0 {
		return 0, errors.New("missing Content-Length header")
	}
	return contentLength, nil
}

// readLine reads a single line terminated by \r\n or \n.
func (f *frameReader) readLine() (string, error) {
	var line bytes.Buffer
	oneByte := make([]byte, 1)
	for {
		n, err := f.reader.Read(oneByte)
		if n == 0 && err != nil {
			if line.Len() > 0 {
				return line.String(), nil
			}
			return "", err
		}
		if oneByte[0] == '\n' {
			return strings.TrimRight(line.String(), "\r"), nil
		}
		line.WriteByte(oneByte[0])
	}
}
