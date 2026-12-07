// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

// Package systemkinds defines the names the system itself uses in the entity graph. The engine
// creates nodes and relationships with these names, and user graph schemas may not declare
// them. Keeping them here gives both sides one definition; this package must not import any
// other package in the module, so anything can depend on it.
package systemkinds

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
