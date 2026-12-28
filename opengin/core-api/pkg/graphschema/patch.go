// Copyright 2025 Lanka Data Foundation
// SPDX-License-Identifier: Apache-2.0

package graphschema

import (
	"fmt"
	"slices"
	"sort"
)

// Patch is an atomic set of changes to a schema: everything in it is applied together, or the
// patch is rejected as a whole.
//
// Additions and removals use the same shapes as the schema (KindDef, RelationshipDef), so a
// block can be moved between add and remove, or copied from a schema. Removal has one extra
// list, Relationships, for removing a whole relationship by name without listing its pairs.
type Patch struct {
	// Description, when set, replaces the schema's description; an empty string clears it. When
	// nil (omitted or null in JSON), the description is left unchanged.
	Description *string        `json:"description,omitempty"`
	Add         PatchAdditions `json:"add"`
	Remove      PatchRemovals  `json:"remove"`
}

// PatchAdditions lists what a patch adds. A KindDef whose Major already exists adds its Minor
// kinds to that Major, and a RelationshipDef whose name already exists adds its endpoint pairs
// to that relationship.
type PatchAdditions struct {
	KindDefs         []KindDef         `json:"kindDefs,omitempty"`
	RelationshipDefs []RelationshipDef `json:"relationshipDefs,omitempty"`
}

// PatchRemovals lists what a patch removes, in the same shapes as PatchAdditions.
type PatchRemovals struct {
	// KindDefs removes the listed minors from existing Majors. Each entry must list at least one
	// minor. A Major left with no minors is removed.
	KindDefs []KindDef `json:"kindDefs,omitempty"`
	// RelationshipDefs removes the listed endpoint pairs from existing relationships. Each entry
	// must list at least one pair; to remove a whole relationship, use Relationships.
	RelationshipDefs []RelationshipDef `json:"relationshipDefs,omitempty"`
	// Relationships removes whole relationships by name, with all their pairs.
	Relationships []string `json:"relationships,omitempty"`
}

// Apply applies a patch to a copy of base and returns the resulting schema. The base schema is
// never modified.
//
// Removals are applied first (endpoint pairs, then whole relationships, then kinds), followed by
// additions, and the result is checked with Validate. Whether a removal leaves something an
// endpoint still needs (a removed minor's kind, a Major used through "Major/*" losing its last
// minor, or a relationship's last pair) is checked after the additions, so a patch can replace
// them in one go.
//
// If anything is wrong, Apply returns a nil schema and every violation found: patch violations
// have paths into the patch (e.g. "remove.kindDefs[0].minors[1]"), and violations from Validate have paths
// into the resulting schema.
func Apply(base *Schema, patch *Patch) (*Schema, []Violation) {
	if base == nil {
		return nil, []Violation{{Path: "", Message: "there is no schema to patch"}}
	}
	if patch == nil {
		return nil, []Violation{{Path: "", Message: "patch is required"}}
	}

	p := &patcher{
		schema:         cloneSchema(base),
		emptiedBy:      map[string]removal{},
		droppedMajors:  map[string]droppedMajor{},
		restoredMajors: map[string]bool{},
	}

	p.removePairs(patch.Remove.RelationshipDefs)
	p.removeRelationships(patch.Remove.Relationships)
	p.removeKinds(patch.Remove.KindDefs)
	p.addKindDefs(patch.Add.KindDefs)
	p.addRelationshipDefs(patch.Add.RelationshipDefs)
	p.checkRemovedKinds()
	p.checkDroppedMajors()
	p.checkEmptiedRelationships()

	if patch.Description != nil {
		p.schema.Description = *patch.Description
	}

	violations := append(p.violations, Validate(p.schema)...)
	if len(violations) > 0 {
		return nil, violations
	}
	return p.schema, nil
}

// patcher holds the schema being patched and the violations found so far.
type patcher struct {
	schema     *Schema
	violations []Violation
	// removals counts the pairs and minors removed so far, to report deferred violations in
	// patch order.
	removals int
	// emptiedBy records each relationship whose endpoint pairs were all removed, keyed by name,
	// with the removal of its last pair.
	emptiedBy map[string]removal
	// removedKinds records each concrete (non-"*") minor removed, in patch order.
	removedKinds []removedKind
	// droppedMajors records each Major whose last minor was removed, keyed by Major name.
	droppedMajors map[string]droppedMajor
	// restoredMajors records each dropped Major that checkRemovedKinds put back in the result, so
	// checkDroppedMajors does not mistake it for one an addition declared again.
	restoredMajors map[string]bool
}

// removedKind is a concrete minor that a patch removed.
type removedKind struct {
	removal
	major string
	minor string
}

// removal is one removed pair or minor whose effect is only judged after additions.
type removal struct {
	order int    // position among all removals in the patch
	path  string // where it is in the patch, e.g. "remove.relationshipDefs[0].endpoints[1]"
}

// droppedMajor is a Major that a patch removed by removing its last minor.
type droppedMajor struct {
	removal
	ref string // the last minor's kind reference, e.g. "Organization/Minister"
}

func (p *patcher) addViolation(path string, format string, args ...interface{}) {
	p.violations = append(p.violations, Violation{Path: path, Message: fmt.Sprintf(format, args...)})
}

func (p *patcher) findRelationship(name string) int {
	for i, relationshipDef := range p.schema.RelationshipDefs {
		if relationshipDef.Name == name {
			return i
		}
	}
	return -1
}

func (p *patcher) findKindDef(major string) int {
	for i, kindDef := range p.schema.KindDefs {
		if kindDef.Major == major {
			return i
		}
	}
	return -1
}

// removePairs removes the listed endpoint pairs from existing relationships. A relationship left
// with no pairs is only judged after additions (checkEmptiedRelationships), so a patch can
// replace a relationship's only pair.
func (p *patcher) removePairs(relationshipDefs []RelationshipDef) {
	for k, toRemove := range relationshipDefs {
		path := fmt.Sprintf("remove.relationshipDefs[%d]", k)

		if p.findRelationship(toRemove.Name) < 0 {
			p.addViolation(path+".name", "unknown relationship %q", toRemove.Name)
			continue
		}
		if len(toRemove.Endpoints) == 0 {
			p.addViolation(path+".endpoints",
				"no pairs listed; to remove the whole relationship %q, use remove.relationships", toRemove.Name)
			continue
		}

		for j, pair := range toRemove.Endpoints {
			pairPath := fmt.Sprintf("%s.endpoints[%d]", path, j)

			relationshipDef := &p.schema.RelationshipDefs[p.findRelationship(toRemove.Name)]
			index := slices.Index(relationshipDef.Endpoints, pair)
			if index < 0 {
				p.addViolation(pairPath, "relationship %q has no pair %s -> %s", toRemove.Name, pair.From, pair.To)
				continue
			}

			relationshipDef.Endpoints = append(relationshipDef.Endpoints[:index], relationshipDef.Endpoints[index+1:]...)
			p.removals++
			if len(relationshipDef.Endpoints) == 0 {
				p.emptiedBy[toRemove.Name] = removal{order: p.removals, path: pairPath}
			}
		}
	}
}

func (p *patcher) removeRelationships(names []string) {
	for k, name := range names {
		i := p.findRelationship(name)
		if i < 0 {
			p.addViolation(fmt.Sprintf("remove.relationships[%d]", k), "unknown relationship %q", name)
			continue
		}
		p.schema.RelationshipDefs = append(p.schema.RelationshipDefs[:i], p.schema.RelationshipDefs[i+1:]...)
	}
}

// removeKinds removes the listed minors. Whether an endpoint still needs one is checked after
// additions (checkRemovedKinds and checkDroppedMajors).
func (p *patcher) removeKinds(kindDefs []KindDef) {
	for k, toRemove := range kindDefs {
		path := fmt.Sprintf("remove.kindDefs[%d]", k)
		major := toRemove.Major

		if p.findKindDef(major) < 0 {
			p.addViolation(path+".major", "unknown Major %q", major)
			continue
		}
		if len(toRemove.Minors) == 0 {
			p.addViolation(path+".minors",
				"no minors listed; list the minors of %q to remove (removing all of them removes the Major)", major)
			continue
		}

		for j, minor := range toRemove.Minors {
			minorPath := fmt.Sprintf("%s.minors[%d]", path, j)
			ref := FormatKindRef(major, minor)

			// Looked up again for each minor: removing the last minor removes the Major.
			i := p.findKindDef(major)
			index := -1
			if i >= 0 {
				index = slices.Index(p.schema.KindDefs[i].Minors, minor)
			}
			if index < 0 {
				p.addViolation(minorPath, "unknown kind %s", ref)
				continue
			}

			kindDef := &p.schema.KindDefs[i]
			kindDef.Minors = append(kindDef.Minors[:index], kindDef.Minors[index+1:]...)
			p.removals++
			// Whether a removed concrete minor is still needed by an endpoint is judged after
			// additions (checkRemovedKinds): a "*" on the Major, or an addition in the same patch,
			// can keep its kind declared. The "*" minor itself is not recorded: its reference,
			// "Major/*", is a wildcard that needs only the Major (checkDroppedMajors), and
			// references that only "*" allowed (e.g. "Person/Anything") are checked by Validate.
			if minor != AnyMinor {
				p.removedKinds = append(p.removedKinds, removedKind{
					removal: removal{order: p.removals, path: minorPath}, major: major, minor: minor,
				})
			}
			if len(kindDef.Minors) == 0 {
				p.schema.KindDefs = append(p.schema.KindDefs[:i], p.schema.KindDefs[i+1:]...)
				p.droppedMajors[major] = droppedMajor{removal: removal{order: p.removals, path: minorPath}, ref: ref}
			}
		}
	}
}

// findEndpointUsing describes the first endpoint with a side exactly equal to ref.
func (p *patcher) findEndpointUsing(ref string) (string, bool) {
	for _, relationshipDef := range p.schema.RelationshipDefs {
		for _, endpoint := range relationshipDef.Endpoints {
			for _, side := range []string{endpoint.From, endpoint.To} {
				if side == ref {
					return fmt.Sprintf("relationship %q pair %s -> %s", relationshipDef.Name, endpoint.From, endpoint.To), true
				}
			}
		}
	}
	return "", false
}

func (p *patcher) addKindDefs(kindDefs []KindDef) {
	for k, kindDef := range kindDefs {
		i := p.findKindDef(kindDef.Major)
		if kindDef.Major == "" || i < 0 {
			// A new Major (or one with no name, which Validate reports).
			p.schema.KindDefs = append(p.schema.KindDefs, KindDef{
				Major:  kindDef.Major,
				Minors: slices.Clone(kindDef.Minors),
			})
			continue
		}

		existing := &p.schema.KindDefs[i]
		for j, minor := range kindDef.Minors {
			if slices.Index(existing.Minors, minor) >= 0 {
				p.addViolation(fmt.Sprintf("add.kindDefs[%d].minors[%d]", k, j),
					"kind %s is already declared", FormatKindRef(kindDef.Major, minor))
				continue
			}
			existing.Minors = append(existing.Minors, minor)
		}
	}
}

func (p *patcher) addRelationshipDefs(relationshipDefs []RelationshipDef) {
	for k, relationshipDef := range relationshipDefs {
		i := p.findRelationship(relationshipDef.Name)
		if relationshipDef.Name == "" || i < 0 {
			// A new relationship (or one with no name, which Validate reports).
			p.schema.RelationshipDefs = append(p.schema.RelationshipDefs, RelationshipDef{
				Name:      relationshipDef.Name,
				Endpoints: slices.Clone(relationshipDef.Endpoints),
			})
			continue
		}

		existing := &p.schema.RelationshipDefs[i]
		for j, endpoint := range relationshipDef.Endpoints {
			if slices.Index(existing.Endpoints, endpoint) >= 0 {
				p.addViolation(fmt.Sprintf("add.relationshipDefs[%d].endpoints[%d]", k, j),
					"relationship %q already has the pair %s -> %s", relationshipDef.Name, endpoint.From, endpoint.To)
				continue
			}
			existing.Endpoints = append(existing.Endpoints, endpoint)
		}
	}
}

// checkRemovedKinds reports removed minors whose exact kind reference ("Organization/Minister")
// an endpoint still uses, unless the result still declares that kind: the minor was added back,
// or the Major lists "*". The minor is put back in the result so Validate does not report the
// endpoint a second time; if that recreates a dropped Major, it is recorded in restoredMajors.
func (p *patcher) checkRemovedKinds() {
	for _, removed := range p.removedKinds {
		if p.kindDeclared(removed.major, removed.minor) {
			continue
		}
		ref := FormatKindRef(removed.major, removed.minor)
		user, found := p.findEndpointUsing(ref)
		if !found {
			continue
		}
		p.addViolation(removed.path,
			"kind %s is still used by %s; remove that pair or relationship in the same patch", ref, user)

		if i := p.findKindDef(removed.major); i >= 0 {
			p.schema.KindDefs[i].Minors = append(p.schema.KindDefs[i].Minors, removed.minor)
		} else {
			p.schema.KindDefs = append(p.schema.KindDefs, KindDef{Major: removed.major, Minors: []string{removed.minor}})
			p.restoredMajors[removed.major] = true
		}
	}
}

// kindDeclared reports whether the schema declares major/minor: the Major lists the minor or "*".
func (p *patcher) kindDeclared(major string, minor string) bool {
	i := p.findKindDef(major)
	if i < 0 {
		return false
	}
	minors := p.schema.KindDefs[i].Minors
	return slices.Contains(minors, minor) || slices.Contains(minors, AnyMinor)
}

// checkDroppedMajors reports Majors that the patch removed (by removing their last minor) while
// an endpoint still uses them through "Major/*", unless an addition in the same patch declared
// the Major again. A Major that checkRemovedKinds put back still gets this check, since that was
// not a replacement. The Major is put back in the result (if it is not back already) so Validate
// does not report the wildcard endpoint a second time.
func (p *patcher) checkDroppedMajors() {
	majors := make([]string, 0, len(p.droppedMajors))
	for major := range p.droppedMajors {
		majors = append(majors, major)
	}
	// report in patch order
	sort.Slice(majors, func(a, b int) bool {
		return p.droppedMajors[majors[a]].order < p.droppedMajors[majors[b]].order
	})

	for _, major := range majors {
		restored := p.restoredMajors[major]
		if p.findKindDef(major) >= 0 && !restored {
			continue
		}
		dropped := p.droppedMajors[major]
		user, found := p.findEndpointUsing(FormatKindRef(major, AnyMinor))
		if !found {
			continue
		}
		p.addViolation(dropped.path,
			"kind %s is still used by %s, as it is the last minor of %s; "+
				"add a replacement minor or remove that pair or relationship in the same patch",
			dropped.ref, user, major)
		if restored {
			// Already back in the result; a second KindDef would be a duplicate Major.
			continue
		}
		_, minor, _ := ParseKindRef(dropped.ref)
		p.schema.KindDefs = append(p.schema.KindDefs, KindDef{Major: major, Minors: []string{minor}})
	}
}

// checkEmptiedRelationships reports relationships left with no endpoint pairs because the patch
// removed them all, without removing the relationship itself or adding a replacement pair. The
// empty relationship is dropped from the result so Validate does not report it a second time.
func (p *patcher) checkEmptiedRelationships() {
	names := make([]string, 0, len(p.emptiedBy))
	for name := range p.emptiedBy {
		names = append(names, name)
	}
	// report in patch order
	sort.Slice(names, func(a, b int) bool { return p.emptiedBy[names[a]].order < p.emptiedBy[names[b]].order })

	for _, name := range names {
		i := p.findRelationship(name)
		if i < 0 || len(p.schema.RelationshipDefs[i].Endpoints) > 0 {
			continue
		}
		p.addViolation(p.emptiedBy[name].path,
			"removes the last pair of relationship %q; use remove.relationships instead", name)
		p.schema.RelationshipDefs = append(p.schema.RelationshipDefs[:i], p.schema.RelationshipDefs[i+1:]...)
	}
}

// cloneSchema returns a deep copy of s, so patching never changes the caller's schema. A nil
// schema is cloned as nil.
func cloneSchema(s *Schema) *Schema {
	if s == nil {
		return nil
	}
	clone := &Schema{Description: s.Description}

	// Keep nil and empty slices distinct, so the clone serializes exactly like the original
	// (null vs []). The inner slices keep it through slices.Clone.
	if s.KindDefs != nil {
		clone.KindDefs = make([]KindDef, 0, len(s.KindDefs))
	}
	if s.RelationshipDefs != nil {
		clone.RelationshipDefs = make([]RelationshipDef, 0, len(s.RelationshipDefs))
	}

	for _, kindDef := range s.KindDefs {
		clone.KindDefs = append(clone.KindDefs, KindDef{
			Major:  kindDef.Major,
			Minors: slices.Clone(kindDef.Minors),
		})
	}
	for _, relationshipDef := range s.RelationshipDefs {
		clone.RelationshipDefs = append(clone.RelationshipDefs, RelationshipDef{
			Name:      relationshipDef.Name,
			Endpoints: slices.Clone(relationshipDef.Endpoints),
		})
	}
	return clone
}
