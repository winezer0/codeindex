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

// EventChannelCalls is the core.Resolver for in-process and cross-language
// event channel framework-dispatch synthesis.
//
// pub/sub extractors materialize a shared KindEvent topic node for each
// (transport, topic) pair, with each publisher function carrying an EdgeEmits
// edge and each subscriber function carrying an EdgeListensOn edge. Message
// broker (Kafka / NATS / RabbitMQ / Redis) producer↔consumer pairing is
// provided by the contracts layer (EdgeProducesTopic / EdgeConsumesTopic),
// so this resolver intentionally covers only channels the contracts layer
// does not handle: in-process emitters (Node EventEmitter, Socket.IO) and
// native cross-language bridges (React Native's NativeEventEmitter where
// Swift/ObjC/Kotlin `sendEvent` is handled by JS `addListener`). For each
// such topic it synthesizes a `calls` edge from every publisher to every
// listener — the runtime dispatch that the static call graph cannot see
// ("who actually runs when this event fires?").
//
// The resolver is fully recomputed and idempotent: every edge is derived
// from emit/listen edges, graph.AddEdge deduplicates by edge key, and
// graph.EvictFile discards the synthesized edge in both directions when
// either endpoint file is re-indexed — so a removed emitter or listener
// leaves no dangling edge. Edges run at ast_inferred confidence (the pairing
// is a name-match heuristic, not typed dispatch) and carry full provenance.
//
// Run returns the number of event-channel call edges synthesized in this run.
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
