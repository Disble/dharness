package cli

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Disble/dharness/internal/runner"
	"github.com/Disble/dharness/internal/tool"
)

// Bun refuses a named file its tsconfig.json leaves out. The gate must type
// check the rest and say which files it could not, never block the commit.
func TestCheckBunSkipsFilesOutsideTheTsconfig(t *testing.T) {
	const note = "\nbun check skipped these staged files, which their tsconfig.json does not include:\n"
	for _, tc := range []struct {
		name, note, wantErr string
		staged, outside     []string
		checked             []string
		failing             bool
	}{
		{name: "every file is included", staged: []string{"src/a.ts"}, checked: []string{"src/a.ts"}},
		{
			name:    "a file with the same name in a member is still checked",
			staged:  []string{"src/a.ts", "vite.config.ts", "packages/m/vite.config.ts"},
			outside: []string{"vite.config.ts"},
			checked: []string{"src/a.ts", "packages/m/vite.config.ts"},
			note:    note + "    vite.config.ts\n",
		},
		{
			name:    "no staged file is included",
			staged:  []string{"eslint.config.js", "scripts/it's.ts"},
			outside: []string{"eslint.config.js", "scripts/it's.ts"},
			note:    note + "    eslint.config.js\n    scripts/it's.ts\n",
		},
		{
			name:    "an included file still fails the gate",
			staged:  []string{"src/a.ts", "eslint.config.js"},
			outside: []string{"eslint.config.js"},
			checked: []string{"src/a.ts"},
			note:    note + "    eslint.config.js\n",
			failing: true,
			wantErr: "bun check exited with code 19",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured, root := stub(t, strings.Join(tc.staged, "\n")+"\n")
			writeFile(t, filepath.Join(root, "package.json"), `{"packageManager":"bun"}`)
			writeFile(t, filepath.Join(root, bunControlsFile), `{"lint":false,"test":false}`)
			for _, file := range tc.staged {
				writeFile(t, filepath.Join(root, filepath.FromSlash(file)), "")
			}
			t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, stderr io.Writer) error {
				_ = captured.run(cmd, stdout, stderr)
				switch {
				case slices.Equal(cmd.Args, []string{"--version"}):
					fmt.Fprint(stdout, "1.5.0\n")
				case slices.Contains(cmd.Args, "--listFilesOnly"):
					for _, file := range tc.outside {
						fmt.Fprintf(stdout, "error: '%s' is not in the project '%s'. --no-follow-imports adds no file to it\n",
							filepath.ToSlash(filepath.Join(root, file)), filepath.ToSlash(filepath.Join(root, "tsconfig.json")))
					}
					return &runner.ExitError{Command: cmd.Label, Code: 1}
				case cmd.Label == "bun check" && tc.failing:
					return &runner.ExitError{Command: cmd.Label, Code: 19}
				}
				return nil
			}))

			var out bytes.Buffer
			err := RunCheck(nil, &out)
			if got := fmt.Sprint(err); tc.wantErr != "" && got != tc.wantErr || tc.wantErr == "" && err != nil {
				t.Fatalf("RunCheck() = %v, want %q", err, tc.wantErr)
			}
			var checked []string
			for _, cmd := range captured.commands {
				if cmd.Label == "bun check" {
					checked = append(checked, cmd.Args[slices.Index(cmd.Args, "--")+1:]...)
				}
			}
			if !slices.Equal(checked, tc.checked) {
				t.Errorf("type checked %q, want %q", checked, tc.checked)
			}
			if want := "\n── bun check ──\n" + tc.note + "\n"; !strings.Contains(out.String(), want) {
				t.Errorf("output lacks %q:\n%s", want, out.String())
			}
		})
	}
}

// cmd.exe, which runs Bun when npm installed it on Windows, accepts 8191
// characters. Every path must still be checked, and every finding reported.
func TestCheckBunSplitsLongPathLists(t *testing.T) {
	var staged []string
	for i := range 700 {
		staged = append(staged, fmt.Sprintf("src/features/a-rather-long-feature-name/component-%03d.ts", i))
	}
	for _, failing := range []string{"", "bun lint", "bun check"} {
		t.Run("failing "+failing, func(t *testing.T) {
			captured, root := stub(t, strings.Join(staged, "\n")+"\n")
			writeFile(t, filepath.Join(root, "package.json"), `{"packageManager":"bun"}`)
			failed := false
			t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, stderr io.Writer) error {
				_ = captured.run(cmd, stdout, stderr)
				if slices.Equal(cmd.Args, []string{"--version"}) {
					fmt.Fprint(stdout, "1.5.0\n")
				} else if cmd.Label == failing && !failed {
					failed = true
					return &runner.ExitError{Command: cmd.Label, Code: 19}
				}
				return nil
			}))

			var out bytes.Buffer
			err := RunCheck(nil, &out)
			if want := map[bool]int{true: 19}[failing != ""]; runner.ExitCode(err) != want {
				t.Errorf("exit = %d, want %d (%v)", runner.ExitCode(err), want, err)
			}
			got := map[string][]string{}
			for _, cmd := range captured.commands {
				if cmd.Name != "bun" || !slices.Contains(cmd.Args, "--") {
					continue
				}
				if length := len(strings.Join(cmd.Args, " ")); length > 8000 {
					t.Errorf("%s was handed %d characters of arguments", cmd.Label, length)
				}
				split := slices.Index(cmd.Args, "--")
				key := strings.Join(cmd.Args[:split], " ")
				got[key] = append(got[key], cmd.Args[split+1:]...)
			}
			want := 3
			if failing == "bun lint" {
				want = 1
			}
			if len(got) != want {
				t.Errorf("ran %d kinds of invocation, want %d", len(got), want)
			}
			for key, files := range got {
				if !slices.Equal(files, staged) {
					t.Errorf("%s received %d of the %d staged files", key, len(files), len(staged))
				}
			}
			if count := strings.Count(out.String(), "── bun lint ──"); count != 1 {
				t.Errorf("bun lint header printed %d times", count)
			}
		})
	}
}

// The skip reads a message Bun owns, so the real one is what proves it.
func TestCheckRealBunAcceptsStagedFilesOutsideTheTsconfig(t *testing.T) {
	if err := tool.RequireBunStatic(t.TempDir()); err != nil {
		t.Skip(err)
	}
	for file, content := range map[string]string{
		"eslint.config.js": "export default [];\n",
		"vite.config.ts":   "export default {};\n",
		"src/a.test.ts":    "export const a = 1;\n",
	} {
		t.Run(file, func(t *testing.T) {
			_, root := stub(t, "src/ok.ts\n"+file+"\n")
			writeFile(t, filepath.Join(root, "package.json"), `{"packageManager":"bun"}`)
			writeFile(t, filepath.Join(root, bunControlsFile), `{"lint":false,"test":false}`)
			writeFile(t, filepath.Join(root, "tsconfig.json"), `{"include":["src"],"exclude":["**/*.test.ts"]}`)
			writeFile(t, filepath.Join(root, "src", "ok.ts"), "export const ok: number = 1;\n")
			writeFile(t, filepath.Join(root, filepath.FromSlash(file)), content)
			t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, stderr io.Writer) error {
				if cmd.Name != "bun" {
					return nil
				}
				real := exec.Command(cmd.Name, cmd.Args...)
				real.Dir, real.Stdout, real.Stderr = cmd.Dir, stdout, stderr
				return real.Run()
			}))

			var out bytes.Buffer
			if err := RunCheck(nil, &out); err != nil {
				t.Fatalf("RunCheck() = %v\n%s", err, out.String())
			}
			if !strings.Contains(out.String(), "    "+file+"\n") {
				t.Errorf("%s was skipped without a word:\n%s", file, out.String())
			}

			writeFile(t, filepath.Join(root, "src", "ok.ts"), "export const ok: number = 'x';\n")
			if err := RunCheck(nil, io.Discard); err == nil {
				t.Error("a type error in an included file passed the gate")
			}
		})
	}
}
