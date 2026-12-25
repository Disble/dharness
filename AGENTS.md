# AGENTS.md

dharness is a Go binary that wraps exactly three command-line tools —
react-doctor, fallow and StrykerJS — and owns their invocation. It does not
reimplement what they do, does not proxy their own commands, and does not decide
what a finding means. The gate also runs project-local commands such as ESLint,
Vitest and native tests for detected Bun projects; these are not additional
remotely wrapped toolkits. Read `docs/design-principles.md` before proposing anything
structural: it holds twenty-two numbered principles, each traced to the concrete
decision that produced it, and a change is accepted or rejected by citing them.

## Commands

    git config core.hooksPath .githooks   # once per clone: enables the gate
    go build ./...
    go vet ./...
    go test ./...
    gofmt -l .
    ditto staged --dry --exclude-prefix tools/
    bash scripts/verify-gate.sh           # proves the gate still refuses

## Project skills

- `skills/dharness-release/SKILL.md` — safe release-please release workflow.

The local gate is `.githooks/pre-commit` and runs what CI runs. There is no hook
manager, and not because of dependencies — lefthook is written in Go and `go
install` would fetch it. The reason is enablement cost: this is one git command
and needs nothing installed, since bash ships with Git for Windows. lefthook is
a binary to fetch plus `lefthook install`, which for three commands from the Go
toolchain buys nothing.

The product remains stdlib-only, and so is the module: `go.mod` requires only
what `internal/jsconfig` parses with. Staged Go mutation testing is `ditto
staged`, a command installed rather than a dependency compiled. A proposal that
adds another dependency has to argue against the stdlib-only boundary first.

## Repo-owned rules with no equivalent below

**Every product invocation lives in `internal/tool`.** The flags dharness passes
to the wrapped tools and local gate commands are the product. Repository development
tools under `tools/` own their own tested process boundary and never add a fourth
wrapped CLI to dharness.

**Seam what cannot be controlled, nothing else.** Process execution, git, the
working directory and build info are package-level vars with a
`SetXForTest` that returns a restore closure. The filesystem is not seamed — a
temp directory is a real tree and costs less than a fake.

**Windows is a first-class target, not a port.** CI runs there, the `.cmd` shim
routing exists only there, and two of this repository's worst bugs were
Windows-only. A change that cannot be run there is not finished.

**Errors name the tool and the fix.** A failure that reports a resolved absolute
path instead of the tool's name turns every message into a small puzzle.

**Never run the dharness binary against this repository. Run it in a throwaway
project.** `sync` installs packages, writes `.dharness/`, edits the project's own
config files and wires a git hook. Pointed at this checkout it would modify the
source tree it was built from, and every subsequent `git status`, gate run and
golden comparison would be reading its own leftovers. Build to a path outside the
repository and run it in a scratch git repo created for that run:

    go build -o "$SCRATCH/dharness.exe" ./cmd/dharness

The fixture needs a tracked `frontend/package.json` and lockfile, a `.gitignore`
holding `node_modules/`, and — whenever the collision path is under test — fallow
installed locally plus a `.fallowrc.json` whose `duplication.mode` is `exact` or
`loose`. The `duplicates` key and the `semantic` mode belong to fallow v3: either
makes fallow 4 exit 2 and the measured path degrades silently, which reads as a
dharness defect and is not one.

**Observable output is verified by running the binary, not by reading the
suite.** A green suite proves the suite agrees with itself. For any change whose
deliverable is what a person or an agent reads, that is not evidence: the
`structured-reports` change shipped four slices with mutation scores of 0.98 to
1.00 while the rendered report was missing eleven things its own approved shape
specified, the whole body of its richest block among them. Every one was found by
building the binary and looking at the output, and four more followed the same
way. A slice that changes observable output carries running it as an explicit,
blocking task — not as a reviewer's optional afterthought.

**`docs/learning-log.md` is this repository's why-log.** It already follows P12
below — one dated line, newest at the bottom, never rewritten — so P12 is
covered natively and needs nothing added.

**The gate checks the commit, not the working tree.** `.githooks/pre-commit`
materialises the index with `git checkout-index` and runs gofmt, vet and the
suite there. On a whole-tree commit that is the same thing; on a partial-index
commit — every commit in a change split into work units — it is not, and the
previous hook reported on the tree that was not being committed. Measured on
21 August 2026: ten consecutive commits reached main failing `gofmt -l .`,
each committed while the working tree was already correct. They are in main
permanently, so `git bisect` across that range fails this repository's own gate
for a reason unrelated to whatever is being bisected. `scripts/verify-gate.sh`
now proves both refusals — a broken file, and a broken commit behind a clean
working tree.

**A rebase invalidates whatever you verified before it.** Verifying each commit
of a branch and then rebasing leaves main holding commits that were never
checked in the form they now have: the rebase rewrites every SHA, and CI runs
on the merge result rather than on each commit. The ten above were verified
pre-rebase and reached main unverified. Whatever proves a commit good has to be
re-run on the commits that actually land.

**Pull requests are merged by squash or rebase; merge commits are disabled.**
A merge commit carries the pull request's title, and when that title is a
conventional commit release-please counts it a second time and the changelog
ships the entry twice. Rebase when the branch carries several work units so each
keeps its own entry; squash when the branch is one. The diagnosis and the
releases it cost are in `docs/learning-log.md`, 15 August 2026.

---

<!-- standards:v1.1.0 -->

## Engineering Principles

Twelve rules extracted from four repositories that arrived at the same thesis
independently: **a rule that only exists in prose does not exist.** Each one is
referenced by ID. To depart from one, write `deviates: Pnn — reason` in this
file's repo-owned section; silence is drift, a stated deviation is a decision.

### Governance of the rules themselves

**P01 — Every prose rule needs a machine owner.** If a convention cannot be
expressed as a lint rule, a test, or a gate job, it is a wish. Write the
enforcement first; prose explains the why behind it.

**P02 — Respect upstream triage, and lock it with a drift test.** A bundled
plugin's per-rule severities are its author's judgment. Override named rule IDs
only, each with a recorded reason. Then snapshot the plugin's error-set to a
contract test, so a version bump that re-triages a rule fails loudly instead of
shifting the gate in silence. Blanket-downgrading a ruleset throws away the exact
work the preset exists to do.

**P03 — Thresholds and exclusions carry their evidence inline.** Record the
measurement in the comment beside the number. An unexplained ignore entry is
indistinguishable from a shortcut, and gets deleted or copied for the wrong
reasons.

**P04 — Rank levers by gaming resistance.** Cognitive complexity has no escape by
relocation, so it is a strong lever. File size is defeated by sharding one file
into two, so it is never the headline. Know which rules actually hold.

**P05 — Baselines are debt with an expiry.** A baseline entry is an active
exception that must shrink and disappear. The healthy state of a baseline file is
empty. Treat a permanent entry as a permission slip that was never granted.

### Gates

**P06 — One entrypoint, and its verdict equals the cloud's.** A single hook
config with no shell orchestration around it, running what CI runs. A local
threshold looser than the cloud's makes local green a lie.

**P07 — Prove the gate's failure path.** Stage a deliberately broken file, run the
hook, assert it fails, clean up. A gate nobody has watched fail is unproven.

**P08 — Marker-comment ownership for generated config.** Anything a tool owns sits
behind a marker comment and is re-merged additively. Everything outside the
markers is repo-owned and survives every update.

### Tests

**P09 — Mutate, don't trust coverage.** RED → GREEN → MUTATE → REFACTOR. Delete
the guard a test claims to cover, run only that test, confirm it fails, restore.
A test that passes with its guard deleted proves nothing, and neither the suite
nor the coverage number will tell you. **Tests own behavior scenarios, never
mutants** — a suite written one test per surviving mutant mirrors the
implementation instead of the behavior it exists to protect. Strengthen the
scenario that already owns the outcome before adding a new test.

**P10 — State the boundary a guard does not cover.** Name what the check cannot
see, in the place someone will look. A guard whose limits are unstated will be
mistaken for a complete one. This applies to the harness as a whole: raising the
cost of a shortcut is worth shipping, and claiming it is impossible is not.

### Platform and knowledge

**P11 — Generators are platform, not convenience.** Never hand-scaffold what a
generator owns. A generator that emits structure the linter rejects is a platform
defect, never a user error.

**P12 — Keep an append-only why-log.** One dated line per non-obvious lesson,
newest at the bottom, never rewritten. A lesson that does not fit on one line has
not been extracted yet — that is an investigation, and it belongs in an ADR or a
postmortem with a one-line pointer from the log. The log complements deterministic
guards and never replaces them: enforce the rule in code first, record the why
second.

<!-- /standards -->

<!-- standards:ladder:v1.0.0 -->

## Enforcement Ladder

Every control in this repo sits on one of nine rungs. Each has a distinct owner
and a distinct failure mode. When adding a guard, name its rung first — two
guards on the same rung usually means one of them is redundant, and a rung with
nothing on it is where the next defect gets through.

| Rung | Control | Catches | Force |
|---|---|---|---|
| L0 | Agent doctrine — this file | The rule was never known | advisory |
| L1 | Architecture rails — lint rules, import contracts | Layer violations, misplaced declarations | blocking |
| L2 | Graph analysis — dead code, duplication, cycles, deps | Rot the compiler accepts | blocking |
| L3 | Test discipline — RED → GREEN → MUTATE → REFACTOR | Tests that pass with the guard deleted | prompt-driven |
| L4 | Local gate — one hook entrypoint | Everything above, before it enters history | blocking |
| L5 | Gate verification — prove the failure path | A gate that silently stopped enforcing | blocking |
| L6 | Cloud parity — CI, quality gate, drift contracts | Local green that is a lie | blocking |
| L7 | Agent-side gate — tool hook wrapping commit/push | An agent committing around the local gate | blocking |
| L8 | The why-record — ADRs, learning log | Rediscovering a solved problem | human process |

Two rules about the ladder itself:

**Advisory rungs stay advisory.** L0 and L8 carry judgment, and a gate that
blocks on documentation makes deleting the entry the cheapest way to commit —
which destroys the record it was meant to protect. Never promote them.

**L5 is the rung most often missing.** A gate nobody has watched fail is
indistinguishable from no gate at all.

<!-- /standards:ladder -->

<!-- standards:gate:v1.0.0 -->

## Gate Contract

**One entrypoint.** The hook config is the single place the local gate is
declared. No shell orchestration wrapped around it, no second script that runs
"the other checks". A reviewer asking "what blocks a commit here" reads one file.

**The local verdict equals the cloud's.** Any threshold looser locally than in
CI makes local green a lie, and the lie is discovered at the least convenient
moment. When a cloud gate flags something the local gate permits, tighten the
local one.

**The failure path is proven.** Stage a deliberately broken file, run the hook,
assert it fails, clean up. Keep that check runnable. A gate nobody has watched
fail is unproven, and gates fail silently far more often than they fire wrongly.

**The gate is slow by design — budget for it.** Give `git commit` a generous
command timeout so it is never killed mid-hook. A killed commit leaves changes
staged and unrecorded: re-run the commit. Never pass `--no-verify`.

**Suppressions are reviewable sentences.** Every inline suppression names the
specific rule and explains itself in prose. Silent suppression becomes a visible
diff a reviewer can catch.

**Weakening a threshold is a decision, not a fix.** Raising a limit or excluding
a path to make a finding disappear is the cheapest available action and almost
never the right one. If it is right, the reason goes in the config beside the
number.

<!-- /standards:gate -->

<!-- standards:threat:v1.0.0 -->

## What This Harness Does Not Guarantee

Every machine-checked rule here constrains code only while the rule stays in
place. A rule can be satisfied by removing it: widening a threshold, dropping a
linter from the enabled set, adding a suppression, excluding a path. Each is a
one-line change, cheaper than the refactor the rule was trying to force.

**A linter cannot police the config that configures it.** Any meta-check lives in
the same mutable tree, editable by the same actor with the same one-line change.
Shipping a partial mechanism here would imply a guarantee that cannot be made.

What this harness actually buys: defeating it is no longer free or silent. Every
threshold sits in one small reviewable file, and every suppression must name its
rule and explain itself in English. A reviewer checking whether anyone weakened
the cage has a short list of places to look.

The credible controls are external and belong to the repository's settings:
CODEOWNERS on the config files, branch protection requiring review, and a CI
check that fails a pull request when a threshold moves in the permissive
direction without a written justification.

**This raises the cost and visibility of cheating. It does not make cheating
impossible.** State the limit rather than decorating it — a guard whose
boundaries are unstated will be mistaken for a complete one.

<!-- /standards:threat -->

<!-- standards:mutation:manual:v1.1.0 -->

### Mutation (L3)

The cycle is RED → GREEN → **MUTATE** → REFACTOR. **Load the `mutation-tdd` skill
after a test goes green** — it owns the decision table and the survivor-triage
rules. The systematic MUTATE step is `ditto staged`; it scopes mutation to the
staged lines, runs the suite against a checkout of the index rather than the
working tree, and refuses a red baseline, a partially staged file, or a scope
that would execute no mutants. See `docs/mutation-testing.md`.

**The focused manual check.** During an edit with nothing staged, delete the
guard the test claims to cover, prove the source changed with
`git diff --quiet -- <file>`, run only the owning test, confirm it FAILS, then
restore the guard. This is rapid feedback for one known suspicion; it never
replaces the systematic staged run.

Mandatory for concurrency and lock tests, defensive branches (nil guards, clamps,
fallbacks, early returns), error and timeout paths, and any test written to close
a coverage gap.

Branches the scheduler cannot reach need direct invocation of the unexported
function from an in-package test. A stress loop that never reaches the branch
passes while proving nothing.

**Report both forms of evidence.** Name manually deleted guards and whether each
survived, then report the staged wrapper's mutant totals and survivors. A test
that still passes with its guard deleted proves nothing, and a hand-selected
mutant cannot survey cases nobody thought to choose.

<!-- /standards:mutation:manual -->

---

## Deviations

Repo-owned. Silence is drift; a stated deviation is a decision.

- `deviates: profile:go — not landed.` Every artifact that profile names is
  absent here: no `golangci-lint`, no `.custom-gcl.yml`, no `gocognit`,
  `nestif`, `funlen`, `revive`, `godoclint` or `deadcode`. Landing it would put
  instructions in this file pointing at tooling that does not exist, which is
  worse than the missing section. It also names the `dlinter` plugin, which this
  project deprecated in its own favour. Land it after the tooling is real.
- `deviates: L1, L2 — empty.` Architecture rails and graph analysis run against
  the TypeScript projects dharness serves, never against dharness itself. `go
  vet` is the whole of L1 here.
- `deviates: P06 — the local gate omits -race.` The race detector needs a C
  toolchain that a Windows checkout frequently does not have, and a gate that
  cannot run is worse than one with a stated limit. CI runs `-race`; the hook
  does not, so data races are caught after the push rather than before it.
- `deviates: L7 — empty.` No agent-side hook wraps commit or push here.
- `deviates: P08 — no generated config.` Nothing in this repository is
  tool-owned, so there is no marker to merge behind. The files dharness
  generates in *other* repositories do follow it, under `.dharness/`.
- `closed: stdlib-only module — development tooling only.` This deviation was
  recorded for ooze, later ditto, compiling `tools/mutationstaged` and
  `internal/testsupport/mutation`. Both are gone: the staged-line scope, the
  index sandbox and the refusals moved into ditto itself, which is now installed
  as a command rather than compiled as a dependency. Nothing here trades the
  boundary for that coverage any more.
- `deviates: stdlib-only product — internal/jsconfig depends on
  github.com/odvcencio/gotreesitter.` The product's first non-development
  dependency: `cmd/dharness` imports it, transitively, through
  `internal/jsconfig`. It exists to parse `eslint.config.js` well enough to
  splice dharness's layer into it without running a Node process to do so
  (`CLAUDE.md`'s second rule). It is a pure-Go tree-sitter reimplementation,
  chosen specifically because the official `tree-sitter/go-tree-sitter`
  bindings need cgo — `CGO_ENABLED=0 go build ./...` MUST keep succeeding
  for all six of `.goreleaser.yaml`'s release targets whenever this
  dependency changes, or the single-binary cross-compile this repository
  ships breaks. If the dependency stops being viable, the recorded fallback
  is cgo with the official bindings, which costs the single-binary
  cross-compile — accepted because `internal/jsconfig` is the sole importer
  of any tree-sitter type, so the fallback is a one-package rewrite, not a
  change to the product.

### Accepted risks

Stated limits rather than departures, in the same form: what it costs, and what
would force revisiting it.

- `accepts: a plain React project receives no react-doctor layer.` The framework
  presets carry it because Next.js and Expo each imply React. A React project on
  Vite or Parcel matches only `generic`, which is Root-scoped and matches
  repositories with no React in them, so it cannot speak for React. The fix is a
  preset keyed on a `react` dependency — a new registry entry, not a change
  here. Unwritten because no measured case has asked for it.
