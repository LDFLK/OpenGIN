// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

package graphschema

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"lk/datafoundation/core-api/pkg/reserved"
)

// identifierPattern restricts Major kinds and relationship names, which become Neo4j labels and
// relationship types and are concatenated into Cypher queries.
var identifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// maxIdentifierLength caps Major kinds and relationship names. Neo4j itself allows much longer
// names; the cap rejects names that are clearly mistakes before they become permanent labels
// and keeps the Cypher built from them small. identifierPattern allows only ASCII, so the
// byte length equals the character count.
const maxIdentifierLength = 64

// identifierRule describes identifierPattern in plain words for error messages. Keep the two
// in sync.
const identifierRule = "must start with a letter or underscore and contain only letters, digits and underscores"

// Violation describes one schema rule that a document breaks. Path locates the offending value
// in the document, e.g. "relationshipDefs[11].endpoints[0].to".
type Violation struct {
	Path    string
	Message string
}

// String formats the violation as "path: message".
func (v Violation) String() string {
	if v.Path == "" {
		return v.Message
	}
	return v.Path + ": " + v.Message
}

// Validate checks a parsed schema against the schema rules and returns every violation found,
// in document order. An empty result means the schema is valid.
func Validate(schema *Schema) []Violation {
	if schema == nil {
		return []Violation{{Path: "", Message: "schema is required"}}
	}

	var violations []Violation
	addViolation := func(path string, format string, args ...interface{}) {
		violations = append(violations, Violation{Path: path, Message: fmt.Sprintf(format, args...)})
	}

	declaredKinds := validateKindDefs(schema.KindDefs, addViolation)
	validateRelationshipDefs(schema.RelationshipDefs, declaredKinds, addViolation)

	return violations
}

type violationFunc func(path string, format string, args ...interface{})

// declaredKinds maps each declared Major kind to the set of its Minor kinds.
type declaredKinds map[string]map[string]bool

// validateKindDefs checks kindDefs and returns the kinds they declare. Every Major that has a
// name is registered, even one that breaks a rule, and duplicate Majors have their Minor kinds
// merged, so that a single mistake is not reported again by every endpoint that uses the kind.
func validateKindDefs(kindDefs []KindDef, addViolation violationFunc) declaredKinds {
	declared := declaredKinds{}
	firstDeclaration := map[string]int{}

	if len(kindDefs) == 0 {
		addViolation("kindDefs", "at least one kind definition is required")
	}

	for i, kindDef := range kindDefs {
		majorPath := fmt.Sprintf("kindDefs[%d].major", i)

		switch {
		case kindDef.Major == "":
			addViolation(majorPath, "major is required")
		case !identifierPattern.MatchString(kindDef.Major):
			addViolation(majorPath, "%q %s", kindDef.Major, identifierRule)
		case len(kindDef.Major) > maxIdentifierLength:
			addViolation(majorPath, "%q is %d characters long; the limit is %d", kindDef.Major, len(kindDef.Major), maxIdentifierLength)
		case slices.Contains(reserved.Majors(), kindDef.Major):
			addViolation(majorPath, "%q is reserved for system use", kindDef.Major)
		}

		if kindDef.Major != "" {
			if first, exists := firstDeclaration[kindDef.Major]; exists {
				addViolation(majorPath, "duplicate Major %q; add its minors to kindDefs[%d] instead", kindDef.Major, first)
			} else {
				firstDeclaration[kindDef.Major] = i
				declared[kindDef.Major] = map[string]bool{}
			}
		}

		if len(kindDef.Minors) == 0 {
			addViolation(fmt.Sprintf("kindDefs[%d].minors", i), "at least one minor kind is required")
		}

		seenMinors := map[string]bool{}
		for j, minor := range kindDef.Minors {
			minorPath := fmt.Sprintf("kindDefs[%d].minors[%d]", i, j)
			segmentErr := ValidateMinorKind(minor)

			switch {
			case minor == "":
				addViolation(minorPath, "minor kind must not be empty")
			case strings.Contains(minor, KindSeparator):
				addViolation(minorPath, "minor kind %q must not contain %q", minor, KindSeparator)
			case segmentErr != nil:
				addViolation(minorPath, "%v", segmentErr)
			case seenMinors[minor]:
				addViolation(minorPath, "duplicate minor kind %q", minor)
			}

			seenMinors[minor] = true
			if kindDef.Major != "" {
				declared[kindDef.Major][minor] = true
			}
		}
	}

	return declared
}

// validateRelationshipDefs checks relationshipDefs, resolving every endpoint against the
// declared kinds.
func validateRelationshipDefs(relationshipDefs []RelationshipDef, declared declaredKinds, addViolation violationFunc) {
	firstDeclaration := map[string]int{}

	for i, relationshipDef := range relationshipDefs {
		namePath := fmt.Sprintf("relationshipDefs[%d].name", i)

		switch {
		case relationshipDef.Name == "":
			addViolation(namePath, "name is required")
		case !identifierPattern.MatchString(relationshipDef.Name):
			addViolation(namePath, "%q %s", relationshipDef.Name, identifierRule)
		case len(relationshipDef.Name) > maxIdentifierLength:
			addViolation(namePath, "%q is %d characters long; the limit is %d",
				relationshipDef.Name, len(relationshipDef.Name), maxIdentifierLength)
		case slices.Contains(reserved.Relationships(), relationshipDef.Name):
			addViolation(namePath, "%q is reserved for system use", relationshipDef.Name)
		}

		if relationshipDef.Name != "" {
			if first, exists := firstDeclaration[relationshipDef.Name]; exists {
				addViolation(namePath, "duplicate relationship %q; add the pair to relationshipDefs[%d].endpoints instead",
					relationshipDef.Name, first)
			} else {
				firstDeclaration[relationshipDef.Name] = i
			}
		}

		if len(relationshipDef.Endpoints) == 0 {
			addViolation(fmt.Sprintf("relationshipDefs[%d].endpoints", i), "at least one endpoint pair is required")
		}

		seenPairs := map[Endpoint]int{}
		for j, endpoint := range relationshipDef.Endpoints {
			endpointPath := fmt.Sprintf("relationshipDefs[%d].endpoints[%d]", i, j)

			validateKindRef(endpointPath+".from", endpoint.From, declared, addViolation)
			validateKindRef(endpointPath+".to", endpoint.To, declared, addViolation)

			// Only exact repeats are duplicates. A pair that a wildcard pair already covers (e.g.
			// Person/Citizen -> X alongside Person/* -> X) is allowed on purpose: it does not change
			// what the schema allows, it can be intentional, and rejecting it would force patches
			// that widen a pair to a wildcard to remove every narrower pair at the same time.
			if first, exists := seenPairs[endpoint]; exists {
				addViolation(endpointPath, "duplicate pair %s -> %s; same as endpoints[%d]", endpoint.From, endpoint.To, first)
			} else {
				seenPairs[endpoint] = j
			}
		}
	}
}

// validateKindRef checks that ref is a "Major/Minor" reference to a declared kind. "Major/*"
// matches any minor of a declared Major, and a Major that lists "*" accepts any minor that
// could itself be declared (no "/", no empty "+" segments).
func validateKindRef(path string, ref string, declared declaredKinds, addViolation violationFunc) {
	if ref == "" {
		addViolation(path, "kind is required")
		return
	}

	major, minor, err := ParseKindRef(ref)
	if err != nil {
		addViolation(path, "%q is not in Major%sMinor form", ref, KindSeparator)
		return
	}

	minors, majorDeclared := declared[major]
	if !majorDeclared {
		addViolation(path, "unknown kind %s: Major %q is not declared", ref, major)
		return
	}

	// An explicitly declared minor is accepted even if it breaks a rule: kindDefs already reported
	// it, and reporting it again for every endpoint would only repeat the same mistake.
	if minors[minor] {
		return
	}
	// A "*" declaration accepts any minor, but never one that could not be declared.
	if strings.Contains(minor, KindSeparator) {
		addViolation(path, "minor kind %q must not contain %q", minor, KindSeparator)
		return
	}
	if minor != AnyMinor {
		if err := ValidateMinorKind(minor); err != nil {
			addViolation(path, "%v", err)
			return
		}
	}
	if minor == AnyMinor || minors[AnyMinor] {
		return
	}
	addViolation(path, "unknown kind %s", ref)
}
