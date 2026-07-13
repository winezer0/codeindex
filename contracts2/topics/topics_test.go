package topics_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/topics"
)

// TestTopicExtractor_KafkaProducer 验证 Kafka 发布方检测。
func TestTopicExtractor_KafkaProducer(t *testing.T) {
	src := []byte(`package producer
import "github.com/segmentio/kafka-go"
func produce() {
	msg := kafka.Message{Topic: "orders", Value: []byte("order-123")}
	writer.WriteMessages(ctx, msg)
}
`)
	ext := &topics.TopicExtractor{}
	got := ext.Extract("producer.go", src, store)

	if len(got) < 1 {
		t.Fatalf("expected at least 1 contract, got %d; details: %+v", len(got), got)
	}

	found := false
	for _, c := range got {
		if c.Role == contracts2.RoleProvider {
			if topic, ok := c.Meta["topic"].(string); ok && topic == "orders" {
				found = true
				break
			}
		}
	}
	if !found {
		t.Errorf("topic 'orders' not found; got: %+v", got)
	}
}

// TestTopicExtractor_SupportedLanguages 验证支持的语言。
func TestTopicExtractor_SupportedLanguages(t *testing.T) {
	ext := &topics.TopicExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) < 2 {
		t.Fatalf("expected at least 2 languages, got %d", len(langs))
	}
}

var store = memstore.NewMemoryStore(nil, nil)
