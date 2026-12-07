// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

package graphschema

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseFullSchema(t *testing.T) {
	schema, err := Parse(readFixture(t, "lk_regions_government.json"))
	if !assert.NoError(t, err) {
		return
	}

	assert.Equal(t, "Sri Lanka regions and central government", schema.Description)

	// Every kind, in document order: 3 Majors declaring 13 kinds in total.
	assert.Equal(t, []KindDef{
		{
			Major: "Region",
			Minors: []string{
				"country",
				"country-level-1+lk-province",
				"country-level-2+lk-administrative-district",
				"country-level-3+lk-divisional-secretariat-division",
				"country-level-4+lk-grama-niladhari-division",
				"country-level-3+lk-local-government",
				"country-level-3+lk-medical-officer-of-health",
				"country-level-2+lk-electoral-district",
				"country-level-3+lk-electoral-polling-division",
			},
		},
		{Major: "Organization", Minors: []string{"Government", "Minister", "Department"}},
		{Major: "Person", Minors: []string{"Citizen"}},
	}, schema.KindDefs)

	// 12 relationship names covering 13 endpoint pairs. Only a few entries are checked in full:
	// they cover every field (name, from, to) and a name with several pairs, and the rest are
	// decoded the same way.
	assert.Len(t, schema.RelationshipDefs, 12)
	pairCount := 0
	for _, relationshipDef := range schema.RelationshipDefs {
		pairCount += len(relationshipDef.Endpoints)
	}
	assert.Equal(t, 13, pairCount)

	assert.Equal(t, RelationshipDef{
		Name: "AS_PROVINCE",
		Endpoints: []Endpoint{
			{From: "Region/country", To: "Region/country-level-1+lk-province"},
		},
	}, schema.RelationshipDefs[0])

	// one name, several pairs
	assert.Equal(t, RelationshipDef{
		Name: "LOCATED_IN",
		Endpoints: []Endpoint{
			{From: "Organization/Department", To: "Region/country-level-2+lk-administrative-district"},
			{From: "Organization/Government", To: "Region/country"},
		},
	}, schema.RelationshipDefs[11])
}

func TestParseRejectsUnknownFields(t *testing.T) {
	assertUnknownField := func(t *testing.T, src []byte, unknownField string) {
		t.Helper()
		schema, err := Parse(src)
		assert.Nil(t, schema)
		if assert.Error(t, err) {
			assert.Contains(t, err.Error(), `unknown field "`+unknownField+`"`)
		}
	}

	for fixture, unknownField := range parseErrorFixtures {
		t.Run(fixture, func(t *testing.T) {
			assertUnknownField(t, readFixture(t, filepath.Join("invalid", fixture)), unknownField)
		})
	}

	// A hierarchical loader document is not the graph schema format. Decoding stops at the
	// first unknown key, so only "major" is ever reported; the keys after it are not checked.
	t.Run("hierarchical loader document", func(t *testing.T) {
		assertUnknownField(t, []byte(`{"major": "Region", "minor": "country", "file": "country.csv", "children": []}`), "major")
	})
}

func TestParseMissingFieldsAreLeftEmpty(t *testing.T) {
	schema, err := Parse(readFixture(t, "invalid/missing_major.json"))
	if !assert.NoError(t, err) {
		return
	}
	assert.Equal(t, "", schema.KindDefs[1].Major)
	assert.Equal(t, []string{"Department"}, schema.KindDefs[1].Minors)
}

func TestParseMalformedInput(t *testing.T) {
	tests := map[string]struct {
		input         string
		errorContains string
	}{
		"empty input": {
			input:         "",
			errorContains: "document is empty",
		},
		"null document": {
			input:         "null",
			errorContains: "document must be a JSON object, not null",
		},
		"null document with whitespace": {
			input:         " null \n",
			errorContains: "document must be a JSON object, not null",
		},
		"whitespace only": {
			input:         "  \n\t ",
			errorContains: "document is empty",
		},
		"truncated JSON": {
			input:         `{"kindDefs": [`,
			errorContains: "invalid graph schema",
		},
		"top-level array": {
			input:         `[{"major": "Region"}]`,
			errorContains: "cannot unmarshal array",
		},
		"wrong field type": {
			input:         `{"kindDefs": [{"major": "Region", "minors": "country"}]}`,
			errorContains: "cannot unmarshal string",
		},
		"second JSON object": {
			input:         `{"kindDefs": []} {"kindDefs": []}`,
			errorContains: "unexpected data after the JSON object",
		},
		"trailing garbage": {
			input:         `{"kindDefs": []} x`,
			errorContains: "unexpected data after the JSON object",
		},
		"top-level string": {
			input:         `"text"`,
			errorContains: "cannot unmarshal string",
		},
		"top-level number": {
			input:         `42`,
			errorContains: "cannot unmarshal number",
		},
		"top-level boolean": {
			input:         `true`,
			errorContains: "cannot unmarshal bool",
		},
		"wrong top-level field type": {
			input:         `{"kindDefs": {}}`,
			errorContains: "cannot unmarshal object",
		},
		"UTF-8 byte order mark": {
			input:         "\xef\xbb\xbf{\"kindDefs\": []}",
			errorContains: "invalid character",
		},
		"trailing comma": {
			input:         `{"kindDefs": [],}`,
			errorContains: "invalid character '}'",
		},
		"comment": {
			input:         "{\"kindDefs\": [] // comment\n}",
			errorContains: "invalid character '/'",
		},
		"second JSON object without whitespace": {
			input:         `{"kindDefs": []}{"kindDefs": []}`,
			errorContains: "unexpected data after the JSON object",
		},
		"trailing null": {
			input:         `{"kindDefs": []} null`,
			errorContains: "unexpected data after the JSON object",
		},
		"stray closing bracket": {
			input:         `{"kindDefs": []}]`,
			errorContains: "unexpected data after the JSON object",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			schema, err := Parse([]byte(tc.input))
			assert.Nil(t, schema)
			if assert.Error(t, err) {
				assert.Contains(t, err.Error(), tc.errorContains)
			}
		})
	}
}

func TestParseAllowsTrailingWhitespace(t *testing.T) {
	_, err := Parse([]byte("{\"kindDefs\": [], \"relationshipDefs\": []}\n\n  "))
	assert.NoError(t, err)
}
