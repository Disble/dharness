// Package tool holds the invocation of every CLI dharness wraps.
//
// These argument lists are the product. dharness owns no configuration file
// inside the project and translates no format: what it contributes over
// calling the tools by hand is exactly the flags below, in the order below.
// Keeping them in one file means a flag is changed in one place and reviewed
// as a whole.
//
// The one file dharness does generate lives outside the project instead:
// internal/cli.writeStagedStrykerConfig writes --staged's own Stryker config
// into the disposable snapshot, never into the project, because cmd.exe's
// 8191-character line cap refuses a --mutate large enough to name a whole
// staged change. It is removed with the snapshot.
package tool

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Disble/dharness/internal/runner"
)

// Binary names exposed by the wrapped packages.
const (
	ReactDoctor = "react-doctor"
	Fallow      = "fallow"
	Stryker     = "stryker"
	ESLint      = "eslint"
)

const strykerCoreLatest = "@stryker-mutator/core@latest"

var strykerRunnerPackages = map[string]string{
	"vitest": "@stryker-mutator/vitest-runner",
	"jest":   "@stryker-mutator/jest-runner",
}

// ErrUnsupportedStrykerExecution identifies a package manager or runner that
// cannot form the required transient Core-plus-runner environment.
var ErrUnsupportedStrykerExecution = errors.New("unsupported Stryker remote execution")

// LatestSpec names the current release of the package behind a wrapped binary.
// The explicit tag matters: npx once resolved react-doctor 0.2.1 from cache
// while react-doctor@latest resolved 0.9.11.
func LatestSpec(binary string) string {
	if binary == Stryker {
		return strykerCoreLatest
	}
	return binary + "@latest"
}

// StrykerPackages names what the project must have installed to mutate, each
// spec pinned to @latest.
//
// dharness installs these instead of provisioning a transient environment, and
// the reason is measured rather than reasoned. Stryker's TSConfigPreprocessor
// imports typescript dynamically from its own location, so a copy of Core
// unpacked into a bunx or npx temporary directory cannot resolve the compiler
// the project installed: every project holding a tsconfig.json died with
// ERR_MODULE_NOT_FOUND before its first mutant. The project's own node_modules
// is the one place Core and the compiler resolve each other.
//
// The transient route also did not do what it claimed. Measured on 2026-08-13,
// bun keeps only the last --package of an invocation and drops the rest, so the
// environment built for "Core and its runner together" held the runner alone
// and reached Core transitively, at the runner's pinned range instead of the
// requested @latest.
//
// @latest on every run is that route's one real benefit, kept: the manager
// re-resolves the tag, so a project sitting on 8.2.6 is lifted to 9.6.1 by the
// install itself and dharness never compares a version. Measured — that exact
// upgrade took 5.7s, and a run with nothing to do costs 436ms and leaves
// package.json byte-identical.
func StrykerPackages(packageManager string, yarnPnP bool, testRunner string) ([]string, error) {
	runnerPackage, ok := strykerRunnerPackages[testRunner]
	if !ok {
		return nil, fmt.Errorf("%w: Stryker has no supported package for test runner %q; use vitest or jest", ErrUnsupportedStrykerExecution, testRunner)
	}
	if packageManager == "yarn" && yarnPnP {
		return nil, fmt.Errorf("%w: Stryker cannot run in a Yarn Plug'n'Play project because it exposes no node_modules for Stryker to resolve the project's compiler through; configure nodeLinker: node-modules, run yarn install, then retry", ErrUnsupportedStrykerExecution)
	}
	if !knownManager(packageManager) {
		return nil, fmt.Errorf("%w: dharness cannot install Stryker with package manager %q; use npm, pnpm, yarn, or bun", ErrUnsupportedStrykerExecution, packageManager)
	}
	return []string{strykerCoreLatest, runnerPackage + "@latest"}, nil
}

// StrykerServe builds the `stryker serve stdio` invocation for MSP discovery:
// the project-local binary in the snapshot source, low priority, and no extra
// CLI options at all. Configuration travels through the MSP configure payload
// (or Stryker's own default resolution), never through argv, so discovery
// observes the project's effective `mutate` decision before dharness narrows it.
func StrykerServe(binaryPath, dir string) runner.Command {
	return runner.Command{
		Label:       Stryker,
		Name:        binaryPath,
		Args:        []string{"serve", "stdio"},
		Dir:         dir,
		LowPriority: true,
	}
}

// VitestRelated builds the one aggregate related-test command: every retained
// file in a single `vitest related` run writing JSON to a run-owned file. The
// optional config travels only when the snapshot selection names one.
//
// It runs at normal priority, unlike Stryker's mutant phase. These are the
// project's ordinary tests with their ordinary timeouts: below normal priority
// on a loaded machine, jsdom tests overran vitest's 5s default and failed for
// no reason in the code, while the same set passed in full at normal
// priority. Low priority is a remedy for a run that saturates the machine,
// and this one does not.
func VitestRelated(binaryPath, dir string, files []string, output, config string) runner.Command {
	args := append([]string{"related"}, files...)
	args = append(args, "--run", "--passWithNoTests", "--reporter=json", "--outputFile", output)
	if config != "" {
		args = append(args, "--config", config)
	}
	return runner.Command{Label: "vitest", Name: binaryPath, Args: args, Dir: dir}
}

// JestRelated builds the J2-confirmed list-only command: related tests as a
// JSON array on stdout, nothing executed. The executing fallback does not
// exist because J2's kill condition was never met. It runs at normal priority
// for the same reason VitestRelated does.
func JestRelated(binaryPath, dir string, files []string) runner.Command {
	args := append([]string{"--findRelatedTests"}, files...)
	args = append(args, "--listTests", "--json")
	return runner.Command{Label: "jest", Name: binaryPath, Args: args, Dir: dir}
}

// StrykerLocal invokes the copy of Stryker the project has installed. The path
// is the command name, never an argument to a remote executor.
//
// It sets no priority. That is a per-run decision the caller makes: a
// mutation run starts at normal priority and is lowered once its dry run
// completes (StrykerDryRunCompleted), while `mutate --dry-run` is a dry run
// from start to end and stays at normal priority throughout.
func StrykerLocal(binaryPath, dir, testRunner string, configuredAppendPlugins []string, args ...string) runner.Command {
	appendPlugins := append([]string{}, configuredAppendPlugins...)
	if runnerPackage, ok := strykerRunnerPackages[testRunner]; ok && !contains(appendPlugins, runnerPackage) {
		appendPlugins = append(appendPlugins, runnerPackage)
	}

	commandArgs := append([]string{}, args...)
	if len(appendPlugins) > 0 {
		commandArgs = append(commandArgs, "--appendPlugins", strings.Join(appendPlugins, ","))
	}

	return runner.Command{
		Label: Stryker,
		Name:  binaryPath,
		Args:  commandArgs,
		Dir:   dir,
	}
}

// strykerDryRunCompletedEvent is the suffix of the file Stryker's
// event-recorder reporter writes when the dry run ends: one file per event,
// named NNNNN-<event>.json, so 00000-onDryRunCompleted.json. Checked in the
// published @stryker-mutator/core 6.0.0, 7.0.0, 8.0.0, 9.0.0, 9.6.1 and
// 10.0.0 tarballs.
const strykerDryRunCompletedEvent = "-onDryRunCompleted.json"

// StrykerDefaultEventsDir is where the event-recorder writes when nothing
// configures eventReporter.baseDir: reports/mutation/events relative to the
// directory Stryker runs in. The base dir cannot be moved from the command
// line — --eventReporter.baseDir is refused as an unknown option — only from
// a config file.
func StrykerDefaultEventsDir(dir string) string {
	return filepath.Join(dir, "reports", "mutation", "events")
}

// StrykerDryRunCompleted reports whether the event-recorder has recorded the
// end of the dry run in eventsDir: the condition for
// runner.Command.LowerPriorityWhen on a mutation run.
//
// In a real run the event appeared ~200ms before the first mutant was tested,
// so the switch lands at the start of the phase that saturates the machine
// and after the phase that low priority breaks. A missing directory is false,
// not an error: the recorder creates it when it starts, and a signal that
// never arrives leaves the run at normal priority, which never affects the
// verdict.
//
// It reads the directory rather than globbing it, so a path holding glob
// metacharacters such as [id] cannot change what matches.
func StrykerDryRunCompleted(eventsDir string) func() bool {
	return func() bool {
		entries, err := os.ReadDir(eventsDir)
		if err != nil {
			return false
		}
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), strykerDryRunCompletedEvent) {
				return true
			}
		}
		return false
	}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// ReactDoctorStaged scopes react-doctor to the index.
//
// Verified against react-doctor 0.9.11 by running it, not by reading about it.
// Its own --help examples advertise a --blocking flag that the published
// binary rejects outright; the exit code already fails on errors by default,
// which is what that flag was for.
//
// --no-dead-code is the ownership split made real: fallow owns the repository
// graph — dead code, dependencies, cycles — and running both analysers over it
// buys duplicated work and two sets of findings that can disagree.
//
// --no-score also covers telemetry, which is documented as its alias. It and
// --no-supply-chain are both on by default and both reach the network, which a
// gate that runs on every commit must not do.
//
// There is no flag for the "Agent guidance" block — thirteen lines of
// instructions addressed to a model — or for the marketing footer that
// follows it, which together are most of what a clean run prints. Measured
// against 0.9.12's own --help: the only switch that removes them is --json,
// documented as "suppresses other output", and taking it would make dharness
// the renderer of react-doctor's findings rather than the thing that runs it.
// That is the boundary §03 draws and the same one FallowAudit's notice is
// left alone for. Filtering the block out of the relayed stream is the same
// trade wearing a different hat. So it stays, and the ask belongs upstream.
func ReactDoctorStaged() []string {
	return []string{
		"--staged",
		"--no-dead-code",
		"--no-score",
		"--no-supply-chain",
		"-y",
	}
}

// FallowAudit reports on the staged change and returns a pass/warn/fail
// verdict.
//
// audit already exits 1 on a fail verdict and already ratchets — its --gate
// default is new-only, so inherited findings are reported without affecting
// the verdict. That part was right and is still not dharness's to build.
//
// What was wrong was leaving the base to audit. The claim this comment used to
// carry — that bare audit is scoped to the changeset — held only in the
// repository it was measured in, which had one changed file, so the branch's
// diff and the staged change were the same set. fallow's --help states the
// real rule: with no base flag the base is "the git merge-base against the
// branch's upstream or the remote default". Measured against fallow 3.16.0 on
// a branch of 24 files with one clean file staged, bare audit exited 1 on 24
// complexity findings and 8 clone groups that the staged change did not touch.
// new-only does not help, because "new" is measured against that same base.
//
// Two flags, and each covers a hole the other leaves:
//
// --changed-since HEAD moves the base to the last commit, which is what the
// ratchet needed all along. Measured: a harmless edit inside a file already
// carrying debt now passes, because against HEAD that debt is correctly
// inherited rather than introduced. The recorded objection to this flag — that
// it "resolves a commit range that cannot see the index" — is false as
// measured on 3.16.0, which reported "Audit scope: 1 changed file vs HEAD" for
// a change that existed only in the index. What is true is that it needs a
// commit to point at, and RunCheck already guards that with HasCommits.
//
// --diff-stdin takes the staged diff and is not a refinement. On its own,
// --changed-since HEAD reported a finding in a file that was never staged —
// the working tree is not the index, and dharness's gate is the index (see
// NotAGitRepositoryError). The diff filter is what holds that line.
//
// The order matters in one direction only: --changed-since HEAD is the safety
// net. Measured, a diff whose paths match nothing is ignored rather than
// rejected, and scope falls back to the file level — which is still the staged
// file set, not the branch. The reverse is the trap: an *empty* diff filters
// everything and audit exits 0 over a genuinely bad staged change, which is
// why RunCheck must never reach this stage with nothing staged.
//
// fallow notices the pair and says so on every run:
//
//	fallow: --diff-file precedes --changed-since for line-level filtering;
//	--changed-since still scopes file discovery. Drop one of them to disable
//	this combination.
//
// That notice is left where it is — dharness reports what a tool says rather
// than editing it — but its closing advice is the one thing not to follow.
// Both flags were measured, and dropping either reopens a hole the other was
// covering: without --changed-since the base returns to the merge-base, and
// without the diff the scope reaches the working tree.
func FallowAudit() []string {
	return []string{"audit", "--changed-since", "HEAD", "--diff-stdin"}
}

// FallowDuplication enforces the duplication ceiling, which audit does not.
//
// Measured against fallow 3.14.0: a repository at 80% duplication with a
// threshold of 3 passes `audit` with exit 0 and fails the duplication command
// with exit 1. audit's verdict is scoped to what the changeset introduces —
// its `--gate` default is new-only — and a percentage over the whole
// repository is a different question, which `duplication` is the command that
// asks.
//
// v3 spelled this command `dupes`. v4 removed that name rather than keeping
// an alias: measured on 4.0.1, it exits 2 and names this one. The gate always
// runs fallow@latest, so there is one spelling here and no version check.
//
// No `--threshold` flag. The number lives in the config dharness owns, where
// the project can read it, argue with it and override it; a flag here would
// be a ceiling nobody could find, and command-line arguments overrule the
// config file, so it would also silently win over a project that had
// disagreed on purpose.
//
// This is a wall rather than a ratchet, and deliberately so after being
// weighed: a repository that inherits duplication above the ceiling is
// blocked until it either refactors or raises the number in its own config.
// `--changed-since` would scope it, but it resolves a commit range and a
// staged change is not a commit — the same reason FallowAudit passes no base.
func FallowDuplication() []string {
	return []string{"duplication"}
}

// FallowDuplicationReport asks the same whole-repository question as FallowDuplication and
// prints the report as JSON on stdout, which is the form a reader can consult
// without reading a rendered one. Like FallowDuplication it carries no base and no
// diff, so the scope stays the whole repository, and it stays a separate
// argument list rather than a flag added to the stage: the gate prints this
// invocation and never runs it, so what the reader gets is the tool's own
// answer rather than a second analysis dharness paid for at commit time.
//
// The two lists are kept in step by their tests, not by one calling the other:
// FallowDuplication must stay exactly ["duplication"] because that is what the gate runs,
// and this one is only ever a pointer.
func FallowDuplicationReport() []string {
	return []string{"duplication", "--format", "json"}
}

// FallowConfigPath prints the resolved config file path, and exits 3 when
// the project has no fallow config at all. It is the probe: --format json
// exits 0 even with no config file (it prints defaults), so it can never be
// used to detect absence. Measured against the reference project: local
// binary roughly 350 ms.
func FallowConfigPath() []string {
	return []string{"config", "show", "--path"}
}

// FallowConfigJSON prints the fully resolved config — `extends` already
// applied — as JSON on stdout. Measured against the reference project: 26
// top-level keys, and the `loaded config: <path>` preamble goes to stderr,
// so stdout needs no stripping. Roughly 350 ms on a local binary.
func FallowConfigJSON() []string {
	return []string{"config", "show", "--format", "json"}
}

// runner returns the --testRunner argument, or nothing when the project's own
// configuration already answers it.
//
// Command-line arguments overrule the config file, so this stays empty when the
// project's own config selected its runner.
func testRunnerArgs(testRunner string) []string {
	if testRunner == "" {
		return nil
	}
	return []string{"--testRunner", testRunner}
}

// StrykerMutate mutates exactly the given paths.
//
// --mutate accepts `file:startLine-endLine`, and a range cannot be combined
// with a glob in the same entry, so the list is always fully computed rather
// than expressed as a pattern.
//
// --incremental reuses the previous report and --force reruns the current
// scope anyway. The pair is deliberate: without --force a scoped rerun would
// reuse stale results, and without --incremental the accumulated report for
// everything outside the scope would be lost.
//
// --concurrency is passed explicitly because the default is derived from the
// core count. It stays deliberately small rather than sized from whatever the
// machine has free at this instant: the mutant phase runs at reduced
// priority, which yields continuously instead of going stale a minute into a
// long run, and a scoped mutation over named paths does not need more.
// The verdict is not a flag. Stryker exposes no --break and no dotted
// equivalent, so the exit code has to come from reading the report it writes;
// see Survivors.
func StrykerMutate(paths []string, testRunner, incrementalFile, sandbox string, concurrency int) []string {
	args := []string{"run"}
	args = append(args, mutate(paths)...)
	args = append(args, testRunnerArgs(testRunner)...)
	// An empty incrementalFile is `dharness mutate --fresh`: the pair is
	// dropped rather than negated, so the run neither reads the accumulated
	// results nor rewrites them. --force stays either way — it is what reruns
	// the named scope, and it means the same thing with no cache to reuse.
	if incrementalFile != "" {
		args = append(args, "--incremental", "--incrementalFile", incrementalFile)
	}
	args = append(args,
		"--force",
		"--concurrency", strconv.Itoa(concurrency),
		// The sandbox goes where dharness can find it again and clean it.
		// cleanTempDir only runs on a successful exit by default, so a failed
		// run leaves a copy of the project inside the repository.
		"--tempDirName", sandbox,
		"--cleanTempDir", "always",
		// clear-text so a person can read it, json so dharness can reach a
		// verdict, and event-recorder so dharness learns when the dry run
		// ends: its onDryRunCompleted event is what lowers the run's priority
		// for the mutant phase (StrykerDryRunCompleted). It never decides a
		// verdict. progress paints a live bar into what is usually a pipe, and
		// html writes a file report nobody in this flow opens.
		"--reporters", "clear-text,json,event-recorder",
	)
	return args
}

// StrykerMutateFromConfig mutates what configFile's own mutate key names, with
// configFile passed as run's [configFile] operand and no --mutate to overrule
// it. Every other flag is StrykerMutate's, for a run with no incremental file.
//
// It exists for a scope a command line cannot hold. On Windows a local
// Stryker is stryker.cmd, which runs through cmd.exe and its 8191-character
// cap, and a long comma-joined --mutate is refused before Stryker starts:
// "The command line is too long." Measured on a real project, the joined
// staged scope passed that cap in 7 to 8 of its last 300 commits, reaching
// 15764 characters and 212 ranges. The config-file mutate key takes the same
// file:start-end entries: measured on Stryker 9.6.1, one range instrumented
// the same 3 mutants from a config file as from --mutate.
func StrykerMutateFromConfig(configFile, testRunner, sandbox string, concurrency int) []string {
	args := StrykerMutate(nil, testRunner, "", sandbox, concurrency)
	return append([]string{args[0], configFile}, args[1:]...)
}

// StrykerDryRun runs the initial test run without mutating anything.
//
// The number of tests it executes is the measurement that decides whether
// scoped review is viable in a repository: the runner derives which tests to
// run from the import graph, and barrel files inflate that graph until every
// test counts as related.
//
// It carries the same --concurrency as the mutation run, and leaving it off was
// a hole rather than a decision. The initial test run is where Stryker starts
// its runner processes, so the phase the budget was written for is the one that
// went unbudgeted: measured on a 20-thread machine, a dry run announced
// "Creating 19 test runner process(es)" and took longer than the mutation it
// was measuring. The budget is a resource budget, and it does not stop applying
// because this run mutates nothing.
func StrykerDryRun(paths []string, testRunner string, concurrency int) []string {
	args := []string{"run"}
	args = append(args, mutate(paths)...)
	args = append(args, testRunnerArgs(testRunner)...)
	return append(args,
		"--dryRunOnly",
		"--concurrency", strconv.Itoa(concurrency),
		// No event-recorder: the whole run is a dry run at normal priority,
		// so there is no switch for its events to signal.
		"--reporters", "clear-text,json",
	)
}

// ESLintTargets narrows the staged list to what the lint stage may be handed:
// everything under ownedDir is dropped.
//
// ownedDir is the directory dharness owns as the linting process sees it —
// relative to the directory ESLint runs in, with forward slashes — or "" when
// that directory lies outside it, which is the split layout's normal case and
// the reason a path here never ascends.
//
// The exclusion is measured, not reasoned. ESLint 10 resolves configuration
// per linted file, starting at that file's own directory and walking upward,
// so a file inside .dharness/ loads .dharness/eslint.config.mjs — the factory
// dharness writes — as its configuration. Measured against ESLint 10.12.0 on a
// project whose root eslint.config.mjs ignores .dharness/**:
//
//	eslint --no-warn-ignored .dharness/coverage-tiers.mjs
//
// exited 2 with "TypeError: Unexpected function." out of the config-array
// loader, the exit 2 eslintConfigErrorNote already reads as ESLint never having
// run; renaming that config away left the same invocation exiting 0 through the
// root config's ignore, and `eslint --no-warn-ignored src/app.mjs` exited 0 in
// the same tree throughout. The walk is upward rather than same-directory:
// .dharness/nested/deep.mjs failed identically.
//
// Ignoring the directory in the config dharness writes does not answer this:
// the lookup happens before any ignore is applied, and --no-warn-ignored
// suppresses a warning rather than a config load. The staged list is dharness's
// own artifact, so the fix belongs on dharness's side of the boundary — never
// name a generated file to the tool. An empty result is the caller's signal
// that the stage has nothing it may lint.
func ESLintTargets(ownedDir string, files []string) []string {
	prefix := ""
	if ownedDir != "" {
		prefix = strings.TrimSuffix(filepath.ToSlash(ownedDir), "/") + "/"
	}

	targets := make([]string, 0, len(files))
	for _, file := range files {
		if prefix != "" && strings.HasPrefix(filepath.ToSlash(file), prefix) {
			continue
		}
		targets = append(targets, file)
	}
	return targets
}

// ESLintStaged lints exactly the staged files, by explicit path.
//
// The list it is given is ESLintTargets' result rather than the raw staged
// list: a path dharness generated is never named here, for the measured reason
// that comment records.
//
// No --cache. It writes .eslintcache into the project's tree, which §03
// would then have to account for as project-owned or dharness-owned, and it
// is stale-prone across branches — a cache keyed on a file's content and
// the config's mtime reports a clean file after a branch switch that
// changed neither. The staged file list is the larger win and it is already
// available. Caching is a measured optimisation, deferred, and this comment
// is here so it is not re-added as an obvious improvement.
//
// The paths arrive relative to p.Source, not to the repository: the command
// runs where the package manager installed ESLint, and git reports paths
// from the repository root — internal/project's
// StagedSourceFilesFromSource does the stripping, so this function stays a
// pure pass-through rather than duplicating that path math.
//
// --no-warn-ignored answers a warning dharness itself causes. Naming files
// explicitly makes ESLint report each one its config ignores — "File ignored
// because of a matching ignore pattern" — and the layer dharness writes
// ignores the .dharness/ directory, so committing a change there prints the
// warning about a file list dharness built rather than about anything the
// user did. It is ESLint's own flag for exactly this, in its own --help
// ("Suppress warnings when the file list includes ignored files"), and it
// suppresses nothing actionable: the file list is not the user's to change.
func ESLintStaged(files []string) []string {
	return append([]string{"--no-warn-ignored"}, files...)
}

// ESLintPrintConfig asks ESLint to resolve its configuration for one file
// and print it, which is how dharness finds out whether the config it just
// wrote can be loaded at all.
//
// It is a read, not a lint: ESLint builds the config array, applies every
// matcher to this one path, and prints the result as JSON. Nothing is
// parsed, so a syntax error in the file is not what this reports; a config
// that throws while loading, or one whose merged objects redefine a plugin,
// is. Exit 2 is ESLint's own configuration-error code and the whole verdict
// (§11) — the JSON on stdout is discarded.
//
// The path is per-file on purpose. A plugin redefinition is only detected
// among the configs that apply to one file, measured against ESLint 9.39.4:
// two configs registering "react-doctor" under files ["**/*.ts"] and
// ["**/*.tsx"] both resolve cleanly, and the same two under one matcher
// exit 2. So a single probe answers for a single extension, and the caller
// decides how many to ask.
func ESLintPrintConfig(file string) []string {
	return []string{"--print-config", file}
}

// ESLintDiagnostics lints an explicit file list and prints machine JSON,
// which is how a sync learns whether the config it just wired can actually
// read the project's sources.
//
// It is a read of a different fact than ESLintPrintConfig's. --print-config
// proves the config array resolves; it parses nothing, so a `.tsx` file the
// consumer's parser cannot handle resolves cleanly and this is the only
// invocation that says so. The verdict is still ESLint's own (§11):
// --format json puts one result per file on stdout, and each message's
// `fatal` flag is what tells a parse or integration diagnostic apart from
// an ordinary rule finding. dharness reads that flag and never the message.
//
// --no-warn-ignored is ESLintStaged's flag for the same reason: the file
// list is dharness's, so a path the consumer's global ignore deliberately
// drops must come back as an empty valid result rather than as a warning
// about a list the user did not build.
//
// No --cache, for ESLintStaged's recorded reason: it writes into the
// project's tree, which §03 would then have to account for.
func ESLintDiagnostics(files []string) []string {
	return append([]string{"--no-warn-ignored", "--format", "json"}, files...)
}

// mutate builds the single --mutate argument Stryker will actually read.
//
// Measured against Stryker 9.6.1's own stryker-cli.js: its splitter for
// --mutate ignores every value but the last on a repeated flag
// (stryker-cli.js:11-14,114), so `dharness mutate a.ts b.ts` emitting one
// --mutate per path mutated only b.ts. The fix is Stryker's own documented
// syntax for naming several paths in one argument: comma-separated.
func mutate(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	return []string{"--mutate", strings.Join(paths, ",")}
}

// FallowBoundaries lists every declared architecture zone with the number of
// files it matched and its expanded rules. The architecture hand-off prints
// it; dharness never runs it.
func FallowBoundaries() []string {
	return []string{"project", "boundaries"}
}

// FallowBoundaryViolations reports the imports that cross a declared zone
// today, and nothing else the architecture command would report. Printed by
// the architecture hand-off, like FallowBoundaries.
func FallowBoundaryViolations() []string {
	return []string{"architecture", "--only-rules", "boundaries"}
}
