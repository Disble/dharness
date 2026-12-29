package cli

import (
	"bytes"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Disble/dharness/internal/project"
	"github.com/Disble/dharness/internal/runner"
	"github.com/Disble/dharness/internal/tool"
)

const (
	eslintStageHeader = "\n── eslint ──\n"
	eslintOnlyGate    = checkRemoteNote + eslintStageHeader + checkStages
	eslintSkippedGate = checkRemoteNote + checkStages
	eslintConfigNote  = "\neslint exited with a configuration error, not lint findings:\n" +
		"it could not load a workspace's config, so none of the staged files in that\nworkspace were linted. " +
		"The fix is in the config the report above names, not in\nthe staged change.\n"
	eslintSkippedNote = "\neslint failed, so react-doctor and fallow audit and fallow duplication did not run. There may be more to fix behind it.\n"
)

func workspaceDir(root, workspace string) string {
	if workspace == "" {
		return root
	}
	return filepath.Join(root, filepath.FromSlash(workspace))
}

func workspaceEslintBin(root, workspace string) string {
	return filepath.Join(workspaceDir(root, workspace), "node_modules", ".bin", binaryName(tool.ESLint))
}

func installWorkspaceEslint(t *testing.T, root, workspace string) {
	t.Helper()
	installLocalEslint(t, workspaceDir(root, workspace))
}

func writeWorkspaceEslintConfig(t *testing.T, root, workspace string) {
	t.Helper()
	writeFile(t, filepath.Join(workspaceDir(root, workspace), "eslint.config.js"), "export default [];\n")
}

func bunControlsMonorepo(t *testing.T, from string, staged []string) (*record, string) {
	t.Helper()
	return monorepo(t, from, staged, map[string]string{bunControlsFile: bunControlsDisabled})
}

func eslintHelpPointer(bin string) string {
	return "\ndharness wraps the gate, not eslint itself. For anything beyond pass or fail —\n" +
		"why a finding fired, what it means, which rules exist — ask the tool:\n\n    " + bin + " --help\n"
}

func assertEslintCommands(t *testing.T, commands []runner.Command, want []runner.Command) {
	t.Helper()
	var got []runner.Command
	for _, cmd := range commands {
		if cmd.Label == tool.ESLint {
			got = append(got, cmd)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("ran %d eslint commands, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Name != want[i].Name || got[i].Dir != want[i].Dir || !slices.Equal(got[i].Args, want[i].Args) {
			t.Errorf("eslint command %d = Name %q Dir %q Args %q, want Name %q Dir %q Args %q",
				i, got[i].Name, got[i].Dir, got[i].Args, want[i].Name, want[i].Dir, want[i].Args)
		}
	}
}

func TestCheckRunsEslintInEachStagedFilesWorkspace(t *testing.T) {
	for _, from := range []string{"plugins/word-legacy", "packages/hub-client"} {
		t.Run("two workspaces run from "+from, func(t *testing.T) {
			captured, root := bunControlsMonorepo(t, from, []string{legacyFile, hubFile})
			for _, workspace := range []string{"plugins/word-legacy", "packages/hub-client"} {
				installWorkspaceEslint(t, root, workspace)
				writeWorkspaceEslintConfig(t, root, workspace)
			}

			var out bytes.Buffer
			assertBunResult(t, RunCheck(nil, &out), 0, "", out.String(), eslintOnlyGate)
			assertEslintCommands(t, captured.commands, []runner.Command{
				{Name: workspaceEslintBin(root, "plugins/word-legacy"), Dir: workspaceDir(root, "plugins/word-legacy"), Args: []string{"--no-warn-ignored", "src/a.ts"}},
				{Name: workspaceEslintBin(root, "packages/hub-client"), Dir: workspaceDir(root, "packages/hub-client"), Args: []string{"--no-warn-ignored", "src/b.ts"}},
			})
		})
	}

	t.Run("nearest install wins and a config above it counts", func(t *testing.T) {
		captured, root := bunControlsMonorepo(t, "", []string{legacyFile})
		installWorkspaceEslint(t, root, "plugins/word-legacy")
		writeWorkspaceEslintConfig(t, root, "plugins/word-legacy")
		installWorkspaceEslint(t, root, "plugins/word-legacy/src")

		var out bytes.Buffer
		assertBunResult(t, RunCheck(nil, &out), 0, "", out.String(), eslintOnlyGate)
		assertEslintCommands(t, captured.commands, []runner.Command{{
			Name: workspaceEslintBin(root, "plugins/word-legacy/src"),
			Dir:  workspaceDir(root, "plugins/word-legacy/src"),
			Args: []string{"--no-warn-ignored", "a.ts"},
		}})
	})

	t.Run("an install in the files workspace is used when run from the root", func(t *testing.T) {
		captured, root := bunControlsMonorepo(t, "", []string{legacyFile})
		installWorkspaceEslint(t, root, "plugins/word-legacy")
		writeWorkspaceEslintConfig(t, root, "plugins/word-legacy")

		var out bytes.Buffer
		assertBunResult(t, RunCheck(nil, &out), 0, "", out.String(), eslintOnlyGate)
		assertEslintCommands(t, captured.commands, []runner.Command{{
			Name: workspaceEslintBin(root, "plugins/word-legacy"),
			Dir:  workspaceDir(root, "plugins/word-legacy"),
			Args: []string{"--no-warn-ignored", "src/a.ts"},
		}})
	})
}

func TestCheckRootEslintWinsOverWorkspaceInstalls(t *testing.T) {
	captured, root := bunControlsMonorepo(t, "plugins/word-legacy", []string{legacyFile, hubFile})
	installLocalEslint(t, root)
	installWorkspaceEslint(t, root, "plugins/word-legacy")

	var out bytes.Buffer
	assertBunResult(t, RunCheck(nil, &out), 0, "", out.String(), eslintOnlyGate)
	assertEslintCommands(t, captured.commands, []runner.Command{{
		Name: workspaceEslintBin(root, ""),
		Dir:  root,
		Args: []string{"--no-warn-ignored", legacyFile, hubFile},
	}})
}

func TestCheckSkipsEslintWorkspacesWithoutAConfig(t *testing.T) {
	t.Run("an install with no config is skipped and named", func(t *testing.T) {
		const configPackageFile = "packages/eslint-config/src/index.ts"
		captured, root := bunControlsMonorepo(t, "", []string{configPackageFile, legacyFile})
		installWorkspaceEslint(t, root, "plugins/word-legacy")
		writeWorkspaceEslintConfig(t, root, "plugins/word-legacy")
		installWorkspaceEslint(t, root, "packages/eslint-config")

		var out bytes.Buffer
		want := eslintOnlyGate +
			"\neslint did not run on 1 staged file(s), which no workspace covers with both an ESLint install and a flat config:\n" +
			"    " + configPackageFile + "\n"
		assertBunResult(t, RunCheck(nil, &out), 0, "", out.String(), want)
		assertEslintCommands(t, captured.commands, []runner.Command{{
			Name: workspaceEslintBin(root, "plugins/word-legacy"),
			Dir:  workspaceDir(root, "plugins/word-legacy"),
			Args: []string{"--no-warn-ignored", "src/a.ts"},
		}})
	})

	t.Run("a legacy config is skipped, since ESLint refuses the gate's flag there", func(t *testing.T) {
		captured, root := bunControlsMonorepo(t, "", []string{legacyFile})
		installWorkspaceEslint(t, root, "plugins/word-legacy")
		writeFile(t, filepath.Join(workspaceDir(root, "plugins/word-legacy"), ".eslintrc.json"), "{}")

		var out bytes.Buffer
		want := eslintSkippedGate +
			"\neslint did not run on 1 staged file(s), which no workspace covers with both an ESLint install and a flat config:\n" +
			"    " + legacyFile + "\n"
		assertBunResult(t, RunCheck(nil, &out), 0, "", out.String(), want)
		assertEslintCommands(t, captured.commands, nil)
	})

	t.Run("an install whose config is at the repository root runs", func(t *testing.T) {
		captured, root := bunControlsMonorepo(t, "", []string{legacyFile})
		installWorkspaceEslint(t, root, "plugins/word-legacy")
		writeWorkspaceEslintConfig(t, root, "")

		var out bytes.Buffer
		assertBunResult(t, RunCheck(nil, &out), 0, "", out.String(), eslintOnlyGate)
		assertEslintCommands(t, captured.commands, []runner.Command{{
			Name: workspaceEslintBin(root, "plugins/word-legacy"),
			Dir:  workspaceDir(root, "plugins/word-legacy"),
			Args: []string{"--no-warn-ignored", "src/a.ts"},
		}})
	})

	t.Run("no runnable workspace runs no eslint stage", func(t *testing.T) {
		const configPackageFile = "packages/eslint-config/src/index.ts"
		captured, root := bunControlsMonorepo(t, "", []string{configPackageFile})
		installWorkspaceEslint(t, root, "packages/eslint-config")

		var out bytes.Buffer
		want := eslintSkippedGate +
			"\neslint did not run on 1 staged file(s), which no workspace covers with both an ESLint install and a flat config:\n" +
			"    " + configPackageFile + "\n"
		assertBunResult(t, RunCheck(nil, &out), 0, "", out.String(), want)
		assertEslintCommands(t, captured.commands, nil)
	})
}

func TestCheckEslintWorkspaceNotices(t *testing.T) {
	t.Run("no target has an install prints the original notice", func(t *testing.T) {
		captured, _ := bunControlsMonorepo(t, "", []string{legacyFile, wordFile})

		var out bytes.Buffer
		assertBunResult(t, RunCheck(nil, &out), 0, "", out.String(), eslintSkippedGate+checkNoESLint)
		assertEslintCommands(t, captured.commands, nil)
	})

	t.Run("some targets covered names the rest in staged order", func(t *testing.T) {
		captured, root := bunControlsMonorepo(t, "", []string{legacyFile, wordFile, hubFile})
		installWorkspaceEslint(t, root, "plugins/word-legacy")
		writeWorkspaceEslintConfig(t, root, "plugins/word-legacy")

		var out bytes.Buffer
		want := eslintOnlyGate +
			"\neslint did not run on 2 staged file(s), which no workspace covers with both an ESLint install and a flat config:\n" +
			"    " + wordFile + "\n" +
			"    " + hubFile + "\n"
		assertBunResult(t, RunCheck(nil, &out), 0, "", out.String(), want)
		assertEslintCommands(t, captured.commands, []runner.Command{{
			Name: workspaceEslintBin(root, "plugins/word-legacy"),
			Dir:  workspaceDir(root, "plugins/word-legacy"),
			Args: []string{"--no-warn-ignored", "src/a.ts"},
		}})
	})
}

func TestCheckRunsEveryEslintWorkspaceBeforeReportingTheFirstFailure(t *testing.T) {
	captured, root := bunControlsMonorepo(t, "", []string{legacyFile, hubFile})
	for _, workspace := range []string{"plugins/word-legacy", "packages/hub-client"} {
		installWorkspaceEslint(t, root, workspace)
		writeWorkspaceEslintConfig(t, root, workspace)
	}
	legacyDir := workspaceDir(root, "plugins/word-legacy")
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, stderr io.Writer) error {
		if err := captured.run(cmd, stdout, stderr); err != nil {
			return err
		}
		if cmd.Label == tool.ESLint && cmd.Dir == legacyDir {
			return &runner.ExitError{Command: tool.ESLint, Code: 1}
		}
		return nil
	}))

	var out bytes.Buffer
	want := checkRemoteNote + eslintStageHeader + eslintSkippedNote +
		eslintHelpPointer(workspaceEslintBin(root, "plugins/word-legacy"))
	assertBunResult(t, RunCheck(nil, &out), 1, "eslint exited with code 1", out.String(), want)
	assertEslintCommands(t, captured.commands, []runner.Command{
		{Name: workspaceEslintBin(root, "plugins/word-legacy"), Dir: workspaceDir(root, "plugins/word-legacy"), Args: []string{"--no-warn-ignored", "src/a.ts"}},
		{Name: workspaceEslintBin(root, "packages/hub-client"), Dir: workspaceDir(root, "packages/hub-client"), Args: []string{"--no-warn-ignored", "src/b.ts"}},
	})
	if len(captured.commands) != 2 {
		t.Errorf("check ran %d commands, want only both eslint workspaces: %+v", len(captured.commands), captured.commands)
	}
}

func TestCheckEslintWorkspaceConfigErrorDropsTheSyncHint(t *testing.T) {
	captured, root := bunControlsMonorepo(t, "", []string{legacyFile})
	installWorkspaceEslint(t, root, "plugins/word-legacy")
	writeWorkspaceEslintConfig(t, root, "plugins/word-legacy")
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, stderr io.Writer) error {
		if err := captured.run(cmd, stdout, stderr); err != nil {
			return err
		}
		if cmd.Label == tool.ESLint {
			return &runner.ExitError{Command: tool.ESLint, Code: 2}
		}
		return nil
	}))

	var out bytes.Buffer
	want := checkRemoteNote + eslintStageHeader + eslintConfigNote + eslintSkippedNote +
		eslintHelpPointer(workspaceEslintBin(root, "plugins/word-legacy"))
	assertBunResult(t, RunCheck(nil, &out), 2, "eslint exited with code 2", out.String(), want)
	if strings.Contains(out.String(), "dharness sync") || strings.Contains(out.String(), "checks the same thing") {
		t.Errorf("workspace config note still points at sync, which only checks p.Source:\n%s", out.String())
	}

	rootStage := localStage(project.Project{Root: root, Source: root}, tool.ESLint, workspaceEslintBin(root, ""))
	rootNote := eslintConfigErrorNote(rootStage, &runner.ExitError{Command: tool.ESLint, Code: 2})
	if !strings.Contains(rootNote, "dharness sync") || !strings.Contains(rootNote, "checks the same thing") {
		t.Errorf("root config note = %q, want the sync hint unchanged", rootNote)
	}
}
