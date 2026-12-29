package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/Disble/dharness/internal/project"
	"github.com/Disble/dharness/internal/runner"
	"github.com/Disble/dharness/internal/setup"
	"github.com/Disble/dharness/internal/tool"
)

// The two fallow stages are named after the subcommand each one runs, because
// the binary alone cannot tell them apart and the gate's own output has to.
const (
	fallowAuditStage       = tool.Fallow + " audit"
	fallowDuplicationStage = tool.Fallow + " duplication"
	bunTestStage           = "bun test"
	bunLintStage           = "bun lint"
	bunCheckStage          = "bun check"
)

// RunCheck is the commit gate.
//
// ESLint runs first: measured cheapest of the four stages against the same
// explicit staged file list on a reference project — 1008 ms median against
// react-doctor's 2959 ms, fallow audit's 2102 ms and fallow duplication's 1398 ms
// (three runs each, docs/learning-log.md, 12 August 2026). Local resolution
// is most of why: it skips the remote executor's package-manager round trip
// that react-doctor and fallow both pay on every run.
//
// Native Bun lint and type checks also take explicit staged paths. They
// run after ESLint, before the remote tools.
// react-doctor runs before fallow because --staged scopes it to the change,
// so its cost tracks the diff rather than the repository. fallow follows because audit
// limits what it reports to changed files but still builds the repository graph,
// which gives it a higher floor — the measurement above found fallow cheaper
// than react-doctor on this reference project too, but that question was
// settled before this slice and stays open rather than being resolved here.
// Cheapest first is not a style preference: a failure in an earlier stage
// skips every stage behind it, and that is where most of the saving in a
// gate that runs on every commit comes from. Native Bun tests run last:
// they cover the whole suite, and none needs to run if an earlier stage fails.
//
// One dependency this gate cannot enforce: react-doctor adopts the project's
// ESLint or oxlint JSON configuration when one exists, so a broken lint config
// is read as a broken config in silence. ESLint therefore stays first when
// installed.
func RunCheck(args []string, stdout io.Writer) error {
	flags := newFlagSet("check", stdout, `Run the commit gate: local ESLint, Bun lint and type checks,
react-doctor, fallow, then Bun tests. Stops at the first failure.

The local ESLint is the project directory's install when it has one, and
otherwise each staged file's closest workspace install, run from that
workspace. Staged files with no install or no flat config there are named.

Native controls are enabled by default for detected Bun projects. Set "lint",
"check", or "test" to false in bun-controls.json to disable that control.

Each staged file reads bun-controls.json from its own directory up to the
repository root. The closest file that sets a selector wins; a selector it omits
is inherited. The workspace you run from decides whether tests run, and disabling
"lint" or "check" there also covers staged files outside it. The output names the
workspace file that turned lint or type checks off.

The static controls require Bun 1.5+ and take staged JS/TS paths within the
project, excluding dharness-owned files. Like ESLint, they read working-tree
contents, not staged contents. Tests run the whole suite from the working tree.
A project without tests passes. These controls do not replace ESLint or Vitest.

Bun tests are off by default in projects that use Vitest in any package, and the
gate says so. Set "test" to true to run them or to false to hide the notice.
With dharness-managed Vitest coverage, explicit "test": true is rejected.`)
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if helpRequested(args) {
		return nil
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected check argument %q", flags.Arg(0))
	}

	dir, err := workingDirectory()
	if err != nil {
		return err
	}

	p, err := project.Discover(dir)
	if err != nil {
		return err
	}
	if !p.HasSource() {
		fmt.Fprintln(stdout, noSourceMessage(p))
		return nil
	}

	staged, err := p.StagedSourceFiles()
	if err != nil {
		return err
	}
	if len(staged) == 0 {
		fmt.Fprintln(stdout, "no staged source files, nothing to check")
		return nil
	}

	files, err := p.StagedSourceFilesFromSource()
	if err != nil {
		return err
	}
	// Share ESLint's explicit path scope with Bun's static controls.
	// Remote tools still see the full staged change.
	targets := tool.ESLintTargets(eslintOwnedDir(p), files)

	bun, err := setup.ReadBunControls(p, targets)
	if err != nil {
		return err
	}

	var stages []stage
	var notices []string

	// dharness does not install ESLint at gate time; that is eslintExtendsStep's
	// question at sync time, and the two are independent by construction — one
	// asks about wiring, this one asks about running what is already wired.
	eslintPath := p.LocalBinary(tool.ESLint)
	if eslintPath != "" {
		if len(targets) > 0 {
			stages = append(stages, localStage(p, tool.ESLint, eslintPath, tool.ESLintStaged(targets)...))
		} else {
			notices = append(notices, fmt.Sprintf(
				"\n%s did not run: every staged source file is one dharness generates under %s/,\nwhich ESLint would load as configuration rather than lint. Nothing here is lintable.\n",
				tool.ESLint, project.Dir))
		}
	} else {
		groups, uncovered, installed := eslintWorkspaces(p, targets)
		if len(groups) > 0 {
			stages = append(stages, workspaceEslintStage(groups))
		}
		if !installed {
			notices = append(notices, fmt.Sprintf(
				"\n%s did not run: no local install was found under node_modules/.bin.\nInstall it as a project dependency to add it to the gate.\n",
				tool.ESLint))
		} else if len(uncovered) > 0 {
			notices = append(notices, fmt.Sprintf(
				"\n%s did not run on %d staged file(s), which no workspace covers with both an ESLint install and a flat config:\n    %s\n",
				tool.ESLint, len(uncovered), strings.Join(uncovered, "\n    ")))
		}
	}

	if len(bun.Lint) > 0 {
		stages = append(stages, stage{label: bunLintStage, help: tool.BunStaticHelp(p.Source, "lint")})
	}
	if len(bun.Check) > 0 {
		stages = append(stages, stage{label: bunCheckStage, help: tool.BunStaticHelp(p.Source, "check")})
	}
	notices = append(notices, bun.StaticNotices...)

	stages = append(stages, remoteStage(p, tool.ReactDoctor, tool.ReactDoctorStaged()...))

	// fallow compares the change against a base, and a repository with no
	// commits has none. Its own error names the fix, but there is nothing to
	// fix: this is the first commit, which is exactly when adoption ends. The
	// cheapest way to run something is not to run it when it cannot answer.
	if project.HasCommits(p.Root) {
		diff, err := p.StagedDiff()
		if err != nil {
			return err
		}
		// An empty diff is refused rather than passed on. fallow reads it as a
		// scope that admits nothing and exits 0, so handing one over would buy
		// a green verdict over an unexamined change — the failure this whole
		// gate exists to prevent. The staged list above already returned early
		// when nothing was staged, which makes this unreachable; it is here
		// because the consequence of reaching it is silence, and silence is
		// what nobody notices.
		if len(diff) == 0 {
			return fmt.Errorf(
				"%s cannot run: %d staged file(s) produced an empty diff, and an empty scope would pass without auditing anything",
				tool.Fallow, len(staged))
		}

		// audit first, duplication second. audit is scoped to the staged change — the
		// base and the diff both come from here, see tool.FallowAudit — so it
		// answers the cheaper question and, failing, spares the second graph
		// build entirely. duplication measures the whole repository against the
		// ceiling dharness writes — a ceiling audit does not enforce, which is
		// the only reason this is a separate invocation rather than a flag.
		audit := remoteStage(p, tool.Fallow, tool.FallowAudit()...).named(fallowAuditStage)
		audit.commands[0].Stdin = bytes.NewReader(diff)
		stages = append(stages, audit,
			remoteStage(p, tool.Fallow, tool.FallowDuplication()...).named(fallowDuplicationStage))
	} else {
		notices = append(notices, fmt.Sprintf(
			"\n%s did not run: this repository has no commits yet, so there is\nno base to compare against. It runs from the next commit on.\n",
			tool.Fallow))
	}

	if bun.Test {
		stages = append(stages, stage{
			commands: []runner.Command{tool.BunTest(p.Source)},
			help:     tool.BunTestHelp(p.Source),
		}.named(bunTestStage))
	} else {
		notices = append(notices, bun.TestNotice)
	}

	// Ranging over a nil slice is already a no-op, so nothing here needs to
	// ask whether there is anything to print before deferring the loop.
	defer func() {
		for _, notice := range notices {
			fmt.Fprint(stdout, notice)
		}
	}()

	fmt.Fprint(stdout, remoteResolutionNote(stages))

	bunVersionChecked := false
	for index, stage := range stages {
		if !bunVersionChecked && (stage.label == bunLintStage || stage.label == bunCheckStage) {
			if err := tool.RequireBunStatic(p.Source); err != nil {
				return err
			}
			bunVersionChecked = true
		}
		// Two tools writing into one stream with nothing between them leaves
		// whoever reads the gate — a person, or the model that ran it — to work
		// out where one report ends and the next begins.
		fmt.Fprintf(stdout, "\n── %s ──\n", stage.label)

		// Bun's static stages are built here rather than above: asking Bun which
		// files a tsconfig.json includes is only safe after the version check.
		commands := stage.commands
		switch stage.label {
		case bunLintStage:
			commands = tool.BunLint(p.Source, bun.Lint)
		case bunCheckStage:
			included, excluded := tool.BunCheckTargets(p.Source, bun.Check)
			fmt.Fprint(stdout, bunCheckSkippedNote(excluded))
			commands = tool.BunCheck(p.Source, included)
		}
		if err := runAll(commands, stdout); err != nil {
			fmt.Fprint(stdout, eslintConfigErrorNote(stage, err))
			fmt.Fprint(stdout, fallowDuplicationFailureNote(stage, p, err))
			if skipped := stages[index+1:]; len(skipped) > 0 {
				fmt.Fprintf(stdout, "\n%s failed, so %s did not run. There may be more to fix behind it.\n",
					stage.label, names(skipped))
			}
			fmt.Fprint(stdout, pointer(stage.help))
			var start *runner.StartError
			if stage.label == bunTestStage && errors.As(err, &start) {
				return fmt.Errorf("%w; install Bun 1.5 or newer on PATH, or set %q to false in bun-controls.json", err, "test")
			}
			return err
		}
	}

	return nil
}

// runAll runs every command of one stage, so a long list of files split in
// batches still reports all its findings, and returns the first failure.
func runAll(commands []runner.Command, stdout io.Writer) error {
	var first error
	for _, command := range commands {
		if err := runner.Run(command, stdout, stdout); first == nil {
			first = err
		}
	}
	return first
}

// bunCheckSkippedNote names the staged files nothing type checked, because a
// green stage would otherwise read as if it had covered them.
func bunCheckSkippedNote(files []string) string {
	if len(files) == 0 {
		return ""
	}
	return "\nbun check skipped these staged files, which their tsconfig.json does not include:\n    " +
		strings.Join(files, "\n    ") + "\n"
}

// eslintConfigErrorCode is ESLint's own exit code for a configuration it
// could not load, as against 1 for a file it linted and found problems in.
// Measured on ESLint 9.39.4: a config whose merged objects redefine a plugin
// exits 2 and lints nothing, and one lint error exits 1.
const eslintConfigErrorCode = 2

// eslintGroup is one directory ESLint runs from, with its own installed
// binary and the staged files rebased to that directory.
type eslintGroup struct {
	dir    string
	binary string
	files  []string
}

// eslintWorkspaces groups each target under the closest directory at or above
// its own that installs ESLint and has a config ESLint would find. It keeps
// first-appearance order for groups and staged order for files, and reports
// the targets left out and whether any target found an install at all.
func eslintWorkspaces(p project.Project, targets []string) (groups []eslintGroup, uncovered []string, installed bool) {
	index := map[string]int{}
	for _, target := range targets {
		dir, bin, ok := p.LocalBinaryFor(tool.ESLint, target)
		if !ok {
			uncovered = append(uncovered, target)
			continue
		}
		installed = true
		if !setup.HasFlatESLintConfig(dir, p.Root) {
			uncovered = append(uncovered, target)
			continue
		}
		at, seen := index[dir]
		if !seen {
			at = len(groups)
			index[dir] = at
			groups = append(groups, eslintGroup{dir: dir, binary: bin})
		}
		rel, err := filepath.Rel(dir, filepath.Join(p.Source, filepath.FromSlash(target)))
		if err != nil {
			rel = target
		}
		groups[at].files = append(groups[at].files, filepath.ToSlash(rel))
	}
	return groups, uncovered, installed
}

// workspaceEslintStage runs one ESLint invocation per workspace group under a
// single stage label, so every workspace reports even if one fails.
func workspaceEslintStage(groups []eslintGroup) stage {
	commands := make([]runner.Command, 0, len(groups))
	for _, group := range groups {
		commands = append(commands, tool.Installed(tool.ESLint, group.binary, group.dir, tool.ESLintStaged(group.files)...))
	}
	first := groups[0]
	return stage{
		label:           tool.ESLint,
		commands:        commands,
		help:            tool.Installed(tool.ESLint, first.binary, first.dir, "--help"),
		workspaceEslint: true,
	}
}

// eslintConfigErrorNote separates the two things an ESLint failure can mean.
//
// The gate is right either way — it stops, and it exits with the tool's own
// code — but the two failures have nothing in common. Exit 1 is the gate
// doing its job: a staged file has a problem, and the fix is in that file.
// Exit 2 is ESLint never having run at all, which means every later stage was
// skipped over a config nobody linted against, and the fix is not in any
// staged file.
//
// It reads the exit code, never the message. The text below is dharness's,
// the report above it is ESLint's, and nothing here parses one to produce the
// other (§11).
func eslintConfigErrorNote(s stage, err error) string {
	// The stage's label, never command.Name: tool.Installed puts the binary's
	// resolved path in Name and the tool's name in Label, so a check against
	// Name matches nothing in the product and everything in a hand-built
	// fixture. That is exactly how this shipped wrong once — the unit test
	// passed against a stage the gate never builds, and running the binary is
	// what said so.
	if s.label != tool.ESLint {
		return ""
	}
	var exit *runner.ExitError
	if !errors.As(err, &exit) || exit.Code != eslintConfigErrorCode {
		return ""
	}
	if s.workspaceEslint {
		return "\n" + tool.ESLint + ` exited with a configuration error, not lint findings:
it could not load a workspace's config, so none of the staged files in that
workspace were linted. The fix is in the config the report above names, not in
the staged change.
`
	}
	return "\n" + tool.ESLint + ` exited with a configuration error, not lint findings:
it could not load this project's config, so no staged file was linted at all.
The fix is in the config the report above names, not in the staged change.

    dharness sync

checks the same thing and says what it would write.
`
}

// fallowErrorCode is fallow's exit code for a configuration or execution error,
// as against 1 for a completed run whose own verdict is a fail. It is recorded
// from this repository's own evidence: an unrecognized `duplication.mode` makes
// fallow exit 2 (AGENTS.md), and a repository at 80% duplication with a 3%
// ceiling exits 1 from the duplication command (docs/learning-log.md, 11 August
// 2026).
const fallowErrorCode = 2

// fallowDuplicationFailureNote explains what a `fallow duplication` failure is a question
// about, and — when the exit code is fallow's error code — what it is not a
// finding about. Every other stage gets "", because the note describes a
// question only `duplication` asks and printing it elsewhere would explain something
// that did not happen.
//
// §16 asks for the tool's raw output uninterpreted, the minimum needed to place
// it, and a way to the next question. Those ways are fallow's own read-only
// `config show` and `duplication --format json` invocations, reached through the argument
// vectors and the invocation dharness already owns (§03) rather than ones
// reimplemented here (§01) — the direct signal, from the tool that already
// answers it (§09), and never a probe this gate runs. The ceiling stays a
// question rather than a value: dharness writes one into the config it owns,
// but the project can override it (§05), so the effective number is whatever
// fallow resolves and not necessarily the one dharness wrote.
func fallowDuplicationFailureNote(s stage, p project.Project, err error) string {
	if s.label != fallowDuplicationStage {
		return ""
	}

	path := invocation(tool.RemoteLatest(p.PackageManager, tool.Fallow, p.Source, tool.FallowConfigPath()...))
	config := invocation(tool.RemoteLatest(p.PackageManager, tool.Fallow, p.Source, tool.FallowConfigJSON()...))
	report := invocation(tool.RemoteLatest(p.PackageManager, tool.Fallow, p.Source, tool.FallowDuplicationReport()...))

	return fmt.Sprintf(`
%s duplication asks one whole-repository question rather than a question about the staged
change: is this project's total duplication above the absolute ceiling in the config
fallow resolves for it? dharness writes a ceiling into the config it owns, but a project
can override it, so the effective value is the one fallow resolves rather than the one
dharness wrote.

The commands below read that config and print the report as JSON; the gate does not run
them:

    %s
    %s
    %s

The output above is the original execution output, relayed unchanged.
`, tool.Fallow, path, config, report) + fallowErrorNote(err)
}

// fallowErrorNote separates an error from a verdict, and stops short of claiming
// which of the two it saw. The gate can say this code is fallow's error code
// rather than a duplication verdict — without that, the report above reads like
// measured duplication. It cannot say that fallow ran, or did not: the stage is
// launched through the package manager's remote executor, and the same code
// arrives when the manager fails before fallow starts. Provenance is not
// observable from here, so §11's exit code is read for what it proves and no
// cause is named.
func fallowErrorNote(err error) string {
	var exit *runner.ExitError
	if !errors.As(err, &exit) || exit.Code != fallowErrorCode {
		return ""
	}
	return fmt.Sprintf(`
This exit code, %d, is not that answer: fallow reports it on a configuration or
execution error rather than a duplication verdict. Because this stage runs
through the package manager's remote executor, the same code also arrives when
the manager fails before fallow starts — dharness cannot tell those apart from
the exit code, and neither one says the ceiling was exceeded.
`, exit.Code)
}

// stage is one wrapped tool, the commands that run it, and the command that
// points at its help. It carries commands rather than arguments because the
// stages no longer resolve the same way: react-doctor and fallow run through
// the remote executor, ESLint runs the project's own installed binary (§03's
// recorded exception — a flat config imports the project's own plugins and
// framework configs, which a transient environment cannot resolve) and may
// need one invocation per workspace.
type stage struct {
	// label is what this stage is called in dharness's own output: the section
	// header, the line naming what a failure skipped, and — through
	// command.Label — the failure message runner reports.
	//
	// It is deliberately not the binary. Two stages run `fallow`, and naming
	// both of them after it made the gate print "fallow failed, so fallow did
	// not run", which describes something that did not happen. The binary is
	// still in command.Name, where it belongs, and stage.help keeps the bare
	// tool name because the sentence it appears in is about the tool rather
	// than about one invocation of it.
	label    string
	commands []runner.Command
	help     runner.Command

	// workspaceEslint marks an ESLint stage that runs once per workspace. Its
	// configuration-error note omits `dharness sync`, which only inspects
	// p.Source and would be a false promise here.
	workspaceEslint bool

	// remoteTool names the package this stage resolves through the package
	// manager's remote executor, or "" for a stage that runs a binary the
	// project installed. It is the tool rather than the label because two
	// stages run fallow, and it is the stage's own answer rather than a list
	// kept beside it, so a stage that changes how it resolves cannot leave
	// the explanation behind.
	remoteTool string
}

// named renames a stage for dharness's own output without changing a byte of
// what runs.
func (s stage) named(label string) stage {
	s.label = label
	for i := range s.commands {
		s.commands[i].Label = label
	}
	return s
}

// remoteStage builds a stage that resolves through the detected package
// manager's remote executor — react-doctor's and fallow's existing
// resolution, unchanged by stage now carrying a command instead of args.
func remoteStage(p project.Project, name string, args ...string) stage {
	return stage{
		label:      name,
		commands:   []runner.Command{tool.RemoteLatest(p.PackageManager, name, p.Source, args...)},
		help:       tool.RemoteLatest(p.PackageManager, name, p.Source, "--help"),
		remoteTool: name,
	}
}

// localStage builds a stage that resolves through the project's own
// installed binary at path, never the remote executor — the recorded
// exception this file's own comment names.
func localStage(p project.Project, name, path string, args ...string) stage {
	return stage{
		label:    name,
		commands: []runner.Command{tool.Installed(name, path, p.Source, args...)},
		help:     tool.Installed(name, path, p.Source, "--help"),
	}
}

// eslintOwnedDir names dharness's own directory the way ESLint sees it when it
// runs: relative to p.Source, forward-slashed, or "" when the directory lies
// outside that directory entirely. It answers the same question
// setup.ownedIgnorePattern answers for the ignore line dharness writes, and the
// split layout gives both the same answer — the owned directory sits above the
// project, so there is nothing under it for ESLint to be handed, and a path
// climbing out with "../" would not be one this stage could resolve.
func eslintOwnedDir(p project.Project) string {
	rel, err := filepath.Rel(p.Source, filepath.Join(p.Root, project.Dir))
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(rel)
}

func names(stages []stage) string {
	list := make([]string, 0, len(stages))
	for _, stage := range stages {
		list = append(list, stage.label)
	}
	return strings.Join(list, " and ")
}

// remoteResolutionNote says where most of the gate's wall time goes, or ""
// when no stage pays for it.
//
// Measured on a five-file create-next-app with warm caches: three consecutive
// commits touching one file took 23.1s, 23.0s and 22.6s, against ~4.6s of
// analysis the four stages report between them. The rest is the package
// manager resolving `react-doctor@latest` and `fallow@latest` against the
// registry, once per invocation and so three times per commit.
//
// dharness keeps that resolution on purpose: §03 makes the gate run the
// current release of each analyser and pin none of them, so two developers on
// the same commit are never checked by different versions of the same tool
// because one of them installed it earlier. Nothing here proposes changing
// that.
//
// What was wrong was leaving it unexplained. A 23-second `git commit` with no
// account of itself reads as the analysis being slow, and the next move is
// --no-verify — so the gate states the trade it is making, before the wait
// rather than after it. Two lines: this prints on every gated commit, and a
// gate that buries its own result under its own prose is the defect one
// directory over.
func remoteResolutionNote(stages []stage) string {
	var tools []string
	resolutions := 0
	for _, stage := range stages {
		if stage.remoteTool == "" {
			continue
		}
		resolutions++
		if !contains(tools, stage.remoteTool) {
			tools = append(tools, stage.remoteTool)
		}
	}
	if resolutions == 0 {
		return ""
	}

	return fmt.Sprintf(
		"\n%s run at @latest, resolved from the registry once per stage — %d times here.\nMost of the wait is that round trip rather than analysis; the gate is never\npinned, so it always runs the release the tools published.\n",
		strings.Join(tools, " and "), resolutions)
}

// contains reports whether values already holds target.
func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
