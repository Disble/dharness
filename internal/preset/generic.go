package preset

import (
	"fmt"

	"github.com/Disble/dharness/internal/project"
)

// generic is the preset every project that matches nothing else falls back
// to. It exists so "today's behaviour" is one preset among several rather
// than a special case reachable only through absence.
//
// Its manifest was empty when it was introduced, which is what made the
// golden pin's byte-identity claim provable through the whole registry
// refactor: no framework, no contribution, no change. It is where dharness's
// framework-independent opinions belong, so the first of them landing here is
// the mechanism working rather than the claim breaking — and the frozen
// golden is what made that change impossible to ship unnoticed.
type generic struct{}

func (generic) ID() string   { return "generic" }
func (generic) Scope() Scope { return Root }

// dharness's cross-cutting opinion about how fallow should look for
// duplication, expressed with fallow's own keys rather than with anything
// dharness invented — this is configuration, not a feature.
//
// Each of the seven departs from a fallow default, measured on 4.0.1. A key
// that only restated a default would be noise every adopting repository has
// to maintain and re-read whenever fallow adds a rule, which is why the
// defensive nine-rule pin that once sat beside this was dropped: if a default
// changes, that shows up in fallow's changelog, not in a file of ours that
// says nothing.
//
//	mode                   fallow: "exact"  → dharness: "loose"
//	minOccurrences         fallow: 2        → dharness: 3
//	threshold              fallow: none     → dharness: 3
//	consistentIdentifiers  fallow: true     → dharness: false (in loose mode)
//	tests.ignore           fallow: true     → dharness: false
//	ignoreSymlinks         fallow: true     → dharness: false
//	ignore                 fallow: none     → dharness: v3's test patterns
//
// v4 renamed the key from `duplicates` and replaced v3's "semantic" mode; it
// rejects either old spelling with exit 2. "loose" without consistent
// identifiers is what matches what "semantic" matched. ignoreSymlinks keeps
// v3's own default. ignore and tests.ignore keep the files v3 measured: it
// skipped *.test.*, *.spec.*, __tests__ and __mocks__ but read test/ and
// tests/, while v4 leaves every test file out unless told otherwise. Without
// the patterns an upgrade alone took a real project from 2.9% to 15.2%.
//
// Loose compares structure rather than text, so it still finds the
// copy-paste that has since diverged — which is the copy-paste that survives
// review. Two occurrences is usually coincidence and three is a pattern, so
// the floor keeps the report to patterns worth reading; it does not bound what
// the ceiling measures, and a pair-only match that never reaches the floor can
// still count against it. Nor is a structural match a verdict: it covers
// declarations that share a shape but no logic, so a reported group is a
// candidate to read.
//
// Three per cent is borrowed from the SonarQube quality gate this repository
// already answers to, and the number is only half the story: the two tools
// measure different things by different algorithms, so this is a companion
// signal rather than the same gate expressed twice. It is worth having anyway
// — a project that never asks the question gets no answer from either.
//
// It travels as a manifest fact rather than sitting in the owned file's
// skeleton, and that placement is load-bearing: fallow's `extends` merges
// this object field by field, so a project declaring only `mode` silently
// keeps dharness's `minOccurrences` and `threshold` — the half-override
// survives rather than being discarded whole. Only a contributed key joins
// boundariesOwnerStep's candidate set, and only a candidate gets reported
// rather than vanishing.
const (
	duplicationMode        = "loose"
	duplicationOccurrences = 3
	duplicationCeiling     = 3
)

// Detect always matches. There is nothing to read, and nothing it could
// fail to find: generic is the answer once nothing else has one, and it is
// where dharness's framework-independent opinions live.
func (generic) Detect(project.Project) (Match, bool) {
	return Match{
		ID:       "generic",
		Scope:    Root,
		Evidence: "no framework signal matched",
		Manifest: Manifest{
			Schema: Schema,
			Facts: []Fact{{
				Key: "duplication",
				Value: map[string]any{
					"mode":           duplicationMode,
					"minOccurrences": duplicationOccurrences,
					"threshold":      duplicationCeiling,
					"normalization":  map[string]any{"consistentIdentifiers": false},
					"tests":          map[string]any{"ignore": false},
					"ignoreSymlinks": false,
					"ignore":         []string{"**/*.test.*", "**/*.spec.*", "**/__tests__/**", "**/__mocks__/**"},
				},
				Because: fmt.Sprintf(
					"dharness compares structure rather than text (mode %q), raises fallow's minimum number of occurrences before a clone group is reported to %d, and caps duplication at %d%%. fallow's own defaults are exact, 2 and no limit, so all three are departures rather than restatements. The other four settings keep the scope fallow 3 had: names need not be renamed consistently for two blocks to match, symlinked paths and test/ directories count, and *.test.*, *.spec.*, __tests__ and __mocks__ do not. The floor is about the report rather than the ceiling: two occurrences is usually coincidence where three is a pattern. Those values come with two limits: the occurrence floor decides which groups are reported, not the percentage the ceiling measures, so a pair that never reaches that floor can still count against the ceiling; and a structural match covers declarations that share a shape but no logic, so a reported group is a candidate to read rather than a verdict. That ceiling is borrowed from the SonarQube gate this toolchain already answers to — different algorithms, so they corroborate a signal rather than repeat each other",
					duplicationMode, duplicationOccurrences, duplicationCeiling),
			}},
		},
	}, true
}
