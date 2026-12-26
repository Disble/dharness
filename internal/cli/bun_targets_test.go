package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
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
		link, listing       string
		agent, failing      bool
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
		{
			name:    "Bun writes for an agent",
			staged:  []string{"src/a.ts", "vite.config.ts"},
			outside: []string{"vite.config.ts"},
			checked: []string{"src/a.ts"},
			note:    note + "    vite.config.ts\n",
			agent:   true,
		},
		{
			name:    "a link outside to an included file",
			staged:  []string{"src/a.ts", "legacy.ts"},
			outside: []string{"legacy.ts"},
			link:    "legacy.ts",
			checked: []string{"src/a.ts"},
			note:    note + "    legacy.ts\n",
		},
		{
			name:    "the tsconfig is broken",
			staged:  []string{"vite.config.ts"},
			outside: []string{"vite.config.ts"},
			listing: "error TS5083: Cannot read file 'gone.json'.\nROOT/src/index.ts\n",
			checked: []string{"vite.config.ts"},
		},
		{
			name:    "a solution that owns no files itself",
			staged:  []string{"eslint.config.js"},
			outside: []string{"eslint.config.js"},
			listing: "bundled:///libs/lib.d.ts\n",
			note:    note + "    eslint.config.js\n",
		},
		{
			name:    "an outside member file does not hide the included one it is named like",
			staged:  []string{"src/a.ts", "packages/m/src/a.ts"},
			outside: []string{"packages/m/src/a.ts"},
			checked: []string{"src/a.ts"},
			note:    note + "    packages/m/src/a.ts\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured, root := stub(t, strings.Join(tc.staged, "\n")+"\n")
			writeFile(t, filepath.Join(root, "package.json"), `{"packageManager":"bun"}`)
			writeFile(t, filepath.Join(root, bunControlsFile), `{"lint":false,"test":false}`)
			for _, file := range tc.staged {
				if file != tc.link {
					writeFile(t, filepath.Join(root, filepath.FromSlash(file)), "")
				}
			}
			if tc.link != "" {
				// The same identity a symlink has, without the privilege Windows asks for.
				if err := os.Link(filepath.Join(root, "src", "a.ts"), filepath.Join(root, tc.link)); err != nil {
					t.Fatal(err)
				}
			}
			if tc.listing == "" {
				tc.listing = "bundled:///libs/lib.d.ts\nROOT/src/index.ts\n"
			}
			format := "error: '%s' is not in the project '%s'. --no-follow-imports adds no file to it\n"
			if tc.agent {
				format = "<error>\n'%s' is not in the project '%s'. --no-follow-imports adds no file to it\n</error>\n"
			}
			t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, stderr io.Writer) error {
				_ = captured.run(cmd, stdout, stderr)
				switch {
				case slices.Equal(cmd.Args, []string{"--version"}):
					fmt.Fprint(stdout, "1.5.0\n")
				case slices.Contains(cmd.Args, "--listFilesOnly"):
					for _, file := range tc.outside {
						fmt.Fprintf(stdout, format, filepath.ToSlash(filepath.Join(root, file)), filepath.ToSlash(filepath.Join(root, "tsconfig.json")))
					}
					fmt.Fprint(stdout, strings.ReplaceAll(tc.listing, "ROOT", filepath.ToSlash(root)))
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

// The skip reads messages Bun owns, so the real ones are what prove it. Bun words
// them differently for an agent, so the cases pin that rather than inherit it.
func TestCheckRealBunSkipsOnlyWhatTheTsconfigLeavesOut(t *testing.T) {
	if err := tool.RequireBunStatic(t.TempDir()); err != nil {
		t.Skip(err)
	}
	const (
		good = "export const ok: number = 1;\n"
		bad  = "export const ok: number = 'x';\n"
		src  = `{"include":["src"],"exclude":["**/*.test.ts"]}`
	)
	for _, tc := range []struct {
		name, agent, tsconfig, source string
		staged                        []string
		want                          string
		fails                         bool
	}{
		{name: "a config in JavaScript", tsconfig: src, source: good, staged: []string{"src/a.ts", "eslint.config.js"}, want: "    eslint.config.js\n"},
		{name: "a config in TypeScript", tsconfig: src, source: good, staged: []string{"src/a.ts", "vite.config.ts"}, want: "    vite.config.ts\n"},
		{name: "an excluded test", tsconfig: src, source: good, staged: []string{"src/a.ts", "src/a.test.ts"}, want: "    src/a.test.ts\n"},
		{name: "Claude Code", agent: "CLAUDECODE", tsconfig: src, source: good, staged: []string{"src/a.ts", "vite.config.ts"}, want: "    vite.config.ts\n"},
		{name: "another agent", agent: "AGENT", tsconfig: src, source: good, staged: []string{"src/a.ts", "vite.config.ts"}, want: "    vite.config.ts\n"},
		{name: "an included type error", tsconfig: src, source: bad, staged: []string{"src/a.ts", "vite.config.ts"}, want: "TS2322", fails: true},
		{name: "an included type error linked from outside", tsconfig: src, source: bad, staged: []string{"src/a.ts", "linked.ts"}, want: "TS2322", fails: true},
		{name: "a missing extends", tsconfig: `{"include":["src"],"extends":"./gone.json"}`, source: good, staged: []string{"vite.config.ts"}, want: "TS5083", fails: true},
		{name: "a missing extends under Claude Code", agent: "CLAUDECODE", tsconfig: `{"include":["src"],"extends":"./gone.json"}`, source: good, staged: []string{"vite.config.ts"}, want: "TS5083", fails: true},
		{name: "an include that matches nothing", tsconfig: `{"include":["scr"]}`, source: bad, staged: []string{"src/a.ts"}, want: "TS18003", fails: true},
		{name: "a solution with only an outside file staged", tsconfig: `{"files":[],"references":[{"path":"./tsconfig.app.json"}]}`, source: good, staged: []string{"eslint.config.js"}, want: "    eslint.config.js\n"},
		{name: "a type error in a referenced project", tsconfig: `{"files":[],"references":[{"path":"./tsconfig.app.json"}]}`, source: bad, staged: []string{"src/a.ts", "eslint.config.js"}, want: "TS2322", fails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, name := range []string{"CLAUDECODE", "AGENT", "REPL_ID"} {
				t.Setenv(name, "") // restores the caller's value afterwards
				if err := os.Unsetenv(name); err != nil {
					t.Fatal(err)
				}
			}
			if tc.agent != "" {
				t.Setenv(tc.agent, "1")
			}
			_, root := stub(t, strings.Join(tc.staged, "\n")+"\n")
			for file, content := range map[string]string{
				"package.json":      `{"packageManager":"bun"}`,
				bunControlsFile:     `{"lint":false,"test":false}`,
				"tsconfig.json":     tc.tsconfig,
				"tsconfig.app.json": `{"include":["src"]}`,
				"eslint.config.js":  "export default [];\n",
				"vite.config.ts":    "export default {};\n",
				"src/a.ts":          tc.source,
				"src/a.test.ts":     good,
			} {
				writeFile(t, filepath.Join(root, filepath.FromSlash(file)), content)
			}
			if err := os.Link(filepath.Join(root, "src", "a.ts"), filepath.Join(root, "linked.ts")); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, stderr io.Writer) error {
				if cmd.Name != "bun" {
					return nil
				}
				real := exec.Command(cmd.Name, cmd.Args...)
				real.Dir, real.Stdout, real.Stderr = cmd.Dir, stdout, stderr
				return real.Run()
			}))

			var out bytes.Buffer
			if err := RunCheck(nil, &out); (err != nil) != tc.fails {
				t.Errorf("RunCheck() = %v, want failure %t", err, tc.fails)
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Errorf("output lacks %q:\n%s", tc.want, out.String())
			}
		})
	}
}
