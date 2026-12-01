package indexer

import (
	"crypto/sha256"
	"encoding"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/pprof"
	"sort"
	"strconv"
	"time"
)

type replayMeasurementSpec struct {
	Output, Stage string
	Iteration     int
	Profile       bool
}

type replayMeasurement struct {
	Stage                                  string
	Iteration                              int
	Instrumented                           bool
	ElapsedNS                              int64
	AllocatedBytes, Allocations            uint64
	NaturalGC                              uint32
	HeapBefore, HeapAfter, RetainedAfterGC uint64
	BoundaryGCOutsideTimer                 bool
}

// replayMeasure isolates the action from setup, validation and explicit boundary collections.
func replayMeasure(spec replayMeasurementSpec, action func() error) (record replayMeasurement, err error) {
	runtime.GC()
	runtime.GC()
	var profile *os.File
	if spec.Profile {
		base := filepath.Join(spec.Output, fmt.Sprintf("%s-%d", spec.Stage, spec.Iteration))
		if err = replayWriteHeap(base + ".before.heap.pprof"); err != nil {
			return record, err
		}
		profile, err = os.OpenFile(base+".cpu.pprof", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return record, err
		}
		if err = pprof.StartCPUProfile(profile); err != nil {
			return record, errors.Join(err, profile.Close())
		}
	}
	var before, after, retained runtime.MemStats
	runtime.ReadMemStats(&before)
	started := time.Now()
	err = action()
	elapsed := time.Since(started)
	runtime.ReadMemStats(&after)
	if profile != nil {
		pprof.StopCPUProfile()
		err = errors.Join(err, profile.Close())
	}
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&retained)
	if spec.Profile {
		err = errors.Join(err, replayWriteHeap(filepath.Join(spec.Output, fmt.Sprintf("%s-%d.after.heap.pprof", spec.Stage, spec.Iteration))))
	}
	return replayMeasurement{Stage: spec.Stage, Iteration: spec.Iteration, Instrumented: spec.Profile,
		ElapsedNS: elapsed.Nanoseconds(), AllocatedBytes: after.TotalAlloc - before.TotalAlloc,
		Allocations: after.Mallocs - before.Mallocs, NaturalGC: after.NumGC - before.NumGC,
		HeapBefore: before.HeapAlloc, HeapAfter: after.HeapAlloc, RetainedAfterGC: retained.HeapAlloc,
		BoundaryGCOutsideTimer: true}, err
}

// replayWriteHeap writes an exclusive diagnostic allocation/retention sample.
func replayWriteHeap(path string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	return errors.Join(pprof.WriteHeapProfile(file), file.Close())
}

// replayWriteJSON persists evidence exclusively so earlier trials cannot be overwritten.
func replayWriteJSON(path string, value any) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return errors.Join(encoder.Encode(value), file.Close())
}

// replayValueHash preserves raw string bytes, dynamic scalar types and ordered arrays.
func replayValueHash(value any) (string, error) {
	h := sha256.New()
	if err := replayHashValue(h, reflect.ValueOf(value), 0); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// replayHashToken length-prefixes exact bytes so neither delimiters nor invalid UTF-8 can alias.
func replayHashToken(h hash.Hash, value string) error {
	_, err := io.WriteString(h, strconv.Itoa(len(value))+":"+value)
	return err
}

// replayHashValue hashes exported graph facts without JSON coercion or pointer-address identity.
func replayHashValue(h hash.Hash, value reflect.Value, depth int) error {
	if depth > 128 {
		return fmt.Errorf("replay fact exceeds maximum nesting depth")
	}
	if !value.IsValid() {
		return replayHashToken(h, "invalid")
	}
	if err := replayHashToken(h, value.Type().String()); err != nil {
		return err
	}
	switch value.Kind() {
	case reflect.Interface, reflect.Pointer:
		if value.IsNil() {
			return replayHashToken(h, "nil")
		}
		return replayHashValue(h, value.Elem(), depth+1)
	case reflect.String:
		return replayHashToken(h, value.String())
	case reflect.Bool:
		return replayHashToken(h, strconv.FormatBool(value.Bool()))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return replayHashToken(h, strconv.FormatInt(value.Int(), 10))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return replayHashToken(h, strconv.FormatUint(value.Uint(), 10))
	case reflect.Float32, reflect.Float64:
		return replayHashToken(h, strconv.FormatUint(math.Float64bits(value.Float()), 16))
	case reflect.Map:
		if value.IsNil() {
			return replayHashToken(h, "nil")
		}
		if value.Type().Key().Kind() != reflect.String {
			return fmt.Errorf("unsupported replay map key %s", value.Type())
		}
		keys := value.MapKeys()
		sort.Slice(keys, func(i, j int) bool { return keys[i].String() < keys[j].String() })
		if err := replayHashToken(h, strconv.Itoa(len(keys))); err != nil {
			return err
		}
		for _, key := range keys {
			if err := replayHashValue(h, key, depth+1); err != nil {
				return err
			}
			if err := replayHashValue(h, value.MapIndex(key), depth+1); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		if value.Kind() == reflect.Slice && value.IsNil() {
			return replayHashToken(h, "nil")
		}
		if err := replayHashToken(h, strconv.Itoa(value.Len())); err != nil {
			return err
		}
		for i := 0; i < value.Len(); i++ {
			if err := replayHashValue(h, value.Index(i), depth+1); err != nil {
				return err
			}
		}
	case reflect.Struct:
		exported := 0
		for i := 0; i < value.NumField(); i++ {
			if value.Type().Field(i).PkgPath != "" {
				continue
			}
			exported++
			if err := replayHashToken(h, value.Type().Field(i).Name); err != nil {
				return err
			}
			if err := replayHashValue(h, value.Field(i), depth+1); err != nil {
				return err
			}
		}
		if value.NumField() > 0 && exported == 0 {
			return replayHashOpaque(h, value)
		}
	default:
		return fmt.Errorf("unsupported replay fact type %s", value.Type())
	}
	return nil
}

// replayHashOpaque uses declared codecs only for types without exported graph facts.
func replayHashOpaque(h hash.Hash, value reflect.Value) error {
	if value.CanAddr() {
		value = value.Addr()
	}
	if value.CanInterface() {
		if marshaler, ok := value.Interface().(json.Marshaler); ok {
			encoded, err := marshaler.MarshalJSON()
			if err != nil {
				return err
			}
			return replayHashToken(h, string(encoded))
		}
		if marshaler, ok := value.Interface().(encoding.TextMarshaler); ok {
			encoded, err := marshaler.MarshalText()
			if err != nil {
				return err
			}
			return replayHashToken(h, string(encoded))
		}
	}
	return fmt.Errorf("opaque replay struct %s", value.Type())
}
