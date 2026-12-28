// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

package graphschema

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Values from regionsGovernmentFixture.
const (
	fixtureRelationships   = 12
	localGovernmentKind    = "Region/country-level-3+lk-local-government"
	administrativeDistrict = "Region/country-level-2+lk-administrative-district"
)

func findKindDef(schema *Schema, major string) *KindDef {
	for i := range schema.KindDefs {
		if schema.KindDefs[i].Major == major {
			return &schema.KindDefs[i]
		}
	}
	return nil
}

func findRelationshipDef(schema *Schema, name string) *RelationshipDef {
	for i := range schema.RelationshipDefs {
		if schema.RelationshipDefs[i].Name == name {
			return &schema.RelationshipDefs[i]
		}
	}
	return nil
}

func TestApplyPatches(t *testing.T) {
	tests := map[string]struct {
		patch Patch
		check func(t *testing.T, result *Schema)
	}{
		"empty patch leaves the schema unchanged": {
			patch: Patch{},
			check: func(t *testing.T, result *Schema) {
				assert.Equal(t, parseFixture(t, regionsGovernmentFixture), result)
			},
		},
		"description replaces the schema description": {
			patch: Patch{Description: ptr("Updated")},
			check: func(t *testing.T, result *Schema) {
				assert.Equal(t, "Updated", result.Description)
			},
		},
		"empty description clears the schema description": {
			patch: Patch{Description: ptr("")},
			check: func(t *testing.T, result *Schema) {
				assert.Equal(t, "", result.Description)
			},
		},
		"no description leaves the schema description unchanged": {
			patch: Patch{Add: PatchAdditions{KindDefs: []KindDef{{Major: "Person", Minors: []string{"Researcher"}}}}},
			check: func(t *testing.T, result *Schema) {
				assert.Equal(t, "Sri Lanka regions and central government", result.Description)
			},
		},
		"minors are merged into an existing Major": {
			patch: Patch{Add: PatchAdditions{KindDefs: []KindDef{
				{Major: "Organization", Minors: []string{"Agency", "Board"}},
			}}},
			check: func(t *testing.T, result *Schema) {
				assert.Len(t, result.KindDefs, 3)
				assert.Equal(t, []string{"Government", "Minister", "Department", "Agency", "Board"},
					findKindDef(result, "Organization").Minors)
			},
		},
		"a new Major is appended": {
			patch: Patch{Add: PatchAdditions{KindDefs: []KindDef{
				{Major: "Place", Minors: []string{"City"}},
			}}},
			check: func(t *testing.T, result *Schema) {
				assert.Len(t, result.KindDefs, 4)
				assert.Equal(t, KindDef{Major: "Place", Minors: []string{"City"}}, result.KindDefs[3])
			},
		},
		"pairs are merged into an existing relationship": {
			patch: Patch{Add: PatchAdditions{RelationshipDefs: []RelationshipDef{
				{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/Minister", To: "Region/country"}}},
			}}},
			check: func(t *testing.T, result *Schema) {
				assert.Len(t, result.RelationshipDefs, fixtureRelationships)
				assert.Equal(t, []Endpoint{
					{From: "Organization/Department", To: administrativeDistrict},
					{From: "Organization/Government", To: "Region/country"},
					{From: "Organization/Minister", To: "Region/country"},
				}, result.AllowedPairs("LOCATED_IN"))
			},
		},
		"a new relationship is appended": {
			patch: Patch{Add: PatchAdditions{RelationshipDefs: []RelationshipDef{
				{Name: "REPORTS_TO", Endpoints: []Endpoint{{From: "Organization/Department", To: "Organization/Minister"}}},
			}}},
			check: func(t *testing.T, result *Schema) {
				assert.Len(t, result.RelationshipDefs, fixtureRelationships+1)
				assert.Equal(t, "REPORTS_TO", result.RelationshipDefs[fixtureRelationships].Name)
			},
		},
		"one of several pairs is removed": {
			patch: Patch{Remove: PatchRemovals{RelationshipDefs: []RelationshipDef{
				{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/Government", To: "Region/country"}}},
			}}},
			check: func(t *testing.T, result *Schema) {
				assert.Equal(t, []Endpoint{{From: "Organization/Department", To: administrativeDistrict}},
					result.AllowedPairs("LOCATED_IN"))
			},
		},
		"several pairs of one relationship are removed in one entry": {
			patch: Patch{
				Add: PatchAdditions{RelationshipDefs: []RelationshipDef{
					{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/Minister", To: "Region/country"}}},
				}},
				Remove: PatchRemovals{RelationshipDefs: []RelationshipDef{
					{Name: "LOCATED_IN", Endpoints: []Endpoint{
						{From: "Organization/Department", To: administrativeDistrict},
						{From: "Organization/Government", To: "Region/country"},
					}},
				}},
			},
			check: func(t *testing.T, result *Schema) {
				assert.Equal(t, []Endpoint{{From: "Organization/Minister", To: "Region/country"}},
					result.AllowedPairs("LOCATED_IN"))
			},
		},
		"several minors of one Major are removed in one entry": {
			patch: Patch{Remove: PatchRemovals{
				KindDefs: []KindDef{{Major: "Region", Minors: []string{
					"country-level-3+lk-local-government", "country-level-3+lk-medical-officer-of-health",
				}}},
				Relationships: []string{"AS_LOCAL_GOVERNMENT", "AS_MEDICAL_OFFICER_OF_HEALTH"},
			}},
			check: func(t *testing.T, result *Schema) {
				region := findKindDef(result, "Region").Minors
				assert.Len(t, region, 7)
				assert.NotContains(t, region, "country-level-3+lk-local-government")
				assert.NotContains(t, region, "country-level-3+lk-medical-officer-of-health")
			},
		},
		"a block can be moved from add to remove to undo it": {
			patch: Patch{Remove: PatchRemovals{
				KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Minister", "Department"}}},
				RelationshipDefs: []RelationshipDef{
					{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/Department", To: administrativeDistrict}}},
				},
				Relationships: []string{"AS_MINISTER", "AS_DEPARTMENT", "AS_APPOINTED"},
			}},
			check: func(t *testing.T, result *Schema) {
				assert.Equal(t, []string{"Government"}, findKindDef(result, "Organization").Minors)
				assert.Equal(t, []Endpoint{{From: "Organization/Government", To: "Region/country"}},
					result.AllowedPairs("LOCATED_IN"))
			},
		},
		"a relationship and the kind only it used are removed together": {
			patch: Patch{Remove: PatchRemovals{
				KindDefs:      []KindDef{{Major: "Region", Minors: []string{"country-level-3+lk-local-government"}}},
				Relationships: []string{"AS_LOCAL_GOVERNMENT"},
			}},
			check: func(t *testing.T, result *Schema) {
				assert.Len(t, result.RelationshipDefs, fixtureRelationships-1)
				assert.Nil(t, findRelationshipDef(result, "AS_LOCAL_GOVERNMENT"))
				assert.NotContains(t, findKindDef(result, "Region").Minors, "country-level-3+lk-local-government")
			},
		},
		"removing a Major's last minor drops the Major": {
			patch: Patch{Remove: PatchRemovals{
				KindDefs:      []KindDef{{Major: "Person", Minors: []string{"Citizen"}}},
				Relationships: []string{"AS_APPOINTED"},
			}},
			check: func(t *testing.T, result *Schema) {
				assert.Len(t, result.KindDefs, 2)
				assert.Nil(t, findKindDef(result, "Person"))
			},
		},
		"the only pair can be replaced in the same patch": {
			patch: Patch{
				Remove: PatchRemovals{RelationshipDefs: []RelationshipDef{
					{Name: "AS_DEPARTMENT", Endpoints: []Endpoint{{From: "Organization/Minister", To: "Organization/Department"}}},
				}},
				Add: PatchAdditions{RelationshipDefs: []RelationshipDef{
					{Name: "AS_DEPARTMENT", Endpoints: []Endpoint{{From: "Organization/Government", To: "Organization/Department"}}},
				}},
			},
			check: func(t *testing.T, result *Schema) {
				assert.Equal(t, []Endpoint{{From: "Organization/Government", To: "Organization/Department"}},
					result.AllowedPairs("AS_DEPARTMENT"))
			},
		},
		"removing a relationship's pairs and the relationship together": {
			patch: Patch{Remove: PatchRemovals{
				RelationshipDefs: []RelationshipDef{{Name: "AS_DEPARTMENT", Endpoints: []Endpoint{{From: "Organization/Minister", To: "Organization/Department"}}}},
				Relationships:    []string{"AS_DEPARTMENT"},
			}},
			check: func(t *testing.T, result *Schema) {
				assert.Nil(t, findRelationshipDef(result, "AS_DEPARTMENT"))
			},
		},
		"plan example: removals and additions in one patch": {
			patch: Patch{
				Description: ptr("Drop local government; add a second province pair"),
				Add: PatchAdditions{
					KindDefs: []KindDef{{Major: "Region", Minors: []string{"country-level-1+lk-western-province-special"}}},
					RelationshipDefs: []RelationshipDef{{Name: "AS_PROVINCE", Endpoints: []Endpoint{
						{From: "Region/country", To: "Region/country-level-1+lk-western-province-special"},
					}}},
				},
				Remove: PatchRemovals{
					KindDefs:         []KindDef{{Major: "Region", Minors: []string{"country-level-3+lk-local-government"}}},
					Relationships:    []string{"AS_LOCAL_GOVERNMENT"},
					RelationshipDefs: []RelationshipDef{{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/Government", To: "Region/country"}}}},
				},
			},
			check: func(t *testing.T, result *Schema) {
				assert.Len(t, result.AllowedPairs("AS_PROVINCE"), 2)
				assert.Len(t, result.AllowedPairs("LOCATED_IN"), 1)
				assert.Nil(t, findRelationshipDef(result, "AS_LOCAL_GOVERNMENT"))
				region := findKindDef(result, "Region").Minors
				assert.Len(t, region, 9)
				assert.Contains(t, region, "country-level-1+lk-western-province-special")
				assert.NotContains(t, region, "country-level-3+lk-local-government")
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, violations := Apply(parseFixture(t, regionsGovernmentFixture), &tc.patch)
			if assert.Empty(t, violations) && assert.NotNil(t, result) {
				tc.check(t, result)
			}
		})
	}
}

func TestApplyViolations(t *testing.T) {
	tests := map[string]struct {
		patch    Patch
		expected []Violation // Message is matched as a substring
	}{
		"removing a pair of an unknown relationship": {
			patch: Patch{Remove: PatchRemovals{RelationshipDefs: []RelationshipDef{{Name: "MISSING", Endpoints: []Endpoint{{From: "a/b", To: "c/d"}}}}}},
			expected: []Violation{
				{Path: "remove.relationshipDefs[0].name", Message: `unknown relationship "MISSING"`},
			},
		},
		"removing a pair the relationship does not have": {
			patch: Patch{Remove: PatchRemovals{RelationshipDefs: []RelationshipDef{
				{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Person/Citizen", To: "Region/country"}}},
			}}},
			expected: []Violation{
				{Path: "remove.relationshipDefs[0].endpoints[0]", Message: `relationship "LOCATED_IN" has no pair Person/Citizen -> Region/country`},
			},
		},
		"removing an unknown relationship": {
			patch: Patch{Remove: PatchRemovals{Relationships: []string{"MISSING"}}},
			expected: []Violation{
				{Path: "remove.relationships[0]", Message: `unknown relationship "MISSING"`},
			},
		},
		"removing an unknown kind": {
			patch: Patch{Remove: PatchRemovals{KindDefs: []KindDef{{Major: "Region", Minors: []string{"district"}}}}},
			expected: []Violation{
				{Path: "remove.kindDefs[0].minors[0]", Message: "unknown kind Region/district"},
			},
		},
		"removing minors of an unknown Major": {
			patch: Patch{Remove: PatchRemovals{KindDefs: []KindDef{{Major: "Place", Minors: []string{"City"}}}}},
			expected: []Violation{
				{Path: "remove.kindDefs[0].major", Message: `unknown Major "Place"`},
			},
		},
		"removing minors without listing any": {
			patch: Patch{Remove: PatchRemovals{KindDefs: []KindDef{{Major: "Region"}}}},
			expected: []Violation{
				{Path: "remove.kindDefs[0].minors", Message: `no minors listed; list the minors of "Region" to remove`},
			},
		},
		"one unknown minor among several": {
			patch: Patch{Remove: PatchRemovals{KindDefs: []KindDef{
				{Major: "Organization", Minors: []string{"Agency", "Minister"}},
			}}},
			expected: []Violation{
				{Path: "remove.kindDefs[0].minors[0]", Message: "unknown kind Organization/Agency"},
				{Path: "remove.kindDefs[0].minors[1]", Message: "kind Organization/Minister is still used by"},
			},
		},
		"removing pairs without listing any": {
			patch: Patch{Remove: PatchRemovals{RelationshipDefs: []RelationshipDef{{Name: "LOCATED_IN"}}}},
			expected: []Violation{
				{Path: "remove.relationshipDefs[0].endpoints",
					Message: `no pairs listed; to remove the whole relationship "LOCATED_IN", use remove.relationships`},
			},
		},
		"removing every pair of a relationship by listing them all": {
			patch: Patch{Remove: PatchRemovals{RelationshipDefs: []RelationshipDef{
				{Name: "LOCATED_IN", Endpoints: []Endpoint{
					{From: "Organization/Department", To: administrativeDistrict},
					{From: "Organization/Government", To: "Region/country"},
				}},
			}}},
			expected: []Violation{
				{Path: "remove.relationshipDefs[0].endpoints[1]",
					Message: `removes the last pair of relationship "LOCATED_IN"; use remove.relationships instead`},
			},
		},
		"removing a kind that is still used": {
			patch: Patch{Remove: PatchRemovals{KindDefs: []KindDef{{Major: "Region", Minors: []string{"country-level-3+lk-medical-officer-of-health"}}}}},
			expected: []Violation{
				{
					Path: "remove.kindDefs[0].minors[0]",
					Message: `kind Region/country-level-3+lk-medical-officer-of-health is still used by relationship ` +
						`"AS_MEDICAL_OFFICER_OF_HEALTH"`,
				},
			},
		},
		"removing the last pair of a relationship": {
			patch: Patch{Remove: PatchRemovals{RelationshipDefs: []RelationshipDef{
				{Name: "AS_DEPARTMENT", Endpoints: []Endpoint{{From: "Organization/Minister", To: "Organization/Department"}}},
			}}},
			expected: []Violation{
				{Path: "remove.relationshipDefs[0].endpoints[0]", Message: `removes the last pair of relationship "AS_DEPARTMENT"; use remove.relationships instead`},
			},
		},
		"adding a pair the relationship already has": {
			patch: Patch{Add: PatchAdditions{RelationshipDefs: []RelationshipDef{
				{Name: "AS_PROVINCE", Endpoints: []Endpoint{{From: "Region/country", To: "Region/country-level-1+lk-province"}}},
			}}},
			expected: []Violation{
				{Path: "add.relationshipDefs[0].endpoints[0]", Message: `relationship "AS_PROVINCE" already has the pair`},
			},
		},
		"adding a kind that is already declared": {
			patch: Patch{Add: PatchAdditions{KindDefs: []KindDef{{Major: "Person", Minors: []string{"Citizen"}}}}},
			expected: []Violation{
				{Path: "add.kindDefs[0].minors[0]", Message: "kind Person/Citizen is already declared"},
			},
		},
		"the result is checked with Validate": {
			patch: Patch{Add: PatchAdditions{RelationshipDefs: []RelationshipDef{
				{Name: "LOCATED_IN_CITY", Endpoints: []Endpoint{{From: "Organization/Department", To: "Place/City"}}},
			}}},
			expected: []Violation{
				{Path: "relationshipDefs[12].endpoints[0].to", Message: `Major "Place" is not declared`},
			},
		},
		"all violations are reported together": {
			patch: Patch{
				Add: PatchAdditions{KindDefs: []KindDef{{Major: "Person", Minors: []string{"Citizen"}}}},
				Remove: PatchRemovals{
					KindDefs:      []KindDef{{Major: "Region", Minors: []string{"district"}}},
					Relationships: []string{"MISSING"},
				},
			},
			expected: []Violation{
				{Path: "remove.relationships[0]", Message: `unknown relationship "MISSING"`},
				{Path: "remove.kindDefs[0].minors[0]", Message: "unknown kind Region/district"},
				{Path: "add.kindDefs[0].minors[0]", Message: "kind Person/Citizen is already declared"},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, violations := Apply(parseFixture(t, regionsGovernmentFixture), &tc.patch)
			assert.Nil(t, result)
			if assert.Len(t, violations, len(tc.expected), "got %v", violations) {
				for i, expected := range tc.expected {
					assert.Equal(t, expected.Path, violations[i].Path)
					assert.Contains(t, violations[i].Message, expected.Message)
				}
			}
		})
	}
}

func TestApplyKindRemovalWithWildcardReference(t *testing.T) {
	base := &Schema{
		KindDefs: []KindDef{
			{Major: "Region", Minors: []string{"country"}},
			{Major: "Organization", Minors: []string{"Minister", "Department"}},
		},
		RelationshipDefs: []RelationshipDef{
			{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/*", To: "Region/country"}}},
		},
	}

	// Organization/* still matches Organization/Department, so Minister can go.
	result, violations := Apply(base, &Patch{Remove: PatchRemovals{KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Minister"}}}}})
	if assert.Empty(t, violations) {
		assert.Equal(t, []string{"Department"}, findKindDef(result, "Organization").Minors)
	}

	// Removing both minors would drop the Major that Organization/* refers to.
	result, violations = Apply(base, &Patch{Remove: PatchRemovals{
		KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Minister", "Department"}}},
	}})
	assert.Nil(t, result)
	if assert.Len(t, violations, 1, "got %v", violations) {
		assert.Equal(t, "remove.kindDefs[0].minors[1]", violations[0].Path)
		assert.Contains(t, violations[0].Message,
			`kind Organization/Department is still used by relationship "LOCATED_IN" pair Organization/* -> Region/country`)
	}
}

func TestApplyReplacingLastMinorUsedByWildcard(t *testing.T) {
	newBase := func() *Schema {
		return &Schema{
			KindDefs: []KindDef{
				{Major: "Organization", Minors: []string{"Minister"}},
				{Major: "Region", Minors: []string{"country"}},
			},
			RelationshipDefs: []RelationshipDef{
				{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/*", To: "Region/country"}}},
			},
		}
	}

	t.Run("replacement minor added in the same patch", func(t *testing.T) {
		result, violations := Apply(newBase(), &Patch{
			Remove: PatchRemovals{KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Minister"}}}},
			Add:    PatchAdditions{KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Ministry"}}}},
		})
		if assert.Empty(t, violations) {
			assert.Equal(t, []string{"Ministry"}, findKindDef(result, "Organization").Minors)
			assert.Equal(t, []Endpoint{{From: "Organization/*", To: "Region/country"}}, result.AllowedPairs("LOCATED_IN"))
		}
	})

	t.Run("no replacement minor", func(t *testing.T) {
		result, violations := Apply(newBase(), &Patch{
			Remove: PatchRemovals{KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Minister"}}}},
		})
		assert.Nil(t, result)
		// Only the patch violation: Validate must not also report Organization/* as unknown.
		if assert.Len(t, violations, 1, "got %v", violations) {
			assert.Equal(t, "remove.kindDefs[0].minors[0]", violations[0].Path)
			assert.Contains(t, violations[0].Message,
				`kind Organization/Minister is still used by relationship "LOCATED_IN" pair Organization/* -> Region/country, as it is the last minor of Organization`)
		}
	})

	t.Run("wildcard pair removed in the same patch", func(t *testing.T) {
		result, violations := Apply(newBase(), &Patch{
			Remove: PatchRemovals{
				KindDefs:      []KindDef{{Major: "Organization", Minors: []string{"Minister"}}},
				Relationships: []string{"LOCATED_IN"},
			},
		})
		if assert.Empty(t, violations) {
			assert.Nil(t, findKindDef(result, "Organization"))
		}
	})

	t.Run("exact reference is still rejected even with a replacement", func(t *testing.T) {
		base := newBase()
		base.RelationshipDefs = append(base.RelationshipDefs, RelationshipDef{
			Name: "REPORTS_TO", Endpoints: []Endpoint{{From: "Organization/Minister", To: "Region/country"}},
		})

		result, violations := Apply(base, &Patch{
			Remove: PatchRemovals{KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Minister"}}}},
			Add:    PatchAdditions{KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Ministry"}}}},
		})
		assert.Nil(t, result)
		if assert.Len(t, violations, 1, "got %v", violations) {
			assert.Equal(t, "remove.kindDefs[0].minors[0]", violations[0].Path)
			assert.Contains(t, violations[0].Message,
				`kind Organization/Minister is still used by relationship "REPORTS_TO" pair Organization/Minister -> Region/country; remove that pair`)
		}
	})
}

// Removing the "*" minor is not blocked by "Major/*" endpoints: those are wildcards that only
// need the Major to exist. Whether the result is still valid is decided after additions.
func TestApplyRemovingWildcardMinor(t *testing.T) {
	newBase := func(organizationMinors ...string) *Schema {
		return &Schema{
			KindDefs: []KindDef{
				{Major: "Organization", Minors: organizationMinors},
				{Major: "Region", Minors: []string{"country"}},
			},
			RelationshipDefs: []RelationshipDef{
				{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/*", To: "Region/country"}}},
			},
		}
	}
	removeWildcard := PatchRemovals{KindDefs: []KindDef{{Major: "Organization", Minors: []string{"*"}}}}

	t.Run("replaced by a concrete minor in the same patch", func(t *testing.T) {
		result, violations := Apply(newBase("*"), &Patch{
			Remove: removeWildcard,
			Add:    PatchAdditions{KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Ministry"}}}},
		})
		if assert.Empty(t, violations) {
			assert.Equal(t, []string{"Ministry"}, findKindDef(result, "Organization").Minors)
			assert.Equal(t, []Endpoint{{From: "Organization/*", To: "Region/country"}}, result.AllowedPairs("LOCATED_IN"))
		}
	})

	t.Run("other minors remain", func(t *testing.T) {
		result, violations := Apply(newBase("*", "Minister"), &Patch{Remove: removeWildcard})
		if assert.Empty(t, violations) {
			assert.Equal(t, []string{"Minister"}, findKindDef(result, "Organization").Minors)
			assert.Equal(t, []Endpoint{{From: "Organization/*", To: "Region/country"}}, result.AllowedPairs("LOCATED_IN"))
		}
	})

	t.Run("last minor with no replacement is rejected", func(t *testing.T) {
		result, violations := Apply(newBase("*"), &Patch{Remove: removeWildcard})
		assert.Nil(t, result)
		if assert.Len(t, violations, 1, "got %v", violations) {
			assert.Equal(t, "remove.kindDefs[0].minors[0]", violations[0].Path)
			assert.Contains(t, violations[0].Message,
				`kind Organization/* is still used by relationship "LOCATED_IN" pair Organization/* -> Region/country, as it is the last minor of Organization`)
		}
	})

	// An endpoint whose minor was allowed only by "*" is no longer valid once "*" is removed,
	// unless the patch adds that minor.
	t.Run("endpoint allowed only by the wildcard minor", func(t *testing.T) {
		base := newBase("*", "Minister")
		base.RelationshipDefs = append(base.RelationshipDefs, RelationshipDef{
			Name: "HEADQUARTERED_IN", Endpoints: []Endpoint{{From: "Organization/Department", To: "Region/country"}},
		})

		result, violations := Apply(base, &Patch{Remove: removeWildcard})
		assert.Nil(t, result)
		if assert.Len(t, violations, 1, "got %v", violations) {
			assert.Equal(t, "relationshipDefs[1].endpoints[0].from", violations[0].Path)
			assert.Contains(t, violations[0].Message, "Organization/Department")
		}

		result, violations = Apply(base, &Patch{
			Remove: removeWildcard,
			Add:    PatchAdditions{KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Department"}}}},
		})
		if assert.Empty(t, violations) {
			assert.Equal(t, []string{"Minister", "Department"}, findKindDef(result, "Organization").Minors)
		}
	})
}

// Removing a concrete minor that an endpoint uses exactly is allowed when the result still
// declares that kind: the Major lists "*", or the same patch adds "*" or the minor back.
func TestApplyRemovingMinorUsedExactly(t *testing.T) {
	newBase := func(organizationMinors ...string) *Schema {
		return &Schema{
			KindDefs: []KindDef{
				{Major: "Organization", Minors: organizationMinors},
				{Major: "Region", Minors: []string{"country"}},
			},
			RelationshipDefs: []RelationshipDef{
				{Name: "REPORTS_TO", Endpoints: []Endpoint{{From: "Organization/Minister", To: "Region/country"}}},
			},
		}
	}
	removeMinors := func(minors ...string) PatchRemovals {
		return PatchRemovals{KindDefs: []KindDef{{Major: "Organization", Minors: minors}}}
	}
	addMinors := func(minors ...string) PatchAdditions {
		return PatchAdditions{KindDefs: []KindDef{{Major: "Organization", Minors: minors}}}
	}
	reportsTo := []Endpoint{{From: "Organization/Minister", To: "Region/country"}}

	t.Run("the Major still lists *", func(t *testing.T) {
		result, violations := Apply(newBase("*", "Minister"), &Patch{Remove: removeMinors("Minister")})
		if assert.Empty(t, violations) {
			assert.Equal(t, []string{"*"}, findKindDef(result, "Organization").Minors)
			assert.Equal(t, reportsTo, result.AllowedPairs("REPORTS_TO"))
		}
	})

	t.Run("* is added in the same patch", func(t *testing.T) {
		result, violations := Apply(newBase("Minister"), &Patch{Remove: removeMinors("Minister"), Add: addMinors("*")})
		if assert.Empty(t, violations) {
			assert.Equal(t, []string{"*"}, findKindDef(result, "Organization").Minors)
			assert.Equal(t, reportsTo, result.AllowedPairs("REPORTS_TO"))
		}
	})

	t.Run("the minor is added back in the same patch", func(t *testing.T) {
		result, violations := Apply(newBase("Minister", "Department"), &Patch{
			Remove: removeMinors("Minister"), Add: addMinors("Minister"),
		})
		if assert.Empty(t, violations) {
			assert.Equal(t, []string{"Department", "Minister"}, findKindDef(result, "Organization").Minors)
		}
	})

	// With both the minor and "*" removed, nothing allows the endpoint any more. It is reported
	// once, at the removal of the minor, not again by Validate.
	t.Run("the minor and * are both removed", func(t *testing.T) {
		result, violations := Apply(newBase("*", "Minister"), &Patch{Remove: removeMinors("Minister", "*")})
		assert.Nil(t, result)
		if assert.Len(t, violations, 1, "got %v", violations) {
			assert.Equal(t, "remove.kindDefs[0].minors[0]", violations[0].Path)
			assert.Contains(t, violations[0].Message,
				`kind Organization/Minister is still used by relationship "REPORTS_TO" pair Organization/Minister -> Region/country; remove that pair`)
		}
	})

	t.Run("removing the pair in the same patch", func(t *testing.T) {
		result, violations := Apply(newBase("Minister", "Department"), &Patch{
			Remove: PatchRemovals{
				KindDefs:      []KindDef{{Major: "Organization", Minors: []string{"Minister"}}},
				Relationships: []string{"REPORTS_TO"},
			},
		})
		if assert.Empty(t, violations) {
			assert.Equal(t, []string{"Department"}, findKindDef(result, "Organization").Minors)
			assert.Nil(t, result.AllowedPairs("REPORTS_TO"))
		}
	})
}

// A Major that declares "*" and a concrete minor, used through both: removing both minors
// orphans two endpoints, and both are reported in one go, whatever order the minors are listed
// in. Restoring the Major for the concrete endpoint must not hide the wildcard one, or add a
// second KindDef for the Major.
func TestApplyRemovingMinorUsedExactlyAndThroughWildcard(t *testing.T) {
	newBase := func() *Schema {
		return &Schema{
			KindDefs: []KindDef{
				{Major: "Organization", Minors: []string{"*", "Minister"}},
				{Major: "Region", Minors: []string{"country"}},
			},
			RelationshipDefs: []RelationshipDef{
				{Name: "REPORTS_TO", Endpoints: []Endpoint{{From: "Organization/Minister", To: "Region/country"}}},
				{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/*", To: "Region/country"}}},
			},
		}
	}
	removeMinors := func(minors ...string) PatchRemovals {
		return PatchRemovals{KindDefs: []KindDef{{Major: "Organization", Minors: minors}}}
	}

	for _, tc := range []struct {
		name         string
		minors       []string
		concretePath string
		wildcardPath string
	}{
		{"* listed first", []string{"*", "Minister"}, "remove.kindDefs[0].minors[1]", "remove.kindDefs[0].minors[1]"},
		{"Minister listed first", []string{"Minister", "*"}, "remove.kindDefs[0].minors[0]", "remove.kindDefs[0].minors[1]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, violations := Apply(newBase(), &Patch{Remove: removeMinors(tc.minors...)})
			assert.Nil(t, result)
			if assert.Len(t, violations, 2, "got %v", violations) {
				assert.Equal(t, tc.concretePath, violations[0].Path)
				assert.Contains(t, violations[0].Message, `relationship "REPORTS_TO" pair Organization/Minister -> Region/country`)
				assert.Equal(t, tc.wildcardPath, violations[1].Path)
				assert.Contains(t, violations[1].Message, `relationship "LOCATED_IN" pair Organization/* -> Region/country`)
			}
		})
	}

	t.Run("only the wildcard use is left", func(t *testing.T) {
		result, violations := Apply(newBase(), &Patch{Remove: PatchRemovals{
			KindDefs:      []KindDef{{Major: "Organization", Minors: []string{"*", "Minister"}}},
			Relationships: []string{"REPORTS_TO"},
		}})
		assert.Nil(t, result)
		if assert.Len(t, violations, 1, "got %v", violations) {
			assert.Contains(t, violations[0].Message, `relationship "LOCATED_IN" pair Organization/* -> Region/country`)
		}
	})

	// Adding a minor declares the Major again, so the wildcard endpoint is still allowed; only
	// the concrete one is reported.
	t.Run("a replacement minor is added", func(t *testing.T) {
		result, violations := Apply(newBase(), &Patch{
			Remove: removeMinors("*", "Minister"),
			Add:    PatchAdditions{KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Department"}}}},
		})
		assert.Nil(t, result)
		if assert.Len(t, violations, 1, "got %v", violations) {
			assert.Contains(t, violations[0].Message, `relationship "REPORTS_TO" pair Organization/Minister -> Region/country`)
		}
	})

	t.Run("a replacement minor is added and the concrete use removed", func(t *testing.T) {
		result, violations := Apply(newBase(), &Patch{
			Remove: PatchRemovals{
				KindDefs:      []KindDef{{Major: "Organization", Minors: []string{"*", "Minister"}}},
				Relationships: []string{"REPORTS_TO"},
			},
			Add: PatchAdditions{KindDefs: []KindDef{{Major: "Organization", Minors: []string{"Department"}}}},
		})
		if assert.Empty(t, violations) {
			assert.Equal(t, []string{"Department"}, findKindDef(result, "Organization").Minors)
			assert.Equal(t, []Endpoint{{From: "Organization/*", To: "Region/country"}}, result.AllowedPairs("LOCATED_IN"))
		}
	})
}

func TestApplyNilInputs(t *testing.T) {
	result, violations := Apply(nil, &Patch{})
	assert.Nil(t, result)
	if assert.Len(t, violations, 1) {
		assert.Equal(t, "there is no schema to patch", violations[0].Message)
	}

	result, violations = Apply(parseFixture(t, regionsGovernmentFixture), nil)
	assert.Nil(t, result)
	if assert.Len(t, violations, 1) {
		assert.Equal(t, "patch is required", violations[0].Message)
	}
}

func TestApplyDoesNotModifyBase(t *testing.T) {
	patches := map[string]Patch{
		"successful patch": {
			Description: ptr("changed"),
			Add: PatchAdditions{
				KindDefs:         []KindDef{{Major: "Region", Minors: []string{"new-minor"}}},
				RelationshipDefs: []RelationshipDef{{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/Minister", To: "Region/country"}}}},
			},
			Remove: PatchRemovals{
				KindDefs:         []KindDef{{Major: "Region", Minors: []string{"country-level-3+lk-local-government"}}},
				Relationships:    []string{"AS_LOCAL_GOVERNMENT"},
				RelationshipDefs: []RelationshipDef{{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/Government", To: "Region/country"}}}},
			},
		},
		"rejected patch": {
			Remove: PatchRemovals{RelationshipDefs: []RelationshipDef{
				{Name: "AS_DEPARTMENT", Endpoints: []Endpoint{{From: "Organization/Minister", To: "Organization/Department"}}},
			}},
		},
	}

	for name, patch := range patches {
		t.Run(name, func(t *testing.T) {
			base := parseFixture(t, regionsGovernmentFixture)
			Apply(base, &patch)
			assert.Equal(t, parseFixture(t, regionsGovernmentFixture), base)
		})
	}
}

func TestApplyResultDoesNotShareMemoryWithPatch(t *testing.T) {
	patch := Patch{Add: PatchAdditions{
		KindDefs: []KindDef{{Major: "Place", Minors: []string{"City"}}},
		RelationshipDefs: []RelationshipDef{
			{Name: "LOCATED_IN_CITY", Endpoints: []Endpoint{{From: "Organization/Department", To: "Place/City"}}},
		},
	}}
	result, violations := Apply(parseFixture(t, regionsGovernmentFixture), &patch)
	if !assert.Empty(t, violations) {
		return
	}

	patch.Add.KindDefs[0].Minors[0] = "changed"
	patch.Add.RelationshipDefs[0].Endpoints[0].To = "changed"

	assert.Equal(t, []string{"City"}, findKindDef(result, "Place").Minors)
	assert.Equal(t, "Place/City", result.AllowedPairs("LOCATED_IN_CITY")[0].To)
}

func TestParsePatch(t *testing.T) {
	body := `{
		"description": "Drop local government",
		"add": {
			"kindDefs": [{ "major": "Region", "minors": ["country-level-1+lk-western-province-special"] }],
			"relationshipDefs": [{ "name": "province", "endpoints": [{ "from": "Region/country", "to": "Region/country-level-1+lk-western-province-special" }] }]
		},
		"remove": {
			"kindDefs": [{ "major": "Region", "minors": ["country-level-3+lk-local-government"] }],
			"relationshipDefs": [{ "name": "LOCATED_IN", "endpoints": [{ "from": "Organization/Government", "to": "Region/country" }] }],
			"relationships": ["AS_LOCAL_GOVERNMENT"]
		}
	}`

	patch, err := ParsePatch([]byte(body))
	if !assert.NoError(t, err) {
		return
	}
	assert.Equal(t, ptr("Drop local government"), patch.Description)
	assert.Len(t, patch.Add.KindDefs, 1)
	assert.Len(t, patch.Add.RelationshipDefs, 1)
	assert.Equal(t, []KindDef{{Major: "Region", Minors: []string{"country-level-3+lk-local-government"}}}, patch.Remove.KindDefs)
	assert.Equal(t, []RelationshipDef{
		{Name: "LOCATED_IN", Endpoints: []Endpoint{{From: "Organization/Government", To: "Region/country"}}},
	}, patch.Remove.RelationshipDefs)
	assert.Equal(t, []string{"AS_LOCAL_GOVERNMENT"}, patch.Remove.Relationships)
}

// A missing or null description is nil (leave unchanged); "" is set (clear it).
func TestParsePatchDescription(t *testing.T) {
	tests := map[string]struct {
		body string
		want *string
	}{
		"missing":      {body: `{}`, want: nil},
		"null":         {body: `{"description": null}`, want: nil},
		"empty string": {body: `{"description": ""}`, want: ptr("")},
		"text":         {body: `{"description": "New"}`, want: ptr("New")},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			patch, err := ParsePatch([]byte(tc.body))
			if assert.NoError(t, err) {
				assert.Equal(t, tc.want, patch.Description)
			}
		})
	}
}

func TestParsePatchRejectsMalformedInput(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		expectErrorMsg string
	}{
		{"unknown top-level key", `{"description": "x", "remvoe": {"relationships": ["AS_PROVINCE"]}}`, `unknown field "remvoe"`},
		{"baseVersion is not a patch field", `{"baseVersion": 1}`, `unknown field "baseVersion"`},
		{"unknown key in add", `{"add": {"kindDef": [{"major": "Region", "minors": ["x"]}]}}`, `unknown field "kindDef"`},
		{"unknown key in remove", `{"remove": {"relationship": ["province"]}}`, `unknown field "relationship"`},
		{"old flat kinds removal", `{"remove": {"kinds": ["Region/country"]}}`, `unknown field "kinds"`},
		{"old flat endpoints removal", `{"remove": {"endpoints": [{"name": "LOCATED_IN", "from": "a/b", "to": "c/d"}]}}`, `unknown field "endpoints"`},
		{"unknown key in removed pair", `{"remove": {"relationshipDefs": [{"name": "LOCATED_IN", "endpoints": [{"form": "Region/country", "to": "Region/x"}]}]}}`, `unknown field "form"`},
		{"null", `null`, "document must be a JSON object, not null"},
		{"empty", ``, "document is empty"},
		{"trailing data", `{"description": "x"} {}`, "unexpected data after the JSON object"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			patch, err := ParsePatch([]byte(tt.body))
			assert.Nil(t, patch)
			if assert.Error(t, err) {
				assert.Contains(t, err.Error(), "invalid graph schema patch: ")
				assert.Contains(t, err.Error(), tt.expectErrorMsg)
			}
		})
	}
}

func TestCloneSchemaPreservesNilAndEmptySlices(t *testing.T) {
	empty := &Schema{
		KindDefs:         []KindDef{{Major: "Region", Minors: []string{}}},
		RelationshipDefs: []RelationshipDef{},
	}
	clone := cloneSchema(empty)
	assert.NotNil(t, clone.RelationshipDefs)
	assert.Empty(t, clone.RelationshipDefs)
	assert.NotNil(t, clone.KindDefs[0].Minors)
	assert.Equal(t, empty, clone)

	missing := &Schema{KindDefs: []KindDef{{Major: "Region"}}}
	clone = cloneSchema(missing)
	assert.Nil(t, clone.RelationshipDefs)
	assert.Nil(t, clone.KindDefs[0].Minors)
	assert.Equal(t, missing, clone)

	assert.Nil(t, cloneSchema(&Schema{}).KindDefs)
}

func TestCloneSchemaNil(t *testing.T) {
	assert.Nil(t, cloneSchema(nil))
}

func TestApplyEmptyPatchKeepsEmptyRelationshipDefsAsArray(t *testing.T) {
	base := &Schema{
		KindDefs:         []KindDef{{Major: "Region", Minors: []string{"country"}}},
		RelationshipDefs: []RelationshipDef{},
	}

	result, violations := Apply(base, &Patch{})
	if !assert.Empty(t, violations) {
		return
	}

	encoded, err := json.Marshal(result)
	if assert.NoError(t, err) {
		assert.Contains(t, string(encoded), `"relationshipDefs":[]`)
	}
}
