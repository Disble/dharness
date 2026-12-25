package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Disble/dharness/internal/jsconfig"
	"github.com/Disble/dharness/internal/preset"
	"github.com/Disble/dharness/internal/project"
	"github.com/Disble/dharness/internal/report"
	"github.com/Disble/dharness/internal/runner"
	"github.com/Disble/dharness/internal/tool"
)

// gateCommand is the single line every hook manager ends up invoking, which is
// what keeps lefthook and husky from becoming a variable anywhere else.
const gateCommand = "dharness check"

// gateConfig is the lefthook configuration dharness owns.
//
// The `root` key is lefthook's own, and it is the whole reason dharness does
// not have to solve this itself: the hook is installed at the repository root
// because that is where git looks for it, but in a split layout the tools have
// to run where the package manager installed them. lefthook already changes
// directory per command, so dharness names the directory and stops there.
//
// It is emitted only when the two roots really differ. A key that says `root:
// ./` in a conventional repository is noise in a file people read.
//
// The coverage line joins it where a declaration or managed footprint exists:
// refused or missing wiring must retain a failing invocation. With neither,
// this renders exactly the legacy bytes. Each native command keeps its own
// exit status; scheduling and short-circuiting remain Lefthook's policy. Its
// default is sequential but not piped, so this renderer must not promise that
// a failed check prevents coverage from running, or depend on insertion order.
func gateConfig(p project.Project) string {
	return gateConfigWithCoverage(p, coverageTiersGateCommand(p))
}

// gateConfigWithCoverage is gateConfig over a coverage line the caller already
// decided on. The coverage step compares this file against the state its own
// writes are about to produce — the splice it has computed but not yet written
// — so it needs the same rendering over a line the repository does not answer
// for yet. One renderer, so the two writers cannot disagree.
func gateConfigWithCoverage(p project.Project, coverage string) string {
	gate := fmt.Sprintf("pre-commit:\n  commands:\n    dharness:\n      run: %s\n", gateCommand)
	root := ""
	if rel := p.SourceRel(); rel != "" {
		root = fmt.Sprintf("      root: %s/\n", rel)
	}
	gate += root
	if coverage != "" {
		gate += fmt.Sprintf("    coverage:\n      run: %s\n%s", coverage, root)
	}
	return gate
}

// ---------------------------------------------------------------- install

type installStep struct{}

func (installStep) ID() string { return "install what this project is missing" }

// Satisfied answers the only question dharness can answer on its own: is there
// a JS project here at all. Whether the package is already there is the
// package manager's question, and every way of asking it from outside is
// wrong. A directory under node_modules is an install artifact — it survives a
// rollback that restored package.json, and Yarn PnP and pnpm's store often
// leave none at all. A name in package.json is a declaration nobody has
// necessarily acted on. Reading a lockfile means parsing four formats to
// re-derive an answer the install command returns for free.
//
// So dharness does not ask. It runs the install, which is idempotent in all
// four managers, and the exit code is the verdict.
func (installStep) Satisfied(p project.Project) bool {
	return !p.HasSource()
}

func (s installStep) Describe(p project.Project) string {
	return fmt.Sprintf("This package provides dharness's project lint rules.\n\n    %s %s",
		tool.InstallCommand(p.PackageManager), strings.Join(integrationPackages(p), " "))
}

// Delegated is always false: there is no repository state that hands
// installing a package to the agent instead of dharness.
func (installStep) Delegated(project.Project) (string, bool) { return "", false }

// Apply routes the install and its rollback compensation through out rather
// than os.Stdout/os.Stderr directly (step-outcome's sink requirement,
// defect 5), and returns the package specs this run asked the manager to
// add as Facts — a fact no byte stream can answer (Decision 2).
func (installStep) Apply(p project.Project, w *Writer, out io.Writer) (Facts, error) {
	packages := integrationPackages(p)

	for _, path := range p.PackageStateFiles() {
		if err := w.remember(path); err != nil {
			return Facts{}, fmt.Errorf("snapshot package state before install: %w", err)
		}
	}

	installErr := runner.Run(tool.InstallPackages(p.PackageManager, p.Source, packages), out, out)
	w.compensate(func() error {
		if err := runner.Run(tool.RemovePackages(p.PackageManager, p.Source, packages), out, out); err != nil {
			return fmt.Errorf("remove integration packages added by this run: %w", err)
		}
		return nil
	})
	if installErr != nil {
		return Facts{}, installErr
	}
	return Facts{Installed: installedWithVersions(p, packages)}, nil
}

// installedWithVersions names each installed package the way a reader can
// act on: "name@version", not the bare name Facts.Installed named before —
// "installed dharness-eslint-plugin" says nothing about what actually
// landed (gap 3, from the team lead's measured run). The version is read
// back from package.json after the install this same call just ran, never
// invented: a package this run added but package.json does not (yet)
// resolve — an unreadable file, a manager that writes it differently, a
// name this scan does not find — falls back to its bare name rather than a
// fabricated version, matching the "reported whole or not at all" rule
// config-collision's own requirement states for a colliding value.
//
// This is a disclosed, deliberate departure from design.md Decision 2
// ("Facts.Installed names what dharness asked for, no version"): that
// decision reasoned from what Apply could answer from its own inputs alone.
// The measured gap shows a reader needs more than that, and package.json is
// already read back after every install for exactly this purpose. The
// caveat design.md's own reasoning correctly anticipated: package.json may
// record a caret/tilde range rather than the exact resolved version,
// depending on the project's own package-manager settings — this reports
// whatever range or exact version package.json actually carries, stripped
// of the range operator, never a version measured from a lockfile (which
// differs by manager and is out of scope here per CLAUDE.md's "if the CLI
// already does it, dharness does not do it").
func installedWithVersions(p project.Project, packages []string) []string {
	raw, err := os.ReadFile(filepath.Join(p.Source, "package.json"))
	if err != nil {
		return packages
	}
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(raw, &pkg) != nil {
		return packages
	}

	versioned := make([]string, len(packages))
	for i, name := range packages {
		// !ok is a proven equivalent condition to version == "" here, not
		// tested separately (mutation-tdd: disable only a proven
		// equivalent mutant, at the narrowest location, with a written
		// reason): Go's comma-ok map lookup always yields the zero value
		// ("") for version when a lookup misses, on both the
		// DevDependencies and (if that also misses) Dependencies try, so
		// !ok can never be true while version is non-empty. The `!ok ||`
		// term is kept for readability — "not found, or found empty" — not
		// because it changes behaviour in any reachable state.
		version, ok := pkg.DevDependencies[name]
		if !ok {
			version, ok = pkg.Dependencies[name]
		}
		if !ok || version == "" {
			versioned[i] = name
			continue
		}
		versioned[i] = name + "@" + strings.TrimLeft(version, "^~")
	}
	return versioned
}

// integrationPackages lists the packages dharness adds to p, as opposed to
// the CLIs it invokes without installing: the fixed set every project gets,
// plus whatever the matched presets contribute. It takes a project now
// because the answer depends on detection — the same re-derive-at-the-
// call-site rule framework-presets decision 4 fixed, and for the same
// reason: a memoised value would be recorded state (§07).
func integrationPackages(p project.Project) []string {
	packages := []string{RulesPackage}
	for _, layer := range preset.Layers(preset.Resolve(p)) {
		packages = append(packages, layer.InstallName())
	}
	return dedupe(packages)
}

// ---------------------------------------------------------- owned files

type ownedFilesStep struct{}

func (ownedFilesStep) ID() string { return "write the files dharness owns" }

// Satisfied compares lefthook.yml byte for byte against the configuration this
// run would write: dharness owns it outright and rewrites it wholesale, but its
// content is derived, so existence alone cannot answer for it.
// rules.json is deliberately not here: its contents are the project's, and a
// second step answers for them (rulesThresholdsStep). Checking its existence
// here would also make one Delegated answer speak for both files, which is
// exactly the reason the thresholds step is split out. fallow.jsonc is
// different again: it is co-owned with the agent's `boundaries` block, so only
// the delimited region's bytes are compared against what the currently matched
// presets would render (design decision 8) — the rest of the file, boundaries
// included, is never read here.
func (ownedFilesStep) Satisfied(p project.Project) bool {
	// The gate configuration is compared byte for byte, not by existence. It is
	// a file dharness writes wholesale, and its content is derived — the
	// coverage step adds a command to it the moment a repository activates the
	// tiers. An existence check would leave that command unwritten until some
	// other step happened to rewrite the file, which is the one state where an
	// activated repository's gate can silently lose its coverage job.
	lefthook, err := os.ReadFile(filepath.Join(p.Root, project.Dir, ownedLefthook))
	if err != nil || string(lefthook) != gateConfig(p) {
		return false
	}

	matches := preset.Resolve(p)

	raw, err := os.ReadFile(filepath.Join(p.Root, project.Dir, ownedFallow))
	if err != nil {
		return false
	}
	if regionBytes(string(raw)) != presetRegion(matches) {
		return false
	}

	// Unlike fallow.jsonc, eslint.config.js carries no agent-editable block —
	// dharness wrote every byte of it — so the whole file is compared, the
	// same way the six severities converge on the next run rather than
	// being written once (design decision 8). The read error is not checked
	// separately: ownedEslintConfig never renders "", so a missing file
	// (read back as empty bytes) can never equal it either way.
	module := projectEslintModule(p)
	eslint, _ := os.ReadFile(filepath.Join(p.Root, project.Dir, ownedEslintName(module)))
	if string(eslint) != ownedEslintConfig(p, projectContributedLayers(p, preset.Layers(matches)), module) {
		return false
	}

	// The allow list is repaired rather than written once (design decision
	// 2): a repository adopted before this change predates the entry, and
	// hand-removing it must bring the step back the same way any other
	// derived state does (§15). Same reasoning as above: a missing
	// .gitignore reads back as empty bytes, which never contains the
	// non-empty entry string either.
	ignore, _ := os.ReadFile(filepath.Join(p.Root, project.Dir, ".gitignore"))
	return strings.Contains(string(ignore), "!"+ownedEslintName(module))
}

func (ownedFilesStep) Describe(project.Project) string {
	return fmt.Sprintf("The gate, the architecture and the rule thresholds live in %s/, which is\ncommitted. The project's own files only ever gain one line pointing at them.",
		project.Dir)
}

// Delegated is always false: the files dharness owns are always dharness's to
// write.
func (ownedFilesStep) Delegated(project.Project) (string, bool) { return "", false }

func (ownedFilesStep) Apply(p project.Project, w *Writer, _ io.Writer) (Facts, error) {
	// EnsureDir also writes the ignore rules, so a transient file appearing
	// later is never the first thing to create them.
	if _, err := p.EnsureDir(""); err != nil {
		return Facts{}, err
	}

	if err := w.Write(filepath.Join(p.Root, project.Dir, ownedLefthook), []byte(gateConfig(p))); err != nil {
		return Facts{}, err
	}

	// The boundaries block is deliberately absent from what dharness ever
	// asserts here: zones encode intent, and no detection can read intent off
	// a tree, so the model fills it in. It survives every later run because
	// only the delimited region below is rewritten, never the whole file
	// (design decision 8) — fallow.jsonc is the one owned file the agent also
	// writes into, and rewriting it wholesale would destroy that block the
	// moment a matched preset's contribution changed.
	fallowPath := filepath.Join(p.Root, project.Dir, ownedFallow)
	base := architectureSkeleton
	if existing, err := os.ReadFile(fallowPath); err == nil {
		base = string(existing)
	}
	matches := preset.Resolve(p)
	content := replaceRegion(base, presetRegion(matches))
	if err := w.Write(fallowPath, []byte(content)); err != nil {
		return Facts{}, err
	}

	module := projectEslintModule(p)
	eslintPath := filepath.Join(p.Root, project.Dir, ownedEslintName(module))
	if err := w.Write(eslintPath, []byte(ownedEslintConfig(p, projectContributedLayers(p, preset.Layers(matches)), module))); err != nil {
		return Facts{}, err
	}
	if err := ensureShared(p, w, ownedEslintName(module)); err != nil {
		return Facts{}, err
	}

	// A project adopted before the name carried its dialect has an
	// eslint.config.js here that nothing imports any more: the reference in
	// its own config lives in a marked region, which this same run rewrites
	// to the new name. Remembering it first is what puts the removal inside
	// the run's transaction — Writer.Undo restores a file it snapshotted,
	// whether the step deleted it or overwrote it.
	legacy := filepath.Join(p.Root, project.Dir, ownedEslintLegacyName)
	if _, err := os.Stat(legacy); err == nil {
		if err := w.remember(legacy); err != nil {
			return Facts{}, err
		}
		if err := os.Remove(legacy); err != nil {
			return Facts{}, fmt.Errorf("remove the eslint config an earlier dharness owned: %w", err)
		}
	}

	// rules.json is not written here any more: its contents are the
	// project's thresholds, and rulesThresholdsStep owns them. Writing a
	// default document from this step — which it used to — destroyed every
	// threshold a project had set on every sync.
	return Facts{}, nil
}

// ------------------------------------------------------- rules thresholds
//
// The thresholds the plugin's rules read live in their own file, and they
// belong to the project: react-doctor accepts only a severity, so the number
// cannot ride on the rule declaration, and a project that wants 300 lines
// instead of 500 says so here.
//
// That is why this is a step of its own rather than a clause in
// ownedFilesStep. The two answer different questions — ownedFilesStep writes
// the files dharness owns outright, and this one rewrites only what a
// project left undecided — and a single Delegated answer cannot speak for
// both: delegating every owned file because the thresholds file is malformed
// would incorrectly skip the gate, fallow and ESLint writes the same run
// still has to make.

type rulesThresholdsStep struct{}

// ID names the file, because a reader deciding what to repair has to know
// which one this entry is about.
func (rulesThresholdsStep) ID() string {
	return "keep the thresholds the rules read in " + thresholdsRelPath()
}

// Satisfied compares the bytes on disk against the document this run would
// write, derived from the file itself (§07): a file that is missing, one that
// carries a value normalization changes, and one that cannot be read as a
// JSON object all answer false — the first two because Apply has work to do,
// the last because Delegated must be asked.
//
// A shape that delegates is never satisfied. run() asks Satisfied first and
// skips a satisfied step without ever asking Delegated, so answering true to
// both would file a refused file under "Already in place" and compute its
// reason for nothing — the same contract eslintExtendsStep.Satisfied
// documents at greater length.
func (rulesThresholdsStep) Satisfied(p project.Project) bool {
	file := readThresholdsFile(filepath.Join(p.Root, project.Dir, ownedRules))
	if file.repair != "" || file.raw == nil {
		return false
	}
	return bytes.Equal(file.raw, file.document)
}

func (rulesThresholdsStep) Describe(project.Project) string {
	return fmt.Sprintf(
		"%s holds the numbers the rules cannot carry: react-doctor accepts only\n`error`, `warn` or `off` as a severity, so the file ceiling and the role\nsuffixes live here. `countComments` and `countBlankLines` decide whether those\nlines count toward the ceiling, and both default to false. dharness fills in\nwhat this project has not decided and leaves everything else as it is.",
		thresholdsRelPath())
}

// Delegated hands the file to the agent when it exists and dharness cannot
// read it as a JSON object. Overwriting it would destroy the only copy of
// what the project tried to say, and decoding it is a decision about intent
// (§05). The reason names the file and the repair, because the reader is the
// agent that ran the commit (§21).
func (rulesThresholdsStep) Delegated(p project.Project) (string, bool) {
	file := readThresholdsFile(filepath.Join(p.Root, project.Dir, ownedRules))
	if file.repair == "" {
		return "", false
	}
	return file.repair, true
}

// Apply writes the normalized document by read-merge-write: the bytes on disk
// are the starting point, so a project's own numbers survive and the write is
// inside the run's transaction (Writer.Undo restores the original bytes).
//
// It refuses a file Delegated already refuses. That branch is unreachable
// from setup.Run — Delegated is asked first and skips it — and it is kept
// because a direct call is the one path where nothing else would stop the
// overwrite.
func (s rulesThresholdsStep) Apply(p project.Project, w *Writer, _ io.Writer) (Facts, error) {
	path := filepath.Join(p.Root, project.Dir, ownedRules)

	file := readThresholdsFile(path)
	if file.repair != "" {
		return Facts{}, fmt.Errorf("%s: %s", s.ID(), file.repair)
	}
	return Facts{}, w.Write(path, file.document)
}

// ------------------------------------------------------------- extends
//
// fallowExtendsStep and lefthookExtendsStep are split rather than one step
// with two targets, because the two targets can have two different
// recipients: the project owns .fallowrc.json but may have no lefthook.yml
// at all, and a single Delegated answer cannot speak for both files at once.

type fallowExtendsStep struct{}

func (fallowExtendsStep) ID() string {
	return fmt.Sprintf("point %s at the file dharness owns", fallowConfig)
}

func (fallowExtendsStep) Satisfied(p project.Project) bool {
	return !p.HasSource() || extendsWired(p.Source, fallowConfig, ownedFrom(p, p.Source, ownedFallow))
}

func (fallowExtendsStep) Describe(p project.Project) string {
	target := ownedFrom(p, p.Source, ownedFallow)
	return fmt.Sprintf(
		"fallow composes with `extends`, so the architecture arrives by reference.\nAdd this line to %s:\n\n    \"extends\": [%q]",
		fallowConfig, target)
}

// Delegated returns ok == true only when the project's own config already
// exists: adding a key to it is then a merge, not a write dharness gets to
// make on its own. With no config present, dharness writes the whole file.
func (fallowExtendsStep) Delegated(p project.Project) (string, bool) {
	if !p.HasSource() {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(p.Source, fallowConfig)); errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	return fmt.Sprintf(
		"%s already exists and belongs to the project; adding a key to it is a merge,\nnot a write.",
		fallowConfig), true
}

func (fallowExtendsStep) Apply(p project.Project, w *Writer, _ io.Writer) (Facts, error) {
	return Facts{}, wireFallowExtends(p, w)
}

type lefthookExtendsStep struct{}

func (lefthookExtendsStep) ID() string {
	return fmt.Sprintf("point %s at the file dharness owns", lefthookConfig)
}

func (lefthookExtendsStep) Satisfied(p project.Project) bool {
	if hookManager(p) != managerLefthook {
		return true
	}
	if !extendsWired(p.Root, lefthookConfig, ownedFrom(p, p.Root, ownedLefthook)) {
		return false
	}
	// A wired config carrying a second complete run duplicates the managed
	// gate on every commit, so it is not satisfied until the agent resolves
	// it. Without an active coverage integration there is no managed gate to
	// duplicate, and the analysis answers clear on its own.
	return analyzeVitestGate(p).status == vitestGateClear
}

func (lefthookExtendsStep) Describe(p project.Project) string {
	target := ownedFrom(p, p.Root, ownedLefthook)
	return fmt.Sprintf(
		"lefthook composes with `extends`, so the gate arrives by reference.\nAdd this line to %s:\n\n    extends:\n      - %s",
		lefthookConfig, target)
}

// Delegated routes three states. A config with no uncommented key is not a
// decision, and one already carrying the reference has nothing left to merge
// — both predate this change. What is new is the middle: a meaningful config
// without the reference is analyzed before it is refused. No detected conflict
// in a shape the additive merge can take integrates automatically, preserving
// every byte the project wrote; a recognized complete Vitest run, an
// invocation that cannot be resolved, or a shape the merge cannot take is the
// agent's precise reconciliation instead of a rewritten file. run() asks
// Satisfied first, so a shape that delegates is never satisfied.
func (lefthookExtendsStep) Delegated(p project.Project) (string, bool) {
	if hookManager(p) != managerLefthook {
		return "", false
	}
	raw, err := os.ReadFile(filepath.Join(p.Root, lefthookConfig))
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err == nil && declaresNothing(raw) {
		return "", false
	}
	// A config already carrying the reference has nothing left to delegate —
	// unless the analysis finds a duplicate beside it, which Satisfied
	// already reports as unsatisfied. A conflict delegates instead of failing
	// the run, so unrelated setup continues around it.
	if finding := analyzeVitestGate(p); finding.status != vitestGateClear {
		return vitestGateReconciliation(p, finding), true
	}
	if extendsWired(p.Root, lefthookConfig, ownedFrom(p, p.Root, ownedLefthook)) {
		return "", false
	}
	if err != nil {
		return fmt.Sprintf(
			"%s could not be read: %s",
			lefthookConfig, err), true
	}
	// An unsupported integration shape is precise reconciliation, never a
	// rewritten file: the reason names the actual form, not always an
	// `extends` key.
	if ok, form := lefthookExtendsSupport(raw); !ok {
		return unsupportedLefthookShapeReason(p, form), true
	}
	return "", false
}

// declaresNothing reports whether raw is comments and blank lines all the way
// down — lefthook's untouched scaffold, or an empty file.
//
// The test is textual because that is the whole of the question: one line
// that is not a comment is a key somebody wrote, whatever it says. A YAML
// parser would answer the same thing at the cost of a grammar dharness does
// not otherwise need, and "#" cannot start a YAML key, so there is no shape
// this reads backwards.
func declaresNothing(raw []byte) bool {
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		return false
	}
	return true
}

func (lefthookExtendsStep) Apply(p project.Project, w *Writer, _ io.Writer) (Facts, error) {
	if _, err := os.Stat(filepath.Join(p.Root, lefthookConfig)); errors.Is(err, os.ErrNotExist) {
		return Facts{}, wireLefthookExtends(p, w)
	}
	raw, err := os.ReadFile(filepath.Join(p.Root, lefthookConfig))
	if err != nil {
		return Facts{}, fmt.Errorf("read %s before wiring: %w", lefthookConfig, err)
	}
	// The contract assertions Delegated already guards: Apply never merges a
	// conflict the agent has not resolved, damages a shape the additive merge
	// cannot take, or writes a second reference over the first.
	if finding := analyzeVitestGate(p); finding.status != vitestGateClear {
		return Facts{}, fmt.Errorf("%s", vitestGateReconciliation(p, finding))
	}
	if extendsWired(p.Root, lefthookConfig, ownedFrom(p, p.Root, ownedLefthook)) {
		return Facts{}, nil
	}
	if ok, form := lefthookExtendsSupport(raw); !ok {
		return Facts{}, fmt.Errorf("%s", unsupportedLefthookShapeReason(p, form))
	}
	return Facts{}, wireLefthookExtends(p, w)
}

// -------------------------------------------------------- eslint extends
//
// eslintExtendsStep is a third member of the family above, for
// eslint.config.js instead of .fallowrc.json or lefthook.yml — split out
// for the same reason that pair already is: the file it targets is neither
// of theirs.
//
// Unlike the other two, presence alone does not delegate (the MODIFIED
// step-delegation requirement in spec.md): where the existing config is
// something dharness understands well enough to edit, Delegated answers
// ok == false and Apply edits it directly — inserting the two marked regions
// when neither exists yet, replacing them in place when they already do
// (design decision 6). Satisfied is a byte comparison, the same rule
// ownedFilesStep.Satisfied already applies to a file dharness owns: true
// when the marked regions are absent for a reason that always delegates (no
// flat config splice is eligible for), or when they are present and equal to
// what this run would render. A config spliced before a preset started
// contributing a layer converges by replacement on the next run instead of
// drifting.

type eslintExtendsStep struct{}

func (eslintExtendsStep) ID() string {
	return fmt.Sprintf("point %s at the file dharness owns", eslintConfig)
}

// Satisfied answers a byte comparison for a splice-eligible flat config
// (design decision 6, ownedFilesStep.Satisfied's rule applied to a file
// dharness does not own): true only when the candidate this run would
// produce is byte-identical to what is already on disk.
//
// A shape that delegates is never satisfied. That is the opposite of what
// this answered before, and the reason is run()'s own order: it asks
// Satisfied first and skips a satisfied step without ever asking Delegated,
// so a step answering true to both has its reason computed and discarded —
// an unwired ESLint layer filed under "Already in place" while the plugins
// step 1 just installed do nothing. The old rule ("Delegated already
// explains it, so Satisfied should not double-report the same state as
// pending") was written against Pending/applySteps, where Satisfied selects
// and Delegated skips; under run() it is not a double report, it is a
// silent one.
//
// Answering false costs nothing on the apply path: Pending gains the entry,
// and applySteps skips every step whose Delegated answers ok == true before
// it can reach Apply.
func (s eslintExtendsStep) Satisfied(p project.Project) bool {
	if !p.HasSource() {
		return true
	}
	if _, delegates := s.Delegated(p); delegates {
		return false
	}

	// Everything Delegated refuses is already gone. What remains is either a
	// project with no flat config at all — Apply writes one, so nothing is
	// satisfied yet — or a config jsconfig recognises with well-formed
	// markers, which converges by byte comparison.
	path := eslintFlatConfig(p.Source)
	if path == "" {
		return false
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	candidate, err := spliceEslintConfig(p, path, raw)
	if err != nil {
		return false
	}
	if !bytes.Equal(candidate, raw) {
		return false
	}

	// The bytes being right is not the same as the wiring working, and this
	// step's whole purpose is the second one. Asked last, so it costs
	// nothing on the runs the comparison above already decided (§12).
	_, loads := eslintConfigLoads(p)
	return loads
}

func (eslintExtendsStep) Describe(p project.Project) string {
	// moduleSpecifier, not ownedFrom's raw path: what this describes is the
	// line dharness is about to write into JavaScript, and the two differ —
	// a reader who copies the path form gets a bare specifier Node cannot
	// resolve.
	target := moduleSpecifier(ownedFrom(p, p.Source, ownedEslintName(projectEslintModule(p))))
	return fmt.Sprintf(
		"ESLint's flat config has no `extends` of its own, so the layer arrives by\nimport and spread instead. A new %s is written:\n\n    import dharnessLayer from %q;\n\n    export default [...dharnessLayer({ plugin: dharnessPlugin })];",
		eslintConfig, target)
}

// Delegated answers the full eslint-config-splice refusal matrix: a project
// with no local ESLint, a TypeScript config, a legacy-only project, an
// unreadable file, a malformed marker pair, or a shape jsconfig.Analyze does
// not recognise all delegate (ok == true). No config at all, or an existing
// flat config jsconfig recognises with well-formed markers, does not
// (ok == false) — the write-if-absent and future splice/replace paths both
// start from there.
//
// The missing runner is asked first. The layer is rules only the project's
// own ESLint runs, so wiring it without one configures rules that never run,
// and the gate then skips ESLint with a notice while the plan said the step
// was in place. That is principle 22: the step stays pending and names the
// install, the same answer coverageTiersStep gives without Vitest. dharness
// does not install it — the version and the manager are the project's — and
// the rest of the plan still runs (§20).
func (eslintExtendsStep) Delegated(p project.Project) (string, bool) {
	if !p.HasSource() {
		return "", false
	}

	if p.LocalBinary(tool.ESLint) == "" {
		return fmt.Sprintf(
			"dharness's ESLint layer is rules the project's own ESLint runs, and none is installed\nhere, so wiring %s now would configure rules that never run: the gate\nskips ESLint without a local install. Install it where the project installs things:\n\n    %s %s\n\ndharness never installs it at sync time; the next `dharness sync` wires the layer.",
			eslintConfig, tool.InstallCommand(p.PackageManager), tool.ESLint), true
	}

	if path := eslintTypeScriptConfig(p.Source); path != "" {
		return fmt.Sprintf(
			"%s is TypeScript, and dharness does not parse it — a second grammar plus\ntyped helpers whose semantics belong to the project, the same reasoning §03's\namendment already applies to Stryker configs.",
			filepath.Base(path)), true
	}

	if path := eslintFlatConfig(p.Source); path != "" {
		return delegateFlatEslintConfig(path)
	}

	if path := eslintLegacyConfig(p.Source); path != "" {
		return fmt.Sprintf(
			"%s is this project's only ESLint configuration, and dharness does not\ncompose a flat config on top of a legacy one — a legacy ESLint config,\nmatching legacyLintConfigStep's own reasoning for the analogous\ndoctor-config case. Migrating to flat config is the project's decision.",
			filepath.Base(path)), true
	}

	return "", false
}

// delegateFlatEslintConfig reads an existing flat config and answers every
// remaining refusal-matrix cell over it: an unreadable file, a malformed
// marker pair, or whatever jsconfig.Analyze itself refuses — an
// unrecognised call expression, an ERROR node, a non-array export.
// Anything jsconfig accepts, with well-formed markers, is not delegated.
func delegateFlatEslintConfig(path string) (string, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Sprintf("%s could not be read: %s", filepath.Base(path), err), true
	}

	if why, malformed := malformedEslintMarkerPair(string(raw)); malformed {
		return why, true
	}

	if _, why, ok := jsconfig.Analyze(raw); !ok {
		return why, true
	}

	return "", false
}

// malformedEslintMarkerPair checks both marker pairs eslintExtendsStep owns
// and reports the first malformed one found, or ("", false) when neither
// is.
func malformedEslintMarkerPair(raw string) (why string, malformed bool) {
	if _, _, state := markerRegion(raw, eslintImportBegin, eslintImportEnd); state == markersMalformed {
		return "the dharness:eslint-import marker pair is malformed — a begin with no\nmatching end, an end with no matching begin, or more than one of either —\nand dharness refuses to guess at a half-written region.", true
	}
	if _, _, state := markerRegion(raw, eslintLayerBegin, eslintLayerEnd); state == markersMalformed {
		return "the dharness:eslint-layer marker pair is malformed — a begin with no\nmatching end, an end with no matching begin, or more than one of either —\nand dharness refuses to guess at a half-written region.", true
	}
	return "", false
}

// Apply writes the config that has none yet (unchanged from slice 3a), or
// splices an existing one: insert when neither marked region exists,
// replace in place when both already do. The candidate is verified — no
// ERROR node, exactly one well-formed region of each marker kind — before
// anything is written, so an unparseable result never reaches disk at all
// (design decision 6); Writer.Undo remains the backstop for steps that ran
// earlier in this same applySteps call, not for this file.
func (eslintExtendsStep) Apply(p project.Project, w *Writer, _ io.Writer) (Facts, error) {
	path := eslintFlatConfig(p.Source)
	if path == "" {
		return Facts{}, wireEslintExtends(p, w)
	}

	src, err := os.ReadFile(path)
	if err != nil {
		return Facts{}, fmt.Errorf("read %s before splicing: %w", filepath.Base(path), err)
	}

	candidate, err := spliceEslintConfig(p, path, src)
	if err != nil {
		return Facts{}, err
	}
	if err := verifyEslintCandidate(candidate); err != nil {
		return Facts{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return Facts{}, w.Write(path, candidate)
}

// Verify runs ESLint against the config this step just wired and reports
// what ESLint says when it cannot load it.
//
// It exists because a green sync and a working config were, until now, the
// same report. `sync` writes the import region, the layer call and the whole
// of .dharness/eslint.config.mjs, and every one of those is inside a region
// it rewrites on the next run — so a config that does not load has no
// project-owned seam to patch around, and the only signal the user got was
// `0 failed`. Two releases shipped that way: 1.7.0 with three defects and
// 1.7.1 with one, and both printed the same clean line. Verify is what makes
// those two runs report differently.
//
// The check is a command ESLint already ships (§01) and a verdict that is an
// exit code (§11): `eslint --print-config` builds the config array, resolves
// it for one path and prints it. Nothing here reads the message — it is
// carried to the user verbatim because the fix is almost never in dharness,
// and ESLint names it better than this function could.
//
// A failure retracts, it does not warn. run() treats a failed postcondition
// as a failed step, so the splice this step wrote is undone and the project
// is left as it was rather than with a config nothing can load.
//
// No local ESLint means no measurement and no failure, the same shape
// resolvedConfig already uses for fallow and for the same reason (§20): a
// missing tool is not a broken config, and dharness does not install one at
// verification time to find out.
func (eslintExtendsStep) Verify(p project.Project) error {
	why, loads := eslintConfigLoads(p)
	if loads {
		return nil
	}
	return errors.New(why)
}

// eslintConfigLoads asks ESLint whether it can load the project's config,
// and returns false only when it measured that it cannot.
//
// It is one function because Satisfied and Verify have to agree about it.
// Verify alone would leave every project already wired by an earlier
// release reporting `0 failed` forever: a byte-identical config is
// satisfied, a satisfied step is never applied, and a step that is never
// applied is never verified — so the release that fixes this would print
// exactly what the release that broke it printed, on the machines that
// actually have the problem. A config ESLint cannot load has not been
// pointed at anything, whoever wrote it and whenever.
//
// It runs after Satisfied's byte comparison rather than before, which is
// §12's ascending-cost order: comparing bytes costs nothing and answers
// most runs.
//
// Shelling out from Satisfied is not new here — boundariesOwnerStep's
// already resolves fallow's own config through two subprocesses for the
// same kind of question, and for the same reason: the direct signal belongs
// to the tool, not to dharness (§09).
//
// The absence row is deliberately "loads". No local ESLint is no
// measurement, not a failure — the shape resolvedConfig already uses for
// fallow (§20). dharness does not install a tool at verification time to
// find out, and a project without ESLint has no config for ESLint to
// refuse.
func eslintConfigLoads(p project.Project) (why string, loads bool) {
	if !p.HasSource() {
		return "", true
	}
	binary := p.LocalBinary(tool.ESLint)
	if binary == "" {
		return "", true
	}

	for _, file := range eslintProbePaths(p) {
		var stderr bytes.Buffer
		probe := tool.Installed(tool.ESLint, binary, p.Source, tool.ESLintPrintConfig(file)...)
		if err := runner.Run(probe, io.Discard, &stderr); err != nil {
			return fmt.Sprintf(
				"the layer is wired, but ESLint cannot load the resulting config for %s:\n\n%s",
				file, strings.TrimSpace(stderr.String())), false
		}
	}
	return "", true
}

// eslintProbePaths lists what Verify asks ESLint about: one file per
// distinct source extension under p.Source.
//
// One path per extension, rather than one path, because a plugin
// redefinition is scoped to the configs that apply to a single file
// (tool.ESLintPrintConfig records the measurement). A project whose two
// toolchains collide only on .tsx would pass a .ts-only probe, and a check
// that answers for a file nobody asked about is the proxy §09 refuses.
//
// The set is bounded at eight by project.IsSourceFile, so it needs no cap of
// its own; in practice it is one or two.
//
// It never returns nothing for a project this step has anything to say
// about. A flat config is itself one of those extensions and sits at the
// root, which the walk never skips — so the config is always among the
// probes, and a project with no other source file still has its config
// asked about. An explicit floor for that was written first and deleted:
// mutation testing found both of its branches unkillable, because the walk
// had already answered.
func eslintProbePaths(p project.Project) []string {
	byExtension := map[string]string{}

	filepath.WalkDir(p.Source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			// Installed packages and dot-directories, and nothing else. The
			// directory dharness owns needs no clause of its own: it is
			// project.Dir, which begins with a dot, and in a split layout it
			// is not under p.Source at all. A third condition that can never
			// decide anything is a line no test can hold to account.
			//
			// The root itself is never skipped. A project whose source
			// directory is itself dot-prefixed is an ordinary layout, and
			// skipping it would probe nothing at all.
			name := entry.Name()
			if path != p.Source && (name == "node_modules" || strings.HasPrefix(name, ".")) {
				return fs.SkipDir
			}
			return nil
		}
		if !project.IsSourceFile(path) {
			return nil
		}
		extension := strings.ToLower(filepath.Ext(path))
		if _, seen := byExtension[extension]; seen {
			return nil
		}
		relative, relErr := filepath.Rel(p.Source, path)
		if relErr != nil {
			return nil
		}
		byExtension[extension] = filepath.ToSlash(relative)
		return nil
	})

	paths := make([]string, 0, len(byExtension))
	for _, extension := range sortedKeys(byExtension) {
		paths = append(paths, byExtension[extension])
	}
	return paths
}

// sortedKeys is the map's keys in a stable order, so two runs over one tree
// probe in the same sequence and a failure names the same file twice.
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// --------------------------------------------------- boundaries owner
//
// fallow's `extends` merges an object-valued key field by field and replaces
// every array and scalar whole. Measured on 2026-10-02 against fallow 3.14.0
// and against the current release, which behave identically: a child
// declaring only `duplicates: {mode: "mild"}` over a parent declaring
// `{mode: "semantic", minOccurrences: 3, threshold: 3}` resolves to
// `mode: mild` with the parent's `minOccurrences` and `threshold` still in
// force. (v4 renamed that key `duplication`.) A note here used to claim the whole key was replaced; that was
// over-generalised from array replacement and was never true of objects.
//
// The mixture can enforce a combination neither side wrote, and it can be
// invalid: a parent declaring `boundaries.zones` and `boundaries.rules`
// with a child declaring only `boundaries.zones` makes fallow exit 2 with
// `boundaries.rules[0].from: references undefined zone`. The `extends` line
// still reads as correct in either case.
//
// That makes it the one way any key dharness (directly, for `boundaries`, or
// through a matched preset, for whatever it contributes) writes can stop
// taking effect — in part, not necessarily whole — while everything else
// still looks wired, and the file does not say which fields are in force.
// That is why it gets a step rather than a line in another step's Describe.
// `boundaries` is a fixed member of the set checked regardless of which
// preset matched — ownedFilesStep writes the architecture block for every
// project, not only preset-matched ones — and every key a matched preset
// contributes joins it (framework-presets design decision 8's second guard,
// generalised by decision 5).

type boundariesOwnerStep struct{}

func (boundariesOwnerStep) ID() string {
	return "resolve the keys this project and dharness both declare"
}

// collidingKeys is this step's whole rule: matches' contributed keys plus
// the fixed "boundaries" member, intersected with what the project's own
// fallow config declares. Split out from the step's methods for the same
// reason resolve is split out of Resolve (framework-presets design decision
// 3): the real registry contributes nothing beyond "boundaries" until slice
// 5 registers a framework preset, so the intersection rule is tested against
// stub matches instead.
func collidingKeys(source string, matches []preset.Match) []string {
	candidates := append([]string{"boundaries"}, preset.Keys(matches)...)
	return declaredKeys(fallowConfigPath(source), candidates)
}

// boundaryCollision computes the collision set for p, guarded the same way
// Satisfied always was: with no JS project there is no config to read, and
// p.Source empty would resolve fallowConfigPath relative to the working
// directory instead of nowhere — the unsafe read
// TestBoundariesOwnerStepIsSatisfiedWithoutASource already guards against.
//
// A config declaredKeys cannot read — fallow.toml, whose keys are bare — is
// not this step's business. It is a blind spot, and UncheckableConfigNote
// reports it beside the plan rather than inside it: see that function for
// why a blind spot is not a step.
func boundaryCollision(p project.Project) (colliding []string, matches []preset.Match) {
	matches = preset.Resolve(p)
	if !p.HasSource() {
		return nil, matches
	}
	return collidingKeys(p.Source, matches), matches
}

func (boundariesOwnerStep) Satisfied(p project.Project) bool {
	colliding, _ := boundaryCollision(p)
	return len(colliding) == 0
}

// resolvedConfig asks fallow which value it actually runs for each key, or
// reports that it could not be asked. Two outcomes and no third: a resolved
// map, or nothing. Nothing is never an error this run reports — a missing
// measurement is not a failed sync (§20).
//
// The probe runs first and its own exit code decides everything: --path
// exits 3 on a project with no fallow config at all, and --format json
// never exits non-zero even then — it prints defaults, so it is useless for
// detecting absence (measured against the reference project, design.md
// Decision 5). Any other exit from the probe collapses to the same absence,
// and the resolve call never runs at all — the short circuit is on any
// non-nil error, not only on code 3.
//
// Resolution is local-only and this is deliberate, not an oversight:
// p.LocalBinary(tool.Fallow) is the only path in, with no remote-executor
// fallback, per the resolved question round and the network rule
// internal/tool/tool.go:101-103 already records for every routine path.
func resolvedConfig(p project.Project) (map[string]json.RawMessage, bool) {
	localBinary := p.LocalBinary(tool.Fallow)
	if localBinary == "" {
		return nil, false
	}

	probe := tool.Installed(tool.Fallow, localBinary, p.Source, tool.FallowConfigPath()...)
	if err := runner.Run(probe, io.Discard, io.Discard); err != nil {
		return nil, false
	}

	var stdout bytes.Buffer
	resolve := tool.Installed(tool.Fallow, localBinary, p.Source, tool.FallowConfigJSON()...)
	if err := runner.Run(resolve, &stdout, io.Discard); err != nil {
		return nil, false
	}

	var resolved map[string]json.RawMessage
	if err := json.Unmarshal(stdout.Bytes(), &resolved); err != nil {
		return nil, false
	}
	return resolved, true
}

// Collisions computes each colliding key once: the value both the report's
// collision block and boundariesOwnerStep.Delegated are rendered from.
// Exported as a package function rather than reached through the Step
// interface, matching UncheckableConfigNote/UncertainPresetNote/
// eslintResidue at their own call site (collectNotes, notes.go) — so no
// requirement about Delegated's (why string, ok bool) contract is reopened
// and nothing type-asserts on a step.
//
// Slice 3 computed this value; describeBoundaries/delegateBoundaries are
// wired to render from it, replacing their own walk, in this slice
// (design.md Decision 4's explicit ordering note — landing the two apart
// would leave a window where a key renders twice).
func Collisions(p project.Project) []report.Collision {
	colliding, matches := boundaryCollision(p)
	if len(colliding) == 0 {
		return nil
	}

	resolved, ok := resolvedConfig(p)
	path := fallowConfigPath(p.Source)
	// Theirs.Path is rendered directly in the human collision block (gap 1),
	// so it is stated the same root-relative way Ours.Path and
	// Report.Source already are — fallowConfigPath itself returns an
	// absolute filesystem path, which is unreadable there (measured against
	// a real project during verification: "project
	// C:\Users\...\frontend\.fallowrc.json"). declaredAt still reads from
	// the real absolute path; only the displayed value is relativised.
	displayPath := path
	if rel, err := filepath.Rel(p.Root, path); err == nil {
		displayPath = rel
	}

	collisions := make([]report.Collision, 0, len(colliding))
	for _, key := range colliding {
		collision := report.Collision{
			ID:   "sync:collision/" + key,
			Key:  key,
			Ours: ourDeclared(p, key, matches),
			Theirs: report.Declared{
				Path: filepath.ToSlash(displayPath),
				Line: declaredAt(path, key),
			},
			// Resolutions is always the same pair, whether or not effective
			// was ever measured: deleting the project's own declaration or
			// moving it into the file dharness owns are the only two ways
			// any collision on a key dharness also owns can be resolved —
			// unlike effective, this fact needs no measurement to state
			// (gap 11: the field existed on the model since slice 1 and was
			// never populated here).
			Resolutions: collisionResolutions,
		}

		if ok {
			if raw, present := resolved[key]; present {
				theirsValue := json.RawMessage(raw)
				collision.Theirs.Value = &theirsValue

				// Classified from the two measured values, field by
				// field: under `extends` an object merges, so a
				// partially overridden value is neither side's whole
				// value and answers "mixed" rather than defaulting to
				// the project. A value that was never measured leaves
				// Effective nil — this run knows nothing about it.
				if effective, measured := report.Effective(collision.Ours.Value, collision.Theirs.Value); measured {
					collision.Effective = &effective
				}
			}
		}

		collisions = append(collisions, collision)
	}
	return collisions
}

// collisionResolutions are the two ways any config collision on a key
// dharness also owns can be resolved. There is no third: both sides declare
// the same key, and the merge leaves no way to say which side is in force —
// that is a question about fields, not about sides — so the only answers
// are to merge the two declarations by hand or to delete one of them.
var collisionResolutions = []string{"delete-theirs", "move-into-ours"}

// ourDeclared reports dharness's own side of a collision: the value it
// wrote, or is about to write, into the file it owns — reported whole, per
// the "colliding value is reported whole or not at all" requirement — and
// where that file is: the owned fallow.jsonc always, and the line inside it
// that declares key when the file already exists on disk (gap 10 — Path was
// left empty, so the human view's "dharness: <value>" had nowhere to point
// a reader). By the time boundariesOwnerStep is evaluated inside setup.Run,
// ownedFilesStep has already applied earlier in Plan() order and written
// this same file, so the line is measured from the real file, not guessed
// at; declaredAt's own documented sentinel (0, omitted by Declared.Line's
// json tag) covers the case where it does not exist yet, matching Theirs'
// own already-established absent-line behaviour.
//
// A matched preset's composed fact already marshals to JSON through
// ownedValue's own json.Marshal; boundaries' own case has no fixed value
// yet — it is agent-authored — so ownedValue's prose is carried as a JSON
// string instead of guessed at as structured data.
//
// json.Marshal of a Go string cannot fail — it has no channel, function or
// cycle to reject — so there is no error branch here to check for one.
func ourDeclared(p project.Project, key string, matches []preset.Match) report.Declared {
	value := ownedValue(key, matches)
	raw := json.RawMessage(value)
	if !json.Valid(raw) {
		encoded, _ := json.Marshal(value)
		raw = json.RawMessage(encoded)
	}

	ownedPath := filepath.Join(p.Root, project.Dir, ownedFallow)
	return report.Declared{
		Path:  filepath.ToSlash(filepath.Join(project.Dir, ownedFallow)),
		Line:  declaredAt(ownedPath, key),
		Value: &raw,
	}
}

// boundariesFallbackDescribe/Why are the single-key text this step always
// produced before this slice widened it. They are the fallback the empty
// intersection reaches, not a stale duplicate: the golden fixtures render
// every step's report unconditionally (framework-presets design decision 7)
// for a generic project, where the intersection is always empty, and that
// report has always read this way. Changing it here would fail a
// byte-identity requirement no real collision ever reaches in practice,
// since Pending only calls Describe/Delegated for a step Satisfied has
// already reported false for.
const boundariesFallbackDescribe = "Move the zones and rules from %s into %s, or delete the block dharness\nowns and keep the project's. Either is a valid answer; both at once is not,\nbecause the two blocks merge field by field and a zone the other one removed\ncan still be referenced."
const boundariesFallbackWhy = "%s declares its own `boundaries`, and fallow's `extends` merges that key\nfield by field while replacing each array in it whole — so the project's\n`zones` can be in force while dharness's `rules` still are, and neither side\nsays which combination you got."

func (boundariesOwnerStep) Describe(p project.Project) string {
	colliding, _ := boundaryCollision(p)
	return describeBoundaries(p, colliding)
}

// describeBoundaries and delegateBoundaries build the step's report from an
// already-computed collision set. The empty-intersection fallback stays a
// fixed pair of constants (Decision 6, guarded by
// TestBoundariesFallbackConstantsStayByteIdentical); the non-empty case
// renders from Collisions(p) — the same computed value the report carries
// on StepResult.Collisions (design.md Decision 4) — rather than walking the
// colliding keys a second time.
func describeBoundaries(p project.Project, colliding []string) string {
	if len(colliding) == 0 {
		return fmt.Sprintf(boundariesFallbackDescribe, fallowConfig, filepath.ToSlash(filepath.Join(project.Dir, ownedFallow)))
	}
	return renderCollisions(Collisions(p))
}

// Delegated always returns ok == true where the step is unsatisfied: a key
// both sides declare is resolved by the two declarations merging field by
// field, and which fields ought to survive is a decision about intent that
// dharness does not hold. It names both values per colliding key, not only
// the key, so the agent does not have to open two files before deciding.
func (boundariesOwnerStep) Delegated(p project.Project) (string, bool) {
	colliding, _ := boundaryCollision(p)
	return delegateBoundaries(p, colliding), true
}

func delegateBoundaries(p project.Project, colliding []string) string {
	if len(colliding) == 0 {
		return fmt.Sprintf(boundariesFallbackWhy, fallowConfig)
	}
	return renderCollisions(Collisions(p))
}

// renderCollisions is the only place a Collision becomes prose (design.md
// Decision 4). Delegated calls it, through delegateBoundaries; the report's
// own WriteHuman/WriteJSON render StepResult.Collisions directly and never
// call it, so one colliding key has exactly one prose form and one
// structured form — never two independently-walked renderers that could
// drift apart (defects 6, 7).
func renderCollisions(cs []report.Collision) string {
	keys := make([]string, len(cs))
	for i, c := range cs {
		keys[i] = c.Key
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s declares its own value for %s, and fallow's `extends` merges each of\nthose objects field by field — the fields the project declares win, the fields\nit omits silently keep dharness's value, and arrays and scalars are replaced\nwhole. More than one value per key is in force, and the configuration does\nnot say which:\n", fallowConfig, quotedKeys(keys))
	for _, c := range cs {
		theirs := declaredValueUnknown
		if c.Theirs.Value != nil {
			theirs = string(*c.Theirs.Value)
		}
		fmt.Fprintf(&b, "\n`%s` — dharness: %s; %s: %s", c.Key, string(*c.Ours.Value), fallowConfig, theirs)
	}
	return b.String()
}

// UncheckableConfigNote reports a fallow config dharness cannot read
// textually, and returns "" when there is nothing to say.
//
// It is a note rather than a step on purpose. fallow.toml's keys are bare, so
// the quoted-key test declaredKeys uses cannot answer for it, and parsing
// TOML exactly is not something this product does. An unsatisfied step would
// put an entry in the plan the project can never clear: the agent can read
// the file by hand, but no state it reaches makes dharness stop asking, and
// §15 says a step disappears once satisfied. A step with no completion state
// is not pending work.
//
// The other direction was worse. Answering "nothing collides" for a file
// dharness never read is the silent no-op this whole change exists to end, so
// the report says the answer is unknown rather than clear.
func UncheckableConfigNote(p project.Project) string {
	if !p.HasSource() || fallowConfigPath(p.Source) != "" || !p.HasFallowConfig() {
		return ""
	}
	return fmt.Sprintf(
		"fallow.toml is this project's only fallow config, and dharness reads these\nfiles textually rather than parsing them — TOML's keys are bare, so the test\nit uses for .fallowrc.json and .fallowrc.jsonc cannot answer for it. Whether\nit declares a key %s also writes is unknown, not clear. Check it by hand.",
		filepath.ToSlash(filepath.Join(project.Dir, ownedFallow)))
}

// UncertainPresetNote reports what a matched preset could not read about
// this project, or "" when every match read everything it needed. Beside
// the plan, not inside it — the same reason UncheckableConfigNote is: a
// blind spot with no resolution the project can reach is a note, never an
// unsatisfiable step (§15). A preset that could not read its own
// configuration still matched and still contributed its documented default
// (Match.Uncertain is set beside a real Manifest, not instead of one), so
// this note says what it guessed from, not that something is broken.
func UncertainPresetNote(p project.Project) string {
	return uncertainNotes(preset.Resolve(p))
}

// uncertainNotes is UncertainPresetNote over an explicit match list, split
// out for the same reason collidingKeys is: no real preset carried a
// non-empty Uncertain until wails registered, so the rendering rule is
// tested against stub matches too.
func uncertainNotes(matches []preset.Match) string {
	var notes []string
	for _, match := range matches {
		if match.Uncertain != "" {
			notes = append(notes, fmt.Sprintf("%s: %s", match.ID, match.Uncertain))
		}
	}
	return strings.Join(notes, "\n\n")
}

// eslintResidue reports the seven dharness/* severities and the RulesPackage
// plugin declaration a repository adopted before this change still carries
// in doctor.config.json, left behind by the mechanism this version retires
// (design decision 8) — entries found, the path they were found in, and why
// they are inert, or (nil, "", "") when there is nothing to report, which is
// every project adopted under this version and any older one hand-cleaned.
//
// It is a note beside the plan, not a step, for UncheckableConfigNote's exact
// reason: dharness cannot tell its own earlier write apart from a value the
// project set into the same file afterwards (§05), so there is no state the
// project can reach that clears it — and a step with no completion state is
// not pending work. Unlike UncheckableConfigNote's blind spot, this is not an
// unknown: dharness can read the file fine and knows exactly what it holds,
// so it reports the found entries as structured data (report.Note.Entries)
// rather than folding them into the reason's prose a second time.
func eslintResidue(p project.Project) (entries []string, path string, reason string) {
	if !p.HasSource() {
		return nil, "", ""
	}

	path = filepath.Join(p.Source, "doctor.config.json")
	candidates := append([]string{RulesPackage}, RuleIDs()...)
	found := declaredKeys(path, candidates)
	if len(found) == 0 {
		return nil, "", ""
	}

	reason = "dharness does not edit or delete them — it cannot tell its own earlier\nwrite apart from a value the project set into the same file afterwards\n(§05) — and they are inert now: the gate's react-doctor invocation runs\nwith `--staged`, and a plugin's rules do not fire under that flag\n(measured against react-doctor 0.5.7)."
	return found, path, reason
}

// ownedValue names what dharness itself would write for key: the
// architecture block the agent writes for "boundaries" — no preset may ever
// contribute that key (framework-presets design decision 2's guard) — or a
// matched preset's composed value otherwise.
func ownedValue(key string, matches []preset.Match) string {
	if key == "boundaries" {
		return "the architecture block the agent writes"
	}
	for _, fact := range composeFacts(matches) {
		if fact.key == key {
			if raw, err := json.Marshal(fact.value); err == nil {
				return string(raw)
			}
		}
	}
	return "its preset default"
}

// declaredValueUnknown is renderCollisions's fallback for a colliding key
// whose project-declared value fallow could not resolve (no local binary,
// a failed probe, or the key absent from what --format json returned) — the
// honest "could not be shown" answer the "reported whole or not at all"
// requirement asks for, never the truncated textual fragment
// ("\"duplicates\": {") declaredValue used to show before design.md
// Decision 5 removed it from the collision path entirely (defect 8).
const declaredValueUnknown = "a value of its own"

// quotedKeys renders a list of keys the way this file already names fallow
// keys elsewhere — backticked, not Go-quoted.
func quotedKeys(keys []string) string {
	backticked := make([]string, len(keys))
	for i, key := range keys {
		backticked[i] = "`" + key + "`"
	}
	return strings.Join(backticked, ", ")
}

// Apply is unreachable: Delegated always answers ok == true, so applySteps
// never calls it. Kept as a contract assertion, matching architectureStep.
func (boundariesOwnerStep) Apply(project.Project, *Writer, io.Writer) (Facts, error) {
	return Facts{}, fmt.Errorf("%s is delegated and must not be applied", boundariesOwnerStep{}.ID())
}

// ------------------------------------------------ legacy lint config
//
// dharness does not run ESLint and does not want to. This step exists because
// react-doctor does something dharness's gate then depends on: it adopts the
// project's `.eslintrc.json` and runs the rules declared there.
//
// Measured against react-doctor 0.5.7. A valid file reports its rules as
// `eslint/no-console` and exits 1. The same file with a trailing comma
// reports nothing, exits 0, and names the file nowhere — not even under
// --verbose. The gate goes green having quietly stopped enforcing rules it
// was enforcing a moment earlier.
//
// Only this one format is adopted. `.eslintrc.cjs`, `.eslintrc.yml`,
// `package.json`'s eslintConfig key and flat config were each measured and
// ignored, so this is one file rather than a family — and a project on flat
// config, the ESLint 9 default, has nothing here however broken its config.

type legacyLintConfigStep struct{}

func (legacyLintConfigStep) ID() string {
	return "fix the lint config react-doctor silently drops"
}

func (legacyLintConfigStep) Satisfied(p project.Project) bool {
	if !p.HasSource() {
		return true
	}
	raw, err := os.ReadFile(filepath.Join(p.Source, legacyLintConfig))
	if err != nil {
		return true
	}
	return json.Valid(raw)
}

func (legacyLintConfigStep) Describe(project.Project) string {
	return fmt.Sprintf(
		"Make %s parse, or delete it. Either answer is fine; a file that is present\nand unreadable is not, because the gate cannot tell you which rules it stopped\nrunning.",
		legacyLintConfig)
}

// Delegated always returns ok == true: the project's lint rules are the
// project's, and repairing broken JSON means deciding what it was meant to
// say.
func (legacyLintConfigStep) Delegated(project.Project) (string, bool) {
	return fmt.Sprintf(
		"%s does not parse. react-doctor adopts this file and runs the rules in it,\nso a broken one drops them all — measured: the same rules that failed the gate\nwith exit 1 report nothing and it exits 0, naming the file nowhere, not even\nunder --verbose. Repairing it means knowing what it was meant to say.",
		legacyLintConfig), true
}

// Apply is unreachable: Delegated always answers ok == true, so applySteps
// never calls it. Kept as a contract assertion, matching architectureStep.
func (legacyLintConfigStep) Apply(project.Project, *Writer, io.Writer) (Facts, error) {
	return Facts{}, fmt.Errorf("%s is delegated and must not be applied", legacyLintConfigStep{}.ID())
}

// ----------------------------------------------------------------- mcp

type mcpStep struct{}

func (mcpStep) ID() string { return "give the agent fallow's own tools" }

func (mcpStep) Satisfied(p project.Project) bool {
	raw, err := os.ReadFile(filepath.Join(p.Root, mcpConfig))
	if err != nil {
		return false
	}
	var config mcpConfigFile
	if json.Unmarshal(raw, &config) != nil {
		return false
	}
	_, registered := config.Servers["fallow"]
	return registered
}

func (mcpStep) Describe(project.Project) string {
	return "fallow ships an MCP server with the analysis an agent would otherwise ask a\nwrapper to invent: boundaries, traces, impact, health."
}

// Delegated is always false: the MCP entry dharness writes has no case where
// it belongs to the project instead.
func (mcpStep) Delegated(project.Project) (string, bool) { return "", false }

func (mcpStep) Apply(p project.Project, w *Writer, _ io.Writer) (Facts, error) {
	path := filepath.Join(p.Root, mcpConfig)

	config := mcpConfigFile{Servers: map[string]mcpServer{}}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &config); err != nil {
			return Facts{}, fmt.Errorf("%s is not readable as JSON, so it cannot be merged: %w", mcpConfig, err)
		}
		if config.Servers == nil {
			config.Servers = map[string]mcpServer{}
		}
	}

	// The binary ships with fallow, so the remote executor names that package
	// explicitly rather than asking the registry for a package named fallow-mcp.
	binary := tool.RemotePackageBinary(p.PackageManager, tool.LatestSpec(tool.Fallow), "fallow-mcp", p.Source)
	config.Servers["fallow"] = mcpServer{
		Command: binary.Name,
		Args:    binary.Args,
	}
	return Facts{}, w.WriteJSON(path, config)
}

type mcpConfigFile struct {
	Servers map[string]mcpServer `json:"mcpServers"`
}

type mcpServer struct {
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
}

// --------------------------------------------------------- hook install

type hookInstallStep struct{}

func (hookInstallStep) ID() string { return "wire the gate into git" }

func (hookInstallStep) Satisfied(p project.Project) bool {
	switch hookManager(p) {
	case managerLefthook:
		return gateInstalled(p)
	case managerHusky:
		// The gate line alone is not the whole answer: a hook that also
		// runs a second complete suite duplicates the managed gate on
		// every commit, so it stays unsatisfied until the agent leaves one
		// gate. run() then asks Delegated, which hands the reconciliation
		// over instead of appending over the duplicate.
		return huskyWired(p) && analyzeVitestGate(p).status == vitestGateClear
	default:
		// Nothing answers, so there is nothing dharness can satisfy on its
		// own. This is an open decision, not a default dharness gets to
		// pick — see Delegated.
		return false
	}
}

func (hookInstallStep) Describe(p project.Project) string {
	switch hookManager(p) {
	case managerHusky:
		return fmt.Sprintf("husky keeps a shell script, so the gate is one appended line in %s.", huskyHook)
	case managerLefthook:
		return "lefthook writes the git hook itself; without running it the configuration\nexists and nothing calls it."
	default:
		return fmt.Sprintf(
			"Choose a hook manager and wire it to run the gate:\n\n    %s\n\nlefthook writes its own git hook once configured and installed; husky keeps\na shell script that needs one appended line. Either way, the step is\nsatisfied once %q runs on commit.",
			gateCommand, gateCommand)
	}
}

// Delegated per manager: lefthook and husky both answer, so dharness installs
// the gate itself. No manager answering is Decision 5's open decision — it is
// not dharness's default to pick.
//
// The lefthook branch carries one more condition, and it is a dependency on
// step 5 rather than a second rule: `lefthook install` reads the project's
// lefthook.yml, so a config that does not carry the reference to the file
// dharness owns installs nothing whatever this step does. When step 5 handed
// that merge to the project, this step is waiting on the same decision and
// says so, instead of running a command that cannot work and failing the run
// over an answer nobody has given yet.
//
// The husky branch carries one of its own: the hook is the project's own
// script, so a reachable complete Vitest run — or one that cannot be resolved
// — keeps the gate unwired until the agent leaves one complete gate, the
// managed coverage-tier invocation. Anything else still appends in place.
func (hookInstallStep) Delegated(p project.Project) (string, bool) {
	switch hookManager(p) {
	case managerHusky:
		if finding := analyzeVitestGate(p); finding.status != vitestGateClear {
			return vitestGateReconciliation(p, finding), true
		}
		return "", false
	case managerLefthook:
		if _, delegated := (lefthookExtendsStep{}).Delegated(p); delegated {
			return fmt.Sprintf(
				"%s has to gain the reference first — see the step above. lefthook installs\nthe hooks its own config declares, so until that merge happens there is no\npre-commit job for it to install.",
				lefthookConfig), true
		}
		return "", false
	default:
		return "nothing answers: there is no lefthook config, no .husky/ and no lefthook\nbinary. Choosing a hook manager is a decision this project has not made, and\nnot a default dharness gets to pick." + blockedPostinstallNote(p), true
	}
}

// blockedPostinstallNote warns a bun project about the step between
// installing lefthook and having a lefthook that runs.
//
// `bun add -d lefthook` succeeds and prints "Blocked 1 postinstall", because
// bun does not run lifecycle scripts by default — and lefthook's postinstall
// is what downloads the platform binary. So the command this delegation asks
// for leaves an unusable binary behind, with the reason two lines up in
// output that has already scrolled past.
//
// Not dharness's defect, and saying so is not dharness doing bun's job
// either: the note sits directly in the path of a step dharness chose to
// delegate, and dharness has already detected the package manager. Only bun
// gets it — the other three run the postinstall, and a sentence about a
// problem they do not have is noise in a block meant to be read.
func blockedPostinstallNote(p project.Project) string {
	if p.PackageManager != "bun" {
		return ""
	}
	return "\n\nOn bun, lifecycle scripts are blocked by default, so `bun add -d lefthook`\ninstalls the package without downloading its binary. `bun pm trust lefthook`\nruns the postinstall that does."
}

func (hookInstallStep) Apply(p project.Project, w *Writer, out io.Writer) (Facts, error) {
	if hookManager(p) == managerHusky {
		return Facts{}, appendHuskyGate(p, w)
	}

	path := p.LocalBinary("lefthook")
	command := tool.RemoteLatest(p.PackageManager, "lefthook", p.Root, "install")
	if path != "" {
		command = tool.Installed("lefthook", path, p.Root, "install")
	}
	return Facts{}, runner.Run(command, out, out)
}

// Verify is the whole of F1: this step's Satisfied already answers the exact
// question Apply cannot — will git run the gate — so the postcondition is
// Satisfied itself, asked once more after the subprocess claims success.
//
// That equivalence is not general. installStep's Satisfied deliberately
// answers a different question ("is there a JS project here at all") and is
// false right after a successful install, which is why run asks this through
// an interface a step opts into rather than re-checking Satisfied for
// everyone.
//
// The error names the file that would have proved it, because the fix is
// almost never in dharness: a lefthook.yml whose pre-commit job is commented
// out, or one carrying the project's own jobs and not the gate, produces
// exactly this — `lefthook install` exits 0 and writes no pre-commit hook.
func (s hookInstallStep) Verify(p project.Project) error {
	if s.Satisfied(p) {
		return nil
	}

	if hookManager(p) == managerHusky {
		return fmt.Errorf(
			"the hook manager reported success, but %s does not carry %q; nothing runs the gate on commit",
			huskyHook, gateCommand)
	}

	hooks, err := project.HooksDir(p.Root)
	if err != nil {
		return fmt.Errorf("the hook manager reported success, but git cannot name this repository's hooks directory: %w", err)
	}
	return fmt.Errorf(
		"the hook manager reported success, but no pre-commit hook was installed in %s; check that %s declares a pre-commit job — lefthook exits 0 and installs nothing when it has none",
		filepath.ToSlash(hooks), lefthookConfig)
}

// --------------------------------------------------------- agent skill

type agentSkillStep struct{}

func (agentSkillStep) ID() string { return "install react-doctor's agent skill" }

func (agentSkillStep) Satisfied(p project.Project) bool {
	// The installer writes into whichever agents it detects, so the honest
	// check is whether any of the places it would write already carries it.
	for _, candidate := range skillLocations {
		if _, err := os.Stat(filepath.Join(p.Root, candidate)); err == nil {
			return true
		}
	}
	return false
}

func (agentSkillStep) Describe(p project.Project) string {
	return fmt.Sprintf("    %s %s install\n\nChoose the skill and decline the rest.", tool.RemoteExec(p.PackageManager), tool.LatestSpec(tool.ReactDoctor))
}

// Delegated always returns ok == true: no non-interactive install exists that
// installs only the skill, so this step is always the agent's to run.
func (agentSkillStep) Delegated(project.Project) (string, bool) {
	return "its only non-interactive form installs five things: skills for every agent it\ndetects, a package script, a git hook that competes with this gate, and a CI\nworkflow. There is no flag to ask for the skill alone.", true
}

// Apply is unreachable: Delegated always answers ok == true, so applySteps
// never calls it. Kept as a contract assertion — see TestAgentSkillApplyIsUnreachable.
func (agentSkillStep) Apply(project.Project, *Writer, io.Writer) (Facts, error) {
	return Facts{}, fmt.Errorf("%s is delegated and must not be applied", agentSkillStep{}.ID())
}

// -------------------------------------------------------- architecture

type architectureStep struct{}

func (architectureStep) ID() string { return "decide this project's architecture" }

// Satisfied follows the extendsWired precedent: a substring check on the
// literal text, not a JSONC parse. The product is stdlib-only, and "does the
// file declare a boundaries block" does not need a parser to answer.
func (architectureStep) Satisfied(p project.Project) bool {
	return len(declaredKeys(filepath.Join(p.Root, project.Dir, ownedFallow), []string{"boundaries"})) > 0
}

func (architectureStep) Describe(p project.Project) string {
	return ArchitecturePrompt(p)
}

// Delegated always returns ok == true: this is Intención, and no detection
// tells dharness what a project's architecture is meant to be.
func (architectureStep) Delegated(project.Project) (string, bool) {
	return "architecture boundaries say what the code is meant to be, and no tool can\nread intent off a tree. Do the analysis and write the result — nothing else\nneeds to change.", true
}

// Apply is unreachable: Delegated always answers ok == true, so applySteps
// never calls it. Kept as a contract assertion, matching agentSkillStep.
func (architectureStep) Apply(project.Project, *Writer, io.Writer) (Facts, error) {
	return Facts{}, fmt.Errorf("%s is delegated and must not be applied", architectureStep{}.ID())
}

func dedupe(values []string) []string {
	seen := map[string]bool{}
	unique := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			unique = append(unique, value)
		}
	}
	return unique
}
