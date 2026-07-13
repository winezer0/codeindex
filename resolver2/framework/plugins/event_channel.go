package plugins

import (
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// eventChannelVia is the Edge.Meta[basetypes.MetaVia] marker on a synthesized
// event-channel call edge.
const eventChannelVia = "event.channel"

// maxEventChannelFanout caps the emitter/listener count a single topic
// may have before the pairing is skipped. An in-process channel with
// dozens of emitters or listeners is almost always a generic logging /
// telemetry bus where an emitter→listener call edge per pair would be
// pure noise (and quadratic). Real domain event channels pair a handful
// of publishers with a handful of handlers.
const maxEventChannelFanout = 32

// unresolvedPrefix is the placeholder prefix for unresolved symbol targets.
const unresolvedPrefix = "UNRS::"

// EventChannelCalls 是处理进程内和跨语言事件通道框架派发合成的 core.Resolver。
//
// pub/sub 提取器为每个 (传输层, 主题) 对物化一个共享的 KindEvent 主题节点，
// 每个发布者函数携带 EdgeEmits 边，每个订阅者函数携带 EdgeListensOn 边。
// 消息代理（Kafka / NATS / RabbitMQ / Redis）的生产者↔消费者配对由契约层
//（EdgeProducesTopic / EdgeConsumesTopic）提供，因此此解析器有意仅覆盖契约层
// 不处理的通道：进程内发射器（Node EventEmitter、Socket.IO）和原生跨语言桥接
//（React Native 的 NativeEventEmitter，其中 Swift/ObjC/Kotlin `sendEvent`
// 由 JS `addListener` 处理）。对于每个此类主题，它从每个发布者到每个监听者
// 合成一条 `calls` 边 —— 静态调用图无法看到的运行时派发
//（"此事件触发时谁实际运行？"）。
//
// 该解析器完全重新计算且幂等：每条边从 emit/listen 边派生，
// graph.AddEdge 通过边键去重，graph.EvictFile 在任一端点文件重新索引时
// 丢弃两个方向的合成边 —— 因此移除的发射器或监听器不会留下悬空边。
// 边以 ast_inferred 置信度运行（配对是名称匹配启发式，而非类型化派发）
// 并携带完整的出处信息。
//
// Run 返回在此运行中合成的事件通道调用边数量。
var EventChannelCalls core.Resolver = core.NewNamedResolver(
	synth.SynthEventChannel,
	core.ResolverFunc(resolveEventChannelCalls),
)

// resolveEventChannelCalls runs the event-channel synthesis pass over g.
func resolveEventChannelCalls(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	type emitSite struct {
		from      string
		filePath  string
		line      int
		transport string
	}
	emittersByEvent := map[string][]emitSite{}
	for e := range g.EdgesByKind(basetypes.EdgeEmits) {
		if e == nil || e.To == "" || e.From == "" {
			continue
		}
		if !isPubsubEventNode(e.To) {
			continue
		}
		emittersByEvent[e.To] = append(emittersByEvent[e.To], emitSite{
			from:      e.From,
			filePath:  e.SourceFile,
			line:      e.Line,
			transport: edgeTransport(e),
		})
	}
	if len(emittersByEvent) == 0 {
		return 0
	}

	listenersByEvent := map[string][]string{}
	for e := range g.EdgesByKind(basetypes.EdgeListensOn) {
		if e == nil || e.To == "" || e.From == "" {
			continue
		}
		if _, ok := emittersByEvent[e.To]; !ok {
			continue
		}
		listenersByEvent[e.To] = append(listenersByEvent[e.To], e.From)
	}

	var batch []*basetypes.Edge
	synthesized := 0
	// Stable iteration so a re-run produces edges in the same order
	// (Date/rand are unavailable in this layer anyway; this keeps logs
	// and any downstream ordering deterministic).
	eventIDs := make([]string, 0, len(emittersByEvent))
	for id := range emittersByEvent {
		eventIDs = append(eventIDs, id)
	}
	sort.Strings(eventIDs)

	for _, eventID := range eventIDs {
		emitters := emittersByEvent[eventID]
		listeners := listenersByEvent[eventID]
		if len(listeners) == 0 {
			continue
		}
		// Only pair channels the contracts broker-pairing layer ignores.
		transport := ""
		for _, em := range emitters {
			if em.transport != "" {
				transport = em.transport
				break
			}
		}
		if transport == "" {
			transport = transportFromEventID(eventID)
		}
		if !eventChannelInProcess(transport) {
			continue
		}
		if len(emitters) > maxEventChannelFanout || len(listeners) > maxEventChannelFanout {
			continue
		}
		topic := topicFromEventID(eventID, transport)

		// Dedupe (from→to) pairs, keeping the emit site with the lowest
		// line as the representative so the edge key is stable across runs
		// even when a function emits the same event from several lines.
		type pairKey struct{ from, to string }
		rep := map[pairKey]emitSite{}
		for _, em := range emitters {
			for _, to := range listeners {
				if em.from == "" || to == "" || em.from == to {
					continue
				}
				k := pairKey{from: em.from, to: to}
				if cur, ok := rep[k]; !ok || em.line < cur.line {
					rep[k] = em
				}
			}
		}
		for k, em := range rep {
			batch = append(batch, &basetypes.Edge{
				From:            k.from,
				To:              k.to,
				Kind:            basetypes.EdgeCalls,
				SourceFile:      em.filePath,
				Line:            em.line,
				Confidence:      0.5,
				ConfidenceLabel: "",
				Origin:          basetypes.OriginASTInferred,
				Meta: map[string]any{
					basetypes.MetaVia:       eventChannelVia,
					"event_topic":           topic,
					"event_transport":       transport,
					synth.MetaSynthesizedBy: synth.SynthEventChannel,
					synth.MetaProvenance:    synth.ProvenanceHeuristic,
				},
			})
			synthesized++
		}
	}

	for _, e := range batch {
		g.AddEdge(e)
	}
	return synthesized
}

// isPubsubEventNode reports whether an ID is a pub/sub KindEvent topic
// node (event::pubsub::<transport>::<topic>).
func isPubsubEventNode(id string) bool {
	return strings.HasPrefix(id, "event::pubsub::")
}

// edgeTransport reads the transport label an emit/listen edge carries.
func edgeTransport(e *basetypes.Edge) string {
	if e == nil || e.Meta == nil {
		return ""
	}
	t, _ := e.Meta["transport"].(string)
	return t
}

// transportFromEventID recovers the transport segment of a pub/sub event
// node ID when the edge Meta did not carry it.
func transportFromEventID(id string) string {
	rest := strings.TrimPrefix(id, "event::pubsub::")
	if t, _, ok := strings.Cut(rest, "::"); ok {
		return t
	}
	return ""
}

// topicFromEventID recovers the topic segment of a pub/sub event node ID.
func topicFromEventID(id, transport string) string {
	return strings.TrimPrefix(id, "event::pubsub::"+transport+"::")
}

// eventChannelInProcess reports whether a transport is an in-process or
// native-bridge channel this pass should pair — i.e. one the contracts
// broker-pairing layer (Kafka / NATS / RabbitMQ / Redis) does not handle.
func eventChannelInProcess(transport string) bool {
	switch transport {
	case "eventemitter", "socketio":
		return true
	}
	// Native cross-language bridges register their event channel under an
	// "rn_*" / "native*" transport so a native `sendEvent` pairs with the
	// JS `addListener` handler.
	return strings.HasPrefix(transport, "rn_") ||
		strings.HasPrefix(transport, "native") ||
		strings.HasPrefix(transport, "rn-")
}
