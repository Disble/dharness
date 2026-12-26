package tool

import (
	"bytes"
	"fmt"
	goversion "go/version"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Disble/dharness/internal/runner"
)

// BunTest runs the native test suite without installing missing dependencies.
// A project with no tests yet passes; Bun would otherwise exit 1 and block it.
func BunTest(dir string) runner.Command {
	return command("bun", "bun", dir, "--no-install", "test", "--pass-with-no-tests")
}

// BunTestHelp points to the native runner's own help, never a package script.
func BunTestHelp(dir string) runner.Command {
	return command("bun", "bun", dir, "test", "--help")
}

// BunLint lints only the supplied paths without invoking a package script.
func BunLint(dir string, targets []string) []runner.Command {
	return bunBatches("bun lint", dir, targets, "--no-install", "lint", "--no-script", "--")
}

// BunCheck reports diagnostics only for the supplied paths, without invoking
// a package script. Give it only paths BunCheckTargets says are included.
func BunCheck(dir string, targets []string) []runner.Command {
	return bunBatches("bun check", dir, targets, "--no-install", "check", "--no-script", "--no-follow-imports", "--")
}

// BunCheckTargets separates the paths their tsconfig.json includes from the
// ones it leaves out, which make `bun check` exit 1 whatever they contain:
// eslint.config.js without allowJs, or vite.config.ts beside an include of src.
//
// Bun answers this itself, tsconfig by tsconfig, when it lists files instead of
// type checking them. Anything else it prints, such as a tsconfig.json it cannot
// read, means the answer cannot be trusted: every path stays included and
// BunCheck reports the problem. So does a changed message, which makes the gate
// block a file rather than skip it.
//
// Bun answers for the project it selects, the nearest tsconfig.json, and says
// nothing about a referenced one it did not select. A broken reference, or an
// enclosing tsconfig.json that includes the file, therefore goes unseen here:
// the file is skipped, and named like any other.
func BunCheckTargets(dir string, targets []string) (included, excluded []string) {
	var out bytes.Buffer
	for _, probe := range bunBatches("bun", dir, targets, "--no-install", "check", "--no-script", "--no-follow-imports", "--listFilesOnly", "--") {
		_ = runner.Run(probe, &out, io.Discard)
	}

	var outside []string
	for line := range strings.Lines(out.String()) {
		line = strings.TrimRight(line, "\r\n")
		// For an agent, Bun wraps the message in <error> lines instead of
		// starting it with "error: ".
		path, _, named := strings.Cut(line, "' is not in the project '")
		switch {
		case named:
			outside = append(outside, strings.TrimPrefix(strings.TrimPrefix(path, "error: "), "'"))
		case filepath.IsAbs(line), line == "<error>", line == "</error>", strings.HasPrefix(line, "bundled:"):
		default:
			return targets, nil
		}
	}
	for _, target := range targets {
		if slices.ContainsFunc(outside, func(path string) bool { return isTarget(path, dir, target) }) {
			excluded = append(excluded, target)
		} else {
			included = append(included, target)
		}
	}
	return included, excluded
}

// isTarget reports whether path is how Bun spells target. Only the directory is
// compared as a file, because Bun may resolve it to another spelling. Comparing
// the whole path that way would take a link for the file it points to.
func isTarget(path, dir, target string) bool {
	root, ok := strings.CutSuffix(path, "/"+target)
	if !ok {
		return false
	}
	want, wantErr := os.Stat(dir)
	got, gotErr := os.Stat(root + "/")
	return wantErr == nil && gotErr == nil && os.SameFile(want, got)
}

// bunPathBytes bounds the paths in one invocation. Windows accepts 32767
// characters for bun.exe but only 8191 for the bun.cmd npm installs; the rest
// is room for the fixed arguments.
const bunPathBytes = 6000

// bunBatches spreads targets over as many invocations as the bound requires.
func bunBatches(label, dir string, targets []string, args ...string) []runner.Command {
	var commands []runner.Command
	var size int
	for _, target := range targets {
		cost := len(target) + 3 // the separating space and a pair of quotes
		if len(commands) == 0 || size+cost > bunPathBytes {
			commands = append(commands, command(label, "bun", dir, args...))
			size = 0
		}
		size += cost
		last := &commands[len(commands)-1]
		last.Args = append(slices.Clip(last.Args), target)
	}
	return commands
}

// BunStaticHelp points to the builtin's help without invoking a package script.
func BunStaticHelp(dir, control string) runner.Command {
	return command("bun", "bun", dir, "--no-install", control, "--no-script", "--help")
}

// RequireBunStatic checks the runtime before either builtin is dispatched.
// Bun 1.4.2 ran the package scripts even with --no-script; 1.5.0 honored it.
func RequireBunStatic(dir string) error {
	const hint = `native Bun lint and type checks require a stable Bun 1.5.0 or newer on PATH; install or upgrade Bun, or set "lint" and "check" to false in bun-controls.json`
	var out bytes.Buffer
	if err := runner.Run(command("bun", "bun", dir, "--version"), &out, io.Discard); err != nil {
		return fmt.Errorf("%s (%v)", hint, err)
	}
	version := strings.TrimSpace(out.String())
	if !supportsBunStatic(version) {
		return fmt.Errorf("%s (found %q)", hint, version)
	}
	return nil
}

// go/version also accepts versions without a patch and ignores dash suffixes.
// Require Bun's stable major.minor.patch format before comparing the release.
func supportsBunStatic(release string) bool {
	return strings.Count(release, ".") == 2 && !strings.Contains(release, "-") &&
		goversion.Compare("go"+release, "go1.5.0") >= 0
}
