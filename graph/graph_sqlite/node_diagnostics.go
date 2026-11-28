package graph_sqlite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/winezer0/parser/basetypes"
)

const (
	insertNodeDiagnosticSetSQL = `INSERT INTO node_diagnostic_sets(scope_id, digest, payload) VALUES (?, ?, ?) ON CONFLICT(scope_id, digest) DO NOTHING`
	nodeDiagnosticSeenLimit    = 1024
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
	digest  [sha256.Size]byte
}

// nodeWriteStatements owns diagnostic inserts while borrowing the node insert.
type nodeWriteStatements struct {
	node        *sql.Stmt
	diagnostics *sql.Stmt
	seen        map[nodeDiagnosticIdentity]struct{}
	lastNodeID  string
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
	payload, err := json.Marshal(value)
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
	sum := sha256.Sum256(payload)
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

// Close releases only the owned diagnostic statement, leaving the node statement open.
func (w *nodeWriteStatements) Close() error {
	return w.diagnostics.Close()
}

// restoreNodeDiagnosticMeta verifies and independently decodes a referenced value.
func restoreNodeDiagnosticMeta(meta map[string]any, digest, payload []byte) (map[string]any, error) {
	if digest == nil {
		if len(payload) != 0 {
			return nil, errors.New(nodeDiagnosticMissingHash)
		}
		return meta, nil
	}
	if len(digest) != sha256.Size {
		return nil, errors.New(nodeDiagnosticHashSize)
	}
	if len(payload) == 0 {
		return nil, errors.New(nodeDiagnosticMissingData)
	}
	if _, present := meta[basetypes.MetaValueFlowDiagnostics]; present {
		return nil, errors.New(nodeDiagnosticDuplicate)
	}
	sum := sha256.Sum256(payload)
	if !bytes.Equal(sum[:], digest) {
		return nil, errors.New(nodeDiagnosticHashMismatch)
	}
	value, err := decodeNodeDiagnosticPayload(payload)
	if err != nil {
		return nil, err
	}
	restored := make(map[string]any, len(meta)+1)
	for key, child := range meta {
		restored[key] = child
	}
	restored[basetypes.MetaValueFlowDiagnostics] = normalizeMetaValue(basetypes.MetaValueFlowDiagnostics, value)
	return restored, nil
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
