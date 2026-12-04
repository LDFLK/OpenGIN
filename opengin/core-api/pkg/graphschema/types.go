// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

// Package graphschema defines the user-supplied schema that describes the shape of the
// entity graph: which kinds (Major/Minor) exist and which relationships may connect them.
//
// The same types are used for the JSON document users submit and for the form
// stored in MongoDB, so there is no conversion step between the two.
package graphschema

import (
	"fmt"
	"strings"
)

// KindSeparator separates the Major and Minor parts of a kind reference, e.g. "Region/country".
const KindSeparator = "/"

// AnyMinor is the wildcard Minor kind. In KindDef.Minors it allows any minor kind under the
// Major, and in a kind reference ("Organization/*") it matches every minor kind of that Major.
const AnyMinor = "*"

// MinorSegmentSeparator separates the levels of a Minor kind, e.g.
// "country-level-2+lk-electoral-district". Filtering entities by a Minor kind also matches
// its subtypes, the values that continue after a "+".
const MinorSegmentSeparator = "+"

// Schema is the complete graph schema for a deployment.
type Schema struct {
	Description      string            `json:"description,omitempty" bson:"description,omitempty"`
	KindDefs         []KindDef         `json:"kindDefs" bson:"kindDefs"`
	RelationshipDefs []RelationshipDef `json:"relationshipDefs" bson:"relationshipDefs"`
}

// KindDef declares a Major kind and the Minor kinds allowed under it.
type KindDef struct {
	Major  string   `json:"major" bson:"major"`
	Minors []string `json:"minors" bson:"minors"`
}

// RelationshipDef declares a relationship name and every (from, to) kind pair it may connect.
// A name is declared once; additional valid pairs are added to its Endpoints.
type RelationshipDef struct {
	Name      string     `json:"name" bson:"name"`
	Endpoints []Endpoint `json:"endpoints" bson:"endpoints"`
}

// Endpoint is one allowed (from, to) pair for a relationship. Both sides are kind references
// in "Major/Minor" form. From is the entity that holds the relationship and To is its
// relatedEntityId, matching the direction edges are created in Neo4j.
type Endpoint struct {
	From string `json:"from" bson:"from"`
	To   string `json:"to" bson:"to"`
}

// ParseKindRef splits a kind reference such as "Region/country-level-1+lk-province" into its
// Major and Minor parts. It splits on the first separator, so only the Major part is guaranteed
// to be free of "/". Both parts must be non-empty.
func ParseKindRef(ref string) (major string, minor string, err error) {
	major, minor, found := strings.Cut(ref, KindSeparator)
	if !found {
		return "", "", fmt.Errorf("invalid kind reference %q: expected Major%sMinor", ref, KindSeparator)
	}
	if major == "" {
		return "", "", fmt.Errorf("invalid kind reference %q: Major is empty", ref)
	}
	if minor == "" {
		return "", "", fmt.Errorf("invalid kind reference %q: Minor is empty", ref)
	}
	return major, minor, nil
}

// FormatKindRef joins a Major and Minor kind into a kind reference, e.g. "Region/country".
//
// It does not check its arguments. ParseKindRef returns the same Major and Minor only when
// both are non-empty and the Major contains no "/", since parsing splits on the first one:
// FormatKindRef("a/b", "c") is "a/b/c", which parses as ("a", "b/c"). Majors in a valid schema
// always meet this, because Validate requires them to be identifiers.
func FormatKindRef(major string, minor string) string {
	return major + KindSeparator + minor
}

// ValidateMinorKind rejects a Minor kind whose "+" segments are empty or only whitespace.
// A leading, trailing or doubled "+" leaves an empty segment ("+a", "a+", "a++b"), and a
// whitespace-only value or segment is just as blank. Such values are rejected so that a
// filter on a Minor kind prefix cannot be widened by a malformed value.
//
// An empty string is accepted: callers decide whether a Minor kind is required (a schema
// requires one, while an entity filter treats an empty Minor kind as "any").
func ValidateMinorKind(minor string) error {
	if minor == "" {
		return nil
	}
	for _, segment := range strings.Split(minor, MinorSegmentSeparator) {
		if strings.TrimSpace(segment) == "" {
			return fmt.Errorf("invalid minor kind %q: segments must be non-empty", minor)
		}
	}
	return nil
}

// AllowedPairs returns the (from, to) pairs declared for the relationship name, or nil if the
// schema does not declare it. The result is a copy, so callers cannot modify the schema
// through it.
func (s *Schema) AllowedPairs(name string) []Endpoint {
	if s == nil {
		return nil
	}
	for _, relationshipDef := range s.RelationshipDefs {
		if relationshipDef.Name == name {
			return append([]Endpoint(nil), relationshipDef.Endpoints...)
		}
	}
	return nil
}
