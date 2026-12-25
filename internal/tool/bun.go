package tool

import (
	"bytes"
	"fmt"
	goversion "go/version"
	"io"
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
func BunLint(dir string, targets []string) runner.Command {
	return command("bun", "bun", dir, append([]string{"--no-install", "lint", "--no-script", "--"}, targets...)...)
}

// BunCheck reports diagnostics only for the supplied paths, without invoking
// a package script.
func BunCheck(dir string, targets []string) runner.Command {
	return command("bun", "bun", dir, append([]string{"--no-install", "check", "--no-script", "--no-follow-imports", "--"}, targets...)...)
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
