package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Disble/dharness/internal/project"
	"github.com/Disble/dharness/internal/runner"
)

const (
	bunControlsFile       = "bun-controls.json"
	bunOptIn              = "{\n  \"test\": true\n}\n"
	bunShapeError         = `Invalid Bun controls in bun-controls.json: expected a JSON object with only optional booleans "test", "lint", and "check"; fix or remove bun-controls.json`
	bunStaticOptIn        = `{"test":false,"lint":true,"check":true}`
	bunTestOnly           = `{"test":true,"lint":false,"check":false}`
	bunControlsDisabled   = `{"test":false,"lint":false,"check":false}`
	bunStaticProjectError = `Bun lint and type checks in bun-controls.json require a detected Bun project; track its Bun lockfile and use Bun, or set "lint" and "check" to false`
	bunConflictError      = `Bun tests in bun-controls.json cannot be combined with managed Vitest coverage (coverage-tiers.json); set "test" to false or remove bun-controls.json`
	checkRemoteNote       = "\nreact-doctor and fallow run at @latest, resolved from the registry once per stage — 3 times here.\nMost of the wait is that round trip rather than analysis; the gate is never\npinned, so it always runs the release the tools published.\n"
	checkStages           = "\n── react-doctor ──\n\n── fallow audit ──\n\n── fallow duplication ──\n"
	checkBunStage         = "\n── bun test ──\n"
	checkNoESLint         = "\neslint did not run: no local install was found under node_modules/.bin.\nInstall it as a project dependency to add it to the gate.\n"
	checkBunHelp          = "\ndharness wraps the gate, not bun itself. For anything beyond pass or fail —\nwhy a finding fired, what it means, which rules exist — ask the tool:\n\n    bun test --help\n"
)

func TestSyncBunControlsRejectsBeforeSetup(t *testing.T) {
	for _, tc := range []struct {
		name, config, lock, coverage, want string
	}{
		{name: "invalid JSON", config: `{"test":`, want: bunShapeError},
		{name: "non-object", config: `null`, want: bunShapeError},
		{name: "non-boolean", config: `{"test":"true"}`, want: bunShapeError},
		{name: "null is not a boolean", config: `{"test":null}`, want: bunShapeError},
		{name: "non-boolean lint", config: `{"lint":"true"}`, want: bunShapeError},
		{name: "null check beside valid opt-in", config: `{"lint":true,"check":null}`, want: bunShapeError},
		{name: "unknown option", config: `{"compile":true}`, want: bunShapeError},
		{name: "unknown option beside valid opt-in", config: `{"test":true,"lint":true,"checks":false}`, want: bunShapeError},
		{name: "manifest path is a directory"},
		{name: "enabled without Bun", config: bunOptIn, lock: "package-lock.json", want: `Bun tests in bun-controls.json require a detected Bun project; track its Bun lockfile and use Bun, or set "test" to false`},
		{name: "lint without Bun", config: `{"lint":true}`, lock: "package-lock.json", want: bunStaticProjectError},
		{name: "check without Bun", config: `{"check":true}`, lock: "package-lock.json", want: bunStaticProjectError},
		{name: "managed Vitest declaration", config: bunOptIn, coverage: "coverage-tiers.json", want: bunConflictError},
		{name: "managed Vitest footprint", config: bunOptIn, coverage: ".dharness/vitest.coverage.mjs", want: bunConflictError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			lock := tc.lock
			if lock == "" {
				lock = "bun.lock"
			}
			gitProject(t, root, lock)
			files := map[string]string{"package.json": `{"name":"app"}`, lock: "", bunControlsFile: tc.config}
			directories := map[string]bool{".": true}
			if tc.coverage != "" {
				files[tc.coverage] = "{}"
				directories[filepath.Dir(tc.coverage)] = true
			}
			want := tc.want
			if want == "" {
				delete(files, bunControlsFile)
				directories[bunControlsFile] = true
				path := filepath.Join(root, bunControlsFile)
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
				_, err := os.ReadFile(path)
				want = fmt.Sprintf("cannot read Bun controls in %s: %v; make the file readable or remove it", bunControlsFile, err)
			}
			for name, content := range files {
				writeFile(t, filepath.Join(root, name), content)
			}
			previous := workingDirectory
			workingDirectory = func() (string, error) { return root, nil }
			t.Cleanup(func() { workingDirectory = previous })
			commands := stubRunner(t)

			var out bytes.Buffer
			assertBunResult(t, RunSync(nil, &out), 1, want, out.String(), "")
			if len(*commands) != 0 {
				t.Errorf("sync ran commands before rejecting configuration: %v", *commands)
			}
			if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				name, err := filepath.Rel(root, path)
				if err != nil {
					return err
				}
				if entry.IsDir() {
					if !directories[name] {
						t.Errorf("sync created directory %s", name)
					}
					delete(directories, name)
					return nil
				}
				actual, err := os.ReadFile(path)
				expected, ok := files[filepath.ToSlash(name)]
				if err != nil || !ok || string(actual) != expected {
					t.Errorf("sync changed or created %s (read error: %v)", name, err)
				}
				delete(files, filepath.ToSlash(name))
				return nil
			}); err != nil || len(files)+len(directories) != 0 {
				t.Errorf("checking for sync side effects: missing files %v, directories %v, error %v", files, directories, err)
			}
		})
	}
}

func TestSyncBunControlsLeavesManifestAndHookJobsAlone(t *testing.T) {
	for _, config := range []string{"", bunOptIn, bunStaticOptIn} {
		t.Run(fmt.Sprintf("declaration=%q", config), func(t *testing.T) {
			commands := stubRunner(t)
			var manifest, hook string
			syncOutput(t, func(root string) {
				satisfied(t, root)
				manifest = filepath.Join(root, bunControlsFile)
				hook = filepath.Join(root, ".dharness", "lefthook.yml")
				if config != "" {
					writeFile(t, manifest, config)
				}
			})
			got, err := os.ReadFile(manifest)
			if config == "" && !errors.Is(err, os.ErrNotExist) || config != "" && (err != nil || string(got) != config) {
				t.Errorf("sync changed the project declaration: %q, %v", got, err)
			}
			for _, cmd := range *commands {
				if cmd.Name == "bun" && slices.ContainsFunc(cmd.Args, func(arg string) bool {
					return arg == "--version" || arg == "test" || arg == "lint" || arg == "check"
				}) {
					t.Errorf("sync dispatched a Bun control or probed the runtime: %v", cmd)
				}
			}
			raw, err := os.ReadFile(hook)
			if err != nil || strings.Count(string(raw), "dharness check") != 1 || strings.Contains(string(raw), "bun ") {
				t.Errorf("expected one existing dharness check job and no Bun job: %s (%v)", raw, err)
			}
		})
	}
}

func TestCheckBunControlsNativeStage(t *testing.T) {
	for _, tc := range []struct {
		name, output, failure, result string
		code                          int
		err                           error
	}{
		{name: "success", output: "Bun stdout\nBun stderr\n"},
		{name: "native failure", output: "Bun stdout\nBun stderr\n", code: 19, err: &runner.ExitError{Command: "bun test", Code: 19}, result: "bun test exited with code 19", failure: checkBunHelp},
		{name: "cannot start Bun", code: 1, err: &runner.StartError{Command: "bun test", Cause: errors.New("missing executable")}, result: `could not run bun test: missing executable; install Bun 1.5 or newer on PATH, or set "test" to false in bun-controls.json`, failure: checkBunHelp},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured, root := stub(t, "frontend/a.ts\n")
			source := filepath.Join(root, "frontend")
			writeFile(t, filepath.Join(source, "bun.lock"), "")
			writeFile(t, filepath.Join(root, bunControlsFile), bunTestOnly)
			t.Cleanup(project.SetGitOutputForTest(func(dir string, args ...string) ([]byte, error) {
				if args[0] == "ls-files" {
					return []byte("frontend/bun.lock\x00"), nil
				}
				return gitStub(root, "frontend/a.ts\n")(dir, args...)
			}))
			t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, stderr io.Writer) error {
				_ = captured.run(cmd, stdout, stderr)
				if cmd.Name == "bun" {
					if tc.output != "" {
						_, _ = io.WriteString(stdout, "Bun stdout\n")
						_, _ = io.WriteString(stderr, "Bun stderr\n")
					}
					return tc.err
				}
				return nil
			}))

			var out bytes.Buffer
			assertBunResult(t, RunCheck(nil, &out), tc.code, tc.result, out.String(), checkRemoteNote+checkStages+checkBunStage+tc.output+tc.failure+checkNoESLint)
			assertBunCheckCommands(t, captured.commands, source, "bunx", true)
		})
	}
}

func TestCheckBunControlsPreservesExistingGate(t *testing.T) {
	for _, tc := range []struct{ name, config, manager, staged string }{
		{name: "all disabled", manager: "bun", config: bunControlsDisabled, staged: "a.ts\n"},
		{name: "all disabled with Vitest", manager: "bun", config: bunControlsDisabled, staged: "a.ts\n"},
		{name: "omitted for npm", manager: "npm", staged: "a.ts\n"},
		{name: "disabled static controls for npm", manager: "npm", config: `{"lint":false,"check":false}`, staged: "a.ts\n"},
		{name: "enabled without staged source", manager: "bun", config: `{"test":true,"lint":true,"check":true}`},
		{name: "enabled with only owned source staged", manager: "bun", config: bunStaticOptIn, staged: ".dharness/nested/generated.mjs\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured, root := stub(t, tc.staged)
			writeFile(t, filepath.Join(root, "package.json"), fmt.Sprintf(`{"packageManager":%q}`, tc.manager))
			if tc.config != "" {
				writeFile(t, filepath.Join(root, bunControlsFile), tc.config)
			}
			if tc.name == "all disabled with Vitest" {
				writeFile(t, filepath.Join(root, "coverage-tiers.json"), "{}")
			}
			var out bytes.Buffer
			err := RunCheck(nil, &out)
			if tc.staged == "" {
				assertBunResult(t, err, 0, "", out.String(), "no staged source files, nothing to check\n")
				if len(captured.commands) != 0 {
					t.Errorf("check ran without staged sources: %v", captured.commands)
				}
				return
			}
			assertBunResult(t, err, 0, "", out.String(), checkRemoteNote+checkStages+checkNoESLint)
			executor := "bunx"
			if tc.manager == "npm" {
				executor = "npx"
			}
			assertBunCheckCommands(t, captured.commands, root, executor, false)
		})
	}
}

func TestCheckBunControlsStopsBeforeNativeStage(t *testing.T) {
	for _, tc := range []struct{ name, config, coverage, result string }{
		{name: "invalid declaration", config: `{"lint":true,"check":null}`, result: bunShapeError},
		{name: "coverage conflict", config: `{"test":true,"lint":true,"check":true}`, coverage: "coverage-tiers.json", result: bunConflictError},
		{name: "earlier stage failed", config: bunTestOnly},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured, root := stub(t, "a.ts\n")
			writeFile(t, filepath.Join(root, "bun.lock"), "")
			writeFile(t, filepath.Join(root, bunControlsFile), tc.config)
			if tc.coverage != "" {
				writeFile(t, filepath.Join(root, tc.coverage), "{}")
			}
			var out bytes.Buffer
			if tc.result != "" {
				assertBunResult(t, RunCheck(nil, &out), 1, tc.result, out.String(), "")
				if len(captured.commands) != 0 {
					t.Errorf("check ran tools before rejecting configuration: %v", captured.commands)
				}
				return
			}
			captured.fail["react-doctor"] = &runner.ExitError{Command: "react-doctor", Code: 17}
			want := checkRemoteNote + "\n── react-doctor ──\n\nreact-doctor failed, so fallow audit and fallow duplication and bun test did not run. There may be more to fix behind it.\n" +
				"\ndharness wraps the gate, not react-doctor itself. For anything beyond pass or fail —\nwhy a finding fired, what it means, which rules exist — ask the tool:\n\n    bunx react-doctor@latest --help\n" + checkNoESLint
			assertBunResult(t, RunCheck(nil, &out), 17, "react-doctor exited with code 17", out.String(), want)
			if len(captured.commands) != 1 || captured.commands[0].Label != "react-doctor" {
				t.Errorf("check ran stages after react-doctor failed: %v", captured.commands)
			}
		})
	}
}

func assertBunResult(t *testing.T, err error, code int, wantErr, output, wantOutput string) {
	t.Helper()
	if got := runner.ExitCode(err); got != code {
		t.Errorf("exit = %d, want %d (%v)", got, code, err)
	}
	if err == nil && wantErr != "" || err != nil && err.Error() != wantErr {
		t.Errorf("error = %v, want %q", err, wantErr)
	}
	if output != wantOutput {
		t.Errorf("stdout = %q, want %q", output, wantOutput)
	}
}

func assertBunCheckCommands(t *testing.T, commands []runner.Command, source, executor string, native bool) {
	t.Helper()
	labels := []string{"react-doctor", "fallow audit", "fallow duplication"}
	if native {
		labels = append(labels, "bun test")
	}
	if len(commands) != len(labels) {
		t.Fatalf("ran %v, want %v", commands, labels)
	}
	for i, cmd := range commands {
		if cmd.Label != labels[i] || cmd.Dir != source {
			t.Errorf("command %d = %+v, want %s in %s", i, cmd, labels[i], source)
		}
		if labels[i] == "bun test" {
			if cmd.Name != "bun" || !slices.Equal(cmd.Args, []string{"--no-install", "test", "--pass-with-no-tests"}) {
				t.Errorf("wrong Bun invocation: %+v", cmd)
			}
		} else if cmd.Name != executor {
			t.Errorf("wrapped tools changed executor: %+v", cmd)
		}
	}
}
