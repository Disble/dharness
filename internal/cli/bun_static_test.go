package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Disble/dharness/internal/project"
	"github.com/Disble/dharness/internal/runner"
)

const (
	declaresVitest     = `,"devDependencies":{"vitest":"^4.0.0"}`
	noticeVitest       = "\nbun test did not run: a package.json in this project declares Vitest.\nIn bun-controls.json, set \"test\" to true to run it or to false to hide this notice.\n"
	noticeManagedTiers = "\nbun test did not run: coverage-tiers.json manages Vitest coverage here.\nSet \"test\" to false in bun-controls.json to hide this notice.\n"
)

func TestCheckBunStaticControls(t *testing.T) {
	for _, tc := range []struct {
		name, config, version, fail, packages, notice string
		controls                                      []string
		split, vitest, noESLint, nativeTest           bool
	}{
		{name: "lint without ESLint uses only usable staged paths", config: `{"test":false,"lint":true,"check":false}`, version: "1.5.0\r\n", controls: []string{"lint"}, noESLint: true},
		{name: "check alone alongside Vitest", config: `{"lint":false,"check":true}`, version: "1.11.0\n", controls: []string{"check"}, vitest: true, notice: noticeManagedTiers},
		{name: "all controls explicitly enabled in a split project", config: `{"test":true,"lint":true,"check":true}`, version: "2.0.0\n", controls: []string{"lint", "check"}, split: true, nativeTest: true},
		{name: "no manifest in a split project", version: "1.5.0\n", controls: []string{"lint", "check"}, split: true, nativeTest: true},
		{name: "empty object inherits all defaults", config: "{}", version: "1.5.0\n", controls: []string{"lint", "check"}, nativeTest: true},
		{name: "false disables only lint", config: `{"lint":false}`, version: "1.5.0\n", controls: []string{"check"}, nativeTest: true},
		{name: "false disables only check", config: `{"check":false}`, version: "1.5.0\n", controls: []string{"lint"}, nativeTest: true},
		{name: "false disables only test", config: `{"test":false}`, version: "1.5.0\n", controls: []string{"lint", "check"}},
		{name: "managed Vitest with no manifest suppresses only Bun test", vitest: true, notice: noticeManagedTiers, version: "1.5.0\n", controls: []string{"lint", "check"}},
		{name: "false for test alongside managed Vitest keeps static defaults", config: `{"test":false}`, vitest: true, version: "1.5.0\n", controls: []string{"lint", "check"}},
		{name: "empty object alongside managed and declared Vitest suppresses only Bun test", config: "{}", vitest: true, packages: declaresVitest, notice: noticeManagedTiers, version: "1.5.0\n", controls: []string{"lint", "check"}},
		{name: "declared Vitest with no manifest suppresses only Bun test", packages: declaresVitest, notice: noticeVitest, version: "1.5.0\n", controls: []string{"lint", "check"}, split: true},
		{name: "false for test in a project that declares Vitest hides the notice", packages: declaresVitest, config: `{"test":false}`, version: "1.5.0\n", controls: []string{"lint", "check"}},
		{name: "declared Vitest keeps the test default off beside another selector", packages: declaresVitest, notice: noticeVitest, config: `{"lint":false}`, version: "1.5.0\n", controls: []string{"check"}},
		{name: "explicit test runs Bun in a project that declares Vitest", packages: declaresVitest, config: `{"test":true}`, version: "1.5.0\n", controls: []string{"lint", "check"}, nativeTest: true},
		{name: "lint diagnostics stop the gate", config: bunStaticOptIn, version: "1.5.0\n", controls: []string{"lint", "check"}, fail: "lint"},
		{name: "type diagnostics stop the gate", config: bunStaticOptIn, version: "1.5.0\n", controls: []string{"lint", "check"}, fail: "check"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			staged := ".dharness/nested/generated.mjs\nsrc/a file.ts\n"
			targets := []string{"src/a file.ts"}
			if tc.split {
				staged = ".dharness/generated.mjs\nserver.ts\nfrontend/src/a file.ts\nfrontend/.dharness/project-owned.ts\n"
				targets = append(targets, ".dharness/project-owned.ts")
			}
			captured, root := stub(t, staged)
			source := root
			if tc.split {
				source = filepath.Join(root, "frontend")
				t.Cleanup(project.SetGitOutputForTest(func(dir string, args ...string) ([]byte, error) {
					if args[0] == "ls-files" {
						return []byte("frontend/bun.lock\x00"), nil
					}
					return gitStub(root, staged)(dir, args...)
				}))
			}
			writeFile(t, filepath.Join(source, "bun.lock"), "")
			writeFile(t, filepath.Join(source, "package.json"), `{"packageManager":"bun","scripts":{"lint":"must not run","check":"must not run"}`+tc.packages+`}`)
			writeFile(t, filepath.Join(source, "unstaged.ts"), "const unstaged = 1")
			if tc.config != "" {
				writeFile(t, filepath.Join(root, bunControlsFile), tc.config)
			}
			if tc.vitest {
				writeFile(t, filepath.Join(root, "coverage-tiers.json"), "{}")
			}
			if !tc.noESLint {
				installLocalEslint(t, source)
			}
			t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, stderr io.Writer) error {
				_ = captured.run(cmd, stdout, stderr)
				if slices.Equal(cmd.Args, []string{"--version"}) {
					fmt.Fprint(stdout, tc.version)
					fmt.Fprint(stderr, "private version diagnostic\n")
				} else if tc.fail != "" && cmd.Label == "bun "+tc.fail {
					fmt.Fprint(stdout, "original stdout\n")
					fmt.Fprint(stderr, "original stderr\n")
					return &runner.ExitError{Command: cmd.Label, Code: 19}
				}
				return nil
			}))

			var out bytes.Buffer
			err := RunCheck(nil, &out)
			wantOut := checkRemoteNote
			var wantArgs [][]string
			if !tc.noESLint {
				wantOut += "\n── eslint ──\n"
				wantArgs = append(wantArgs, append([]string{"--no-warn-ignored"}, targets...))
			}
			wantArgs = append(wantArgs, []string{"--version"})
			wantBunHelp := "\ndharness wraps the gate, not bun itself. For anything beyond pass or fail —\nwhy a finding fired, what it means, which rules exist — ask the tool:\n\n    bun --no-install %s --no-script --help\n"
			for _, control := range tc.controls {
				wantOut += "\n── bun " + control + " ──\n"
				args := []string{"--no-install", control, "--no-script"}
				if control == "check" {
					args = append(args, "--no-follow-imports")
					wantArgs = append(wantArgs, append(append(slices.Clone(args), "--listFilesOnly", "--"), targets...))
				}
				wantArgs = append(wantArgs, append(append(args, "--"), targets...))
				if control == tc.fail {
					break
				}
			}
			if tc.fail != "" {
				skipped := "react-doctor and fallow audit and fallow duplication"
				if tc.fail == "lint" {
					skipped = "bun check and " + skipped
				}
				wantOut += "original stdout\noriginal stderr\n\nbun " + tc.fail + " failed, so " + skipped + " did not run. There may be more to fix behind it.\n"
				assertBunResult(t, err, 19, "bun "+tc.fail+" exited with code 19", out.String(), wantOut+fmt.Sprintf(wantBunHelp, tc.fail))
			} else {
				wantOut += checkStages
				if tc.nativeTest {
					wantOut += checkBunStage
				}
				if tc.noESLint {
					wantOut += checkNoESLint
				}
				wantOut += tc.notice
				assertBunResult(t, err, 0, "", out.String(), wantOut)
			}
			if len(captured.commands) < len(wantArgs) {
				t.Fatalf("commands = %v, missing local invocations %v", captured.commands, wantArgs)
			}
			for i, args := range wantArgs {
				cmd := captured.commands[i]
				name := "bun"
				if i == 0 && !tc.noESLint {
					name = filepath.Join(source, "node_modules", ".bin", binaryName("eslint"))
				}
				if cmd.Name != name || cmd.Dir != source || !slices.Equal(cmd.Args, args) {
					t.Errorf("command %d = %+v, want %s %q in %s", i, cmd, name, args, source)
				}
			}
			rest := captured.commands[len(wantArgs):]
			if tc.fail == "" {
				assertBunCheckCommands(t, rest, source, "bunx", tc.nativeTest)
			} else if len(rest) != 0 {
				t.Errorf("commands after the first failure: %v", rest)
			}
		})
	}
}

func TestCheckBunStaticRefusesUnusableRuntime(t *testing.T) {
	const hint = `native Bun lint and type checks require a stable Bun 1.5.0 or newer on PATH; install or upgrade Bun, or set "lint" and "check" to false in bun-controls.json`
	for _, tc := range []struct {
		name, config, version, cause string
		probeError                   error
	}{
		{name: "Bun missing", config: bunStaticOptIn, cause: " (could not run bun: missing executable)", probeError: &runner.StartError{Command: "bun", Cause: errors.New("missing executable")}},
		{name: "Bun falls back to scripts", config: bunStaticOptIn, version: "1.4.2\n", cause: ` (found "1.4.2")`},
		{name: "default controls refuse old Bun", version: "1.4.2\n", cause: ` (found "1.4.2")`},
		{name: "check alone refuses old Bun", config: `{"test":false,"lint":false,"check":true}`, version: "1.4.2\n", cause: ` (found "1.4.2")`},
		{name: "older major release", config: bunStaticOptIn, version: "0.99.5\n", cause: ` (found "0.99.5")`},
		{name: "incomplete version", config: bunStaticOptIn, version: "1.5\n", cause: ` (found "1.5")`},
		{name: "prerelease", config: bunStaticOptIn, version: "1.5.0-canary\n", cause: ` (found "1.5.0-canary")`},
		{name: "unrecognized version", config: bunStaticOptIn, version: "1.5.0 unexpected output\n", cause: ` (found "1.5.0 unexpected output")`},
		{name: "version command fails", config: bunStaticOptIn, version: "1.5.0\n", cause: " (bun exited with code 7)", probeError: &runner.ExitError{Command: "bun", Code: 7}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured, root := stub(t, "a.ts\n")
			writeFile(t, filepath.Join(root, "package.json"), `{"packageManager":"bun","scripts":{"lint":"must not run","check":"must not run"}}`)
			if tc.config != "" {
				writeFile(t, filepath.Join(root, bunControlsFile), tc.config)
			}
			t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, stderr io.Writer) error {
				_ = captured.run(cmd, stdout, stderr)
				if slices.Equal(cmd.Args, []string{"--version"}) {
					fmt.Fprint(stdout, tc.version)
					fmt.Fprint(stderr, "private version diagnostic\n")
					return tc.probeError
				}
				return nil
			}))

			var out bytes.Buffer
			assertBunResult(t, RunCheck(nil, &out), 1, hint+tc.cause, out.String(), checkRemoteNote+checkNoESLint)
			commands := captured.commands
			if len(commands) != 1 || commands[0].Name != "bun" || commands[0].Dir != root || !slices.Equal(commands[0].Args, []string{"--version"}) {
				t.Errorf("only a version probe may be dispatched: %v", commands)
			}
		})
	}
}
