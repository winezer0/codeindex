package graph_sqlite

// Shape captures the full structure exposed by a contract request/response type, mounted on
// the type-graph node's Meta[basetypes.MetaShape] field. Downstream tools (frontend schema
// panel, contracts validation command, change-impact analysis) can diff fields directly from
// this struct without re-parsing source code.
//
// The reason for proactively serialising the structure instead of re-reading source at runtime:
// in cross-repo contract-diff scenarios, only one side may have been indexed, yet field-level
// diffing must still be supported.
type Shape struct {
	// Kind is the type-definition syntax category:
	// "struct" (Go), "interface"/"type" (TS), "class" (Python/Java/Kotlin), "message" (Protobuf).
	Kind   string       `json:"kind"`
	Fields []ShapeField `json:"fields"`
	// Notes are extractor diagnostic hints (not fatal errors); they annotate why the current
	// structure information may be incomplete.
	Notes []string `json:"notes,omitempty"`
}

// ShapeField is the full description of a single field within a struct/message.
type ShapeField struct {
	// Name is the original field name as declared in source, not the wire serialisation name;
	// Go does not lowercase the field, and the serialisation alias is stored in JSONTag, leaving
	// the display name decision to the consumer.
	Name string `json:"name"`
	// Type is a textual type expression supporting primitives, generics, and nested custom types;
	// e.g. "string", "int64", "[]User", "Optional[int]", "List<User>". May later be upgraded to
	// a symbol-ID reference.
	Type string `json:"type"`
	// JSONTag is the serialisation alias, mapping to each language's annotation:
	// Go struct json tag, Java Jackson @JsonProperty, Python Pydantic alias, Protobuf json_name;
	// empty when there is no alias.
	JSONTag string `json:"json_tag,omitempty"`
	// Required marks whether the field is mandatory on the wire; per-language rules:
	// Go: no omitempty tag AND field is not a pointer;
	// TS: field has no ? and is not unioned with null/undefined;
	// Python: no default value and type is not Optional / | None;
	// Java: no @Nullable and not Optional<T>;
	// Proto3: optional by default — this field simulates required semantics.
	Required bool `json:"required"`
	// Repeated marks whether the field is an array/slice/list repeated type.
	Repeated bool `json:"repeated,omitempty"`
	// Comment is the adjacent single-line doc comment; overly long comments are truncated to
	// control graph storage data volume.
	Comment string `json:"comment,omitempty"`
}
