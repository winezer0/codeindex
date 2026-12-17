package indexer

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"

	"github.com/winezer0/parser/basetypes"
)

// replayWireValue preserves native types, raw strings and nil versus empty containers.
type replayWireValue struct {
	Type              string
	FrozenDiagnostics bool
	Nil               bool
	Atom              string
	Keys              []string
	Children          []replayWireValue
}

// replayWireTypes builds a closed native-type registry without global gob registration.
func replayWireTypes() map[string]reflect.Type {
	types := make(map[string]reflect.Type)
	frozen, err := replayFreezeDiagnostics([]basetypes.StageDiagnostic{{Code: basetypes.GapValueDefinitionMissing}})
	if err != nil {
		panic(err)
	}
	types[frozen.Type().String()] = frozen.Type()
	for _, value := range []any{basetypes.Node{}, basetypes.Edge{}, basetypes.DataflowFact{}, basetypes.CandidateEvidence{}, []basetypes.TypeSlotFact{}, []basetypes.StageDiagnostic{}, []basetypes.RouteParticipant{}, map[string]any{}, map[string]string{}, []any{}, []string{}, []map[string]any{}, []basetypes.CandidateEvidence{}, json.RawMessage{}, json.Number(""), bool(false), string(""), int(0), int8(0), int16(0), int32(0), int64(0), uint(0), uint8(0), uint16(0), uint32(0), uint64(0), float32(0), float64(0)} {
		replayRegisterType(types, reflect.TypeOf(value))
	}
	return types
}

// replayRegisterType includes all declared exported fields and pointer forms of native records.
func replayRegisterType(types map[string]reflect.Type, t reflect.Type) {
	if _, ok := types[t.String()]; ok {
		return
	}
	types[t.String()] = t
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array:
		replayRegisterType(types, t.Elem())
	case reflect.Map:
		replayRegisterType(types, t.Key())
		replayRegisterType(types, t.Elem())
	case reflect.Struct:
		replayRegisterType(types, reflect.PointerTo(t))
		for i := 0; i < t.NumField(); i++ {
			if t.Field(i).IsExported() {
				replayRegisterType(types, t.Field(i).Type)
			}
		}
	}
}

// replayEncodeValue encodes every exported field without invoking lossy JSON codecs.
func replayEncodeValue(v reflect.Value, depth int) (replayWireValue, error) {
	if depth > 128 {
		return replayWireValue{}, fmt.Errorf("fixture exceeds maximum depth")
	}
	w := replayWireValue{}
	if !v.IsValid() {
		w.Nil = true
		return w, nil
	}
	w.Type = v.Type().String()
	if v.Kind() == reflect.Pointer && v.CanInterface() && basetypes.IsFrozenValueFlowDiagnostics(v.Interface()) {
		items, err := basetypes.ValueFlowDiagnostics(&basetypes.Node{Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: v.Interface()}})
		if err != nil {
			return w, err
		}
		child, err := replayEncodeValue(reflect.ValueOf(items), depth+1)
		w.FrozenDiagnostics, w.Children = true, []replayWireValue{child}
		return w, err
	}
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		w.Nil = v.IsNil()
		if !w.Nil {
			child, err := replayEncodeValue(v.Elem(), depth+1)
			if err != nil {
				return w, err
			}
			w.Children = []replayWireValue{child}
		}
	case reflect.Map:
		w.Nil = v.IsNil()
		keys := v.MapKeys()
		if v.Type().Key().Kind() != reflect.String {
			return w, fmt.Errorf("unsupported fixture map %s", v.Type())
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i].String() < keys[j].String() })
		for _, key := range keys {
			child, err := replayEncodeValue(v.MapIndex(key), depth+1)
			if err != nil {
				return w, err
			}
			w.Keys = append(w.Keys, key.String())
			w.Children = append(w.Children, child)
		}
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice {
			w.Nil = v.IsNil()
		}
		for i := 0; i < v.Len(); i++ {
			child, err := replayEncodeValue(v.Index(i), depth+1)
			if err != nil {
				return w, err
			}
			w.Children = append(w.Children, child)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if !v.Type().Field(i).IsExported() {
				return w, fmt.Errorf("unsupported private fixture field %s.%s", v.Type(), v.Type().Field(i).Name)
			}
			child, err := replayEncodeValue(v.Field(i), depth+1)
			if err != nil {
				return w, err
			}
			w.Keys = append(w.Keys, v.Type().Field(i).Name)
			w.Children = append(w.Children, child)
		}
	case reflect.String:
		w.Atom = v.String()
	case reflect.Bool:
		w.Atom = strconv.FormatBool(v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		w.Atom = strconv.FormatInt(v.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		w.Atom = strconv.FormatUint(v.Uint(), 10)
	case reflect.Float32:
		w.Atom = strconv.FormatUint(uint64(math.Float32bits(float32(v.Float()))), 16)
	case reflect.Float64:
		w.Atom = strconv.FormatUint(math.Float64bits(v.Float()), 16)
	default:
		return w, fmt.Errorf("unsupported fixture type %s", v.Type())
	}
	return w, nil
}

// replayDecodeValue restores an exact declared type and rejects unknown dynamic types or schemas.
func replayDecodeValue(w replayWireValue, t reflect.Type, types map[string]reflect.Type, depth int) (reflect.Value, error) {
	v := reflect.New(t).Elem()
	if depth > 128 {
		return v, fmt.Errorf("fixture exceeds maximum depth")
	}
	if w.Type != t.String() {
		return v, fmt.Errorf("fixture type mismatch: %q versus %s", w.Type, t)
	}
	if w.FrozenDiagnostics {
		if w.Nil || len(w.Children) != 1 {
			return v, fmt.Errorf("invalid frozen diagnostic fixture")
		}
		items, err := replayDecodeValue(w.Children[0], reflect.TypeOf([]basetypes.StageDiagnostic{}), types, depth+1)
		if err != nil {
			return v, err
		}
		frozen, err := replayFreezeDiagnostics(items.Interface().([]basetypes.StageDiagnostic))
		if err != nil {
			return v, err
		}
		if frozen.Type() != t {
			return v, fmt.Errorf("frozen diagnostic fixture type mismatch")
		}
		return frozen, nil
	}
	if w.Nil {
		switch t.Kind() {
		case reflect.Interface, reflect.Pointer, reflect.Slice, reflect.Map:
			return v, nil
		}
		return v, fmt.Errorf("invalid nil fixture scalar %s", t)
	}
	switch t.Kind() {
	case reflect.Interface, reflect.Pointer:
		if len(w.Children) != 1 {
			return v, fmt.Errorf("invalid fixture indirection")
		}
		var childType reflect.Type
		if t.Kind() == reflect.Pointer {
			childType = t.Elem()
		}
		if t.Kind() == reflect.Interface {
			childType = types[w.Children[0].Type]
			if childType == nil {
				return v, fmt.Errorf("unknown fixture dynamic type %q", w.Children[0].Type)
			}
		}
		child, err := replayDecodeValue(w.Children[0], childType, types, depth+1)
		if err != nil {
			return v, err
		}
		if t.Kind() == reflect.Pointer {
			v.Set(reflect.New(t.Elem()))
			v.Elem().Set(child)
		} else {
			if !child.Type().AssignableTo(t) {
				return v, fmt.Errorf("fixture interface mismatch")
			}
			v.Set(child)
		}
	case reflect.Map:
		if len(w.Keys) != len(w.Children) || t.Key().Kind() != reflect.String {
			return v, fmt.Errorf("invalid fixture map")
		}
		v.Set(reflect.MakeMapWithSize(t, len(w.Keys)))
		for i, key := range w.Keys {
			k := reflect.New(t.Key()).Elem()
			k.SetString(key)
			if v.MapIndex(k).IsValid() {
				return v, fmt.Errorf("duplicate fixture map key")
			}
			child, err := replayDecodeValue(w.Children[i], t.Elem(), types, depth+1)
			if err != nil {
				return v, err
			}
			v.SetMapIndex(k, child)
		}
	case reflect.Slice, reflect.Array:
		if t.Kind() == reflect.Slice {
			v.Set(reflect.MakeSlice(t, len(w.Children), len(w.Children)))
		} else if len(w.Children) != t.Len() {
			return v, fmt.Errorf("fixture array length mismatch")
		}
		for i, wire := range w.Children {
			child, err := replayDecodeValue(wire, t.Elem(), types, depth+1)
			if err != nil {
				return v, err
			}
			v.Index(i).Set(child)
		}
	case reflect.Struct:
		if len(w.Keys) != t.NumField() || len(w.Children) != t.NumField() {
			return v, fmt.Errorf("fixture struct layout mismatch: %s", t)
		}
		for i, key := range w.Keys {
			if !t.Field(i).IsExported() || key != t.Field(i).Name {
				return v, fmt.Errorf("fixture field mismatch: %s.%s", t, key)
			}
			child, err := replayDecodeValue(w.Children[i], t.Field(i).Type, types, depth+1)
			if err != nil {
				return v, err
			}
			v.Field(i).Set(child)
		}
	default:
		if err := replayDecodeAtom(v, w.Atom); err != nil {
			return v, err
		}
	}
	return v, nil
}

// replayFreezeDiagnostics restores sealed metadata through its owning package.
func replayFreezeDiagnostics(items []basetypes.StageDiagnostic) (reflect.Value, error) {
	node := &basetypes.Node{Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: items}}
	if err := basetypes.FreezeValueFlowDiagnostics([]*basetypes.Node{node}); err != nil {
		return reflect.Value{}, err
	}
	return reflect.ValueOf(node.Meta[basetypes.MetaValueFlowDiagnostics]), nil
}

// replayDecodeAtom rejects overflow and preserves IEEE floating-point bit patterns.
func replayDecodeAtom(v reflect.Value, atom string) error {
	switch v.Kind() {
	case reflect.String:
		v.SetString(atom)
	case reflect.Bool:
		x, e := strconv.ParseBool(atom)
		if e != nil {
			return e
		}
		v.SetBool(x)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		x, e := strconv.ParseInt(atom, 10, v.Type().Bits())
		if e != nil {
			return e
		}
		v.SetInt(x)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		x, e := strconv.ParseUint(atom, 10, v.Type().Bits())
		if e != nil {
			return e
		}
		v.SetUint(x)
	case reflect.Float32:
		x, e := strconv.ParseUint(atom, 16, 32)
		if e != nil {
			return e
		}
		v.SetFloat(float64(math.Float32frombits(uint32(x))))
	case reflect.Float64:
		x, e := strconv.ParseUint(atom, 16, 64)
		if e != nil {
			return e
		}
		v.SetFloat(math.Float64frombits(x))
	default:
		return fmt.Errorf("unsupported fixture scalar %s", v.Type())
	}
	return nil
}
