// Package edgeidentity defines query evidence and call-coverage identities.
package edgeidentity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

const (
	invalidMetadataMessage = "query edge metadata cannot be normalized"
	metadataErrorFormat    = "%w: %v"
	metadataFieldFormat    = "%w: invalid annotation field %s"
	metadataScanDepth      = 32
)

// ErrInvalidMetadata rejects evidence that cannot have a stable query identity.
var ErrInvalidMetadata = errors.New(invalidMetadataMessage)

// Sequence encodes identity components without separator ambiguity.
func Sequence(parts ...string) string {
	var key strings.Builder
	size := 0
	for _, part := range parts {
		size += len(part) + 2
		for length := len(part); length >= 10; length /= 10 {
			size++
		}
	}
	key.Grow(size)
	for _, part := range parts {
		key.WriteString(strconv.Itoa(len(part)))
		key.WriteByte(':')
		key.WriteString(part)
	}
	return key.String()
}

// Metadata retains unknown semantic facts while excluding validated annotations.
// Coverage removes invocation positions only for Calls; value-flow bindings stay exact.
func Metadata(meta map[string]any, callCoverage bool) (string, error) {
	if len(meta) == 0 {
		return "", nil
	}
	var semantic map[string]any
	for key, value := range meta {
		if annotationField(key) {
			if !annotation(key, value) {
				return "", fmt.Errorf(metadataFieldFormat, ErrInvalidMetadata, key)
			}
			continue
		}
		if callCoverage && invocationPosition(key, value) {
			continue
		}
		if semantic == nil {
			semantic = make(map[string]any, len(meta))
		}
		semantic[key] = value
	}
	if len(semantic) == 0 {
		return "", nil
	}
	encoded, err := json.Marshal(semantic)
	if err != nil {
		return "", fmt.Errorf(metadataErrorFormat, ErrInvalidMetadata, err)
	}
	if !needsWireNormalization(semantic, 0) {
		return string(encoded), nil
	}
	// Struct-valued metadata and its SQLite-decoded map must share one encoding.
	var value any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return "", fmt.Errorf(metadataErrorFormat, ErrInvalidMetadata, err)
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf(metadataErrorFormat, ErrInvalidMetadata, err)
	}
	return string(canonical), nil
}

// needsWireNormalization detects typed objects whose JSON field order can change after persistence.
// Marshal already validated the input, and the depth bound only selects the safe canonical fallback.
func needsWireNormalization(value any, depth int) bool {
	if depth >= metadataScanDepth {
		return true
	}
	if _, custom := value.(json.Marshaler); custom {
		return true
	}
	switch values := value.(type) {
	case map[string]any:
		for _, item := range values {
			if needsWireNormalization(item, depth+1) {
				return true
			}
		}
		return false
	case []any:
		for _, item := range values {
			if needsWireNormalization(item, depth+1) {
				return true
			}
		}
		return false
	case nil:
		return false
	}
	typeOf := reflect.TypeOf(value)
	switch typeOf.Kind() {
	case reflect.Struct, reflect.Map, reflect.Pointer, reflect.Interface:
		return true
	case reflect.Array, reflect.Slice:
		element := typeOf.Elem().Kind()
		return element == reflect.Struct || element == reflect.Map || element == reflect.Pointer ||
			element == reflect.Interface || element == reflect.Array || element == reflect.Slice
	}
	return false
}

// Edge returns a complete query identity, or call coverage when explicitly requested.
func Edge(edge *basetypes.Edge, coverage bool) (string, error) {
	if edge == nil {
		return "", nil
	}
	callCoverage := coverage && edge.Kind == basetypes.EdgeCalls
	meta, err := Metadata(edge.Meta, callCoverage)
	if err != nil {
		return "", err
	}
	file, line, column := edge.SourceFile, edge.Line, edge.SourceCol
	if callCoverage {
		file, line, column = "", 0, 0
	}
	arity := ""
	if edge.ArgCount != nil {
		arity = edge.ArgCount.String()
	}
	return Sequence(edge.From, edge.To, string(edge.Kind), file, strconv.Itoa(line), strconv.Itoa(column),
		strconv.Itoa(int(edge.TargetModuleClass)), strconv.Itoa(int(edge.ResolutionState)),
		strconv.Itoa(int(edge.TargetRelation)), strconv.Itoa(int(edge.ResolutionEvidence)),
		strconv.Itoa(int(edge.CallBoundaryKind)), edge.Alias, strconv.FormatBool(edge.CrossRepo), arity, edge.Origin, meta), nil
}

// invocationPosition identifies parser-owned invocation occurrence fields.
func invocationPosition(key string, value any) bool {
	switch key {
	case basetypes.MetaCallSourceSpan:
		_, ok := basetypes.CallSourceSpanFromMeta(map[string]any{basetypes.MetaCallSourceSpan: value})
		return ok
	case basetypes.MetaCallSiteID, basetypes.MetaOccurrenceID:
		_, ok := value.(string)
		return ok
	case basetypes.MetaOccurrenceOrdinal:
		switch value.(type) {
		case int, int32, int64, uint, uint32, uint64:
			return true
		}
		if number, ok := value.(float64); ok {
			return number >= 0 && number == float64(int64(number))
		}
	}
	return false
}
