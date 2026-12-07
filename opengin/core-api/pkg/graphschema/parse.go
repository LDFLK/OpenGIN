// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

package graphschema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Parse decodes a graph schema document from JSON.
//
// Decoding is strict: unknown fields are rejected (so typos and unsupported keys such as
// "category" or loader fields like "file" are reported rather than silently dropped), and
// anything after the top-level JSON object is an error. The document must be a JSON object;
// a top-level null is rejected. Parse only checks that the document is well-formed; use
// Validate to check the schema rules.
func Parse(src []byte) (*Schema, error) {
	return decodeStrict[Schema](src, "graph schema")
}

// ParsePatch decodes a graph schema patch from JSON, with the same strictness as Parse: unknown
// fields at any depth (e.g. "remvoe" or "add.kindDef"), a top-level null, an empty document and
// anything after the JSON object are errors. A misspelled key is rejected rather than decoded
// into a patch that silently does nothing. ParsePatch only checks that the patch is well-formed;
// Apply checks it against a schema.
func ParsePatch(src []byte) (*Patch, error) {
	return decodeStrict[Patch](src, "graph schema patch")
}

// decodeStrict decodes src as exactly one JSON object into a new T. Unknown fields, a top-level
// null, an empty document and any data after the object are errors. documentName says what kind
// of document src is and starts every error message, e.g. "invalid graph schema: document is
// empty".
func decodeStrict[T any](src []byte, documentName string) (*T, error) {
	decoder := json.NewDecoder(bytes.NewReader(src))
	decoder.DisallowUnknownFields()

	// Decoding into a pointer leaves it nil for a JSON null, so null can be told apart from an
	// object.
	var value *T
	if err := decoder.Decode(&value); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("invalid %s: document is empty", documentName)
		}
		return nil, fmt.Errorf("invalid %s: %w", documentName, err)
	}
	if value == nil {
		return nil, fmt.Errorf("invalid %s: document must be a JSON object, not null", documentName)
	}

	// Only whitespace may follow the object.
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("invalid %s: unexpected data after the JSON object", documentName)
	}

	return value, nil
}
