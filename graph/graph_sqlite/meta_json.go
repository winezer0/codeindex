package graph_sqlite

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

func encodeAccessScopes(value []basetypes.AccessScopeFact) ([]byte, error) {
	if len(value) == 0 {
		return nil, nil
	}
	return json.Marshal(value)
}

func decodeAccessScopes(value []byte) ([]basetypes.AccessScopeFact, error) {
	if len(value) == 0 {
		return nil, nil
	}
	var result []basetypes.AccessScopeFact
	if err := json.Unmarshal(value, &result); err != nil {
		return nil, fmt.Errorf("decode access boundaries: %w", err)
	}
	return result, nil
}

// Node / edge Meta is a map[string]any persisted in the `meta` column.
// It is stored as JSON so the representation is deterministic, inspectable,
// and free of a backend-specific binary type registry.
//
// JSON has one numeric type, so a naive json.Unmarshal into a
// map[string]any widens every number to float64 and every []T to []any,
// silently corrupting the readers that type-assert .(int) / .(float64) /
// .([]string). decodeMeta therefore routes the
// document through metaWire — a typed DTO whose fields parse each known
// key as its exact Go type — and normalises the open tail (Extra plus
// nested maps) with a small key-type table. The in-memory map a caller
// receives preserves the established Go value types through the typed wire
// representation.
//
// Non-JSON blobs are rejected. The schema contract requires a full rebuild
// when the metadata representation changes.
// metaWire is the decode-side DTO. Scalar fields are pointers so an absent
// key (nil) is distinguished from a present zero value — comma-ok readers
// rely on that distinction. Slices and maps are already nil-able.
type metaWire struct {
	// Symbol metadata stamped by language extractors (node).
	Signature  *string `json:"signature,omitempty"`
	Visibility *string `json:"visibility,omitempty"`
	Doc        *string `json:"doc,omitempty"`
	// Analyzer / contract scalar keys (node).
	Complexity *int `json:"complexity,omitempty"`
	LoopDepth  *int `json:"loop_depth,omitempty"`
	Position   *int `json:"position,omitempty"`
	Line       *int `json:"line,omitempty"`
	// Edge scalar keys.
	CandidateCount      *int                           `json:"candidate_count,omitempty"`
	CandidateEvidence   []basetypes.CandidateEvidence  `json:"candidate_evidence,omitempty"`
	CandidateExclusions []basetypes.CandidateExclusion `json:"candidate_exclusions,omitempty"`
	ResolutionSupports  []basetypes.CandidateSupport   `json:"resolution_supports,omitempty"`
	// Nested enrichment maps. Decoded as plain maps then
	// normalised via the key-type table so their integer children come
	// back as int / int64 rather than float64.
	ContractMeta map[string]any `json:"contract_meta,omitempty"`
	// Extra captures every key not named above (the open / plugin /
	// per-language tail, overwhelmingly strings and bools).
	Extra map[string]any `json:"-"`
}

// metaWireKnownKeys are the JSON keys consumed by metaWire's typed fields;
// everything else is captured into Extra.
var metaWireKnownKeys = []string{
	basetypes.MetaSignature, basetypes.MetaVisibility, basetypes.MetaDoc,
	basetypes.MetaComplexity, basetypes.MetaLoopDepth, basetypes.MetaPosition, basetypes.MetaLine,
	basetypes.MetaCandidateCount, basetypes.MetaCandidateEvidence, basetypes.MetaCandidateExclusions,
	basetypes.MetaResolutionSupports, basetypes.MetaContractMeta,
}

// metaStringSliceKeys are keys whose array value must be []string (JSON
// arrays decode to []any); readers assert .([]string).
var metaStringSliceKeys = map[string]bool{
	basetypes.MetaMethods: true, basetypes.MetaArgNames: true, basetypes.MetaArgTypes: true, basetypes.MetaParamTypes: true,
	basetypes.MetaCallablePolicyRejectedReasons: true, basetypes.MetaCallablePolicyIndeterminateReasons: true,
}

// UnmarshalJSON decodes the typed fields and captures every other key into
// Extra (with UseNumber so the tail keeps int/float fidelity).
func (w *metaWire) UnmarshalJSON(b []byte) error {
	type alias metaWire
	if err := json.Unmarshal(b, (*alias)(w)); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var raw map[string]any
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	for _, k := range metaWireKnownKeys {
		delete(raw, k)
	}
	if len(raw) > 0 {
		for k, v := range raw {
			raw[k] = normalizeMetaValue(k, v)
		}
		// The decoder owns raw exclusively; transfer it instead of copying its entries.
		w.Extra = raw
	}
	return nil
}

// toMap transfers the private decode map and restores exact typed fields.
// Each wire is consumed once by decodeMeta; no map is shared between decoded rows.
func (w *metaWire) toMap() map[string]any {
	m := w.Extra
	w.Extra = nil
	if m == nil {
		m = make(map[string]any)
	}
	putString(m, basetypes.MetaSignature, w.Signature)
	putString(m, basetypes.MetaVisibility, w.Visibility)
	putString(m, basetypes.MetaDoc, w.Doc)
	putInt(m, basetypes.MetaComplexity, w.Complexity)
	putInt(m, basetypes.MetaLoopDepth, w.LoopDepth)
	putInt(m, basetypes.MetaPosition, w.Position)
	putInt(m, basetypes.MetaLine, w.Line)
	putInt(m, basetypes.MetaCandidateCount, w.CandidateCount)
	if w.CandidateEvidence != nil {
		m[basetypes.MetaCandidateEvidence] = w.CandidateEvidence
	}
	if w.CandidateExclusions != nil {
		m[basetypes.MetaCandidateExclusions] = w.CandidateExclusions
	}
	if w.ResolutionSupports != nil {
		m[basetypes.MetaResolutionSupports] = w.ResolutionSupports
	}
	putNestedMap(m, basetypes.MetaContractMeta, w.ContractMeta)
	if len(m) == 0 {
		return nil
	}
	return m
}
func putString(m map[string]any, k string, v *string) {
	if v != nil {
		m[k] = *v
	}
}
func putInt(m map[string]any, k string, v *int) {
	if v != nil {
		m[k] = *v
	}
}

// putNestedMap normalises a nested enrichment map (decoded by the standard
// json path, so its numbers are float64) into exact Go types.
func putNestedMap(m map[string]any, k string, nested map[string]any) {
	if nested == nil {
		return
	}
	out := make(map[string]any, len(nested))
	for nk, nv := range nested {
		out[nk] = normalizeMetaValue(nk, nv)
	}
	m[k] = out
}

// normalizeMetaValue coerces a json-decoded value to the exact Go type the
// readers expect, recursing through nested maps and slices. It accepts both
// json.Number (the Extra path uses UseNumber) and float64 (the typed-field
// path decodes nested maps with standard json), so it is correct for both.
func normalizeMetaValue(key string, v any) any {
	switch vv := v.(type) {
	case json.Number:
		return normalizeNumber(key, numberToFloat(vv), &vv)
	case float64:
		return normalizeNumber(key, vv, nil)
	case []any:
		return normalizeSlice(key, vv)
	case map[string]any:
		out := make(map[string]any, len(vv))
		for nk, nv := range vv {
			out[nk] = normalizeMetaValue(nk, nv)
		}
		return out
	default:
		return v
	}
}
func numberToFloat(n json.Number) float64 {
	f, _ := n.Float64()
	return f
}

// normalizeNumber picks the Go numeric type for key. num is the float view;
// jn (may be nil) is the original json.Number for exact integer recovery.
func normalizeNumber(key string, num float64, jn *json.Number) any {
	if num == float64(int64(num)) {
		if jn != nil {
			if i, err := jn.Int64(); err == nil {
				return int(i)
			}
		}
		return int(num)
	}
	return num
}
func normalizeSlice(key string, s []any) any {
	if metaStringSliceKeys[key] {
		out := make([]string, 0, len(s))
		for _, e := range s {
			if str, ok := e.(string); ok {
				out = append(out, str)
			}
		}
		return out
	}
	out := make([]any, len(s))
	for i, e := range s {
		out[i] = normalizeMetaValue(key, e)
	}
	return out
}

// encodeMeta serialises Meta to JSON. nil / empty Meta stores as NULL.
func encodeMeta(m map[string]any) ([]byte, error) {
	if len(m) == 0 {
		return nil, nil
	}
	return json.Marshal(m)
}

// decodeMeta reads a JSON object through metaWire for exact Go types.
func decodeMeta(b []byte) (map[string]any, error) {
	if len(b) == 0 {
		return nil, nil
	}
	if !isJSONObject(b) {
		return nil, fmt.Errorf("meta blob is not a JSON object")
	}
	var w metaWire
	if err := json.Unmarshal(b, &w); err != nil {
		return nil, err
	}
	return w.toMap(), nil
}

type auditMetaSummary struct {
	version                 string
	resolverReason          string
	hasValueFlowDiagnostics bool
	queryCandidateBranch    bool
}

// decodeMetaForAudit validates a metadata object without retaining its open-ended values.
func decodeMetaForAudit(blob []byte) (auditMetaSummary, error) {
	var summary auditMetaSummary
	if len(blob) == 0 {
		return summary, nil
	}
	if !isJSONObject(blob) {
		return summary, fmt.Errorf("meta blob is not a JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(blob))
	decoder.UseNumber()
	token, err := decoder.Token()
	if err != nil {
		return summary, err
	}
	if token != json.Delim('{') {
		return summary, fmt.Errorf("meta blob is not a JSON object")
	}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return summary, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return summary, fmt.Errorf("meta object key is not a string")
		}
		known, err := validateAuditMetaField(decoder, key)
		if err != nil {
			return summary, err
		}
		if known {
			continue
		}
		switch key {
		case basetypes.MetaVersion:
			summary.version = ""
			value, err := decoder.Token()
			if err != nil {
				return summary, err
			}
			if version, ok := value.(string); ok {
				summary.version = version
			} else if err := skipAuditJSONValueAfterToken(decoder, value); err != nil {
				return summary, err
			}
		case basetypes.MetaQueryCandidateBranch:
			summary.queryCandidateBranch = false
			value, err := decoder.Token()
			if err != nil {
				return summary, err
			}
			if branch, ok := value.(bool); ok {
				summary.queryCandidateBranch = branch
			} else if err := skipAuditJSONValueAfterToken(decoder, value); err != nil {
				return summary, err
			}
		case basetypes.MetaResolverReason:
			summary.resolverReason = ""
			value, err := decoder.Token()
			if err != nil {
				return summary, err
			}
			if reason, ok := value.(string); ok {
				summary.resolverReason = reason
			} else if err := skipAuditJSONValueAfterToken(decoder, value); err != nil {
				return summary, err
			}
		case basetypes.MetaValueFlowDiagnostics:
			summary.hasValueFlowDiagnostics = true
			if err := skipAuditJSONValue(decoder); err != nil {
				return summary, err
			}
		default:
			if err := skipAuditJSONValue(decoder); err != nil {
				return summary, err
			}
		}
	}
	if _, err := decoder.Token(); err != nil {
		return summary, err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return summary, err
		}
		return summary, fmt.Errorf("meta JSON has trailing value")
	}
	return summary, nil
}

func validateAuditMetaField(decoder *json.Decoder, key string) (bool, error) {
	switch {
	case strings.EqualFold(key, basetypes.MetaSignature):
		var value *string
		return true, decoder.Decode(&value)
	case strings.EqualFold(key, basetypes.MetaVisibility):
		var value *string
		return true, decoder.Decode(&value)
	case strings.EqualFold(key, basetypes.MetaDoc):
		var value *string
		return true, decoder.Decode(&value)
	case strings.EqualFold(key, basetypes.MetaComplexity):
		var value *int
		return true, decoder.Decode(&value)
	case strings.EqualFold(key, basetypes.MetaLoopDepth):
		var value *int
		return true, decoder.Decode(&value)
	case strings.EqualFold(key, basetypes.MetaPosition):
		var value *int
		return true, decoder.Decode(&value)
	case strings.EqualFold(key, basetypes.MetaLine):
		var value *int
		return true, decoder.Decode(&value)
	case strings.EqualFold(key, basetypes.MetaCandidateCount):
		var value *int
		return true, decoder.Decode(&value)
	case strings.EqualFold(key, basetypes.MetaCandidateEvidence):
		var value []basetypes.CandidateEvidence
		return true, decoder.Decode(&value)
	case strings.EqualFold(key, basetypes.MetaCandidateExclusions):
		var value []basetypes.CandidateExclusion
		return true, decoder.Decode(&value)
	case strings.EqualFold(key, basetypes.MetaResolutionSupports):
		var value []basetypes.CandidateSupport
		return true, decoder.Decode(&value)
	case strings.EqualFold(key, basetypes.MetaContractMeta):
		var blob json.RawMessage
		if err := decoder.Decode(&blob); err != nil {
			return true, err
		}
		var value map[string]any
		return true, json.Unmarshal(blob, &value)
	default:
		return false, nil
	}
}

func skipAuditJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	return skipAuditJSONValueAfterToken(decoder, token)
}

func skipAuditJSONValueAfterToken(decoder *json.Decoder, token any) error {
	type container struct {
		closing json.Delim
		object  bool
	}
	stack := make([]container, 0, 4)
	push := func(token any) {
		delim, ok := token.(json.Delim)
		if !ok {
			return
		}
		switch delim {
		case '{':
			stack = append(stack, container{closing: '}', object: true})
		case '[':
			stack = append(stack, container{closing: ']'})
		}
	}
	push(token)
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		if !decoder.More() {
			closing, err := decoder.Token()
			if err != nil {
				return err
			}
			if closing != current.closing {
				return fmt.Errorf("unexpected metadata delimiter %v", closing)
			}
			stack = stack[:len(stack)-1]
			continue
		}
		if current.object {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			if _, ok := key.(string); !ok {
				return fmt.Errorf("meta object key is not a string")
			}
		}
		value, err := decoder.Token()
		if err != nil {
			return err
		}
		push(value)
	}
	return nil
}

// isJSONObject reports whether b looks like a JSON object (the only shape
// encodeMeta ever produces). Leading whitespace is tolerated.
func isJSONObject(b []byte) bool {
	for _, c := range b {
		switch c {
		case ' ', '\t', '\n', '\r':
			continue
		case '{':
			return true
		default:
			return false
		}
	}
	return false
}

// -- promoted node columns ------------------------------------------------
//
// signature / visibility / doc are universal, hot-read node keys. They are
// lifted into dedicated nullable columns: stripped from the JSON blob on write
// (extractPromotedMeta) and restored into Meta on read (restorePromotedMeta),
// so the in-memory map is unchanged while the keys become queryable and the
// common blob shrinks.
var promotedMetaColumns = []string{
	basetypes.MetaSignature,
	basetypes.MetaVisibility,
	basetypes.MetaDoc,
}

// extractPromotedMeta splits the promoted keys out of m into typed column
// values and returns the remaining map destined for the JSON blob. m is
// not mutated; a copy is made only when a promoted key is present and has
// the expected type (otherwise the value stays in the blob).
func extractPromotedMeta(m map[string]any) (sig, vis, doc sql.NullString, rest map[string]any) {
	rest = m
	if len(m) == 0 {
		return
	}
	has := false
	for _, key := range promotedMetaColumns {
		if _, ok := m[key]; ok {
			has = true
			break
		}
	}
	if !has {
		return
	}
	rest = make(map[string]any, len(m))
	for k, v := range m {
		switch k {
		case basetypes.MetaSignature:
			if s, ok := v.(string); ok {
				sig = sql.NullString{String: s, Valid: true}
				continue
			}
		case basetypes.MetaVisibility:
			if s, ok := v.(string); ok {
				vis = sql.NullString{String: s, Valid: true}
				continue
			}
		case basetypes.MetaDoc:
			if s, ok := v.(string); ok {
				doc = sql.NullString{String: s, Valid: true}
				continue
			}
		}
		rest[k] = v
	}
	return
}

// restorePromotedMeta writes the non-NULL promoted columns back into the
// node's Meta. A NULL column is left alone when no promoted value was stored.
func restorePromotedMeta(n *basetypes.Node, sig, vis, doc sql.NullString) {
	if !sig.Valid && !vis.Valid && !doc.Valid {
		return
	}
	if n.Meta == nil {
		n.Meta = make(map[string]any, 4)
	}
	if sig.Valid {
		n.Meta[basetypes.MetaSignature] = sig.String
	}
	if vis.Valid {
		n.Meta[basetypes.MetaVisibility] = vis.String
	}
	if doc.Valid {
		n.Meta[basetypes.MetaDoc] = doc.String
	}
}
