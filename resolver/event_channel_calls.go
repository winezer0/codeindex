package resolver

import (
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// eventChannelVia is the Edge.Meta["via"] marker on a synthesized
// event-channel call edge.
const eventChannelVia = "event.channel"

// maxEventChannelFanout caps the emitter/listener count a single topic
// may have before the pairing is skipped. An in-process channel with
// dozens of emitters or listeners is almost always a generic logging /
// telemetry bus where an emitter→listener call edge per pair would be
// pure noise (and quadratic). Real domain event channels pair a handful
// of publishers with a handful of handlers.
const maxEventChannelFanout = 32

// ResolveEventChannelCalls 是进程内与跨语言 event channel 的
// framework-dispatch 合成器。pub/sub 抽取器已为每个 (transport, topic) 对
// 物化了一个共享的 KindEvent topic 节点，每个发布函数带有一条 EdgeEmits，
// 每个订阅函数带有一条 EdgeListensOn。消息中间件
// （Kafka / NATS / RabbitMQ / Redis）的生产者↔消费者配对由 contracts 层
// （EdgeProducesTopic / EdgeConsumesTopic）提供，故本 pass 有意只覆盖
// contracts 层不处理的 channel：进程内 emitter（Node EventEmitter、
// Socket.IO）以及原生跨语言桥（React Native 的 NativeEventEmitter，其中
// Swift/ObjC/Kotlin 的 `sendEvent` 由 JS 的 `addListener` 处理）。对每个
// 这样的 topic，它从每个发布函数到每个监听函数合成一条 `calls` 边——即静态
// 调用图无法看到的运行时分派（"这个事件触发时究竟谁会运行？"）。
//
// 全量重算且幂等：每条边都从 emit / listen 边重新推导，graph.AddEdge 按边键
// 去重，且 graph.EvictFile 在任一端点文件被重建索引时双向丢弃该合成边——
// 因此被移除的 emitter 或 listener 不会留下悬空边。边运行在 ast_inferred
// 等级（该配对是按名称匹配的启发式，而非有类型的分派），并携带完整溯源。
//
// 返回本 pass 合成的 event-channel 调用边数量。
func ResolveEventChannelCalls(g graph_store.Store) int {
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
			filePath:  e.FilePath,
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
				FilePath:        em.filePath,
				Line:            em.line,
				Confidence:      0.5,
				ConfidenceLabel: basetypes.ConfidenceLabelFor(basetypes.EdgeCalls, 0.5),
				Origin:          basetypes.OriginASTInferred,
				Meta: map[string]any{
					"via":             eventChannelVia,
					"event_topic":     topic,
					"event_transport": transport,
					MetaSynthesizedBy: SynthEventChannel,
					MetaProvenance:    ProvenanceHeuristic,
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
