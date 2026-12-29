package app

import (
	"fmt"
	"io"
)

func printHelp(w io.Writer, version string) {
	fmt.Fprintf(w, `dharness — a thin wrapper around react-doctor, fallow and Stryker (%s)

USAGE
  dharness <command> [flags]

COMMANDS
  sync                      Set this project up: install what is missing, write
                            the files dharness owns, wire the gate, and hand the
                            rest to the agent. Derived from the repository as it
                            is right now, so re-running it is safe and reports
                            drift.
  check                     Run the commit gate: local ESLint, Bun lint and type
                            checks, react-doctor, fallow, then Bun tests. Stops
                            at the first failure. An ESLint exit 2 is a config
                            that never loaded, not a lint finding.
                            Native controls are enabled by default for detected
                            Bun projects. Set "lint", "check", or "test" to false
                            in bun-controls.json to disable that control, at the
                            repository root or in a workspace; the closest wins.
                            On Bun 1.5+, lint and check use staged JS/TS paths
                            outside managed .dharness/ but read working-tree
                            contents, like ESLint. Bun tests run the whole suite
                            from the working tree, and are off by default in
                            projects that use Vitest. These controls do not
                            replace ESLint or Vitest; see dharness check --help.
  mutate <path...>          Run mutation testing over the given files, to find
                            out whether their tests would notice the code
                            breaking. Use it once those tests are green.
                            A path can name lines instead of the whole file,
                            as src/thing.ts:12-40, and the verdict then covers
                            exactly those lines. Runs the Stryker the project
                            installed, which is the only place it can resolve
                            the project's own TypeScript, and adds it at @latest
                            only when the project declares none. It needs the
                            project to run its tests on vitest or jest; Stryker
                            supports no other runner here.
                            A mutant that cannot be killed because it changes
                            nothing is silenced in the code, with Stryker's own
                            directive and a reason that stays next to it:
                              // Stryker disable next-line all: equivalent, X is
                              // undefined either way
                            Those mutants report as ignored and stop failing the
                            run, which is what keeps the verdict worth reading.
                            --staged mutates exactly the line ranges a staged
                            change added, instead of named paths: it never
                            installs Stryker, and a file whose compiled output
                            is empty — types-only, tsc erases it entirely — is
                            skipped rather than mutated. It also runs Stryker
                            over every scoped file, dropped ones included, and
                            fails loudly if one believed empty turns up
                            carrying a mutant anyway.
  version                   Print version

FLAGS
  --dry-run                 mutate only: measure how many tests a scoped run
                            executes, without mutating anything
  --concurrency <n>         mutate only: Stryker workers (default 2)
  --upgrade                 mutate only: bring Stryker to @latest, rewriting
                            the version the project declares
  --fresh                   mutate only: measure just the paths you named.
                            Without it, results from earlier runs are reused —
                            they are kept in .git/dharness/, they make the run
                            faster, and they are why the table Stryker prints
                            can cover more files than you asked about.
  --staged                  mutate only: mutate what a staged change added,
                            instead of named paths. Refuses a path, --dry-run
                            and --upgrade; --fresh is accepted but changes
                            nothing, since a staged run never reads or writes
                            an incremental file.
  --exclude-prefix <p>      mutate --staged only: exclude staged files under
                            this prefix from scope (repeatable)
  --help, -h                Show this message; every command also accepts help

INTEGRATION HELPERS
  policy --root <path>      Resolve coverage tiers as read-only JSON; not a test runner
                            or another manual step before tests.

dharness owns invocation only. Each wrapped tool keeps its own configuration,
written by that tool's own installer.
`, version)
}
