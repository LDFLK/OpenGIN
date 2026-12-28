// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

package graphschema

import (
	"os"
	"path/filepath"
	"testing"
)

// Shared test helpers and fixture tables for the graphschema tests. Fixture files live in
// testdata; testdata/README.md describes what each one is for.

// regionsGovernmentFixture is the main valid fixture: a realistic schema (Sri Lanka regions and
// government structure) used by the Parse, Validate and Apply tests.
const regionsGovernmentFixture = "lk_regions_government.json"

// ptr returns a pointer to v, for optional fields such as Patch.Description.
func ptr[T any](v T) *T {
	return &v
}

// readFixture returns the raw contents of testdata/<name>.
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("failed to read fixture %s: %v", name, err)
	}
	return data
}

// parseFixture reads testdata/<name> and parses it, failing the test if it does not parse.
func parseFixture(t *testing.T, name string) *Schema {
	t.Helper()
	schema, err := Parse(readFixture(t, name))
	if err != nil {
		t.Fatalf("failed to parse fixture %s: %v", name, err)
	}
	return schema
}

// parseErrorFixtures lists every fixture in testdata/invalid that Parse rejects (so it never
// reaches Validate), with the unknown field it must report. TestParseRejectsUnknownFields reads
// each listed file, so an entry whose file was renamed or deleted fails the test.
//
// Every other fixture in testdata/invalid must be listed in ruleFixtures, and
// TestValidateRuleFixtures parses each of those, so a rule-violation fixture that Parse
// rejects fails there.
var parseErrorFixtures = map[string]string{
	"unknown_top_level_key.json": "namespace",
	"category_field.json":        "category",
	"cardinality_field.json":     "cardinality",
}
