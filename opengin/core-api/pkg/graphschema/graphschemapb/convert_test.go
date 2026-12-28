// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

package graphschemapb

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/proto"

	mongorepository "lk/datafoundation/core-api/db/repository/mongo"
	pb "lk/datafoundation/core-api/lk/datafoundation/core-api"
	"lk/datafoundation/core-api/pkg/graphschema"
)

func loadGraphSchemaFixture(t *testing.T, name string) graphschema.Schema {
	t.Helper()
	src, err := os.ReadFile("../testdata/" + name)
	if err != nil {
		t.Fatalf("failed to read fixture %s: %v", name, err)
	}
	schema, err := graphschema.Parse(src)
	if err != nil {
		t.Fatalf("failed to parse fixture %s: %v", name, err)
	}
	return *schema
}

// A schema converted to proto and back is unchanged, including wildcard kinds and minors that
// contain "+".
func TestGraphSchemaConversionRoundTrip(t *testing.T) {
	for _, fixture := range []string{"lk_regions_government.json", "valid_wildcards.json"} {
		t.Run(fixture, func(t *testing.T) {
			schema := loadGraphSchemaFixture(t, fixture)

			response := VersionToProto(&mongorepository.GraphSchemaVersion{
				Version: 1, Change: mongorepository.GraphSchemaChangeReplace, Schema: schema,
			})
			back := SchemaFromReplaceRequest(&pb.ReplaceGraphSchemaRequest{
				Description:      response.Description,
				KindDefs:         response.KindDefs,
				RelationshipDefs: response.RelationshipDefs,
			})

			assert.Equal(t, schema, back)
		})
	}
}

func TestGraphSchemaFromReplaceRequest(t *testing.T) {
	req := &pb.ReplaceGraphSchemaRequest{
		Description: "regions",
		KindDefs: []*pb.GraphSchemaKindDef{
			{Major: "Region", Minors: []string{"country", "country-level-1+lk-province"}},
			{Major: "Organization", Minors: []string{"*"}},
		},
		RelationshipDefs: []*pb.GraphSchemaRelationshipDef{{
			Name: "LOCATED_IN",
			Endpoints: []*pb.GraphSchemaEndpoint{
				{From: &pb.Kind{Major: "Organization", Minor: "*"}, To: &pb.Kind{Major: "Region", Minor: "country"}},
				{From: &pb.Kind{Major: "Region", Minor: "country-level-1+lk-province"}, To: &pb.Kind{Major: "Region", Minor: "country"}},
			},
		}},
	}

	assert.Equal(t, graphschema.Schema{
		Description: "regions",
		KindDefs: []graphschema.KindDef{
			{Major: "Region", Minors: []string{"country", "country-level-1+lk-province"}},
			{Major: "Organization", Minors: []string{"*"}},
		},
		RelationshipDefs: []graphschema.RelationshipDef{{
			Name: "LOCATED_IN",
			Endpoints: []graphschema.Endpoint{
				{From: "Organization/*", To: "Region/country"},
				{From: "Region/country-level-1+lk-province", To: "Region/country"},
			},
		}},
	}, SchemaFromReplaceRequest(req))
}

// Missing lists become empty lists, not nil, so they are stored and returned as [] rather than
// null.
func TestGraphSchemaFromReplaceRequestEmptyLists(t *testing.T) {
	schema := SchemaFromReplaceRequest(&pb.ReplaceGraphSchemaRequest{
		KindDefs: []*pb.GraphSchemaKindDef{{Major: "Region"}},
	})

	assert.NotNil(t, schema.RelationshipDefs)
	assert.Empty(t, schema.RelationshipDefs)
	if assert.Len(t, schema.KindDefs, 1) {
		assert.NotNil(t, schema.KindDefs[0].Minors)
		assert.Empty(t, schema.KindDefs[0].Minors)
	}

	empty := SchemaFromReplaceRequest(&pb.ReplaceGraphSchemaRequest{})
	assert.NotNil(t, empty.KindDefs)
	assert.NotNil(t, empty.RelationshipDefs)
}

// A missing or half-filled Kind is not rejected here: it becomes a kind reference that
// Validate rejects, so the error is reported with a path like every other schema error.
func TestGraphSchemaFromReplaceRequestMissingKindIsLeftToValidate(t *testing.T) {
	schema := SchemaFromReplaceRequest(&pb.ReplaceGraphSchemaRequest{
		KindDefs: []*pb.GraphSchemaKindDef{{Major: "Region", Minors: []string{"country"}}},
		RelationshipDefs: []*pb.GraphSchemaRelationshipDef{{
			Name: "LOCATED_IN",
			Endpoints: []*pb.GraphSchemaEndpoint{
				{From: nil, To: &pb.Kind{Major: "Region"}},
			},
		}},
	})

	assert.Equal(t, []graphschema.Endpoint{{From: "/", To: "Region/"}}, schema.RelationshipDefs[0].Endpoints)

	violations := graphschema.Validate(&schema)
	paths := make([]string, 0, len(violations))
	for _, violation := range violations {
		paths = append(paths, violation.Path)
	}
	assert.Contains(t, paths, "relationshipDefs[0].endpoints[0].from")
	assert.Contains(t, paths, "relationshipDefs[0].endpoints[0].to")
}

// The result does not share slices with the request, so changing one never changes the other.
func TestGraphSchemaFromReplaceRequestCopiesSlices(t *testing.T) {
	req := &pb.ReplaceGraphSchemaRequest{
		KindDefs: []*pb.GraphSchemaKindDef{{Major: "Region", Minors: []string{"country"}}},
	}
	schema := SchemaFromReplaceRequest(req)
	schema.KindDefs[0].Minors[0] = "changed"

	assert.Equal(t, "country", req.KindDefs[0].Minors[0])
}

func TestGraphSchemaPatchFromRequest(t *testing.T) {
	req := &pb.PatchGraphSchemaRequest{
		Description: proto.String("with local government"),
		Add: &pb.GraphSchemaAdditions{
			KindDefs: []*pb.GraphSchemaKindDef{{Major: "Region", Minors: []string{"country-level-3+lk-local-government"}}},
			RelationshipDefs: []*pb.GraphSchemaRelationshipDef{{
				Name: "AS_LOCAL_GOVERNMENT",
				Endpoints: []*pb.GraphSchemaEndpoint{{
					From: &pb.Kind{Major: "Region", Minor: "country-level-2+lk-administrative-district"},
					To:   &pb.Kind{Major: "Region", Minor: "country-level-3+lk-local-government"},
				}},
			}},
		},
		Remove: &pb.GraphSchemaRemovals{
			KindDefs: []*pb.GraphSchemaKindDef{{Major: "Region", Minors: []string{"country-level-4+lk-grama-niladhari-division"}}},
			RelationshipDefs: []*pb.GraphSchemaRelationshipDef{{
				Name: "LOCATED_IN",
				Endpoints: []*pb.GraphSchemaEndpoint{{
					From: &pb.Kind{Major: "Organization", Minor: "Government"},
					To:   &pb.Kind{Major: "Region", Minor: "country"},
				}},
			}},
			Relationships: []string{"AS_GRAMA_NILADHARI_DIVISION"},
		},
	}

	assert.Equal(t, graphschema.Patch{
		Description: proto.String("with local government"),
		Add: graphschema.PatchAdditions{
			KindDefs: []graphschema.KindDef{{Major: "Region", Minors: []string{"country-level-3+lk-local-government"}}},
			RelationshipDefs: []graphschema.RelationshipDef{{
				Name: "AS_LOCAL_GOVERNMENT",
				Endpoints: []graphschema.Endpoint{{
					From: "Region/country-level-2+lk-administrative-district",
					To:   "Region/country-level-3+lk-local-government",
				}},
			}},
		},
		Remove: graphschema.PatchRemovals{
			KindDefs: []graphschema.KindDef{{Major: "Region", Minors: []string{"country-level-4+lk-grama-niladhari-division"}}},
			RelationshipDefs: []graphschema.RelationshipDef{{
				Name:      "LOCATED_IN",
				Endpoints: []graphschema.Endpoint{{From: "Organization/Government", To: "Region/country"}},
			}},
			Relationships: []string{"AS_GRAMA_NILADHARI_DIVISION"},
		},
	}, PatchFromRequest(req))
}

// A patch with only a description has no add or remove section; both convert to empty lists.
func TestGraphSchemaPatchFromRequestWithoutSections(t *testing.T) {
	patch := PatchFromRequest(&pb.PatchGraphSchemaRequest{Description: proto.String("new description")})

	assert.Equal(t, proto.String("new description"), patch.Description)
	assert.NotNil(t, patch.Add.KindDefs)
	assert.Empty(t, patch.Add.KindDefs)
	assert.NotNil(t, patch.Add.RelationshipDefs)
	assert.Empty(t, patch.Add.RelationshipDefs)
	assert.NotNil(t, patch.Remove.KindDefs)
	assert.Empty(t, patch.Remove.KindDefs)
	assert.NotNil(t, patch.Remove.RelationshipDefs)
	assert.Empty(t, patch.Remove.RelationshipDefs)
	assert.NotNil(t, patch.Remove.Relationships)
	assert.Empty(t, patch.Remove.Relationships)
}

// An unset description stays nil (leave unchanged); a set one, even "", is copied (replace or
// clear), without sharing memory with the request.
func TestGraphSchemaPatchFromRequestDescription(t *testing.T) {
	assert.Nil(t, PatchFromRequest(&pb.PatchGraphSchemaRequest{}).Description)

	cleared := PatchFromRequest(&pb.PatchGraphSchemaRequest{Description: proto.String("")})
	assert.Equal(t, proto.String(""), cleared.Description)

	req := &pb.PatchGraphSchemaRequest{Description: proto.String("new")}
	patch := PatchFromRequest(req)
	*patch.Description = "changed"
	assert.Equal(t, "new", req.GetDescription())
}

func TestGraphSchemaVersionToProto(t *testing.T) {
	createdAt := time.Date(2026, 12, 18, 9, 30, 0, 0, time.FixedZone("LKT", 5*60*60+30*60))

	response := VersionToProto(&mongorepository.GraphSchemaVersion{
		Version: 3,
		Change:  mongorepository.GraphSchemaChangePatch,
		Schema: graphschema.Schema{
			Description: "patched",
			KindDefs:    []graphschema.KindDef{{Major: "Region", Minors: []string{"country", "country-level-1+lk-province"}}},
			RelationshipDefs: []graphschema.RelationshipDef{{
				Name:      "AS_PROVINCE",
				Endpoints: []graphschema.Endpoint{{From: "Region/country", To: "Region/country-level-1+lk-province"}},
			}},
		},
		CreatedAt: createdAt,
	})

	expected := &pb.GraphSchema{
		Version:     3,
		Description: "patched",
		KindDefs:    []*pb.GraphSchemaKindDef{{Major: "Region", Minors: []string{"country", "country-level-1+lk-province"}}},
		RelationshipDefs: []*pb.GraphSchemaRelationshipDef{{
			Name: "AS_PROVINCE",
			Endpoints: []*pb.GraphSchemaEndpoint{{
				From: &pb.Kind{Major: "Region", Minor: "country"},
				To:   &pb.Kind{Major: "Region", Minor: "country-level-1+lk-province"},
			}},
		}},
		Change: pb.GraphSchemaChange_GRAPH_SCHEMA_CHANGE_PATCH,
		// Always reported in UTC.
		CreatedAt: "2026-12-18T04:00:00Z",
	}
	assert.True(t, proto.Equal(expected, response), "got %v", response)
}

// A schema with no relationships is returned with an empty, non-nil list.
func TestGraphSchemaVersionToProtoEmptyRelationships(t *testing.T) {
	response := VersionToProto(&mongorepository.GraphSchemaVersion{
		Version: 1,
		Change:  mongorepository.GraphSchemaChangeReplace,
		Schema: graphschema.Schema{
			KindDefs: []graphschema.KindDef{{Major: "Region", Minors: []string{"country"}}},
		},
	})

	assert.NotNil(t, response.RelationshipDefs)
	assert.Empty(t, response.RelationshipDefs)
}

// The stored change strings map to the enum; anything else is UNSPECIFIED.
func TestGraphSchemaChangeToProto(t *testing.T) {
	assert.Equal(t, pb.GraphSchemaChange_GRAPH_SCHEMA_CHANGE_REPLACE, ChangeToProto(mongorepository.GraphSchemaChangeReplace))
	assert.Equal(t, pb.GraphSchemaChange_GRAPH_SCHEMA_CHANGE_PATCH, ChangeToProto(mongorepository.GraphSchemaChangePatch))
	assert.Equal(t, pb.GraphSchemaChange_GRAPH_SCHEMA_CHANGE_UNSPECIFIED, ChangeToProto(""))
	assert.Equal(t, pb.GraphSchemaChange_GRAPH_SCHEMA_CHANGE_UNSPECIFIED, ChangeToProto("edit"))
}
