package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Disble/dharness/internal/preset"
	"github.com/Disble/dharness/internal/project"
	"github.com/Disble/dharness/internal/report"
	"github.com/Disble/dharness/internal/runner"
	"github.com/Disble/dharness/internal/tool"
)

// stubMatch builds a preset.Match with one fact, for tests that need to
// simulate a matched preset without depending on the real registry — which,
// until slice 5 registers a framework preset, contributes nothing beyond
// generic's empty manifest.
func stubMatch(id string, scope preset.Scope, key string, value any, because string) preset.Match {
	return preset.Match{ID: id, Scope: scope, Manifest: preset.Manifest{
		Schema: preset.Schema,
		Facts:  []preset.Fact{{Key: key, Value: value, Because: because}},
	}}
}

// stepIDPresent reports whether steps contains one whose ID matches id —
// used to assert a step's presence or absence in Pending() without depending
// on Plan()'s exact index.
func stepIDPresent(steps []Step, id string) bool {
	for _, step := range steps {
		if step.ID() == id {
			return true
		}
	}
	return false
}

// writeLocalFallowBinary creates the file p.LocalBinary(tool.Fallow) looks
// for, in the platform-specific shape npm actually writes: a .cmd shim on
// Windows, a plain file everywhere else — the same fixture shape
// internal/cli's own tests already use for a locally installed tool. Its
// contents never run; runner.Run is always seamed in these tests.
func writeLocalFallowBinary(t *testing.T, source string) {
	t.Helper()
	name := "fallow"
	if runtime.GOOS == "windows" {
		name = "fallow.cmd"
	}
	path := filepath.Join(source, "node_modules", ".bin", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestCollisionNamesEveryContributedKeyTheProjectDeclares pins the widened
// step's whole contract: every colliding key is named, and a key the
// project never declared is never mentioned. It uses a real preset match
// (wails) rather than a stub, because design.md Decision 4 wires this slice
// so describeBoundaries/delegateBoundaries's non-empty branch renders from
// Collisions(p) — which resolves matches through preset.Resolve(p), not
// through whatever a caller happens to pass — so a stub matches slice is no
// longer reachable from that branch at all. entryPointsLikeKey exercises
// the "never mentioned" half without depending on a second real preset.
func TestCollisionNamesEveryContributedKeyTheProjectDeclares(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "wails.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeProjectFallow(t, root, `{"boundaries":{"zones":[]},"ignorePatterns":["dist/**"]}`)
	p := project.Project{Root: root, Source: root}

	colliding, _ := boundaryCollision(p)
	if len(colliding) != 2 {
		t.Fatalf("boundaryCollision() = %v, want exactly 2 colliding keys (boundaries, ignorePatterns)", colliding)
	}

	rendered := renderCollisions(Collisions(p))
	why := delegateBoundaries(p, colliding)
	describe := describeBoundaries(p, colliding)

	if why != rendered {
		t.Errorf("delegateBoundaries() = %q, want renderCollisions(Collisions(p)) = %q (the report's collision rendering and the delegated reason must not drift apart)", why, rendered)
	}
	if describe != rendered {
		t.Errorf("describeBoundaries() = %q, want renderCollisions(Collisions(p)) = %q", describe, rendered)
	}

	for _, key := range colliding {
		if !strings.Contains(rendered, key) {
			t.Errorf("rendered collision prose omits colliding key %q:\n%s", key, rendered)
		}
	}
	if strings.Contains(rendered, "entryPoints") {
		t.Errorf("rendered collision prose mentions entryPoints, which the project never declared:\n%s", rendered)
	}
}

// TestDelegatedCollisionMatchesTheComputedReportValue pins step-delegation's
// added requirement: boundariesOwnerStep's delegation hands back the same
// structured Collision value the report is rendered from, not a
// pre-rendered prose string a second, independent renderer could drift
// away from. Asserted for a single colliding key — the "boundaries" fixture
// every other boundariesOwnerStep test already uses, so this test isolates
// the byte-for-byte equality rather than the multi-key case above.
func TestDelegatedCollisionMatchesTheComputedReportValue(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}
	writeProjectFallow(t, root, `{"extends":["./.dharness/fallow.jsonc"],"boundaries":{"zones":[]}}`)

	why, ok := (boundariesOwnerStep{}).Delegated(p)
	if !ok {
		t.Fatal("Delegated() ok = false; a real collision must delegate")
	}

	want := renderCollisions(Collisions(p))
	if why != want {
		t.Errorf("Delegated() why = %q, want renderCollisions(Collisions(p)) = %q", why, want)
	}
}

// TestBoundariesOwnerStepIDMakesNoArchitectureClaim pins spec's amended
// requirement (a) by content, not exact wording: ID() takes no
// project.Project, so it cannot know whether this project declares one
// architecture, two, or none — the string it returns must not claim two
// regardless.
func TestBoundariesOwnerStepIDMakesNoArchitectureClaim(t *testing.T) {
	id := (boundariesOwnerStep{}).ID()
	if strings.Contains(id, "two architectures") || strings.Contains(id, "architectures this project declares") {
		t.Errorf("ID() = %q, still asserts an architecture claim it cannot back", id)
	}
}

// TestBoundariesFallbackConstantsStayByteIdentical guards design.md
// Decision 6's "six lines is the complete golden impact" claim: the generic
// golden fixtures render a project where collidingKeys is always empty, so
// describeBoundaries/delegateBoundaries reach only these two fallback
// constants. If either changes by even one byte, the six-line figure is no
// longer true and every golden fixture needs re-measuring, not just line 26.
func TestBoundariesFallbackConstantsStayByteIdentical(t *testing.T) {
	const wantDescribe = "Move the zones and rules from %s into %s, or delete the block dharness\nowns and keep the project's. Either is a valid answer; both at once is not,\nbecause the two blocks merge field by field and a zone the other one removed\ncan still be referenced."
	const wantWhy = "%s declares its own `boundaries`, and fallow's `extends` merges that key\nfield by field while replacing each array in it whole — so the project's\n`zones` can be in force while dharness's `rules` still are, and neither side\nsays which combination you got."

	if boundariesFallbackDescribe != wantDescribe {
		t.Errorf("boundariesFallbackDescribe changed:\ngot  %q\nwant %q", boundariesFallbackDescribe, wantDescribe)
	}
	if boundariesFallbackWhy != wantWhy {
		t.Errorf("boundariesFallbackWhy changed:\ngot  %q\nwant %q", boundariesFallbackWhy, wantWhy)
	}
}

// TestResolvedConfigShortCircuitsOnNoLocalBinary pins the measurement's
// first exit: with no local fallow binary, resolvedConfig never builds a
// subprocess at all — the cheapest of the absence rows, and the one that
// costs nothing.
func TestResolvedConfigShortCircuitsOnNoLocalBinary(t *testing.T) {
	var commands []runner.Command
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, _, _ io.Writer) error {
		commands = append(commands, cmd)
		return nil
	}))

	root := t.TempDir()
	p := project.Project{Root: root, Source: root}

	resolved, ok := resolvedConfig(p)
	if ok {
		t.Error("resolvedConfig() ok = true with no local fallow binary")
	}
	if resolved != nil {
		t.Errorf("resolvedConfig() = %v, want nil", resolved)
	}
	if len(commands) != 0 {
		t.Errorf("resolvedConfig() ran %d commands with no local binary, want 0: %v", len(commands), commands)
	}
}

// TestResolvedConfigShortCircuitsOnExit3 pins the exit-3 short circuit
// itself: the --format json call must never run once --path answers "no
// config at all". Asserted on command count, not merely on the result, so a
// mutant that runs both commands and still lands on absence through the
// unmarshal failure cannot survive (design.md's named mutation risk).
func TestResolvedConfigShortCircuitsOnExit3(t *testing.T) {
	root := t.TempDir()
	writeLocalFallowBinary(t, root)
	p := project.Project{Root: root, Source: root}

	var commands []runner.Command
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, _, _ io.Writer) error {
		commands = append(commands, cmd)
		return &runner.ExitError{Command: "fallow", Code: 3}
	}))

	resolved, ok := resolvedConfig(p)
	if ok {
		t.Error("resolvedConfig() ok = true after a --path exit 3")
	}
	if resolved != nil {
		t.Errorf("resolvedConfig() = %v, want nil", resolved)
	}
	if len(commands) != 1 {
		t.Fatalf("resolvedConfig() ran %d commands after exit 3, want exactly 1 (--format json must never run): %v", len(commands), commands)
	}
	if !slices.Contains(commands[0].Args, "--path") {
		t.Errorf("the one command run was %v, want the --path probe", commands[0].Args)
	}
}

// TestResolvedConfigAbsenceHasOneShape covers the two remaining failure
// modes at resolvedConfig's own layer, beyond the no-local-binary and
// exit-3 cases pinned above: a non-zero, non-3 --path exit, and --format
// json succeeding but returning stdout that does not parse as JSON. Every
// row: absent, never fabricated.
func TestResolvedConfigAbsenceHasOneShape(t *testing.T) {
	cases := []struct {
		name string
		run  func(cmd runner.Command, stdout io.Writer) error
	}{
		{
			name: "non-zero, non-3 exit from --path",
			run: func(cmd runner.Command, _ io.Writer) error {
				if slices.Contains(cmd.Args, "--path") {
					return &runner.ExitError{Command: "fallow", Code: 2}
				}
				return nil
			},
		},
		{
			name: "non-JSON stdout from --format json",
			run: func(cmd runner.Command, stdout io.Writer) error {
				if slices.Contains(cmd.Args, "--format") {
					_, _ = io.WriteString(stdout, "not json")
				}
				return nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeLocalFallowBinary(t, root)
			p := project.Project{Root: root, Source: root}

			t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, _ io.Writer) error {
				return tc.run(cmd, stdout)
			}))

			resolved, ok := resolvedConfig(p)
			if ok {
				t.Error("resolvedConfig() ok = true, want false")
			}
			if resolved != nil {
				t.Errorf("resolvedConfig() = %v, want nil", resolved)
			}
		})
	}
}

// TestResolvedConfigSucceedsAfterExit0Probe pins the success path: a config
// present, a clean --path probe, and --format json invoked exactly once,
// its resolved map becoming the return value.
func TestResolvedConfigSucceedsAfterExit0Probe(t *testing.T) {
	root := t.TempDir()
	writeLocalFallowBinary(t, root)
	p := project.Project{Root: root, Source: root}

	var jsonCalls int
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, _ io.Writer) error {
		if slices.Contains(cmd.Args, "--path") {
			return nil
		}
		jsonCalls++
		_, _ = io.WriteString(stdout, `{"duplication":{"threshold":3}}`)
		return nil
	}))

	resolved, ok := resolvedConfig(p)
	if !ok {
		t.Fatal("resolvedConfig() ok = false, want true")
	}
	if jsonCalls != 1 {
		t.Errorf("--format json ran %d times, want exactly 1", jsonCalls)
	}
	raw, present := resolved["duplication"]
	if !present {
		t.Fatal(`resolvedConfig() map has no "duplication" key`)
	}
	if string(raw) != `{"threshold":3}` {
		t.Errorf(`resolvedConfig()["duplication"] = %s, want {"threshold":3}`, raw)
	}
}

// TestCollisionsComputesEachKeyOnce pins "a collision is computed once and
// rendered from that one value in both views" at the computation layer: two
// colliding keys through the real preset registry (a wails-matched project
// whose own config also declares boundaries), each producing exactly one
// report.Collision. Ours is always populated from the dharness-owned value;
// Effective and Theirs.Value are populated only when the resolve actually
// succeeds — exercised for both outcomes, since a stub that always resolved
// could not tell the two apart.
func TestCollisionsComputesEachKeyOnce(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "wails.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeProjectFallow(t, root, `{"boundaries":{"zones":[]},"ignorePatterns":["dist/**"]}`)
	p := project.Project{Root: root, Source: root}

	// Absent case: no local fallow binary at all.
	absent := Collisions(p)
	if len(absent) != 2 {
		t.Fatalf("Collisions() returned %d entries, want 2: %+v", len(absent), absent)
	}
	for _, c := range absent {
		if c.ID != "sync:collision/"+c.Key {
			t.Errorf("collision %q: ID = %q, want sync:collision/%s", c.Key, c.ID, c.Key)
		}
		if c.Ours.Value == nil {
			t.Errorf("collision %q: Ours.Value is nil, want the dharness-owned value", c.Key)
		}
		if c.Effective != nil || c.Theirs.Value != nil {
			t.Errorf("collision %q: Effective/Theirs.Value populated with no local fallow binary to resolve them", c.Key)
		}
	}

	// Present case: a stubbed local binary resolves both keys.
	writeLocalFallowBinary(t, root)
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, _ io.Writer) error {
		if slices.Contains(cmd.Args, "--format") {
			_, _ = io.WriteString(stdout, `{"boundaries":{"zones":[]},"ignorePatterns":["dist/**"]}`)
		}
		return nil
	}))

	resolved := Collisions(p)
	if len(resolved) != 2 {
		t.Fatalf("Collisions() (resolved) returned %d entries, want 2: %+v", len(resolved), resolved)
	}
	for _, c := range resolved {
		if c.Theirs.Value == nil {
			t.Errorf("collision %q: Theirs.Value is nil after a successful resolve", c.Key)
		}
		if c.Effective == nil {
			t.Errorf("collision %q: Effective is nil after a successful resolve", c.Key)
		}
	}
}

// TestCollisionsClassifiesEffectiveByFieldsNotWholeValue pins the measured
// semantics of fallow's `extends` (2026-10-02, fallow 3.14.0 and the current
// release behaving identically): an object-valued key merges field by field,
// so a partially overridden object equals neither side. The rule this
// replaces compared the resolved value against dharness's whole value by
// bytes, and answered "theirs" for every non-equal case — reporting the
// project's value as effective while dharness's fields were demonstrably
// still in force.
//
// Arrays and scalars are replaced whole, so they admit no mixture and keep
// the byte comparison; that is why the table carries one row per non-object
// shape. The not-measured row asserts the honest absence: no local fallow
// binary means Effective stays nil rather than guessing a side.
func TestCollisionsClassifiesEffectiveByFieldsNotWholeValue(t *testing.T) {
	cases := []struct {
		name     string
		declared string
		resolved string // "" means fallow was never asked: no local binary
		want     *string
	}{
		{
			name:     "every dharness field kept",
			declared: `{"duplication":{"mode":"exact"}}`,
			resolved: `{"duplication":{"ignore":["**/*.test.*","**/*.spec.*","**/__tests__/**","**/__mocks__/**"],"ignoreSymlinks":false,"minOccurrences":3,"mode":"loose","normalization":{"consistentIdentifiers":false},"tests":{"ignore":false},"threshold":3}}`,
			want:     stringPtr("ours"),
		},
		{
			name:     "a mix of kept and lost fields",
			declared: `{"duplication":{"mode":"exact"}}`,
			resolved: `{"duplication":{"ignore":["**/*.test.*","**/*.spec.*","**/__tests__/**","**/__mocks__/**"],"ignoreSymlinks":false,"minOccurrences":3,"mode":"exact","normalization":{"consistentIdentifiers":false},"tests":{"ignore":false},"threshold":3}}`,
			want:     stringPtr("mixed"),
		},
		{
			// The defect measured with the real binary: fallow resolves
			// dharness's own `threshold: 3` into the same number spelled
			// `3.0`, and comparing the two spellings read a fully kept
			// declaration as a mixture.
			name:     "the same number written another way",
			declared: `{"duplication":{"mode":"exact"}}`,
			resolved: `{"duplication":{"ignore":["**/*.test.*","**/*.spec.*","**/__tests__/**","**/__mocks__/**"],"ignoreSymlinks":false,"minOccurrences":3,"mode":"loose","normalization":{"consistentIdentifiers":false},"tests":{"ignore":false},"threshold":3.0}}`,
			want:     stringPtr("ours"),
		},
		{
			name:     "every dharness field lost",
			declared: `{"duplication":{"mode":"exact"}}`,
			resolved: `{"duplication":{"ignore":[],"ignoreSymlinks":true,"minOccurrences":1,"mode":"exact","normalization":{},"tests":{"ignore":true},"threshold":1}}`,
			want:     stringPtr("theirs"),
		},
		{
			name:     "fallow was never asked",
			declared: `{"duplication":{"mode":"exact"}}`,
			want:     nil,
		},
		{
			// fallow answered and the answer does not carry the key at
			// all — the third way a collision can end up unmeasured,
			// distinct from never asking: Effective must stay nil here
			// too, and this row walks Collisions' own present/missing
			// branch rather than the no-binary branch the row above
			// covers.
			name:     "fallow answered without the key",
			declared: `{"duplication":{"mode":"exact"}}`,
			resolved: `{"ignorePatterns":["dist/**"]}`,
			want:     nil,
		},
		{
			name:     "an array replaced by an equal array",
			declared: `{"ignorePatterns":["frontend/wailsjs/**"]}`,
			resolved: `{"ignorePatterns":["frontend/wailsjs/**"]}`,
			want:     stringPtr("ours"),
		},
		{
			name:     "an array replaced by a different array",
			declared: `{"ignorePatterns":["frontend/wailsjs/**"]}`,
			resolved: `{"ignorePatterns":["dist/**"]}`,
			want:     stringPtr("theirs"),
		},
		{
			name:     "a scalar against a resolved object",
			declared: `{"boundaries":{"zones":[]}}`,
			resolved: `{"boundaries":{"zones":["src"]}}`,
			want:     stringPtr("theirs"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "wails.json"), []byte("{}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			writeProjectFallow(t, root, tc.declared)
			p := project.Project{Root: root, Source: root}

			if tc.resolved != "" {
				writeLocalFallowBinary(t, root)
				t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, _ io.Writer) error {
					if slices.Contains(cmd.Args, "--format") {
						_, _ = io.WriteString(stdout, tc.resolved)
					}
					return nil
				}))
			}

			collisions := Collisions(p)
			if len(collisions) != 1 {
				t.Fatalf("Collisions() = %+v, want exactly 1", collisions)
			}
			got := collisions[0].Effective

			switch {
			case tc.want == nil && got != nil:
				t.Errorf("Effective = %q, want nil: a value that was never measured must not be classified", *got)
			case tc.want != nil && got == nil:
				t.Errorf("Effective = nil, want %q", *tc.want)
			case tc.want != nil && *got != *tc.want:
				t.Errorf("Effective = %q, want %q", *got, *tc.want)
			}
		})
	}
}

// stringPtr is the table's own pointer literal for the *string Collision
// carries, so a wanted "ours"/"theirs"/"mixed" and a wanted nil read the
// same way in the source.
func stringPtr(value string) *string { return &value }

// TestCollisionsOursNamesTheOwnedFallowPath pins gap 10 from the team
// lead's measured run: Collision.Ours.Path must name the file dharness owns
// (.dharness/fallow.jsonc), never an empty string — a reader cannot act on
// "dharness: <value>" with nowhere to look.
func TestCollisionsOursNamesTheOwnedFallowPath(t *testing.T) {
	root := t.TempDir()
	writeProjectFallow(t, root, `{"boundaries":{"zones":[]}}`)
	p := project.Project{Root: root, Source: root}

	collisions := Collisions(p)
	if len(collisions) != 1 {
		t.Fatalf("Collisions() = %+v, want exactly 1", collisions)
	}
	want := filepath.ToSlash(filepath.Join(project.Dir, ownedFallow))
	if collisions[0].Ours.Path != want {
		t.Errorf("Ours.Path = %q, want %q", collisions[0].Ours.Path, want)
	}
}

// TestCollisionsOursLineMeasuresTheOwnedFileWhenItExists triangulates the
// case above once the owned file is actually on disk (as it is by the time
// boundariesOwnerStep runs inside setup.Run, since ownedFilesStep applies
// first in Plan() order): the line number must be measured from that real
// file, not left at the zero sentinel declaredAt documents for "not found".
func TestCollisionsOursLineMeasuresTheOwnedFileWhenItExists(t *testing.T) {
	root := t.TempDir()
	writeProjectFallow(t, root, `{"boundaries":{"zones":[]}}`)
	ownedPath := filepath.Join(root, project.Dir, ownedFallow)
	if err := os.MkdirAll(filepath.Dir(ownedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ownedPath, []byte("{\n  \"boundaries\": []\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := project.Project{Root: root, Source: root}

	collisions := Collisions(p)
	if len(collisions) != 1 {
		t.Fatalf("Collisions() = %+v, want exactly 1", collisions)
	}
	if collisions[0].Ours.Line != 2 {
		t.Errorf("Ours.Line = %d, want 2 (the line declaring \"boundaries\" in the owned file)", collisions[0].Ours.Line)
	}
}

// TestCollisionsTheirsPathIsRootRelative pins a defect found while verifying
// the human collision block against a real project: fallowConfigPath(p.Source)
// is an absolute filesystem path, and Collisions used to store it verbatim —
// the collision block ends up unreadable ("project
// C:\Users\...\frontend\.fallowrc.json") instead of the short, root-relative
// form Ours.Path already uses (.dharness/fallow.jsonc) and Report.Source
// itself already uses (p.SourceRel()).
func TestCollisionsTheirsPathIsRootRelative(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "frontend")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	writeProjectFallow(t, source, `{"boundaries":{"zones":[]}}`)
	p := project.Project{Root: root, Source: source}

	collisions := Collisions(p)
	if len(collisions) != 1 {
		t.Fatalf("Collisions() = %+v, want exactly 1", collisions)
	}
	want := "frontend/" + fallowConfig
	if collisions[0].Theirs.Path != want {
		t.Errorf("Theirs.Path = %q, want %q (root-relative, matching Ours.Path's own convention)", collisions[0].Theirs.Path, want)
	}
}

// TestCollisionsAlwaysCarriesTheTwoResolutions pins gap 11: Resolutions must
// never be null — there is exactly one way to resolve any config collision
// on a key dharness also owns (delete the project's own declaration, or move
// it into the file dharness owns), whether or not effective was ever
// measured.
func TestCollisionsAlwaysCarriesTheTwoResolutions(t *testing.T) {
	root := t.TempDir()
	writeProjectFallow(t, root, `{"boundaries":{"zones":[]}}`)
	p := project.Project{Root: root, Source: root}

	collisions := Collisions(p)
	if len(collisions) != 1 {
		t.Fatalf("Collisions() = %+v, want exactly 1", collisions)
	}
	want := []string{"delete-theirs", "move-into-ours"}
	if !slices.Equal(collisions[0].Resolutions, want) {
		t.Errorf("Resolutions = %v, want %v", collisions[0].Resolutions, want)
	}
}

// TestCollisionsSpawnsNoProcessWithNoCollidingKey pins design.md Decision
// 5's "cheaper than the proposal's one cheap probe, and free (§13)": with
// nothing colliding, Collisions must never call resolvedConfig at all, not
// merely resolve it to absence. A local fallow binary is present so this
// isolates the collision-count short circuit from the no-binary short
// circuit TestResolvedConfigShortCircuitsOnNoLocalBinary already covers.
func TestCollisionsSpawnsNoProcessWithNoCollidingKey(t *testing.T) {
	root := t.TempDir()
	writeLocalFallowBinary(t, root)
	writeProjectFallow(t, root, `{"extends":["./.dharness/fallow.jsonc"]}`)
	p := project.Project{Root: root, Source: root}

	var commands []runner.Command
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, _, _ io.Writer) error {
		commands = append(commands, cmd)
		return nil
	}))

	if collisions := Collisions(p); collisions != nil {
		t.Fatalf("Collisions() = %+v, want nil with nothing colliding", collisions)
	}
	if len(commands) != 0 {
		t.Errorf("Collisions() ran %d commands with no colliding key, want 0: %v", len(commands), commands)
	}
}

func TestQuotedKeysBackticksEachKey(t *testing.T) {
	got := quotedKeys([]string{"boundaries", "ignorePatterns"})
	want := "`boundaries`, `ignorePatterns`"
	if got != want {
		t.Errorf("quotedKeys() = %q, want %q", got, want)
	}
}

// TestBoundariesAloneStillCollidesUnchanged is the regression guard: with no
// preset matched beyond generic (the real registry, contributing nothing),
// the widened step must behave exactly as boundariesOwnerStep did before
// this slice for the one key it has always checked.
func TestBoundariesAloneStillCollidesUnchanged(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}
	writeProjectFallow(t, root, `{"extends":["./.dharness/fallow.jsonc"],"boundaries":{"zones":[]}}`)

	if (boundariesOwnerStep{}).Satisfied(p) {
		t.Error("Satisfied() = true while the project declares boundaries of its own")
	}

	why, ok := (boundariesOwnerStep{}).Delegated(p)
	if !ok {
		t.Fatal("Delegated() = false; dharness cannot merge two values for one key")
	}
	if !strings.Contains(why, "merges") {
		t.Errorf("the reason does not say the two declarations merge field by field:\n%s", why)
	}
	if !strings.Contains(why, "boundaries") {
		t.Errorf("the reason does not name the colliding key:\n%s", why)
	}

	describe := (boundariesOwnerStep{}).Describe(p)
	if !strings.Contains(describe, "the architecture block the agent writes") {
		t.Errorf("Describe() does not name dharness's own side of the boundaries collision:\n%s", describe)
	}
}

// TestNoCollisionLeavesTheStepSatisfied pins the intersection-empty branch:
// Satisfied is true and the step is absent from Pending.
func TestNoCollisionLeavesTheStepSatisfied(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}
	writeProjectFallow(t, root, `{"extends":["./.dharness/fallow.jsonc"]}`)

	if !(boundariesOwnerStep{}).Satisfied(p) {
		t.Error("Satisfied() = false with nothing declared that a matched preset also contributes")
	}
	if stepIDPresent(Pending(p), (boundariesOwnerStep{}).ID()) {
		t.Error("boundariesOwnerStep is present in Pending() despite being satisfied")
	}
}

// TestOwnedFileWritesContributedKeyRegardlessOfCollision pins that the
// region write is unconditional on the collision step's outcome. No real
// preset with a non-empty manifest exists until slice 5, so — matching the
// judgment call slice 2 already made for presetRegion/replaceRegion — this
// is proven directly against presetRegion with a stub match, alongside
// collidingKeys computed from the exact same fixture, rather than through a
// real preset end to end.
func TestOwnedFileWritesContributedKeyRegardlessOfCollision(t *testing.T) {
	root := t.TempDir()
	writeProjectFallow(t, root, `{"ignorePatterns": ["src/**"]}`)

	matches := []preset.Match{stubMatch("stub", preset.Root, "ignorePatterns", []string{"wailsjs/**"}, "wails.json")}

	if colliding := collidingKeys(root, matches); len(colliding) != 1 || colliding[0] != "ignorePatterns" {
		t.Fatalf("collidingKeys() = %v, want the fixture to actually collide on ignorePatterns", colliding)
	}

	region := presetRegion(matches)
	if !strings.Contains(region, `"ignorePatterns": ["wailsjs/**"]`) {
		t.Errorf("presetRegion() withheld the contributed key because it collides with the project's own:\n%s", region)
	}
}

// TestWailsMatchedOwnedFileIsNoLongerEmpty is the success criterion stated
// directly (task 19.3): a Wails-matched project's .dharness/fallow.jsonc
// carries the ignore pattern after Apply(), through the real registry —
// wails{} — for the first time in this change, not a stub.
func TestWailsMatchedOwnedFileIsNoLongerEmpty(t *testing.T) {
	t.Cleanup(runner.SetForTest(func(runner.Command, io.Writer, io.Writer) error { return nil }))
	t.Cleanup(project.SetGitOutputForTest(func(string, ...string) ([]byte, error) { return nil, nil }))

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "wails.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte("{\n  \"name\": \"wails-app\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	p := project.At(root, root)
	p.InRepository = true

	if err := Apply(p, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(root, project.Dir, ownedFallow))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"ignorePatterns": ["frontend/wailsjs/**"]`) {
		t.Errorf("%s does not carry the Wails ignore pattern after Apply():\n%s", ownedFallow, raw)
	}
}

// TestIgnorePatternsCollidesInTheMotivatingShape is task 19.4, the end-to-end
// proof of the proposal's "applied to the motivating repository" claim: a
// Wails-matched project whose own .fallowrc.json already declares
// ignorePatterns collides, names the key and the preset's own value, and
// still gets the preset's value written into the file dharness owns. The
// project's own declared value is asserted as the honest interim phrase
// (declaredValueUnknown) rather than the fragment it used to show — see
// TestCollisionNamesEveryContributedKeyTheProjectDeclares's own comment.
func TestIgnorePatternsCollidesInTheMotivatingShape(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "wails.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeProjectFallow(t, root, `{"ignorePatterns": ["dist/**"]}`)

	p := project.Project{Root: root, Source: root}

	if (boundariesOwnerStep{}).Satisfied(p) {
		t.Fatal("Satisfied() = true while the project's own ignorePatterns collides with wails'")
	}

	why, ok := (boundariesOwnerStep{}).Delegated(p)
	if !ok {
		t.Fatal("Delegated() = false; dharness cannot merge two values for one key")
	}
	if !strings.Contains(why, "ignorePatterns") {
		t.Errorf("Delegated() why does not name ignorePatterns:\n%s", why)
	}
	if !strings.Contains(why, `["frontend/wailsjs/**"]`) {
		t.Errorf("Delegated() why does not show wails' contributed value:\n%s", why)
	}
	if !strings.Contains(why, declaredValueUnknown) {
		t.Errorf("Delegated() why does not carry the honest interim phrase for the project's own value:\n%s", why)
	}

	region := presetRegion(preset.Resolve(p))
	if !strings.Contains(region, `"ignorePatterns": ["frontend/wailsjs/**"]`) {
		t.Errorf("presetRegion() withheld wails' contribution because the project's own config collides with it:\n%s", region)
	}
}

// TestCollisionStepDisappearsWhenIntersectionEmpties pins §07/§15: resolving
// a collision by removing the project's own key makes the step disappear on
// the next Pending() call, with nothing recorded to remember it existed.
func TestCollisionStepDisappearsWhenIntersectionEmpties(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}
	writeProjectFallow(t, root, `{"boundaries":{"zones":[]}}`)

	if !stepIDPresent(Pending(p), (boundariesOwnerStep{}).ID()) {
		t.Fatal("boundariesOwnerStep absent from Pending() while the project still declares boundaries")
	}

	writeProjectFallow(t, root, `{}`)

	if stepIDPresent(Pending(p), (boundariesOwnerStep{}).ID()) {
		t.Error("boundariesOwnerStep is still present in Pending() after the project's own key was removed")
	}
}

// TestCollisionStepReappearsWhenTheKeyIsReDeclared is TestCollisionStepDisappearsWhenIntersectionEmpties's
// inverse: Satisfied is re-derived every run, never cached.
func TestCollisionStepReappearsWhenTheKeyIsReDeclared(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}
	writeProjectFallow(t, root, `{}`)

	if stepIDPresent(Pending(p), (boundariesOwnerStep{}).ID()) {
		t.Fatal("boundariesOwnerStep present in Pending() before the project ever declared boundaries")
	}

	writeProjectFallow(t, root, `{"boundaries":{"zones":[]}}`)

	if !stepIDPresent(Pending(p), (boundariesOwnerStep{}).ID()) {
		t.Error("boundariesOwnerStep did not reappear after the key was re-declared")
	}
}

// TestBoundariesOwnerDescribeAndDelegatedDoNotReadCwdWithoutASource extends
// TestBoundariesOwnerStepIsSatisfiedWithoutASource's guard to Describe and
// Delegated: both now read a file, where before this slice they were fully
// static, so both need the same !HasSource() guard Satisfied has always had.
func TestBoundariesOwnerDescribeAndDelegatedDoNotReadCwdWithoutASource(t *testing.T) {
	elsewhere := t.TempDir()
	if err := os.WriteFile(filepath.Join(elsewhere, fallowConfig), []byte(`{"boundaries":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(elsewhere)

	p := project.Project{Root: t.TempDir()}

	wantDescribe := describeBoundaries(p, nil)
	if got := (boundariesOwnerStep{}).Describe(p); got != wantDescribe {
		t.Errorf("Describe() = %q, want the no-collision fallback %q — an unrelated config was read from the working directory", got, wantDescribe)
	}

	wantWhy := delegateBoundaries(p, nil)
	if got, _ := (boundariesOwnerStep{}).Delegated(p); got != wantWhy {
		t.Errorf("Delegated() = %q, want the no-collision fallback %q — an unrelated config was read from the working directory", got, wantWhy)
	}
}

// A config dharness cannot read textually is a blind spot, and a blind spot
// is not a step.
//
// fallow.toml's keys are bare, so the quoted-key test cannot answer for it.
// Reporting that as an unsatisfied step would put an entry in the plan that
// the project can never clear: the agent can read the file by hand, but there
// is no state it can reach that makes dharness stop asking. §15 says a step
// disappears once satisfied, and a step with no completion state is not
// pending work — it is a note, and it belongs in the report beside the plan
// rather than inside it.
//
// The alternative was worse in the other direction: answering "nothing
// collides" for a file dharness never read is the silent no-op this whole
// change exists to end. So the check stays honest and moves out of the plan.
// uncertainNotes is tested against stub matches for the same reason
// collidingKeys is: the real registry carried nothing with a non-empty
// Uncertain until wails registered.
func TestUncertainNotesNamesTheMatchAndWhatItCouldNotRead(t *testing.T) {
	matches := []preset.Match{{ID: "wails", Uncertain: "wails.json exists but does not parse"}}
	got := uncertainNotes(matches)
	if !strings.Contains(got, "wails") || !strings.Contains(got, "does not parse") {
		t.Errorf("uncertainNotes() = %q, want it to name the match and what it could not read", got)
	}
}

func TestUncertainNotesEmptyWhenNothingIsUncertain(t *testing.T) {
	matches := []preset.Match{{ID: "generic"}}
	if got := uncertainNotes(matches); got != "" {
		t.Errorf("uncertainNotes() = %q, want empty — no match left anything unread", got)
	}
}

func TestAnUncheckableConfigIsANoteRatherThanAnUnclearableStep(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}
	if err := os.WriteFile(filepath.Join(root, "fallow.toml"), []byte("ignorePatterns = [\"wailsjs/**\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if !(boundariesOwnerStep{}).Satisfied(p) {
		t.Error("Satisfied() = false for a config dharness cannot check: the plan gains an entry nothing can clear")
	}
	if stepIDPresent(Pending(p), (boundariesOwnerStep{}).ID()) {
		t.Error("boundariesOwnerStep is in Pending() for a blind spot the project cannot resolve")
	}

	note := UncheckableConfigNote(p)
	if note == "" {
		t.Fatal("UncheckableConfigNote() = \"\"; the blind spot must still be reported somewhere")
	}
	for _, expected := range []string{"fallow.toml", "unknown"} {
		if !strings.Contains(strings.ToLower(note), expected) {
			t.Errorf("the note omits %q — it must name the file and refuse to claim the check passed:\n%s", expected, note)
		}
	}
}

// The note is silent where there is nothing to say, or it becomes noise on
// every run of every project.
func TestUncheckableConfigNoteIsSilentWhenTheConfigCanBeRead(t *testing.T) {
	for _, layout := range []struct {
		name  string
		write func(t *testing.T, root string)
	}{
		{name: "no fallow config at all", write: func(*testing.T, string) {}},
		{name: "a config declaredKeys can read", write: func(t *testing.T, root string) {
			if err := os.WriteFile(filepath.Join(root, fallowConfig), []byte(`{"extends":["./.dharness/fallow.jsonc"]}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(layout.name, func(t *testing.T) {
			root := t.TempDir()
			layout.write(t, root)
			if note := UncheckableConfigNote(project.Project{Root: root, Source: root}); note != "" {
				t.Errorf("UncheckableConfigNote() = %q, want \"\"", note)
			}
		})
	}

	// With no JS project, Source is empty and every path built from it would
	// resolve against the working directory instead of nowhere. The chdir is
	// what makes dropping that guard observable: without it, dharness reports
	// on whatever config happens to sit where the process was started.
	elsewhere := t.TempDir()
	if err := os.WriteFile(filepath.Join(elsewhere, "fallow.toml"), []byte("ignorePatterns = []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(elsewhere)

	if note := UncheckableConfigNote(project.Project{Root: t.TempDir()}); note != "" {
		t.Errorf("UncheckableConfigNote() = %q with no JS project: an unrelated config was read from the working directory", note)
	}
}

// TestEslintExtendsStepDelegatedRefusalMatrix walks every eslint-config-splice
// refusal-matrix cell in spec.md: ok == true only for a TypeScript config, a
// legacy-only project, an unreadable file, an unrecognised call, an ERROR
// node, or a malformed marker pair. No config at all, or a config
// jsconfig.Analyze recognises with well-formed markers, must not delegate —
// the write-if-absent and (later) splice/replace paths both start from
// ok == false.
func TestEslintExtendsStepDelegatedRefusalMatrix(t *testing.T) {
	cases := []struct {
		name       string
		write      func(t *testing.T, source string)
		wantOK     bool
		wantWhyHas string
	}{
		{
			name:       "no config at all",
			write:      func(*testing.T, string) {},
			wantOK:     false,
			wantWhyHas: "",
		},
		{
			name:       "TypeScript config always delegates",
			write:      writeFixture("eslint.config.ts", "export default [];\n"),
			wantOK:     true,
			wantWhyHas: "TypeScript",
		},
		{
			name:       "TypeScript .mts config always delegates",
			write:      writeFixture("eslint.config.mts", "export default [];\n"),
			wantOK:     true,
			wantWhyHas: "TypeScript",
		},
		{
			name:       "legacy .eslintrc.json-only delegates",
			write:      writeFixture(".eslintrc.json", "{}"),
			wantOK:     true,
			wantWhyHas: "legacy",
		},
		{
			name:   "plain array-literal export is not delegated",
			write:  writeFixture("eslint.config.js", "export default [\n  { rules: {} },\n];\n"),
			wantOK: false,
		},
		{
			name:   "recognised defineConfig(...) is not delegated",
			write:  writeFixture("eslint.config.js", "import { defineConfig } from \"eslint/config\";\nexport default defineConfig([\n  { rules: {} },\n]);\n"),
			wantOK: false,
		},
		{
			name:       "unrecognised call expression delegates",
			write:      writeFixture("eslint.config.js", "export default tseslint.config(\n  { rules: {} },\n);\n"),
			wantOK:     true,
			wantWhyHas: "callee",
		},
		{
			name:       "ERROR node delegates",
			write:      writeFixture("eslint.config.js", "export default [\n  { a: 1 + },\n];\n"),
			wantOK:     true,
			wantWhyHas: "ERROR",
		},
		{
			name:       "malformed dharness:eslint-import marker pair delegates",
			write:      writeFixture("eslint.config.js", eslintImportBegin+"\nimport dharnessPlugin from \"dharness-eslint-plugin\";\nexport default [];\n"),
			wantOK:     true,
			wantWhyHas: "eslint-import",
		},
		{
			name:       "malformed dharness:eslint-layer marker pair delegates",
			write:      writeFixture("eslint.config.js", "export default [\n  "+eslintLayerBegin+"\n  ...dharnessLayer({ plugin: dharnessPlugin }),\n];\n"),
			wantOK:     true,
			wantWhyHas: "eslint-layer",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tc.write(t, root)
			writeLocalESLintBinary(t, root)
			p := project.Project{Root: root, Source: root}

			why, ok := (eslintExtendsStep{}).Delegated(p)
			if ok != tc.wantOK {
				t.Fatalf("Delegated() ok = %t, why = %q, want ok = %t", ok, why, tc.wantOK)
			}
			if tc.wantOK && why == "" {
				t.Error("Delegated() why is empty on ok = true")
			}
			if tc.wantWhyHas != "" && !strings.Contains(why, tc.wantWhyHas) {
				t.Errorf("Delegated() why = %q, want it to mention %q", why, tc.wantWhyHas)
			}
			if !tc.wantOK && why != "" {
				t.Errorf("Delegated() why = %q, want empty on ok = false", why)
			}
		})
	}
}

// TestEslintExtendsStepDelegatesUntilTheProjectInstallsESLint pins
// principle 22: the layer is rules the project's own ESLint runs, so with
// none installed the step is pending — never "Already in place", never
// applied — and its reason is the install command in the project's own
// package manager. The flat config is left untouched, as coverageTiersStep
// leaves the Vitest config untouched without Vitest.
func TestEslintExtendsStepDelegatesUntilTheProjectInstallsESLint(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root, PackageManager: "bun"}

	why, ok := (eslintExtendsStep{}).Delegated(p)
	if !ok {
		t.Fatal("Delegated() ok = false with no local ESLint, want the step handed over")
	}
	if want := tool.InstallCommand("bun") + " eslint"; !strings.Contains(why, want) {
		t.Errorf("Delegated() why = %q, want it to name %q", why, want)
	}
	if (eslintExtendsStep{}).Satisfied(p) {
		t.Error("Satisfied() = true with no local ESLint, want the step pending")
	}

	writeLocalESLintBinary(t, root)
	if why, ok := (eslintExtendsStep{}).Delegated(p); ok {
		t.Errorf("Delegated() ok = true once ESLint is installed, why = %q", why)
	}
}

// TestEslintExtendsStepDelegatedWithoutASource pins the same guard every
// other extends step already has: no JS project means nothing to inspect.
func TestEslintExtendsStepDelegatedWithoutASource(t *testing.T) {
	why, ok := (eslintExtendsStep{}).Delegated(project.Project{Root: t.TempDir()})
	if ok {
		t.Errorf("Delegated() ok = true with no source, why = %q", why)
	}
}

func writeStepFixtureFile(t *testing.T, dir, name, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

// writeFixture builds the one-file setup every refusal-matrix case needs.
//
// The cases differ by a file name and its bytes and by nothing else, so
// spelling the closure out per case repeated its signature once per row and
// buried that difference in boilerplate. Returning the closure keeps the
// table a table.
func writeFixture(name, contents string) func(*testing.T, string) {
	return func(t *testing.T, source string) {
		t.Helper()
		writeStepFixtureFile(t, source, name, contents)
	}
}

// TestEslintExtendsStepApplyWritesAConfigWhenNoneExists pins the spec
// scenario "a project with no ESLint config gets one written": Apply writes
// a complete eslint.config.js importing and spreading the owned factory,
// matching wireFallowExtends's write-if-absent shape.
func TestEslintExtendsStepApplyWritesAConfigWhenNoneExists(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}

	if _, err := (eslintExtendsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(root, eslintConfig))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)

	for _, want := range []string{
		eslintImportBegin,
		"import dharnessPlugin from \"dharness-eslint-plugin\";",
		"import dharnessLayer from \"./.dharness/eslint.config.mjs\";",
		eslintImportEnd,
		"export default [",
		eslintLayerBegin,
		"...dharnessLayer({ plugin: dharnessPlugin }),",
		eslintLayerEnd,
		"];",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Apply() wrote a file missing %q:\n%s", want, got)
		}
	}
}

// TestEslintExtendsStepApplyResolvesFromASplitLayout triangulates the case
// above against the split-layout target ownedFrom already gives every other
// project file.
func TestEslintExtendsStepApplyResolvesFromASplitLayout(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "frontend")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	p := project.Project{Root: root, Source: source}

	if _, err := (eslintExtendsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(source, eslintConfig))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "import dharnessLayer from \"../.dharness/eslint.config.mjs\";") {
		t.Errorf("Apply() did not resolve the owned factory from the split layout:\n%s", raw)
	}
}

// TestEslintExtendsStepApplyResultIsAlreadySatisfied triangulates
// write-if-absent against Satisfied: once Apply has run, a fresh Satisfied
// call over the same project must already report true — the same
// idempotency shape every other extends step gives.
func TestEslintExtendsStepApplyResultIsAlreadySatisfied(t *testing.T) {
	root := t.TempDir()
	installESLintForTest(t, root)
	p := project.Project{Root: root, Source: root}

	if (eslintExtendsStep{}).Satisfied(p) {
		t.Fatal("Satisfied() = true before Apply ever ran")
	}
	if _, err := (eslintExtendsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}
	if !(eslintExtendsStep{}).Satisfied(p) {
		t.Error("Satisfied() = false right after Apply wrote the file")
	}
}

// TestEslintExtendsStepApplyInsertsBothRegionsIntoAnExistingArrayLiteral
// pins slice 3b's insert path, exercised through the step rather than
// jsconfig directly: the layer region lands before the project's own
// element, the import region lands after the project's own import, and
// nothing the project wrote is lost — the later offset splices first so it
// does not shift the earlier one (design decision 6).
func TestEslintExtendsStepApplyInsertsBothRegionsIntoAnExistingArrayLiteral(t *testing.T) {
	root := t.TempDir()
	original := "import next from \"eslint-config-next\";\n\nexport default [\n  ...next,\n];\n"
	writeStepFixtureFile(t, root, eslintConfig, original)
	p := project.Project{Root: root, Source: root}

	if _, err := (eslintExtendsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(root, eslintConfig))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)

	if !strings.Contains(got, "import next from \"eslint-config-next\";") {
		t.Errorf("Apply() lost the project's own import:\n%s", got)
	}
	if !strings.Contains(got, "  ...next,\n") {
		t.Errorf("Apply() lost the project's own array element:\n%s", got)
	}
	if strings.Count(got, eslintImportBegin) != 1 || strings.Count(got, eslintImportEnd) != 1 {
		t.Errorf("Apply() did not insert exactly one dharness:eslint-import region:\n%s", got)
	}
	if strings.Count(got, eslintLayerBegin) != 1 || strings.Count(got, eslintLayerEnd) != 1 {
		t.Errorf("Apply() did not insert exactly one dharness:eslint-layer region:\n%s", got)
	}

	layerIdx, nextIdx := strings.Index(got, eslintLayerBegin), strings.Index(got, "...next,")
	if layerIdx == -1 || nextIdx == -1 || layerIdx > nextIdx {
		t.Errorf("Apply() did not insert dharness's layer before the project's own element:\n%s", got)
	}

	importIdx, projectImportIdx := strings.Index(got, eslintImportBegin), strings.Index(got, "import next from")
	if importIdx == -1 || projectImportIdx == -1 || importIdx < projectImportIdx {
		t.Errorf("Apply() did not insert the import region after the project's existing import:\n%s", got)
	}
}

// TestPresentMarkersWithStaleBytesAreReplacedNotDuplicated pins slice 3b's
// replace path (design decision 6): markers already present with bytes that
// differ from what this run renders converge by rewriting the region in
// place, not by inserting a second one — an implementation that could only
// insert would leave two regions of one kind, which the candidate guard
// must reject.
func TestPresentMarkersWithStaleBytesAreReplacedNotDuplicated(t *testing.T) {
	root := t.TempDir()
	stale := eslintImportBegin + "\n" +
		"import dharnessPlugin from \"dharness-eslint-plugin\";\n" +
		"import dharnessLayer from \"./.dharness/eslint.config.mjs\";\n" +
		eslintImportEnd + "\n" +
		"\n" +
		"export default [\n" +
		"  " + eslintLayerBegin + "\n" +
		"  ...dharnessLayer({ plugin: dharnessPlugin, stale: true }),\n" +
		"  " + eslintLayerEnd + "\n" +
		"  { rules: { semi: \"error\" } },\n" +
		"];\n"
	writeStepFixtureFile(t, root, eslintConfig, stale)
	p := project.Project{Root: root, Source: root}

	if _, err := (eslintExtendsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(root, eslintConfig))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)

	if strings.Count(got, eslintLayerBegin) != 1 || strings.Count(got, eslintLayerEnd) != 1 {
		t.Fatalf("Apply() left more than one dharness:eslint-layer region — a second insertion, not a replacement:\n%s", got)
	}
	if strings.Count(got, eslintImportBegin) != 1 || strings.Count(got, eslintImportEnd) != 1 {
		t.Fatalf("Apply() left more than one dharness:eslint-import region — a second insertion, not a replacement:\n%s", got)
	}
	if strings.Contains(got, "stale: true") {
		t.Errorf("Apply() kept the stale bytes instead of replacing the region:\n%s", got)
	}
	if !strings.Contains(got, "...dharnessLayer({ plugin: dharnessPlugin }),") {
		t.Errorf("Apply() did not render the current layer call:\n%s", got)
	}
	if !strings.Contains(got, "{ rules: { semi: \"error\" } },") {
		t.Errorf("Apply() did not preserve the project's own array element outside the marked region:\n%s", got)
	}
}

// TestSpliceGuardRollsBackAnUnparseableResult pins design decision 6's
// candidate guard: a splice that, applied, would leave an ERROR node inside
// the default export must never reach disk. The adversarial region is
// injected through spliceEslintRegion — every real caller only ever
// composes well-formed regions, so there is no way to reach this candidate
// through the public rendering functions alone.
func TestSpliceGuardRollsBackAnUnparseableResult(t *testing.T) {
	root := t.TempDir()
	original := "export default [\n  { rules: {} },\n];\n"
	path := filepath.Join(root, eslintConfig)
	writeStepFixtureFile(t, root, eslintConfig, original)
	p := project.Project{Root: root, Source: root}

	restore := SetEslintSpliceForTest(func(src []byte, at int, region string) []byte {
		if strings.Contains(region, "eslint-layer") {
			region = "  " + eslintLayerBegin + "\n  ...dharnessLayer({ a: 1 + }),\n  " + eslintLayerEnd + "\n"
		}
		out := make([]byte, 0, len(src)+len(region))
		out = append(out, src[:at]...)
		out = append(out, region...)
		out = append(out, src[at:]...)
		return out
	})
	defer restore()

	if _, err := (eslintExtendsStep{}).Apply(p, &Writer{}, io.Discard); err == nil {
		t.Fatal("Apply() = nil, want an error from the candidate guard")
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != original {
		t.Errorf("Apply() modified the file despite the guard failing:\ngot  %q\nwant %q", raw, original)
	}
}

// TestSecondSyncWritesNothing pins slice 3b's idempotency requirement:
// Satisfied(p) is already true right after the first Apply, and even a
// direct second Apply call renders byte-identical output — no drift on
// repeat.
func TestSecondSyncWritesNothing(t *testing.T) {
	root := t.TempDir()
	original := "import next from \"eslint-config-next\";\n\nexport default [\n  ...next,\n];\n"
	writeStepFixtureFile(t, root, eslintConfig, original)
	installESLintForTest(t, root)
	p := project.Project{Root: root, Source: root}

	if _, err := (eslintExtendsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("first Apply() = %v", err)
	}
	if !(eslintExtendsStep{}).Satisfied(p) {
		t.Fatal("Satisfied() = false right after the first Apply")
	}

	path := filepath.Join(root, eslintConfig)
	afterFirst, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := (eslintExtendsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("second Apply() = %v", err)
	}
	afterSecond, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(afterSecond) != string(afterFirst) {
		t.Errorf("second Apply() changed the file:\nfirst  %q\nsecond %q", afterFirst, afterSecond)
	}
}

// TestEslintExtendsStepSatisfiedIsFalseWhenMarkedRegionsAreStale pins that
// Satisfied is a byte comparison (design decision 6), not merely "do the
// marker regions exist": a splice-eligible config whose regions are present
// but stale must report unsatisfied, or applySteps never converges it.
func TestEslintExtendsStepSatisfiedIsFalseWhenMarkedRegionsAreStale(t *testing.T) {
	root := t.TempDir()
	stale := "export default [\n  " + eslintLayerBegin + "\n  ...dharnessLayer({ stale: true }),\n  " + eslintLayerEnd + "\n];\n"
	writeStepFixtureFile(t, root, eslintConfig, stale)
	p := project.Project{Root: root, Source: root}

	if (eslintExtendsStep{}).Satisfied(p) {
		t.Error("Satisfied() = true for a config whose marker pairs are mixed/stale")
	}
}

// TestEslintExtendsStepIsNeverSatisfiedAndDelegatedAtOnce pins the invariant
// run() depends on: it asks Satisfied first and never asks Delegated once
// Satisfied answers true, so a step that answers true to both loses its
// explanation entirely — the reason is computed and thrown away, and the step
// lands under "Already in place" with freshly installed dependencies wired to
// nothing.
//
// This inverts what the suite asserted before. The earlier rule — "Delegated
// already explains why nothing will be applied, so Satisfied should not
// double-report the same state as pending" — was written against
// Pending/applySteps, where Satisfied selects and Delegated skips, so both
// answering true was harmless there. run() decides status in the other
// direction, and under it that pair is not a double report: it is a silent
// one.
//
// Each shape is asserted on its own, so no case can be carried by another's
// branch.
func TestEslintExtendsStepIsNeverSatisfiedAndDelegatedAtOnce(t *testing.T) {
	shapes := []struct {
		name string
		file string
		body string
	}{
		{"TypeScript config", "eslint.config.ts", "export default [];\n"},
		{"legacy-only config, no TypeScript config present", ".eslintrc.json", "{}"},
		{"unrecognised call expression", eslintConfig, "export default tseslint.config(\n  { rules: {} },\n);\n"},
		{"malformed marker pair", eslintConfig, eslintImportBegin + "\nexport default [];\n"},
	}

	for _, shape := range shapes {
		t.Run(shape.name, func(t *testing.T) {
			root := t.TempDir()
			writeStepFixtureFile(t, root, shape.file, shape.body)
			p := project.Project{Root: root, Source: root}

			why, delegated := (eslintExtendsStep{}).Delegated(p)
			if !delegated {
				t.Fatal("Delegated() = false; the fixture no longer exercises a delegating shape")
			}
			if why == "" {
				t.Error("Delegated() answered true with no reason to report")
			}
			if (eslintExtendsStep{}).Satisfied(p) {
				t.Error("Satisfied() = true for a shape that delegates: run() reports it as already in place and never prints the reason")
			}
		})
	}
}

// TestEslintExtendsStepApplyPreservesCRLFAndBOMThroughTheSplice replays
// 1.9's constructed CRLF/BOM bytes (design decision 11) through the real
// step: every pre-existing line keeps its CRLF, the newly inserted regions
// adopt CRLF too, and the leading BOM survives.
func TestEslintExtendsStepApplyPreservesCRLFAndBOMThroughTheSplice(t *testing.T) {
	lf := "import next from \"eslint-config-next\";\n\nexport default [\n  ...next,\n];\n"
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")
	bom := "\xEF\xBB\xBF" + crlf

	root := t.TempDir()
	writeStepFixtureFile(t, root, eslintConfig, bom)
	p := project.Project{Root: root, Source: root}

	if _, err := (eslintExtendsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(root, eslintConfig))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)

	if !strings.HasPrefix(got, "\xEF\xBB\xBF") {
		t.Error("Apply() lost the BOM")
	}
	for i := 0; i < len(got); i++ {
		if got[i] == '\n' && (i == 0 || got[i-1] != '\r') {
			t.Fatalf("Apply() wrote a lone LF at byte %d — a line ending was normalised:\n%q", i, got)
		}
	}
	if !strings.Contains(got, eslintLayerBegin+"\r\n") {
		t.Errorf("Apply() did not adopt CRLF for the inserted layer region:\n%q", got)
	}
}

// lefthookScaffold is what `lefthook install` writes into a repository that
// has no config of its own: an example file with every key commented out.
// Trimmed from lefthook 2.1.10's own output.
const lefthookScaffold = `# EXAMPLE USAGE:
#
#   Refer for explanation to following link:
#   https://lefthook.dev/configuration/
#
# pre-push:
#   jobs:
#     - name: packages audit
#       tags:
#         - frontend
#         - security
#       run: yarn audit
#
# pre-commit:
#   parallel: true
#   jobs:
#     - run: yarn eslint {staged_files}
`

// TestLefthookExtendsStepWritesIntoLefthooksOwnScaffold is F3: the file this
// step refused to touch as "belonging to the project" was written by
// `lefthook install`, and contains no project content at all — every line is
// commented. Refusing it left the step delegated forever, on a file nobody
// decided anything in.
//
// The scaffold's own comments survive the write. They are lefthook
// documenting its own format, and there is no reason for dharness to delete
// them just because it now owns the first two lines.
func TestLefthookExtendsStepWritesIntoLefthooksOwnScaffold(t *testing.T) {
	p := lefthookExtendsFixture(t, lefthookScaffold)

	if why, delegated := (lefthookExtendsStep{}).Delegated(p); delegated {
		t.Fatalf("Delegated() = %q, true for a config that is entirely commented out", why)
	}

	got := applyLefthookExtendsStep(t, p)
	if !strings.Contains(got, "extends:") || !strings.Contains(got, ownedFrom(p, p.Root, ownedLefthook)) {
		t.Errorf("Apply() did not point the config at the file dharness owns:\n%s", got)
	}
	if !strings.Contains(got, "# EXAMPLE USAGE:") {
		t.Errorf("Apply() discarded lefthook's own commented example:\n%s", got)
	}
	if !(lefthookExtendsStep{}).Satisfied(p) {
		t.Error("Satisfied() = false right after Apply wrote the reference")
	}
}

// TestLefthookExtendsStepIntegratesAroundUnrelatedJobs is the new middle:
// one uncommented key used to be a decision on its own, and adding to it a
// merge dharness never performs. Now a hook carrying only unrelated jobs is
// analyzed and integrated automatically, preserving every byte the project
// wrote — the scaffold's comments, the pre-push job, all of it.
func TestLefthookExtendsStepIntegratesAroundUnrelatedJobs(t *testing.T) {
	p := lefthookExtendsFixture(t, lefthookScaffold+"\npre-push:\n  commands:\n    audit:\n      run: bun audit\n")

	if why, delegated := (lefthookExtendsStep{}).Delegated(p); delegated {
		t.Fatalf("Delegated() = %q, true for a hook with no Vitest in it", why)
	}

	got := applyLefthookExtendsStep(t, p)
	if !strings.Contains(got, ownedFrom(p, p.Root, ownedLefthook)) {
		t.Errorf("Apply() did not point the config at the file dharness owns:\n%s", got)
	}
	for _, kept := range []string{"# EXAMPLE USAGE:", "bun audit"} {
		if !strings.Contains(got, kept) {
			t.Errorf("Apply() dropped the consumer's own %q:\n%s", kept, got)
		}
	}
	if !(lefthookExtendsStep{}).Satisfied(p) {
		t.Error("Satisfied() = false right after Apply wrote the reference")
	}
}

// TestLefthookExtendsStepStillRefusesACompleteVitestDuplicate keeps the
// refusal half: a reachable complete run is the agent's reconciliation, not
// an automatic merge. Nothing is written and nothing is renamed.
func TestLefthookExtendsStepStillRefusesACompleteVitestDuplicate(t *testing.T) {
	root := t.TempDir()
	writeStepFixtureFile(t, root, "coverage-tiers.json", "{}\n")
	original := lefthookScaffold + "\npre-commit:\n  commands:\n    test:\n      run: npx --no-install vitest run\n"
	writeStepFixtureFile(t, root, lefthookConfig, original)
	p := project.Project{Root: root, Source: root}

	why, delegated := (lefthookExtendsStep{}).Delegated(p)
	if !delegated {
		t.Fatal("Delegated() = false for a config running the complete suite beside the managed gate")
	}
	for _, want := range []string{lefthookConfig, "vitest run", "coverage"} {
		if !strings.Contains(why, want) {
			t.Errorf("reconciliation does not name %q:\n%s", want, why)
		}
	}
	if _, err := (lefthookExtendsStep{}).Apply(p, &Writer{}, io.Discard); err == nil {
		t.Error("Apply() = nil for a duplicate the agent has not resolved")
	}
	raw, _ := os.ReadFile(filepath.Join(root, lefthookConfig))
	if string(raw) != original {
		t.Errorf("the refused run touched the consumer's config:\n%s", raw)
	}
}

// stubHooksDir points project.HooksDir at dir, the way a repository that
// sets core.hooksPath makes git answer.
func stubHooksDir(t *testing.T, dir string) {
	t.Helper()
	t.Cleanup(project.SetGitOutputForTest(func(string, ...string) ([]byte, error) {
		return []byte(dir + "\n"), nil
	}))
}

// TestHookInstallStepVerifiesTheHookRatherThanTheExitCode is F1 at the step
// that owns it: `lefthook install` exiting 0 proves lefthook ran, not that
// git will run the gate. Verify reads the hook.
func TestHookInstallStepVerifiesTheHookRatherThanTheExitCode(t *testing.T) {
	root := t.TempDir()
	hooks := filepath.Join(root, ".githooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	stubHooksDir(t, hooks)
	writeStepFixtureFile(t, root, lefthookConfig, "extends:\n  - .dharness/lefthook.yml\n")
	p := project.Project{Root: root, Source: root}

	err := (hookInstallStep{}).Verify(p)
	if err == nil {
		t.Fatal("Verify() = nil with no pre-commit hook on disk: the gate never runs and the step reports applied")
	}
	if !strings.Contains(err.Error(), "pre-commit") {
		t.Errorf("Verify() = %q, want it to name the hook that is missing", err)
	}

	writeStepFixtureFile(t, hooks, "pre-commit", "#!/bin/sh\nlefthook run pre-commit\n")
	if err := (hookInstallStep{}).Verify(p); err != nil {
		t.Errorf("Verify() = %v with a pre-commit hook that carries lefthook", err)
	}
}

// TestGateInstalledFollowsCoreHooksPath pins the direct signal against the
// assumption it replaced: the hook lives where git says it lives. Under the
// old `.git/hooks` join this fixture answered false with the hook plainly
// installed, which made step 9 re-run `lefthook install` on every sync and
// would now fail the run outright.
func TestGateInstalledFollowsCoreHooksPath(t *testing.T) {
	root := t.TempDir()
	hooks := filepath.Join(root, ".githooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	writeStepFixtureFile(t, hooks, "pre-commit", "#!/bin/sh\nlefthook run pre-commit\n")
	if err := os.MkdirAll(filepath.Join(root, ".git", "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeStepFixtureFile(t, filepath.Join(root, ".git", "hooks"), "pre-commit", "#!/bin/sh\nsomething else\n")
	stubHooksDir(t, hooks)

	if !gateInstalled(project.Project{Root: root, Source: root}) {
		t.Error("gateInstalled() = false for a hook installed where core.hooksPath points")
	}
}

// TestHookInstallStepDelegatesWhenTheConfigItNeedsIsDelegated pins the
// dependency between steps 5 and 9, found by running the binary rather than
// the suite.
//
// A project whose lefthook.yml step 5 hands to the agent gets step 9
// delegated too: `lefthook install` reads the project's lefthook.yml, so a
// config carrying a duplicate the agent has not resolved installs nothing
// whatever this step does. (The fixture duplicates the complete Vitest run,
// which is what still delegates step 5; an unrelated job alone would now
// integrate automatically.) Step 9 then ran `lefthook install` anyway, which succeeds and installs nothing, and the
// postcondition check turned that into a failed run — rolling back the
// install, the owned files and the ESLint layer over a decision the project
// simply had not made yet, and taking step 5's own instructions down with
// it.
//
// The two steps have the same answer here, so they give it the same way. The
// postcondition stays for what it was written for: a config that does carry
// the reference and a hook manager that still installs nothing.
func TestHookInstallStepDelegatesWhenTheConfigItNeedsIsDelegated(t *testing.T) {
	root := t.TempDir()
	writeStepFixtureFile(t, root, "coverage-tiers.json", "{}\n")
	writeStepFixtureFile(t, root, lefthookConfig, "pre-commit:\n  commands:\n    test:\n      run: npx --no-install vitest run\n")
	p := project.Project{Root: root, Source: root}

	if _, delegated := (lefthookExtendsStep{}).Delegated(p); !delegated {
		t.Fatal("the fixture no longer delegates step 5; fix it before trusting this assertion")
	}

	why, delegated := (hookInstallStep{}).Delegated(p)
	if !delegated {
		t.Fatal("Delegated() = false while the config it installs from is still the project's to merge")
	}
	if !strings.Contains(why, lefthookConfig) {
		t.Errorf("Delegated() = %q, want it to name the config that has to gain the reference", why)
	}
}

// TestHookInstallStepAppliesOnceTheConfigCarriesTheReference is the other
// side: a config already pointing at the file dharness owns is not a
// decision anyone is waiting on, so step 9 runs.
func TestHookInstallStepAppliesOnceTheConfigCarriesTheReference(t *testing.T) {
	root := t.TempDir()
	writeStepFixtureFile(t, root, lefthookConfig, "extends:\n  - .dharness/lefthook.yml\n")
	p := project.Project{Root: root, Source: root}

	if why, delegated := (hookInstallStep{}).Delegated(p); delegated {
		t.Errorf("Delegated() = %q, true for a config that already carries the reference", why)
	}
}

// TestHookInstallDelegationWarnsAboutBunsBlockedPostinstall covers the one
// thing standing between step 9's instructions and them working.
//
// `bun add -d lefthook` installs the package and prints "Blocked 1
// postinstall. Run `bun pm untrusted` for details." lefthook's postinstall is
// what downloads the platform binary, so the command the delegation just
// asked for leaves an unusable binary behind. Not a dharness defect, but it
// sits directly in the path of the step dharness delegates, and dharness has
// already detected that the package manager is bun.
//
// Only for bun. npm, pnpm and yarn run the postinstall, and a sentence about
// a problem those projects do not have is the noise this output already has
// enough of.
func TestHookInstallDelegationWarnsAboutBunsBlockedPostinstall(t *testing.T) {
	root := t.TempDir()
	bun := project.Project{Root: root, Source: root, PackageManager: "bun"}

	why, delegated := (hookInstallStep{}).Delegated(bun)
	if !delegated {
		t.Fatal("Delegated() = false with no hook manager present")
	}
	if !strings.Contains(why, "bun pm trust lefthook") {
		t.Errorf("Delegated() = %q, want it to name the command that makes the binary usable", why)
	}

	npm := project.Project{Root: root, Source: root, PackageManager: "npm"}
	npmWhy, _ := (hookInstallStep{}).Delegated(npm)
	if strings.Contains(npmWhy, "bun pm trust") {
		t.Errorf("Delegated() = %q for npm, want no advice about a problem npm does not have", npmWhy)
	}
}

// writeNestedFixtureFile is writeGoldenFixtureFile for a path whose
// directory does not exist yet, which is every fixture the ESLint probe
// walk needs: the walk is about tree shape, so the tree has to have one.
func writeNestedFixtureFile(t *testing.T, dir, name, contents string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeGoldenFixtureFile(t, dir, name, contents)
}

// writeLocalESLintBinary is writeLocalFallowBinary for ESLint: the file
// p.LocalBinary(tool.ESLint) looks for, in the shape npm writes it. Its
// contents never run — runner.Run is seamed in every test that uses it.
func writeLocalESLintBinary(t *testing.T, source string) {
	t.Helper()
	name := tool.ESLint
	if runtime.GOOS == "windows" {
		name = tool.ESLint + ".cmd"
	}
	path := filepath.Join(source, "node_modules", ".bin", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// installESLintForTest is a project whose own ESLint is installed and loads
// whatever it is asked about: the binary eslintExtendsStep requires before
// it wires anything (principle 22), and a runner seam answering every probe
// with exit 0. Tests about the splice, not the runner, start from here.
func installESLintForTest(t *testing.T, source string) {
	t.Helper()
	writeLocalESLintBinary(t, source)
	t.Cleanup(runner.SetForTest(func(runner.Command, io.Writer, io.Writer) error { return nil }))
}

// TestEslintVerifyShortCircuitsOnNoLocalBinary pins the absence row: a
// project with no ESLint installed produces no measurement and no failure,
// and never builds a subprocess to find that out. A missing tool is not a
// broken config (§20), and dharness does not install one at verification
// time.
func TestEslintVerifyShortCircuitsOnNoLocalBinary(t *testing.T) {
	var commands []runner.Command
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, _, _ io.Writer) error {
		commands = append(commands, cmd)
		return nil
	}))

	root := t.TempDir()
	writeGoldenFixtureFile(t, root, "package.json", `{"name":"x"}`)
	writeGoldenFixtureFile(t, root, "package-lock.json", `{"lockfileVersion":3}`)
	p := project.Project{Root: root, Source: root}

	if err := (eslintExtendsStep{}).Verify(p); err != nil {
		t.Errorf("Verify() = %v, want nil with no local ESLint", err)
	}
	if len(commands) != 0 {
		t.Errorf("Verify() ran %d commands with no local binary, want 0: %v", len(commands), commands)
	}
}

// TestEslintVerifyCarriesESLintsOwnMessage is the whole point of the step:
// a config that does not load must fail the step and say why in ESLint's
// own words. Nothing here parses that message — the exit code is the
// verdict (§11) and the text is carried verbatim, because the fix is almost
// never in dharness.
func TestEslintVerifyCarriesESLintsOwnMessage(t *testing.T) {
	const message = `ConfigError: Config (unnamed): Key "plugins": Cannot redefine plugin "react-doctor".`
	t.Cleanup(runner.SetForTest(func(_ runner.Command, _, stderr io.Writer) error {
		fmt.Fprintln(stderr, message)
		return errors.New("exit status 2")
	}))

	root := t.TempDir()
	writeGoldenFixtureFile(t, root, "package.json", `{"name":"x"}`)
	writeGoldenFixtureFile(t, root, "package-lock.json", `{"lockfileVersion":3}`)
	writeGoldenFixtureFile(t, root, "eslint.config.js", "export default [];\n")
	writeLocalESLintBinary(t, root)
	p := project.Project{Root: root, Source: root}

	err := (eslintExtendsStep{}).Verify(p)
	if err == nil {
		t.Fatal("Verify() = nil, want a failure: ESLint could not load the config")
	}
	if !strings.Contains(err.Error(), message) {
		t.Errorf("Verify() = %v, want it to carry ESLint's own message", err)
	}
}

// TestEslintVerifyPassesWhenTheConfigLoads is the other half: an exit 0
// from every probe is the step's postcondition holding, and Verify adds no
// caveat of its own.
func TestEslintVerifyPassesWhenTheConfigLoads(t *testing.T) {
	var probes []string
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, _, _ io.Writer) error {
		probes = append(probes, strings.Join(cmd.Args, " "))
		return nil
	}))

	root := t.TempDir()
	writeGoldenFixtureFile(t, root, "package.json", `{"name":"x"}`)
	writeGoldenFixtureFile(t, root, "package-lock.json", `{"lockfileVersion":3}`)
	writeGoldenFixtureFile(t, root, "eslint.config.js", "export default [];\n")
	writeNestedFixtureFile(t, filepath.Join(root, "src"), "a.ts", "export const a = 1;\n")
	writeLocalESLintBinary(t, root)
	p := project.Project{Root: root, Source: root}

	if err := (eslintExtendsStep{}).Verify(p); err != nil {
		t.Errorf("Verify() = %v, want nil when every probe exits 0", err)
	}
	if len(probes) == 0 {
		t.Fatal("Verify() ran no probe at all")
	}
	for _, probe := range probes {
		if !strings.Contains(probe, "--print-config") {
			t.Errorf("Verify() ran %q, want ESLint's own --print-config", probe)
		}
	}
}

// TestEslintProbePathsCoverEveryExtensionOnce pins the per-extension rule
// tool.ESLintPrintConfig's measurement forces: a plugin redefinition is
// scoped to the configs that apply to one file, so a .ts-only probe passes
// a project whose collision is on .tsx. One path per distinct extension,
// and never two for the same one.
func TestEslintProbePathsCoverEveryExtensionOnce(t *testing.T) {
	root := t.TempDir()
	writeNestedFixtureFile(t, filepath.Join(root, "src"), "a.ts", "")
	writeNestedFixtureFile(t, filepath.Join(root, "src"), "b.ts", "")
	writeNestedFixtureFile(t, filepath.Join(root, "src"), "c.tsx", "")
	writeGoldenFixtureFile(t, root, "eslint.config.js", "export default [];\n")
	p := project.Project{Root: root, Source: root}

	paths := eslintProbePaths(p)

	extensions := map[string]int{}
	for _, path := range paths {
		extensions[filepath.Ext(path)]++
	}
	if extensions[".ts"] != 1 || extensions[".tsx"] != 1 {
		t.Errorf("eslintProbePaths() = %v, want exactly one .ts and one .tsx probe", paths)
	}
	if len(paths) != 3 {
		t.Errorf("eslintProbePaths() = %v, want three probes: one .ts, one .tsx, and the config", paths)
	}
}

// TestEslintProbePathsIgnoreInstalledPackages keeps the walk out of
// node_modules. Every dependency ships source files, and probing one would
// ask ESLint about a path the project does not lint and cannot fix.
func TestEslintProbePathsIgnoreInstalledPackages(t *testing.T) {
	root := t.TempDir()
	// .mjs, not .js: the config at the root already claims the .js probe, so
	// a .js file under node_modules is deduped away and the assertion would
	// hold whether or not the walk descended into it.
	writeNestedFixtureFile(t, filepath.Join(root, "node_modules", "left-pad"), "index.mjs", "")
	writeGoldenFixtureFile(t, root, "eslint.config.js", "export default [];\n")
	p := project.Project{Root: root, Source: root}

	paths := eslintProbePaths(p)
	for _, path := range paths {
		if strings.Contains(path, "node_modules") {
			t.Errorf("eslintProbePaths() = %q, want nothing under node_modules", path)
		}
	}
	if len(paths) != 1 {
		t.Errorf("eslintProbePaths() = %v, want only the project's own config", paths)
	}
}

// TestEslintProbePathsAlwaysAskAboutTheConfig is the floor, and the walk is
// what provides it: a flat config is itself a source file, at a root the
// walk never skips. A project with no other source file would otherwise
// report a config that loads because nothing asked, which is the same
// silence this step exists to end. An explicit floor was written first and
// deleted — mutation testing found both its branches unkillable.
func TestEslintProbePathsAlwaysAskAboutTheConfig(t *testing.T) {
	root := t.TempDir()
	writeGoldenFixtureFile(t, root, "eslint.config.js", "export default [];\n")
	p := project.Project{Root: root, Source: root}

	paths := eslintProbePaths(p)
	if len(paths) != 1 || paths[0] != "eslint.config.js" {
		t.Errorf("eslintProbePaths() = %v, want just the config itself", paths)
	}
}

// TestEslintSatisfiedIsFalseWhenTheConfigCannotLoad is what makes this
// release reach the machines that have the problem. A project wired by an
// earlier dharness has a byte-identical config, so the comparison says
// satisfied, a satisfied step is never applied, and a step never applied is
// never verified — the fix would print exactly what the defect printed.
func TestEslintSatisfiedIsFalseWhenTheConfigCannotLoad(t *testing.T) {
	t.Cleanup(runner.SetForTest(func(_ runner.Command, _, stderr io.Writer) error {
		fmt.Fprintln(stderr, `ConfigError: Cannot redefine plugin "react-doctor".`)
		return errors.New("exit status 2")
	}))

	root := t.TempDir()
	writeGoldenFixtureFile(t, root, "package.json", `{"name":"x"}`)
	writeGoldenFixtureFile(t, root, "package-lock.json", `{"lockfileVersion":3}`)
	writeLocalESLintBinary(t, root)
	p := project.Project{Root: root, Source: root}

	// Wire it exactly as dharness would, so the byte comparison is the one
	// thing that cannot be what makes this unsatisfied.
	if err := wireEslintExtends(p, &Writer{}); err != nil {
		t.Fatalf("wireEslintExtends() = %v", err)
	}

	if (eslintExtendsStep{}).Satisfied(p) {
		t.Error("Satisfied() = true for a byte-perfect config ESLint cannot load")
	}
}

// TestEslintStepStaysPendingWithoutESLint holds principle 22 at the
// Satisfied end: a byte-perfect wiring with no local ESLint is rules that
// never run, so the step is pending, not in place. What §20's absence row
// still guarantees holds too — no ESLint means no measurement, so no probe
// is ever started to find that out.
func TestEslintStepStaysPendingWithoutESLint(t *testing.T) {
	var commands []runner.Command
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, _, _ io.Writer) error {
		commands = append(commands, cmd)
		return errors.New("exit status 2")
	}))

	root := t.TempDir()
	writeGoldenFixtureFile(t, root, "package.json", `{"name":"x"}`)
	writeGoldenFixtureFile(t, root, "package-lock.json", `{"lockfileVersion":3}`)
	p := project.Project{Root: root, Source: root}
	if err := wireEslintExtends(p, &Writer{}); err != nil {
		t.Fatalf("wireEslintExtends() = %v", err)
	}

	if (eslintExtendsStep{}).Satisfied(p) {
		t.Error("Satisfied() = true with no local ESLint; the wired rules never run")
	}
	if len(commands) != 0 {
		t.Errorf("Satisfied() ran %d commands with no local binary, want 0", len(commands))
	}
}

// TestEslintProbePathsIgnoreDotDirectories keeps the walk out of everything
// a dot names: .git, .next, .expo, and the directory dharness itself owns —
// which is why that one needs no clause of its own. A build artefact is not
// a file the project lints, and asking ESLint about one is asking about a
// path nobody can fix.
func TestEslintProbePathsIgnoreDotDirectories(t *testing.T) {
	root := t.TempDir()
	writeNestedFixtureFile(t, filepath.Join(root, ".next", "static"), "chunk.js", "")
	writeNestedFixtureFile(t, filepath.Join(root, project.Dir), "eslint.config.mjs", "")
	writeGoldenFixtureFile(t, root, "eslint.config.js", "export default [];\n")
	p := project.Project{Root: root, Source: root}

	for _, path := range eslintProbePaths(p) {
		if strings.Contains(path, ".next") || strings.Contains(path, project.Dir) {
			t.Errorf("eslintProbePaths() = %q, want nothing under a dot-directory", path)
		}
	}
}

// TestEslintProbePathsWalkADotPrefixedSourceRoot is the other side of the
// same condition. The skip applies to directories the walk descends into,
// never to the root it starts from: a project whose source directory is
// itself dot-prefixed is an ordinary layout, and skipping it would probe
// nothing at all.
func TestEslintProbePathsWalkADotPrefixedSourceRoot(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, ".app")
	writeNestedFixtureFile(t, filepath.Join(source, "src"), "thing.ts", "")
	writeGoldenFixtureFile(t, source, "eslint.config.js", "export default [];\n")
	p := project.Project{Root: root, Source: source}

	paths := eslintProbePaths(p)
	if !slices.Contains(paths, "src/thing.ts") {
		t.Errorf("eslintProbePaths() = %v, want src/thing.ts: the root is never what the skip is about", paths)
	}
}

// TestEslintProbePathsCoverTheConfigsOwnExtension is the invariant the
// withdrawal rule leans on and a reader would reasonably doubt: the union
// the detector builds has to include the config file's own extension, not
// only the extensions of the sources beside it.
//
// A project registering a plugin globally rather than under a files matcher
// shows it on every path including the config, and one registering it for
// TS only shows it on none of the config's kind — so a set that covered
// sources alone would answer for a narrower world than "any file dharness
// would lint". It holds for free because a flat config is itself a source
// file at a root the walk never skips, which is exactly the kind of "holds
// for free" that stops holding silently.
func TestEslintProbePathsCoverTheConfigsOwnExtension(t *testing.T) {
	root := t.TempDir()
	writeNestedFixtureFile(t, filepath.Join(root, "src"), "a.ts", "")
	writeNestedFixtureFile(t, filepath.Join(root, "src"), "b.tsx", "")
	writeGoldenFixtureFile(t, root, "eslint.config.mjs", "export default [];\n")
	p := project.Project{Root: root, Source: root}

	paths := eslintProbePaths(p)

	if !slices.Contains(paths, "eslint.config.mjs") {
		t.Errorf("eslintProbePaths() = %v, want the config's own extension covered", paths)
	}
	for _, want := range []string{"src/a.ts", "src/b.tsx"} {
		if !slices.Contains(paths, want) {
			t.Errorf("eslintProbePaths() = %v, want %s covered too", paths, want)
		}
	}
}

// --------------------------------------------------- rules thresholds
//
// Every test below drives the real step over a real temporary tree. The
// thresholds file is the whole deliverable, so reading it back is the only
// evidence that counts: a private helper returning the right struct would
// prove nothing about what a project finds on disk.

// writeThresholdsFixture writes a rules file under p.Root and returns its
// path.
func writeThresholdsFixture(t *testing.T, p project.Project, raw string) string {
	t.Helper()

	path := filepath.Join(p.Root, project.Dir, ownedRules)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRulesThresholdsStepWritesTheDefaultsForAProjectThatNeverDecided is the
// adoption case and §15's convergence rule over this file: no file at all is
// the defaults, the first write is already the answer so a second run writes
// nothing, and replaying it produces the same bytes again.
func TestRulesThresholdsStepWritesTheDefaultsForAProjectThatNeverDecided(t *testing.T) {
	root := t.TempDir()
	p := project.At(root, root)

	if (rulesThresholdsStep{}).Satisfied(p) {
		t.Fatal("Satisfied() = true before the thresholds file exists")
	}
	if _, delegated := (rulesThresholdsStep{}).Delegated(p); delegated {
		t.Fatal("Delegated() ok = true for a file that does not exist, want false")
	}

	if _, err := (rulesThresholdsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	path := filepath.Join(root, project.Dir, ownedRules)
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("Apply() did not write the thresholds file: %v", err)
	}
	got := decodedThresholds(t, first)
	if got.MaxFileLines != 500 || got.CountComments || got.CountBlankLines {
		t.Errorf("written thresholds = %+v, want 500 with both counting flags false", got)
	}
	if !(rulesThresholdsStep{}).Satisfied(p) {
		t.Fatal("Satisfied() = false after the first Apply(), want convergence")
	}

	if _, err := (rulesThresholdsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("second Apply() = %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Errorf("replay drifted:\nfirst  %q\nsecond %q", first, second)
	}
}

// TestRulesThresholdsStepUpgradesAFileWrittenBeforeTheFlagsExisted is the
// upgrade path: a file from an earlier dharness gains the two flags, and
// every number the project had already chosen survives it.
func TestRulesThresholdsStepUpgradesAFileWrittenBeforeTheFlagsExisted(t *testing.T) {
	root := t.TempDir()
	p := project.At(root, root)
	writeThresholdsFixture(t, p, "{\n  \"schema\": \"dharness.rules/v1\",\n  \"maxFileLines\": 300,\n  \"roleSuffixes\": [\".ts\"]\n}\n")

	if (rulesThresholdsStep{}).Satisfied(p) {
		t.Fatal("Satisfied() = true for a file that predates the counting flags, want false")
	}

	if _, err := (rulesThresholdsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(root, project.Dir, ownedRules))
	if err != nil {
		t.Fatal(err)
	}
	got := decodedThresholds(t, raw)
	if got.MaxFileLines != 300 || !slices.Equal(got.RoleSuffixes, []string{".ts"}) {
		t.Errorf("upgrade lost the project's own choices: %+v", got)
	}
	if got.CountComments || got.CountBlankLines {
		t.Errorf("upgrade left the counting flags %t/%t, want both false", got.CountComments, got.CountBlankLines)
	}
}

// TestRulesThresholdsStepKeepsEveryCountingCombination pins that all four
// combinations survive a sync, explicit false included: a project that chose
// true must not be reset, and one that chose false must not be flipped by a
// default that happens to share its value.
func TestRulesThresholdsStepKeepsEveryCountingCombination(t *testing.T) {
	for _, combination := range []struct {
		comments bool
		blanks   bool
	}{
		{comments: false, blanks: false},
		{comments: false, blanks: true},
		{comments: true, blanks: false},
		{comments: true, blanks: true},
	} {
		t.Run(fmt.Sprintf("comments=%t blanks=%t", combination.comments, combination.blanks), func(t *testing.T) {
			root := t.TempDir()
			p := project.At(root, root)
			writeThresholdsFixture(t, p, fmt.Sprintf(
				`{"maxFileLines":250,"roleSuffixes":[".ts"],"countComments":%t,"countBlankLines":%t}`,
				combination.comments, combination.blanks))

			if _, err := (rulesThresholdsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
				t.Fatalf("Apply() = %v", err)
			}

			raw, err := os.ReadFile(filepath.Join(root, project.Dir, ownedRules))
			if err != nil {
				t.Fatal(err)
			}
			got := decodedThresholds(t, raw)
			if got.CountComments != combination.comments || got.CountBlankLines != combination.blanks {
				t.Errorf("written flags = comments %t blanks %t, want %t/%t",
					got.CountComments, got.CountBlankLines, combination.comments, combination.blanks)
			}
			if got.MaxFileLines != 250 || !slices.Equal(got.RoleSuffixes, []string{".ts"}) {
				t.Errorf("a valid threshold was lost while the flags were kept: %+v", got)
			}
			if !(rulesThresholdsStep{}).Satisfied(p) {
				t.Error("Satisfied() = false after Apply(), want convergence in one run")
			}
		})
	}
}

// TestRulesThresholdsStepPreservesUnknownKeysAcrossSync pins the whole
// document's round trip: a normalized file keeps every key dharness does not
// read — values included, and a number's own literal with them, so a 1e309 or
// a hand-written 9007199254740993 inside a project key is never re-parsed — so
// a project that stores extra data beside the thresholds does not lose it on
// the next commit.
func TestRulesThresholdsStepPreservesUnknownKeysAcrossSync(t *testing.T) {
	t.Run("unknown keys and their raw numbers survive", func(t *testing.T) {
		root := t.TempDir()
		p := project.At(root, root)
		writeThresholdsFixture(t, p, `{"maxFileLines":120,"repo":{"owner":"team"},"limits":{"hard":1e309,"exact":9007199254740993},"note":"keep me"}`)

		if _, err := (rulesThresholdsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
			t.Fatalf("Apply() = %v", err)
		}

		raw, err := os.ReadFile(filepath.Join(root, project.Dir, ownedRules))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			`"maxFileLines": 120`,
			`"note": "keep me"`,
			`"owner": "team"`,
			`"hard": 1e309`,
			`"exact": 9007199254740993`,
		} {
			if !strings.Contains(string(raw), want) {
				t.Errorf("the project's own value %s did not survive:\n%s", want, raw)
			}
		}
	})

	// The public half of the numeric contract with the plugin: it validates
	// this field with `Number.isInteger(value) && value > 0`, which has no
	// upper bound, so a whole ceiling above Go's own int range is still the
	// project's decision and must survive the write untouched.
	t.Run("a ceiling the plugin would honour survives", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			raw  string
			want string
		}{
			{name: "above any 64-bit integer", raw: "1e19", want: "10000000000000000000"},
			{name: "past the float64 integer precision", raw: "9007199254740993", want: "9007199254740992"},
			{name: "the largest finite float64", raw: "1e308", want: "1e+308"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				root := t.TempDir()
				p := project.At(root, root)
				writeThresholdsFixture(t, p, fmt.Sprintf(`{"maxFileLines":%s,"roleSuffixes":[".ts"]}`, tc.raw))

				if _, err := (rulesThresholdsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
					t.Fatalf("Apply() = %v", err)
				}

				raw, err := os.ReadFile(filepath.Join(root, project.Dir, ownedRules))
				if err != nil {
					t.Fatal(err)
				}
				if want := `"maxFileLines": ` + tc.want; !strings.Contains(string(raw), want) {
					t.Errorf("the ceiling the plugin honours was not preserved:\n got %s\nwant a line with %s", raw, want)
				}
			})
		}
	})
}

// TestRulesThresholdsStepPreservesWhatItCannotReadAndDelegatesIt is the
// preserve-and-delegate contract: malformed JSON and a non-object document
// are left byte-for-byte alone, reported as the agent's to repair, and never
// overwritten even when Apply is called directly — Delegated is what keeps
// it out of a normal run, and Apply's own guard is what keeps a direct call
// honest.
func TestRulesThresholdsStepPreservesWhatItCannotReadAndDelegatesIt(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{name: "malformed JSON", raw: "{\n  \"maxFileLines\": 300,\n"},
		{name: "a zero-byte file", raw: ""},
		{name: "a null document", raw: "null\n"},
		{name: "an array", raw: "[1, 2]\n"},
		{name: "a scalar", raw: "500\n"},
		{name: "a string", raw: "\"thresholds\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			p := project.At(root, root)
			path := writeThresholdsFixture(t, p, tc.raw)

			if (rulesThresholdsStep{}).Satisfied(p) {
				t.Error("Satisfied() = true for a document dharness cannot read, want false")
			}
			why, delegated := (rulesThresholdsStep{}).Delegated(p)
			if !delegated {
				t.Fatal("Delegated() ok = false, want true — the file is the agent's to repair")
			}
			if !strings.Contains(why, thresholdsRelPath()) || !strings.Contains(why, "dharness sync") {
				t.Errorf("Delegated() why = %q, want it to name the file and the command that resumes the run", why)
			}

			if _, err := (rulesThresholdsStep{}).Apply(p, &Writer{}, io.Discard); err == nil {
				t.Error("Apply() = nil, want an error — a direct call must not overwrite what a normal run delegates")
			}

			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != tc.raw {
				t.Errorf("the file changed:\n got %q\nwant %q", after, tc.raw)
			}
		})
	}
}

// TestRulesThresholdsStepPreservesAnUnreadableFile covers the read-error
// branch with a real failure the filesystem can produce without permissions:
// a directory where the file belongs.
func TestRulesThresholdsStepPreservesAnUnreadableFile(t *testing.T) {
	root := t.TempDir()
	p := project.At(root, root)
	path := filepath.Join(root, project.Dir, ownedRules)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}

	if (rulesThresholdsStep{}).Satisfied(p) {
		t.Error("Satisfied() = true for an unreadable path, want false")
	}
	if _, delegated := (rulesThresholdsStep{}).Delegated(p); !delegated {
		t.Error("Delegated() ok = false, want true for an unreadable path")
	}
	if _, err := (rulesThresholdsStep{}).Apply(p, &Writer{}, io.Discard); err == nil {
		t.Error("Apply() = nil, want an error for an unreadable path")
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Errorf("the unreadable path was disturbed: info=%v err=%v", info, err)
	}
}

// TestRulesThresholdsStepUndoRestoresTheOriginalBytes keeps the write inside
// the run's transaction: whatever the file said before a sync, a rolled-back
// run puts those bytes back.
func TestRulesThresholdsStepUndoRestoresTheOriginalBytes(t *testing.T) {
	root := t.TempDir()
	p := project.At(root, root)
	original := `{"maxFileLines":275,"roleSuffixes":[".ts"]}`
	path := writeThresholdsFixture(t, p, original)

	w := &Writer{}
	if _, err := (rulesThresholdsStep{}).Apply(p, w, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}
	if err := w.Undo(); err != nil {
		t.Fatalf("Undo() = %v", err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("Undo() did not restore the thresholds file: %v", err)
	}
	if string(after) != original {
		t.Errorf("Undo() restored %q, want the bytes it found %q", after, original)
	}
}

// TestRunPreservesABrokenThresholdsFileAndStillWritesTheOtherOwnedFiles is
// the reason this is a step of its own rather than a clause in
// ownedFilesStep: a broken thresholds file is delegated, and the gate,
// architecture and ESLint files dharness owns are still written in the same
// run. Folding the two into one Delegated answer would silently skip all
// three.
func TestRunPreservesABrokenThresholdsFileAndStillWritesTheOtherOwnedFiles(t *testing.T) {
	root := t.TempDir()
	p := project.At(root, root)
	p.InRepository = true
	broken := "{\n  \"maxFileLines\":\n"
	thresholds := writeThresholdsFixture(t, p, broken)

	t.Cleanup(runner.SetForTest(func(runner.Command, io.Writer, io.Writer) error { return nil }))
	t.Cleanup(project.SetGitOutputForTest(func(string, ...string) ([]byte, error) { return nil, nil }))

	steps, _, err := Run(p)
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}

	var thresholdsResult *report.StepResult
	for i := range steps {
		if steps[i].ID == (rulesThresholdsStep{}).ID() {
			thresholdsResult = &steps[i]
		}
	}
	if thresholdsResult == nil {
		t.Fatalf("Run() returned no result for %q", (rulesThresholdsStep{}).ID())
	}
	if thresholdsResult.Status != report.Delegated {
		t.Errorf("thresholds step status = %q, want delegated — the broken file is the agent's to repair", thresholdsResult.Status)
	}
	if !strings.Contains(thresholdsResult.Why, thresholdsRelPath()) {
		t.Errorf("Why = %q, want it to name %s", thresholdsResult.Why, thresholdsRelPath())
	}

	after, err := os.ReadFile(thresholds)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != broken {
		t.Errorf("the broken file changed:\n got %q\nwant %q", after, broken)
	}

	for _, name := range []string{ownedLefthook, ownedFallow, ownedEslintName(projectEslintModule(p))} {
		if _, err := os.Stat(filepath.Join(root, project.Dir, name)); err != nil {
			t.Errorf("%s was not written while the thresholds step was delegated: %v", name, err)
		}
	}
}

// TestRulesThresholdsStepIsRegisteredRightAfterTheOwnedFilesStep pins the
// one structural fact the split depends on: the thresholds step applies
// immediately after the step that writes the rest of the owned files, so the
// directory exists and the two never fight over the same file.
func TestRulesThresholdsStepIsRegisteredRightAfterTheOwnedFilesStep(t *testing.T) {
	for i, step := range Plan() {
		if _, ok := step.(rulesThresholdsStep); !ok {
			continue
		}
		if i == 0 {
			t.Fatal("rulesThresholdsStep is first in Plan(), so ownedFilesStep never runs before it")
		}
		if _, ok := Plan()[i-1].(ownedFilesStep); !ok {
			t.Errorf("Plan()[%d] is %T, want ownedFilesStep immediately before rulesThresholdsStep", i-1, Plan()[i-1])
		}
		return
	}
	t.Fatal("rulesThresholdsStep is not registered in Plan()")
}

// lefthookExtendsFixture writes one hook into a fresh root and returns the
// project, so a scenario asserts the delegation answer it expects before the
// merge runs.
func lefthookExtendsFixture(t *testing.T, hook string) project.Project {
	t.Helper()
	root := t.TempDir()
	writeStepFixtureFile(t, root, lefthookConfig, hook)
	return project.Project{Root: root, Source: root}
}

// applyLefthookExtendsStep runs the merge the way a sync does and returns the
// config's bytes afterwards.
func applyLefthookExtendsStep(t *testing.T, p project.Project) string {
	t.Helper()
	if _, err := (lefthookExtendsStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(p.Root, lefthookConfig))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
