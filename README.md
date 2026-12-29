# dharness

A commit gate for TypeScript projects, built out of three tools that already
exist: [react-doctor](https://www.react.doctor), [fallow](https://fallow.tools)
and [StrykerJS](https://stryker-mutator.io).

dharness owns their invocation and nothing else. It does not reimplement what
they do, does not proxy their own commands, and does not decide what a finding
means — the verdict is their exit code, passed through untouched.

## Why it exists

The problem was never sharing configuration. Configuration is small, specific to
one repository, and the tools generate it themselves. What repeats across every
project is **execution**: which tool owns which diagnostic, in what order, scoped
to what, with what ceiling on resources, and what the gate does when one fails.
That is what lives here.

## Install

```
go install github.com/Disble/dharness/cmd/dharness@latest
```

`@latest` resolves to the newest tagged release. Releases are cut by
release-please from the conventional commits on main — it opens a pull request
carrying the version and the `CHANGELOG.md` entry, and merging it tags the
release and builds the binaries. Nothing about a release is decided by hand.

## Use

```
dharness sync      # set the project up, end to end; safe to re-run
dharness check     # ESLint, native lint/check for Bun projects, react-doctor, fallow, then Bun tests when enabled
dharness mutate <path...>   # find out whether these files' tests would notice the code breaking
dharness mutate --staged    # mutate exactly the lines a staged change added, never installs Stryker
```

`--staged` reads the scope from the index instead of named paths: every line
range a staged change added, minus what compiles to nothing at all — a
`declare`-only file, a types-only namespace, `export type *`, `declare
global` — which the project's own local `tsc` classifies before Stryker ever
runs. `--exclude-prefix <p>` excludes staged files under that prefix from
scope and is repeatable. It refuses a positional path, `--dry-run` and
`--upgrade`; `--fresh` is accepted but changes nothing, since a staged run
never reads or writes an incremental file. It never installs Stryker — a
project without a local install is refused, naming the command that would
fix it — and it mutates every scoped file, dropped ones included, so a file
the classifier believed empty but Stryker still instruments a mutant for
fails the run as a classifier disagreement rather than passing silently.

Every run prints exactly one phase record — `phases: snapshot <duration>s ·
classify <duration>s · discover <duration>s · related <duration>s · stryker
<duration>s` — with `not started` for phases it never entered and `failed:
<reason>` for the one that stopped it. Membership comes from Stryker's own
MSP `discover`: a file both discovery forms omit prints `outside Stryker's
mutate set: <path>` (a configured exclusion and whole-file zero mutants look
identical, so the line names the observation, never the cause), and a file in
the set with no mutant in the staged lines prints `in the set, 0 mutants in
the staged lines: <path>`. One aggregate related-test command follows —
`vitest related` or Jest's list-only form — and a zero aggregate exits 1 with
`no test reaches: <files>; the fix is a test that imports them` before Stryker
ever runs.

Stryker's JSON config must select `vitest` or `jest`; dharness preserves that
selection and any `appendPlugins` while adding the remote runner it provisions.
Executable `.js`, `.mjs` and `.cjs` configs stop with a clear error because
determining their runner would require dharness to execute project code. Yarn
projects with `node_modules` use the npx transient route. Yarn Plug'n'Play must
switch to `nodeLinker: node-modules` and run `yarn install` before mutation.

`sync` installs what is missing, writes the files dharness owns into
`.dharness/`, points the project's own configuration at them with one `extends`
line, wires the gate into git, and ends by handing the architecture analysis to
the agent — because zones encode intent, and no tool can read intent off a tree.

It derives everything from the repository as it is right now, so re-running it
after months converges the project and reports drift rather than a stale record
of what once happened.

The ESLint layer dharness writes into `.dharness/` declares its own `files`
matchers for the extensions dharness recognises — `.ts`, `.tsx`, `.js`, `.jsx`,
`.mts`, `.cts`, `.mjs`, `.cjs`, each letter case-folded — so its rules no longer
depend on a matcher the project happens to supply, which is how a
TypeScript-only matcher left `.tsx` unconfigured while ESLint exited 0. Plain
ESLint semantics decide the rest: the parser stays the project's, so a `.tsx`
file with no parser reaches ESLint's own parsing error instead of passing
silently; an extension outside that list is not claimed by the owned block; and
an explicit global ignore still wins.

`sync` also reports when that wiring cannot read the project's sources. Once
the plan has run, it hands its own bounded probe set — one file per source
extension it recognises, the project's config among them — to the local ESLint
with `--no-warn-ignored --format json`, and reads ESLint's machine verdict
rather than its prose: a message ESLint marks `fatal` becomes an actionable
note naming each file, ESLint's own location and message, and the parser and
`files` matchers in the project's config to review. Ordinary rule findings
produce no note, because sync is not a whole-tree lint gate, and a fatal
diagnostic is evidence rather than proof that a parser is missing. Nothing is
rolled back and no consumer source or parser is edited; the note disappears by
itself on the next sync once ESLint parses those files. A run whose ESLint
output cannot be read is reported as an unchecked question, never as clean.

`dharness check` runs the ESLint installed in the project directory when there
is one. Without one, each staged file is linted by the closest workspace
install, from that workspace directory, so ESLint resolves that workspace's own
config. The gate names the staged files it leaves out: those with no install, and
those whose workspace has no flat config in its directory or above it up to the
repository root. A legacy `.eslintrc` does not count, because ESLint rejects the
flags the gate uses with one. `dharness sync` still wires its layer only into the
project directory's config.

### Native Bun controls

Detected Bun projects enable native lint, type checks, and tests by default,
except that tests stay off when any tracked `package.json` in the JS project,
workspace packages included, declares Vitest.
To override a default, commit `bun-controls.json` at the repository root. A
missing file, empty object, or omitted selector keeps the applicable defaults.
Set a selector to `false` to disable just that control:

```json
{ "test": false }
```

In a monorepo, a workspace can carry its own `bun-controls.json` beside its
`package.json`. Each staged file reads every `bun-controls.json` from its own
directory up to the repository root, and each selector is settled on its own:
the **closest file that sets it wins**, and a selector it omits is inherited
from the next file up, then from the default. With this file, `bun check` leaves
one ES5 workspace alone and keeps running for the others:

```json
// plugins/word-legacy/bun-controls.json
{ "check": false }
```

The directory you run `dharness check` from matters in two ways. It decides
whether `bun test` runs, because tests are not scoped to files. And a workspace
that disables `lint` or `check` disables it for its whole run, including staged
files outside that workspace; run from any other directory, those files follow
their own workspace, so a shared ES5 package needs a `bun-controls.json` too.
When a workspace file turns a static control off, the gate says which file did
it and how many staged files it left out, naming the ones from other
workspaces. ESLint, react-doctor and fallow are not affected and still see the
full staged change.

To run none of the native controls, set `lint`, `check`, and `test` to `false`.
Other package managers run no native Bun controls and reject any selector set
to `true`. Package-manager routing is unchanged, including `bunx` for wrapped
tools.

`dharness sync` validates every `bun-controls.json` in the JS project and in
the directories above it, before applying setup but never creates or rewrites
one. Untracked files are included; git-ignored ones are not. The existing Husky
or Lefthook job already calls `dharness check`; no second job is added.

`lint` and `check` are separate stages after local ESLint and before the remote
checks. They run from the detected JS project directory with explicit staged
JS/TS paths inside that project, excluding the `.dharness/` directory dharness
owns. As with ESLint, Git supplies the **filenames** but the tools read
**working-tree contents**: unstaged edits to a staged file are checked, and
unstaged-only files are not passed as targets. `check` reports diagnostics only
for the supplied paths, not their imports. It skips and names staged files that
Bun reports as outside the project it selects, the nearest `tsconfig.json` and
its references, such as an `eslint.config.js` without `allowJs`; to have one
checked, include it there. A reference that is missing or broken can leave its
files skipped rather than fail the gate.
Neither control installs dependencies, runs package scripts, rewrites files,
or compiles. With eligible targets, a missing Bun or a release older than
**1.5.0** stops the gate before either static control runs.

`test` runs `bun --no-install test --pass-with-no-tests` after the other stages
if JS/TS files are staged. It runs the whole suite in the JS project working
tree, not the staged file list or the package's `test` script. A project with no
tests yet passes. The native controls do not replace ESLint or Vitest.

In a project that declares Vitest, Bun tests default to off while lint and type
checks still default to on: Bun's runner does not read `vitest.config`, so its
aliases, `setupFiles` and `exclude` would not apply. `dharness check` prints a
notice when this happens. Set `"test": true` to run them anyway, or `false` to
hide the notice. With dharness-managed Vitest coverage that explicit `true` is an
error; set it to `false` or omit the selector. This adds neither coverage nor
Stryker support for Bun's runner.

## What it will not do

- **Wrap a command that already exists.** If a tool exposes it, dharness runs it.
- **Interpret output.** Both readers — a person and the model that ran the commit
  — get the tools' own text, and a failure hands over that tool's own help.
- **Let a model decide.** The verdict comes from exit codes and JSON. The agent
  edits; it never decides whether something passes.
- **Touch configuration it does not own.** dharness writes into `.dharness/` and
  adds one reference line to the project's file.

## Ownership

fallow owns the repository graph: dead code, dependencies, cycles, boundaries.
react-doctor owns React and React Native semantics, and runs with `--no-dead-code`
so the two never answer the same question twice. Stryker answers one question
neither can: whether the tests would notice the code breaking.

### fallow 4

dharness runs `fallow@latest` and speaks fallow 4's commands and configuration.
After upgrading dharness, run `dharness sync` once: it rewrites the marked region
of `.dharness/fallow.jsonc` from `duplicates` to `duplication`, keeping the 3%
ceiling, the three-occurrence floor and the files fallow 3 measured: `*.test.*`,
`*.spec.*`, `__tests__` and `__mocks__` stay out, `test/` and `tests/` stay in.

A project's own fallow config is not migrated. If it still uses fallow 3 names,
such as `duplicates` or the rule `dev-dependencies-in-production`, fallow 4 exits 2
until you update that file yourself. To preview the changes, run this from the
repository root, then repeat it with `--write`:

    fallow migrate v4 --config <path to the project's fallow config>

Two settings need a decision the migration does not make:

- **You set `duplicates.ignoreDefaults: false` to measure those test files.** In
  fallow 4 that option no longer covers them, so they would silently stop being
  measured. Unless your `duplication` block already has its own `ignore` list, add
  `"ignore": []` to it.
- **You add a `duplication.ignore` list by hand.** It replaces dharness's list
  instead of extending it. Repeat `**/*.test.*`, `**/*.spec.*`,
  `**/__tests__/**` and `**/__mocks__/**` in yours to keep those files out.

If fallow is installed in the project, update it to 4 as well: `sync` asks that
local copy which values are in force, and an older one cannot answer.

### The line-count thresholds

`.dharness/rules.json` holds the policy the `dharness/*` ESLint rules read.
The staged ESLint phase enforces file length; an ESLint failure prevents
react-doctor from running. A standalone react-doctor scan does not prove these
rules passed: the verified 0.9.17 host does not adopt this generated flat ESLint
configuration.

| Field | Default | Meaning |
| --- | --- | --- |
| `maxFileLines` | `500` | The ceiling a single file may not cross. |
| `countComments` | `false` | Whether comment-only lines count toward the ceiling. |
| `countBlankLines` | `false` | Whether blank lines count toward the ceiling. |
| `roleSuffixes` | `.types.ts`, `.constants.ts`, `.helpers.ts`, `.schema.ts` | The file kinds whose contents are constrained. |

A file ceiling counts code by default; setting both flags to `true` recovers a
total-source-line count, and a line that is code plus a trailing comment counts
once either way. The file is the project's to edit: `sync` fills in only the
fields the project has not decided, keeps valid values and unknown keys, and
falls back field by field when one value is not a decision — a negative ceiling,
a role list with one non-string entry, a flag that is not a boolean. It never
overwrites a file it cannot read as a JSON object: malformed JSON, `null`, an
array or a scalar is preserved byte for byte and handed to the agent to repair,
while independent setup steps continue.

## Documentation

- [`docs/design-principles.md`](docs/design-principles.md) — nineteen numbered
  principles, each traced to the decision that produced it.
- [`docs/learning-log.md`](docs/learning-log.md) — what turned out to be true,
  dated, one line each.
- [`docs/mutation-testing.md`](docs/mutation-testing.md) — staged-line Go
  mutation testing for contributors.
- [`AGENTS.md`](AGENTS.md) — the engineering doctrine, for humans and agents.

## Development

```
git config core.hooksPath .githooks   # once per clone: enables the local gate
go test ./...
go run ./tools/mutationstaged -dry   # inspect staged Go mutation scope
go run ./tools/mutationstaged        # execute staged Go mutants
bash scripts/verify-gate.sh           # proves the gate still refuses
```

The shipped dharness binary remains stdlib-only. ooze is a development-only Go
module dependency used by the repository mutation wrapper.
