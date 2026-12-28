// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

// Package graphschemapb converts between the graph schema proto messages and the graphschema
// types.
//
// The graph schema RPCs receive and return proto messages, while validation, patching and
// storage work on the graphschema types. These functions copy between the two. They only
// translate: nothing is validated here, so that every rule stays in pkg/graphschema (a missing
// or empty kind becomes a kind reference that Validate or Apply rejects with a precise path).
//
// The main difference between the two forms is how a kind in an endpoint is written: proto uses
// Kind{major, minor}, the graphschema types use a "Major/Minor" string.
//
// Lists are always returned non-nil, even when empty, so a schema with no relationships is
// stored and returned as an empty list rather than null.
package graphschemapb

import (
	"strings"
	"time"

	mongorepository "lk/datafoundation/core-api/db/repository/mongo"
	pb "lk/datafoundation/core-api/lk/datafoundation/core-api"
	"lk/datafoundation/core-api/pkg/graphschema"
)

// SchemaFromReplaceRequest converts a ReplaceGraphSchemaRequest into the schema it declares.
func SchemaFromReplaceRequest(req *pb.ReplaceGraphSchemaRequest) graphschema.Schema {
	return graphschema.Schema{
		Description:      req.GetDescription(),
		KindDefs:         kindDefsFromProto(req.GetKindDefs()),
		RelationshipDefs: relationshipDefsFromProto(req.GetRelationshipDefs()),
	}
}

// PatchFromRequest converts a PatchGraphSchemaRequest into a graphschema.Patch. A
// missing add or remove section is treated as empty. An unset description stays nil (leave it
// unchanged), while a set one, even "", is copied (replace or clear it).
func PatchFromRequest(req *pb.PatchGraphSchemaRequest) graphschema.Patch {
	var description *string
	if req.Description != nil {
		value := req.GetDescription()
		description = &value
	}
	return graphschema.Patch{
		Description: description,
		Add: graphschema.PatchAdditions{
			KindDefs:         kindDefsFromProto(req.GetAdd().GetKindDefs()),
			RelationshipDefs: relationshipDefsFromProto(req.GetAdd().GetRelationshipDefs()),
		},
		Remove: graphschema.PatchRemovals{
			KindDefs:         kindDefsFromProto(req.GetRemove().GetKindDefs()),
			RelationshipDefs: relationshipDefsFromProto(req.GetRemove().GetRelationshipDefs()),
			Relationships:    append([]string{}, req.GetRemove().GetRelationships()...),
		},
	}
}

// VersionToProto converts a stored graph schema version into the GraphSchema message
// that every graph schema RPC returns.
func VersionToProto(version *mongorepository.GraphSchemaVersion) *pb.GraphSchema {
	return &pb.GraphSchema{
		Version:          int32(version.Version),
		Description:      version.Schema.Description,
		KindDefs:         kindDefsToProto(version.Schema.KindDefs),
		RelationshipDefs: relationshipDefsToProto(version.Schema.RelationshipDefs),
		Change:           ChangeToProto(version.Change),
		CreatedAt:        version.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// ChangeToProto converts a stored change ("replace" or "patch") into the
// GraphSchemaChange enum. MongoDB keeps the strings so stored documents stay readable; an unknown
// value becomes GRAPH_SCHEMA_CHANGE_UNSPECIFIED.
func ChangeToProto(change string) pb.GraphSchemaChange {
	switch change {
	case mongorepository.GraphSchemaChangeReplace:
		return pb.GraphSchemaChange_GRAPH_SCHEMA_CHANGE_REPLACE
	case mongorepository.GraphSchemaChangePatch:
		return pb.GraphSchemaChange_GRAPH_SCHEMA_CHANGE_PATCH
	default:
		return pb.GraphSchemaChange_GRAPH_SCHEMA_CHANGE_UNSPECIFIED
	}
}

func kindDefsFromProto(kindDefs []*pb.GraphSchemaKindDef) []graphschema.KindDef {
	result := make([]graphschema.KindDef, 0, len(kindDefs))
	for _, kindDef := range kindDefs {
		result = append(result, graphschema.KindDef{
			Major:  kindDef.GetMajor(),
			Minors: append([]string{}, kindDef.GetMinors()...),
		})
	}
	return result
}

func kindDefsToProto(kindDefs []graphschema.KindDef) []*pb.GraphSchemaKindDef {
	result := make([]*pb.GraphSchemaKindDef, 0, len(kindDefs))
	for _, kindDef := range kindDefs {
		result = append(result, &pb.GraphSchemaKindDef{
			Major:  kindDef.Major,
			Minors: append([]string{}, kindDef.Minors...),
		})
	}
	return result
}

func relationshipDefsFromProto(relationshipDefs []*pb.GraphSchemaRelationshipDef) []graphschema.RelationshipDef {
	result := make([]graphschema.RelationshipDef, 0, len(relationshipDefs))
	for _, relationshipDef := range relationshipDefs {
		endpoints := make([]graphschema.Endpoint, 0, len(relationshipDef.GetEndpoints()))
		for _, endpoint := range relationshipDef.GetEndpoints() {
			endpoints = append(endpoints, graphschema.Endpoint{
				From: kindRefFromProto(endpoint.GetFrom()),
				To:   kindRefFromProto(endpoint.GetTo()),
			})
		}
		result = append(result, graphschema.RelationshipDef{Name: relationshipDef.GetName(), Endpoints: endpoints})
	}
	return result
}

func relationshipDefsToProto(relationshipDefs []graphschema.RelationshipDef) []*pb.GraphSchemaRelationshipDef {
	result := make([]*pb.GraphSchemaRelationshipDef, 0, len(relationshipDefs))
	for _, relationshipDef := range relationshipDefs {
		endpoints := make([]*pb.GraphSchemaEndpoint, 0, len(relationshipDef.Endpoints))
		for _, endpoint := range relationshipDef.Endpoints {
			endpoints = append(endpoints, &pb.GraphSchemaEndpoint{
				From: kindRefToProto(endpoint.From),
				To:   kindRefToProto(endpoint.To),
			})
		}
		result = append(result, &pb.GraphSchemaRelationshipDef{Name: relationshipDef.Name, Endpoints: endpoints})
	}
	return result
}

// kindRefFromProto joins a Kind into a "Major/Minor" kind reference. A missing Kind becomes "/",
// which Validate and Apply reject.
func kindRefFromProto(kind *pb.Kind) string {
	return graphschema.FormatKindRef(kind.GetMajor(), kind.GetMinor())
}

// kindRefToProto splits a "Major/Minor" kind reference into a Kind, on the first "/" like
// graphschema.ParseKindRef. Stored schemas are validated, so every reference has a separator.
func kindRefToProto(ref string) *pb.Kind {
	major, minor, _ := strings.Cut(ref, graphschema.KindSeparator)
	return &pb.Kind{Major: major, Minor: minor}
}
