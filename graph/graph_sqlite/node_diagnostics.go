package graph_sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/contenthash"
)

const (
	insertNodeDiagnosticSetSQL = `INSERT INTO node_diagnostic_sets(scope_id, digest, payload) VALUES (?, ?, ?) ON CONFLICT(scope_id, digest) DO NOTHING`
	nodeDiagnosticSeenLimit    = 1024
	nodeDiagnosticBufferLimit  = 1 << 20
	nodeDiagnosticMissingHash  = "sqlite node diagnostics: payload has no digest"
	nodeDiagnosticMissingData  = "sqlite node diagnostics: referenced payload is missing"
	nodeDiagnosticHashSize     = "sqlite node diagnostics: invalid digest size"
	nodeDiagnosticHashMismatch = "sqlite node diagnostics: payload digest mismatch"
	nodeDiagnosticDuplicate    = "sqlite node diagnostics: inline and referenced diagnostics coexist"
	nodeDiagnosticDecodeError  = "sqlite node diagnostics: decode payload: %w"
	nodeDiagnosticExtraValue   = "sqlite node diagnostics: payload contains multiple JSON values"
)

// nodeDiagnosticIdentity keeps transaction-local payload reuse isolated by scope.
type nodeDiagnosticIdentity struct {
	scopeID string
	digest  [contenthash.Size]byte
}

// nodeWriteStatements owns diagnostic inserts while borrowing the node insert.
type nodeWriteStatements struct {
	node           *sql.Stmt
	diagnostics    *sql.Stmt
	seen           map[nodeDiagnosticIdentity]struct{}
	lastNodeID     string
	payloadBuffer  bytes.Buffer
	payloadEncoder *json.Encoder
}

// prepareNodeWriteStatements prepares diagnostic inserts in the node transaction.
func prepareNodeWriteStatements(ctx context.Context, tx *sql.Tx, insertNode *sql.Stmt) (*nodeWriteStatements, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	diagnostics, err := tx.PrepareContext(ctx, insertNodeDiagnosticSetSQL)
	if err != nil {
		return nil, err
	}
	return &nodeWriteStatements{node: insertNode, diagnostics: diagnostics, seen: make(map[nodeDiagnosticIdentity]struct{})}, nil
}

// encodeMeta stores the complete diagnostic value separately without changing Meta.
func (w *nodeWriteStatements) encodeMeta(ctx context.Context, scopeID, nodeID string, meta map[string]any) (blob, digest []byte, err error) {
	if err := contextErr(ctx); err != nil {
		return nil, nil, err
	}
	// Within a strictly increasing ID window, previously written nodes cannot
	// be overwritten, so their diagnostic payloads remain referenced. Reset on
	// any repeated or decreasing ID because replacement may collect a payload.
	if nodeID <= w.lastNodeID {
		clear(w.seen)
	}
	w.lastNodeID = nodeID
	value, present := meta[basetypes.MetaValueFlowDiagnostics]
	if !present {
		blob, err = encodeMeta(meta)
		return blob, nil, err
	}
	defer w.releaseDiagnosticPayload()
	payload, err := w.marshalDiagnosticPayload(value)
	if err != nil {
		return nil, nil, err
	}
	rest := make(map[string]any, len(meta)-1)
	for key, child := range meta {
		if key != basetypes.MetaValueFlowDiagnostics {
			rest[key] = child
		}
	}
	blob, err = encodeMeta(rest)
	if err != nil {
		return nil, nil, err
	}
	sum := contenthash.Sum256(payload)
	identity := nodeDiagnosticIdentity{scopeID: scopeID, digest: sum}
	if _, present := w.seen[identity]; present {
		return blob, sum[:], nil
	}
	if _, err := w.diagnostics.ExecContext(ctx, scopeID, sum[:], payload); err != nil {
		return nil, nil, err
	}
	if len(w.seen) < nodeDiagnosticSeenLimit {
		w.seen[identity] = struct{}{}
	}
	return blob, sum[:], nil
}

// marshalDiagnosticPayload borrows one buffer until encodeMeta returns.
// Encoder uses Marshal's default encoding and appends exactly one newline.
func (w *nodeWriteStatements) marshalDiagnosticPayload(value any) ([]byte, error) {
	w.payloadBuffer.Reset()
	if w.payloadEncoder == nil {
		w.payloadEncoder = json.NewEncoder(&w.payloadBuffer)
	}
	if err := w.payloadEncoder.Encode(value); err != nil {
		return nil, err
	}
	payload := w.payloadBuffer.Bytes()
	return payload[:len(payload)-1], nil
}

// releaseDiagnosticPayload bounds scratch retention without caching encoded values.
func (w *nodeWriteStatements) releaseDiagnosticPayload() {
	if w.payloadBuffer.Cap() > nodeDiagnosticBufferLimit {
		w.payloadBuffer = bytes.Buffer{}
		return
	}
	w.payloadBuffer.Reset()
}

// Close releases only the owned diagnostic statement, leaving the node statement open.
func (w *nodeWriteStatements) Close() error {
	return w.diagnostics.Close()
}

// restoreNodeDiagnosticMeta verifies and independently decodes a referenced value.
func restoreNodeDiagnosticMeta(meta map[string]any, digest, payload []byte) (map[string]any, error) {
	return restoreNodeDiagnosticMetaWithCache(meta, digest, payload, "", nil)
}

// restoreNodeDiagnosticMetaWithCache verifies every row before reusing a private JSON template.
func restoreNodeDiagnosticMetaWithCache(meta map[string]any, digest, payload []byte, scopeID string, cache *nodeDiagnosticReadCache) (map[string]any, error) {
	_, hasInlineValue := meta[basetypes.MetaValueFlowDiagnostics]
	value, present, err := readNodeDiagnosticValue(hasInlineValue, digest, payload, scopeID, cache)
	if err != nil {
		return nil, err
	}
	if !present {
		return meta, nil
	}
	restored := make(map[string]any, len(meta)+1)
	for key, child := range meta {
		restored[key] = child
	}
	restored[basetypes.MetaValueFlowDiagnostics] = normalizeMetaValue(basetypes.MetaValueFlowDiagnostics, value)
	return restored, nil
}

func validateNodeDiagnosticMetaWithCache(hasInlineValue bool, digest, payload []byte, scopeID string, cache *nodeDiagnosticReadCache) error {
	_, _, err := readNodeDiagnosticValue(hasInlineValue, digest, payload, scopeID, cache)
	return err
}

func readNodeDiagnosticValue(hasInlineValue bool, digest, payload []byte, scopeID string, cache *nodeDiagnosticReadCache) (any, bool, error) {
	if digest == nil {
		if len(payload) != 0 {
			return nil, false, errors.New(nodeDiagnosticMissingHash)
		}
		return nil, false, nil
	}
	if len(digest) != contenthash.Size {
		return nil, false, errors.New(nodeDiagnosticHashSize)
	}
	if len(payload) == 0 {
		return nil, false, errors.New(nodeDiagnosticMissingData)
	}
	if hasInlineValue {
		return nil, false, errors.New(nodeDiagnosticDuplicate)
	}
	sum := contenthash.Sum256(payload)
	if !bytes.Equal(sum[:], digest) {
		return nil, false, errors.New(nodeDiagnosticHashMismatch)
	}
	value, err := cache.decode(nodeDiagnosticIdentity{scopeID: scopeID, digest: sum}, payload)
	if err != nil {
		return nil, false, err
	}
	return value, true, nil
}

const (
	nodeDiagnosticReadEntries = 256
	nodeDiagnosticReadBytes   = 4 << 20
)

// nodeDiagnosticReadCache belongs to one audit node stream. Its raw JSON values
// are never returned to callbacks: normalization allocates each node's mutable
// maps and slices independently. The byte budget counts input payloads, not Go
// heap usage. Once either bound is reached, uncached payloads decode normally.
type nodeDiagnosticReadCache struct {
	values       map[nodeDiagnosticIdentity]any
	payloadBytes int
}

// decode reuses successful JSON decodes after the caller has verified the row's hash.
func (c *nodeDiagnosticReadCache) decode(identity nodeDiagnosticIdentity, payload []byte) (any, error) {
	if c == nil {
		return decodeNodeDiagnosticPayload(payload)
	}
	if value, ok := c.values[identity]; ok {
		return value, nil
	}
	value, err := decodeNodeDiagnosticPayload(payload)
	if err != nil {
		return nil, err
	}
	if len(c.values) < nodeDiagnosticReadEntries && len(payload) <= nodeDiagnosticReadBytes-c.payloadBytes {
		if c.values == nil {
			c.values = make(map[nodeDiagnosticIdentity]any)
		}
		c.values[identity] = value
		c.payloadBytes += len(payload)
	}
	return value, nil
}

// decodeNodeDiagnosticPayload retains Extra numeric fidelity and rejects trailing input.
func decodeNodeDiagnosticPayload(payload []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf(nodeDiagnosticDecodeError, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return nil, fmt.Errorf(nodeDiagnosticDecodeError, err)
		}
		return nil, errors.New(nodeDiagnosticExtraValue)
	}
	return value, nil
}
