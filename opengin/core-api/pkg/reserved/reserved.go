// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

// Package reserved defines the graph names the engine itself creates: the Major kinds of the
// nodes it adds and the names of the relationships it adds. User graph schemas may not declare
// these names. It holds only such reserved names, not other constants the engine uses. Keeping
// them here gives the engine and the schema validator one definition; this package must not
// import any other package in the module, so anything can depend on it.
package reserved

// DatasetMajor is the Major kind of the attribute nodes the engine creates for each entity
// attribute (Minor kinds such as "Tabular" or "Graph" give the storage type).
const DatasetMajor = "Dataset"

// AttributeRelationship is the relationship the engine uses to link an entity to its
// attribute nodes.
const AttributeRelationship = "IS_ATTRIBUTE"

// Majors returns every Major kind the system creates. User graph schemas may not declare them,
// so a Major added here is reserved automatically. It returns a new slice on each call, so
// callers cannot change the list.
func Majors() []string {
	return []string{DatasetMajor}
}

// Relationships returns every relationship name the system creates. User graph schemas may
// not declare them. It returns a new slice on each call, so callers cannot change the list.
func Relationships() []string {
	return []string{AttributeRelationship}
}
