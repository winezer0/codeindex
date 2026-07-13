package websocket_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/websocket"
)

// TestWebSocketExtractor_Emit 验证 WebSocket 事件发送检测。
func TestWebSocketExtractor_Emit(t *testing.T) {
	src := []byte(`package handler
import "github.com/gorilla/websocket"
func handle(conn *websocket.Conn) {
	conn.emit("message", []byte("hello"))
	conn.emit("notification", data)
}
`)
	ext := &websocket.WebSocketExtractor{}
	got := ext.Extract("handler.go", src, store)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}

	events := map[string]bool{}
	for _, c := range got {
		if c.Role == contracts2.RoleProvider {
			if event, ok := c.Meta["event"].(string); ok {
				events[event] = true
			}
		}
	}
	if !events["message"] {
		t.Errorf("event 'message' not found; got: %+v", events)
	}
	if !events["notification"] {
		t.Errorf("event 'notification' not found; got: %+v", events)
	}
}

// TestWebSocketExtractor_Listen 验证 WebSocket 事件监听检测。
func TestWebSocketExtractor_Listen(t *testing.T) {
	src := []byte(`package handler
func handle() {
	socket.on("message", (data) => { process(data); })
	socket.on("close", () => { cleanup(); })
}
`)
	ext := &websocket.WebSocketExtractor{}
	got := ext.Extract("handler.js", src, store)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}

	events := map[string]bool{}
	for _, c := range got {
		if c.Role == contracts2.RoleConsumer {
			if event, ok := c.Meta["event"].(string); ok {
				events[event] = true
			}
		}
	}
	if !events["message"] {
		t.Errorf("event 'message' not found; got: %+v", events)
	}
}

// TestWebSocketExtractor_SupportedLanguages 验证支持的语言。
func TestWebSocketExtractor_SupportedLanguages(t *testing.T) {
	ext := &websocket.WebSocketExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) < 2 {
		t.Fatalf("expected at least 2 languages, got %d", len(langs))
	}
}

var store = memstore.NewMemoryStore(nil, nil)
