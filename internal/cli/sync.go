package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/Disble/dharness/internal/preset"
	"github.com/Disble/dharness/internal/project"
	"github.com/Disble/dharness/internal/report"
	"github.com/Disble/dharness/internal/runner"
	"github.com/Disble/dharness/internal/setup"
)

// RunSync sets a project up: applies every step dharness can perform, then
// hands the rest to the agent with the reason it could not be run here.
//
// It derives its plan from the repository on every invocation rather than
// from a record of what a previous run did. That is what makes it safe to run
// at any time and useful long after adoption: a hook rewritten, a package
// removed, a runner swapped, a `boundaries` block written by hand — each one
// makes its step reappear or disappear on its own.
//
// setup.Run builds one report.Report — the single analysis both the human
// view and --format json render (design.md Decision 8). Neither writer
// reads the repository a second time or recomputes anything; the flag only
// picks which of the two already-built renderings reaches stdout.
func RunSync(args []string, stdout io.Writer) error {
	flags := newFlagSet("sync", stdout, `Set this project up: apply what dharness can, then hand the rest to the
agent. Derived from the repository as it is right now, so re-running it is
safe and reports drift. Validates every optional bun-controls.json, at the
repository root and in workspaces, before applying; "test", "lint", and "check"
are enabled by default for detected Bun projects.
Set a selector to false to disable it. Bun tests are off by default in projects
that use Vitest; with managed Vitest coverage, explicit "test": true is rejected.`)
	format := flags.String("format", "human", "output format: human or json")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if helpRequested(args) {
		return nil
	}
	if *format != "human" && *format != "json" {
		return fmt.Errorf("unknown --format %q; expected human or json", *format)
	}

	dir, err := workingDirectory()
	if err != nil {
		return err
	}
	p, err := project.Discover(dir)
	if err != nil {
		return err
	}
	if !p.InRepository {
		return fmt.Errorf(
			"%s is not inside a git repository. dharness owns a commit gate, so there is\n"+
				"nothing for adoption to attach to: no .git/hooks to install the hook into and\n"+
				"nothing to commit .dharness/ to. Run it from inside a repository.",
			dir)
	}
	if err := setup.ValidateBunControls(p); err != nil {
		return err
	}
	if !p.HasSource() {
		fmt.Fprintln(stdout, noSourceMessage(p))
		return nil
	}

	start := time.Now()
	steps, notes, runErr := setup.Run(p)
	ms := time.Since(start).Milliseconds()

	rpt := report.Report{
		Version:        Version,
		Root:           p.Root,
		Source:         p.SourceRel(),
		PackageManager: p.PackageManager,
		TestRunner:     p.TestRunner,
		Presets:        matchedPresetIDs(preset.Resolve(p)),
		OwnedDir:       project.Dir,
		Summary:        summarizeSteps(steps, ms),
		Steps:          steps,
		Notes:          notes,
		Exit:           runner.ExitCode(runErr),
	}
	if measured := p.ReadEvidence().ScopedMutation; measured != nil {
		rpt.Evidence = &report.Evidence{RelatedTests: measured.RelatedTests, MeasuredPath: measured.MeasuredPath}
	}
	if retracted := retractedStepNames(steps); len(retracted) > 0 {
		rpt.Rollback = &report.Rollback{Retracted: retracted}
	}

	if *format == "json" {
		if err := report.WriteJSON(stdout, rpt); err != nil {
			return err
		}
	} else if err := report.WriteHuman(stdout, rpt); err != nil {
		return err
	}

	return runErr
}

// summarizeSteps counts steps by status — the same counts both renderings
// read from Report.Summary, computed once here rather than by either
// writer (design.md Property 2: the verdict, and every count that feeds
// it, is assigned, never recomputed downstream).
func summarizeSteps(steps []report.StepResult, ms int64) report.Summary {
	s := report.Summary{Steps: len(steps), MS: ms}
	for _, step := range steps {
		switch step.Status {
		case report.Applied:
			s.Applied++
		case report.Delegated:
			s.Delegated++
		case report.Satisfied:
			s.Satisfied++
		case report.Failed:
			s.Failed++
		case report.Retracted:
			s.Retracted++
		}
	}
	return s
}

// matchedPresetIDs names every preset that actually contributed something,
// for the human view's header block (gap 7). "generic" is preset.Resolve's
// own always-present fallback for a project no framework preset recognises
// — reporting it as a "matched preset" would tell a reader something
// matched when nothing framework-specific did.
func matchedPresetIDs(matches []preset.Match) []string {
	var ids []string
	for _, m := range matches {
		if m.ID != "generic" {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// retractedStepNames names every step setup.Run marked retracted, which is
// what Report.Rollback is built from — the explicit-retraction obligation
// project-sync's added requirement states, carried by the report rather
// than by the error a second time (design.md Decision 8, change #3).
func retractedStepNames(steps []report.StepResult) []string {
	var names []string
	for _, step := range steps {
		if step.Status == report.Retracted {
			names = append(names, step.ID)
		}
	}
	return names
}
