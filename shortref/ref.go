// Package shortref encodes typed references within a caller-supplied namespace.
package shortref

import (
	"errors"
	"strconv"
	"strings"
)

// Kind identifies the object represented by a reference.
type Kind byte

const (
	Node     Kind = 'N'
	Path     Kind = 'P'
	Endpoint Kind = 'U'
	Evidence Kind = 'E'
	Block    Kind = 'B'
)

// ErrInvalid denotes a noncanonical reference or an invalid kind or ordinal.
var ErrInvalid = errors.New("invalid short reference")

// valid reports whether the kind has a defined prefix.
func (k Kind) valid() bool {
	switch k {
	case Node, Path, Endpoint, Evidence, Block:
		return true
	}
	return false
}

// Encode returns the canonical uppercase reference for a positive ordinal.
func Encode(kind Kind, ordinal int64) (string, error) {
	if !kind.valid() || ordinal <= 0 {
		return "", ErrInvalid
	}
	return string(kind) + strings.ToUpper(strconv.FormatInt(ordinal, 36)), nil
}

// Decode returns the ordinal if ref has the expected kind and canonical format.
func Decode(ref string, expected Kind) (int64, error) {
	if len(ref) < 2 || len(ref) > 14 || Kind(ref[0]) != expected {
		return 0, ErrInvalid
	}
	ordinal, err := strconv.ParseInt(ref[1:], 36, 64)
	if err != nil {
		return 0, ErrInvalid
	}
	canonical, err := Encode(expected, ordinal)
	if err != nil || canonical != ref {
		return 0, ErrInvalid
	}
	return ordinal, nil
}
