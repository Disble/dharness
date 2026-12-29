package cli

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Disble/dharness/internal/project"
	"github.com/Disble/dharness/internal/runner"
)

const (
	legacyFile   = "plugins/word-legacy/src/a.ts"
	hubFile      = "packages/hub-client/src/b.ts"
	wordFile     = "plugins/word/src/c.ts"
	legacyConfig = "plugins/word-legacy/bun-controls.json"
	wordConfig   = "plugins/word/bun-controls.json"
	noCheck      = `{"check":false}`
)

// monorepo is one lockfile at the repository root and workspaces below it, with
// dharness run from the workspace named by from.
func monorepo(t *testing.T, from string, staged []string, configs map[string]string) (*record, string) {
	t.Helper()
	list := strings.Join(staged, "\n") + "\n"
	captured, root := stub(t, list)
	t.Cleanup(project.SetGitOutputForTest(func(dir string, args ...string) ([]byte, error) {
		if args[0] == "ls-files" {
			if slices.ContainsFunc(args, func(arg string) bool { return strings.Contains(arg, bunControlsFile) }) {
				var names []string
				for name := range configs {
					names = append(names, name)
				}
				return []byte(strings.Join(names, "\x00") + "\x00"), nil
			}
			return []byte("bun.lock\x00"), nil
		}
		return gitStub(root, list)(dir, args...)
	}))
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, stderr io.Writer) error {
		if slices.Equal(cmd.Args, []string{"--version"}) {
			fmt.Fprint(stdout, "1.5.0\n")
			return nil
		}
		return captured.run(cmd, stdout, stderr)
	}))
	writeFile(t, filepath.Join(root, "bun.lock"), "")
	writeFile(t, filepath.Join(root, "package.json"), `{"workspaces":["plugins/*","packages/*"]}`)
	for _, workspace := range []string{"plugins/word", "plugins/word-legacy", "plugins/word-legacy/src", "packages/hub-client"} {
		writeFile(t, filepath.Join(root, filepath.FromSlash(workspace), "package.json"), "{}")
	}
	for name, config := range configs {
		writeFile(t, filepath.Join(root, filepath.FromSlash(name)), config)
	}
	workingDirectory = func() (string, error) { return filepath.Join(root, filepath.FromSlash(from)), nil }
	return captured, root
}

func TestCheckResolvesBunControlsPerWorkspace(t *testing.T) {
	const (
		lint = "\n── bun lint ──\n"
		kind = "\n── bun check ──\n"
	)
	for _, tc := range []struct {
		name, from          string
		staged              []string
		configs             map[string]string
		lint, check         []string
		stages, test, notes string
	}{
		{
			name: "an opt-out covers its whole run, files outside it included", from: "plugins/word-legacy",
			staged: []string{hubFile, legacyFile, wordFile}, configs: map[string]string{legacyConfig: noCheck},
			lint: []string{hubFile, legacyFile, wordFile}, stages: lint, test: checkBunStage,
			notes: "\nbun check did not run on 3 staged file(s): plugins/word-legacy/bun-controls.json sets \"check\" to false.\n" +
				"Nothing in this gate type checked them. These are outside plugins/word-legacy:\n    packages/hub-client/src/b.ts\n    plugins/word/src/c.ts\n",
		},
		{
			name: "another workspace keeps its control and leaves the opted-out files alone", from: "plugins/word",
			staged: []string{legacyFile, wordFile}, configs: map[string]string{legacyConfig: noCheck},
			lint: []string{legacyFile, wordFile}, check: []string{wordFile}, stages: lint + kind, test: checkBunStage,
			notes: "\nbun check did not run on 1 staged file(s): plugins/word-legacy/bun-controls.json sets \"check\" to false.\nNothing in this gate type checked them.\n",
		},
		{
			name:   "a run from the repository root honours each workspace",
			staged: []string{legacyFile, wordFile}, configs: map[string]string{legacyConfig: `{"check":false,"lint":false}`},
			lint: []string{wordFile}, check: []string{wordFile}, stages: lint + kind, test: checkBunStage,
			notes: "\nbun lint did not run on 1 staged file(s): plugins/word-legacy/bun-controls.json sets \"lint\" to false.\n" +
				"\nbun check did not run on 1 staged file(s): plugins/word-legacy/bun-controls.json sets \"check\" to false.\nNothing in this gate type checked them.\n",
		},
		{
			name: "a workspace overrides one selector and inherits the rest from the root", from: "plugins/word",
			staged: []string{wordFile}, configs: map[string]string{bunControlsFile: bunControlsDisabled, wordConfig: `{"check":true}`},
			check: []string{wordFile}, stages: kind,
		},
		{
			name:   "a root opt-out does not cancel a workspace opt-in below it",
			staged: []string{hubFile, wordFile}, configs: map[string]string{bunControlsFile: bunControlsDisabled, wordConfig: `{"check":true}`},
			check: []string{wordFile}, stages: kind,
		},
		{
			name: "a root opt-out does not cancel another workspace's opt-in", from: "packages/hub-client",
			staged: []string{hubFile, wordFile}, configs: map[string]string{bunControlsFile: bunControlsDisabled, wordConfig: `{"check":true}`},
			check: []string{wordFile}, stages: kind,
		},
		{
			name: "an opt-in nested in an opted-out workspace holds from any directory in it", from: "plugins/word-legacy/src",
			staged: []string{"plugins/word-legacy/modern/d.ts"}, configs: map[string]string{legacyConfig: noCheck, "plugins/word-legacy/modern/bun-controls.json": `{"check":true}`},
			lint: []string{"plugins/word-legacy/modern/d.ts"}, check: []string{"plugins/word-legacy/modern/d.ts"}, stages: lint + kind, test: checkBunStage,
		},
		{
			name: "an opt-in does not extend to another workspace that opted out", from: "plugins/word",
			staged: []string{legacyFile, wordFile}, configs: map[string]string{legacyConfig: noCheck, wordConfig: `{"check":true}`},
			lint: []string{legacyFile, wordFile}, check: []string{wordFile}, stages: lint + kind, test: checkBunStage,
			notes: "\nbun check did not run on 1 staged file(s): plugins/word-legacy/bun-controls.json sets \"check\" to false.\nNothing in this gate type checked them.\n",
		},
		{
			name: "a workspace decides whether its own run tests", from: "plugins/word",
			staged: []string{wordFile}, configs: map[string]string{wordConfig: `{"test":false}`},
			lint: []string{wordFile}, check: []string{wordFile}, stages: lint + kind,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured, root := monorepo(t, tc.from, tc.staged, tc.configs)

			var out bytes.Buffer
			assertBunResult(t, RunCheck(nil, &out), 0, "", out.String(),
				checkRemoteNote+tc.stages+checkStages+tc.test+checkNoESLint+tc.notes)
			for control, want := range map[string][]string{"lint": tc.lint, "check": tc.check} {
				var got []string
				for _, cmd := range captured.commands {
					if cmd.Label == "bun "+control && !slices.Contains(cmd.Args, "--listFilesOnly") {
						got = append(got, cmd.Args[slices.Index(cmd.Args, "--")+1:]...)
						if cmd.Dir != root {
							t.Errorf("bun %s ran in %s, want %s", control, cmd.Dir, root)
						}
					}
				}
				if !slices.Equal(got, want) {
					t.Errorf("bun %s targets = %q, want %q", control, got, want)
				}
			}
		})
	}
}

func TestInvalidWorkspaceBunControlsNameTheirFile(t *testing.T) {
	shape := strings.ReplaceAll(bunShapeError, bunControlsFile, legacyConfig)
	conflict := `Bun tests in plugins/word-legacy/bun-controls.json cannot be combined with managed Vitest coverage (coverage-tiers.json); set "test" to false or remove plugins/word-legacy/bun-controls.json`
	for _, command := range []struct {
		name string
		run  func([]string, io.Writer) error
	}{{"check", RunCheck}, {"sync", RunSync}} {
		for _, tc := range []struct{ name, from, config, coverage, want string }{
			{name: "from its workspace", from: "plugins/word-legacy", config: `{"check":"false"}`, want: shape},
			{name: "from the root", config: `{"chekc":false}`, want: shape},
			{name: "managed coverage conflict", from: "plugins/word-legacy", config: bunOptIn, coverage: "coverage-tiers.json", want: conflict},
		} {
			t.Run(command.name+" "+tc.name, func(t *testing.T) {
				captured, root := monorepo(t, tc.from, []string{legacyFile}, map[string]string{legacyConfig: tc.config})
				if tc.coverage != "" {
					writeFile(t, filepath.Join(root, tc.coverage), "{}")
				}
				var out bytes.Buffer
				assertBunResult(t, command.run(nil, &out), 1, tc.want, out.String(), "")
				if len(captured.commands) != 0 {
					t.Errorf("%s ran tools before rejecting configuration: %v", command.name, captured.commands)
				}
			})
		}
	}
}
