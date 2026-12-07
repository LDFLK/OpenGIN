// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

package graphschema

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseKindRef(t *testing.T) {
	tests := map[string]struct {
		input          string
		expectedMajor  string
		expectedMinor  string
		expectError    bool
		expectErrorMsg string
	}{
		"simple kind": {
			input:         "Organization/Department",
			expectedMajor: "Organization",
			expectedMinor: "Department",
		},
		"minor with plus and dashes": {
			input:         "Region/country-level-1+lk-province",
			expectedMajor: "Region",
			expectedMinor: "country-level-1+lk-province",
		},
		"wildcard minor": {
			input:         "Person/*",
			expectedMajor: "Person",
			expectedMinor: AnyMinor,
		},
		"splits on first separator only": {
			input:         "Region/a/b",
			expectedMajor: "Region",
			expectedMinor: "a/b",
		},
		// ParseKindRef only splits; a "/" left in the Minor is rejected by Validate, not here.
		"trailing separator": {
			input:         "Region/a/",
			expectedMajor: "Region",
			expectedMinor: "a/",
		},
		// ParseKindRef does not check that the Major is a valid or declared name; Validate does.
		"wildcard major": {
			input:         "*/Department",
			expectedMajor: "*",
			expectedMinor: "Department",
		},
		"separator only": {
			input:          "/",
			expectError:    true,
			expectErrorMsg: "Major is empty",
		},
		"missing separator": {
			input:          "Region",
			expectError:    true,
			expectErrorMsg: "expected Major/Minor",
		},
		"empty major": {
			input:          "/country",
			expectError:    true,
			expectErrorMsg: "Major is empty",
		},
		"empty minor": {
			input:          "Region/",
			expectError:    true,
			expectErrorMsg: "Minor is empty",
		},
		"empty string": {
			input:          "",
			expectError:    true,
			expectErrorMsg: "expected Major/Minor",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			major, minor, err := ParseKindRef(tc.input)
			if tc.expectError {
				assert.ErrorContains(t, err, tc.expectErrorMsg)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.expectedMajor, major)
			assert.Equal(t, tc.expectedMinor, minor)
		})
	}
}

func TestFormatKindRef(t *testing.T) {
	assert.Equal(t, "Region/country", FormatKindRef("Region", "country"))
	assert.Equal(t, "Person/*", FormatKindRef("Person", AnyMinor))
	assert.Equal(t, "  Person  /  *  ", FormatKindRef("  Person  ", "  *  "))
}

func TestKindRefRoundTrip(t *testing.T) {
	refs := []string{
		"Region/country",
		"Region/country-level-3+lk-divisional-secretariat-division",
		"Organization/Minister",
	}
	for _, ref := range refs {
		major, minor, err := ParseKindRef(ref)
		assert.NoError(t, err)
		assert.Equal(t, ref, FormatKindRef(major, minor))
	}
}

func TestKindRefRoundTripFromParts(t *testing.T) {
	tests := map[string]struct {
		major string
		minor string
	}{
		"simple kind":        {major: "Region", minor: "country"},
		"minor with subtype": {major: "Region", minor: "country-level-1+lk-province"},
		"wildcard minor":     {major: "Person", minor: AnyMinor},
		// Parsing splits on the first "/", so a "/" in the Minor survives the round trip.
		"minor with slash": {major: "Region", minor: "a/b"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			major, minor, err := ParseKindRef(FormatKindRef(tc.major, tc.minor))
			assert.NoError(t, err)
			assert.Equal(t, tc.major, major)
			assert.Equal(t, tc.minor, minor)
		})
	}
}

// A Major containing "/" does not survive the round trip. Valid schemas never have one, since
// Validate requires Majors to be identifiers; this pins the documented limitation.
func TestKindRefRoundTripMajorWithSlash(t *testing.T) {
	ref := FormatKindRef("a/b", "c")
	assert.Equal(t, "a/b/c", ref)

	major, minor, err := ParseKindRef(ref)
	assert.NoError(t, err)
	assert.Equal(t, "a", major)
	assert.Equal(t, "b/c", minor)
}

// allowedPairsSchema is a small schema for the AllowedPairs tests, built in Go so the tests do
// not depend on a fixture file and their expected pairs sit next to the data.
func allowedPairsSchema() *Schema {
	return &Schema{
		KindDefs: []KindDef{
			{Major: "Region", Minors: []string{"country", "province"}},
			{Major: "Organization", Minors: []string{"Government", "Department"}},
		},
		RelationshipDefs: []RelationshipDef{
			{Name: "AS_PROVINCE", Endpoints: []Endpoint{{From: "Region/country", To: "Region/province"}}},
			{Name: "LOCATED_IN", Endpoints: []Endpoint{
				{From: "Organization/Department", To: "Region/province"},
				{From: "Organization/Government", To: "Region/country"},
			}},
		},
	}
}

func TestAllowedPairs(t *testing.T) {
	schema := allowedPairsSchema()

	tests := map[string]struct {
		name     string
		expected []Endpoint
	}{
		"single pair": {
			name: "AS_PROVINCE",
			expected: []Endpoint{
				{From: "Region/country", To: "Region/province"},
			},
		},
		"several pairs for one name": {
			name: "LOCATED_IN",
			expected: []Endpoint{
				{From: "Organization/Department", To: "Region/province"},
				{From: "Organization/Government", To: "Region/country"},
			},
		},
		"undeclared name": {
			name:     "NOT_DECLARED",
			expected: nil,
		},
		"names are case-sensitive": {
			name:     "located_in",
			expected: nil,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.expected, schema.AllowedPairs(tc.name))
		})
	}
}

func TestAllowedPairsReturnsCopy(t *testing.T) {
	schema := allowedPairsSchema()

	pairs := schema.AllowedPairs("LOCATED_IN")
	pairs[0] = Endpoint{From: "changed", To: "changed"}

	assert.Equal(t, "Organization/Department", schema.AllowedPairs("LOCATED_IN")[0].From)
}

func TestAllowedPairsNilSchema(t *testing.T) {
	var schema *Schema
	assert.Nil(t, schema.AllowedPairs("AS_PROVINCE"))
}

func TestValidateMinorKind(t *testing.T) {
	tests := map[string]struct {
		minor       string
		expectError bool
	}{
		"empty is accepted":           {minor: "", expectError: false},
		"single segment":              {minor: "country-level-2", expectError: false},
		"two segments":                {minor: "country-level-2+lk-electoral-district", expectError: false},
		"three segments":              {minor: "country-level-2+lk-electoral-district+ward", expectError: false},
		"hyphens are not separators":  {minor: "country-level-2-lk", expectError: false},
		"wildcard":                    {minor: AnyMinor, expectError: false},
		"only separator":              {minor: "+", expectError: true},
		"leading separator":           {minor: "+country-level-2", expectError: true},
		"trailing separator":          {minor: "country-level-2+", expectError: true},
		"doubled separator":           {minor: "country-level-2++lk-electoral-district", expectError: true},
		"only separators":             {minor: "++", expectError: true},
		"only spaces":                 {minor: "   ", expectError: true},
		"only a tab":                  {minor: "\t", expectError: true},
		"whitespace trailing segment": {minor: "country-level-2+ ", expectError: true},
		"whitespace middle segment":   {minor: "country-level-2+  +ward", expectError: true},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := ValidateMinorKind(tc.minor)
			if tc.expectError {
				assert.ErrorContains(t, err, "segments must be non-empty")
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
