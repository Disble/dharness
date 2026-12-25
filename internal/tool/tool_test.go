package tool

import (
	"slices"
	"testing"
)

// TestFallowConfigPathAndJSONArgs pins the exact two argument lists
// design.md Decision 5 measured against the reference project: local fallow
// binary ~350 ms, 26 top-level keys, and the `loaded config: <path>`
// preamble on stderr only, so stdout needs no stripping. A mutant altering
// either flag string dies here.
func TestFallowConfigPathAndJSONArgs(t *testing.T) {
	if got := FallowConfigPath(); !slices.Equal(got, []string{"config", "show", "--path"}) {
		t.Errorf("FallowConfigPath() = %v, want [config show --path]", got)
	}
	if got := FallowConfigJSON(); !slices.Equal(got, []string{"config", "show", "--format", "json"}) {
		t.Errorf("FallowConfigJSON() = %v, want [config show --format json]", got)
	}
}

// The architecture hand-off prints these two and never runs them, so nothing
// else would notice a spelling fallow removed: v4 dropped `list --boundaries`
// and `dead-code --boundary-violations`.
func TestFallowBoundaryArgsUseTheV4Subcommands(t *testing.T) {
	if got := FallowBoundaries(); !slices.Equal(got, []string{"project", "boundaries"}) {
		t.Errorf("FallowBoundaries() = %v, want [project boundaries]", got)
	}
	if got := FallowBoundaryViolations(); !slices.Equal(got, []string{"architecture", "--only-rules", "boundaries"}) {
		t.Errorf("FallowBoundaryViolations() = %v, want [architecture --only-rules boundaries]", got)
	}
}

// TestFallowAuditPinsTheBaseAndTheScope pins the two flags that make audit
// answer about the staged change rather than about the branch, and the
// measurement behind each — see FallowAudit for the full record.
//
// Measured against fallow 3.16.0 on a branch of 24 changed files with one
// clean file staged: bare `audit` reported "Audit scope: 25 changed files vs
// main (local main)" and exited 1 on 24 complexity findings and 8 clone
// groups, none of them in the staged file. Adding both flags took the same
// repository to exit 0, while a deliberately bad staged file still exited 1
// with exactly one finding and one clone group.
//
// A mutant dropping either flag dies here, and they are separate assertions
// because they fail differently: without --changed-since the base returns to
// the merge-base and the branch's inherited debt blocks the commit; without
// --diff-stdin the scope reaches files that were never staged.
func TestFallowAuditPinsTheBaseAndTheScope(t *testing.T) {
	got := FallowAudit()

	if len(got) == 0 || got[0] != "audit" {
		t.Fatalf("FallowAudit() = %v, want the audit subcommand first", got)
	}
	base := slices.Index(got, "--changed-since")
	if base < 0 || base+1 >= len(got) || got[base+1] != "HEAD" {
		t.Errorf("FallowAudit() = %v, want --changed-since HEAD; without it the base is the merge-base and the whole branch is audited", got)
	}
	if !slices.Contains(got, "--diff-stdin") {
		t.Errorf("FallowAudit() = %v, want --diff-stdin; without it the scope reaches files that were never staged", got)
	}
	// No --gate. new-only is already the default, and restating a tool's own
	// default is the noise every adopting repository then has to maintain.
	for _, arg := range got {
		if arg == "--gate" {
			t.Errorf("FallowAudit() carries --gate: new-only is already fallow's default, so this restates it: %v", got)
		}
	}
}

// duplication stays a whole-repository question. It exposes the same --changed-since
// and --diff-stdin flags audit does, and it deliberately takes neither: the
// duplication ceiling is a wall rather than a ratchet, which is the only
// reason it is a separate invocation instead of a flag on audit.
func TestFallowDuplicationStaysWholeRepository(t *testing.T) {
	got := FallowDuplication()

	if !slices.Equal(got, []string{"duplication"}) {
		t.Errorf("FallowDuplication() = %v, want [duplication]", got)
	}
}

// FallowDuplicationReport is a pointer the gate prints and never runs, so it has to
// name the same whole-repository command the stage runs plus the JSON form —
// no base, no diff, nothing that would narrow the scope the reader was just
// told about. A mutant dropping --format or folding it into FallowDuplication dies
// here, and so does one that quietly adds a scope flag to either list.
func TestFallowDuplicationReportAsksTheSameQuestionInJSON(t *testing.T) {
	got := FallowDuplicationReport()

	if !slices.Equal(got, []string{"duplication", "--format", "json"}) {
		t.Errorf("FallowDuplicationReport() = %v, want [duplication --format json]", got)
	}
	// The stage's own list must not have grown a format flag: the gate runs
	// `duplication` and reads its rendered output, and a JSON stage would make
	// dharness the interpreter of a report it currently only relays.
	if stage := FallowDuplication(); !slices.Equal(stage, []string{"duplication"}) {
		t.Errorf("FallowDuplication() = %v, want the stage to stay [duplication]", stage)
	}
}

// TestESLintStagedSuppressesTheIgnoredFileWarning covers a warning dharness
// causes and only dharness can answer for.
//
// The gate names every staged file explicitly, and ESLint warns when a file
// it was handed is one its config ignores: "File ignored because of a
// matching ignore pattern." Since the layer dharness writes ignores the
// .dharness/ directory — so its own generated config stops failing its own
// require-jsdoc rule — committing a change to that directory prints the
// warning on the gate, about a list dharness built rather than about
// anything the user did.
//
// --no-warn-ignored is ESLint's own answer, in its own --help: "Suppress
// warnings when the file list includes ignored files". It suppresses nothing
// actionable, because the file list is not the user's to change.
func TestESLintStagedSuppressesTheIgnoredFileWarning(t *testing.T) {
	args := ESLintStaged([]string{"src/a.ts"})

	if !contains(args, "--no-warn-ignored") {
		t.Errorf("ESLintStaged() = %v, want --no-warn-ignored", args)
	}
	if !contains(args, "src/a.ts") {
		t.Errorf("ESLintStaged() = %v, want it to still name the staged file", args)
	}
}

// ESLint 10 resolves configuration per linted file, walking up from that
// file's own directory, so a file inside .dharness/ makes ESLint load
// .dharness/eslint.config.mjs — dharness's own factory export — as its
// configuration and exit 2 before it lints anything. The staged list is
// dharness's artifact, so the generated paths never reach the tool.
func TestESLintTargetsDropsTheOwnedDirectory(t *testing.T) {
	got := ESLintTargets(".dharness", []string{
		".dharness/eslint.config.mjs",
		".dharness/coverage-tiers.mjs",
		".dharness/nested/deep.mjs",
		"src/app.mjs",
	})
	want := []string{"src/app.mjs"}
	if !slices.Equal(got, want) {
		t.Errorf("ESLintTargets() = %v, want %v", got, want)
	}
}

// The boundary is the separator, not the string: a sibling path that merely
// shares the prefix is not inside the owned directory.
func TestESLintTargetsKeepsPathsThatOnlyShareThePrefix(t *testing.T) {
	files := []string{".dharness-notes.mjs", "src/.dharnessing.mjs"}
	if got := ESLintTargets(".dharness", files); !slices.Equal(got, files) {
		t.Errorf("ESLintTargets() = %v, want every path kept: %v", got, files)
	}
}

// In a split layout the owned directory sits above the directory ESLint runs
// in, so there is no path under it to drop and the list passes through
// unchanged.
func TestESLintTargetsWithoutAnOwnedDirectoryKeepsEveryPath(t *testing.T) {
	files := []string{"src/app.mjs"}
	if got := ESLintTargets("", files); !slices.Equal(got, files) {
		t.Errorf("ESLintTargets() = %v, want %v", got, files)
	}
}

// An all-owned list narrows to nothing, which is the caller's signal that this
// stage has nothing it may lint.
func TestESLintTargetsReturnsNothingWhenEveryPathIsOwned(t *testing.T) {
	if got := ESLintTargets(".dharness", []string{".dharness/coverage-tiers.mjs"}); len(got) != 0 {
		t.Errorf("ESLintTargets() = %v, want nothing", got)
	}
}

// TestESLintDiagnosticsPinsTheMachineVerdict pins the argv of the one lint
// invocation sync uses to ask whether the wired config can read the
// project's own sources: machine JSON on stdout, so dharness reads
// ESLint's `fatal` flag instead of its prose, and --no-warn-ignored for the
// same reason ESLintStaged passes it — a path the consumer's global ignore
// deliberately drops must read as an empty result rather than as a warning
// about a file list the user did not build.
func TestESLintDiagnosticsPinsTheMachineVerdict(t *testing.T) {
	got := ESLintDiagnostics([]string{"src/a.ts", "src/b.tsx"})

	want := []string{"--no-warn-ignored", "--format", "json", "src/a.ts", "src/b.tsx"}
	if !slices.Equal(got, want) {
		t.Errorf("ESLintDiagnostics() = %v, want %v", got, want)
	}
}

// TestMutateNamesEveryPathInOneArgument pins the comma join. Stryker 9.6.1's own
// stryker-cli.js parses --mutate with a splitter that ignores the previous
// value on a repeated flag (stryker-cli.js:11-14,114), so dharness emitting
// one --mutate per path silently mutated only the last one named. The fix is
// one --mutate whose value is every path joined by commas.
func TestMutateNamesEveryPathInOneArgument(t *testing.T) {
	args := StrykerMutate([]string{"src/a.ts", "src/b.ts"}, "vitest", "", "sandbox", 2)

	count := 0
	for _, arg := range args {
		if arg == "--mutate" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("StrykerMutate() carries %d --mutate flag(s), want exactly 1: %v", count, args)
	}

	index := slices.Index(args, "--mutate")
	if index < 0 || index+1 >= len(args) || args[index+1] != "src/a.ts,src/b.ts" {
		t.Errorf("StrykerMutate() = %v, want --mutate src/a.ts,src/b.ts", args)
	}
}

// A single path still carries no comma: joining one element changes nothing.
func TestMutateJoinsASinglePathWithNoComma(t *testing.T) {
	args := StrykerMutate([]string{"src/a.ts"}, "vitest", "", "sandbox", 2)

	index := slices.Index(args, "--mutate")
	if index < 0 || index+1 >= len(args) || args[index+1] != "src/a.ts" {
		t.Errorf("StrykerMutate() = %v, want --mutate src/a.ts", args)
	}
}

// TestMutateOmitsTheFlagWithNoPaths pins the empty case rather than leaving it
// to whatever strings.Join(nil, ",") happens to produce: no paths means no
// --mutate flag at all, never one carrying an empty value Stryker would read
// as "mutate nothing named", which is a different question from "mutate
// everything" — Stryker's own default when --mutate is absent entirely.
func TestMutateOmitsTheFlagWithNoPaths(t *testing.T) {
	args := StrykerMutate(nil, "vitest", "", "sandbox", 2)

	if slices.Contains(args, "--mutate") {
		t.Errorf("StrykerMutate() = %v, want no --mutate flag for zero paths", args)
	}
}

// A scope named by a config file reaches Stryker as run's own [configFile]
// operand, with no --mutate to overrule the file's mutate key, and with every
// other flag a run without an incremental file carries.
func TestStrykerMutateFromConfigNamesTheFileInsteadOfTheScope(t *testing.T) {
	args := StrykerMutateFromConfig("scoped.stryker.config.json", "vitest", "sandbox", 3)

	want := []string{
		"run", "scoped.stryker.config.json",
		"--testRunner", "vitest",
		"--force",
		"--concurrency", "3",
		"--tempDirName", "sandbox",
		"--cleanTempDir", "always",
		"--reporters", "clear-text,json,event-recorder",
	}
	if !slices.Equal(args, want) {
		t.Errorf("StrykerMutateFromConfig() = %v, want %v", args, want)
	}
}
