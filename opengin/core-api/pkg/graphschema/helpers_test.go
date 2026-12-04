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

// Fixtures in testdata/invalid that Parse rejects, so they never reach Validate.
var parseErrorFixtures = map[string]bool{
	"unknown_top_level_key.json": true,
	"category_field.json":        true,
	"cardinality_field.json":     true,
}
