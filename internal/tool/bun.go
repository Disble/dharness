package tool

import "github.com/Disble/dharness/internal/runner"

// BunTest runs the native test suite without installing missing dependencies.
func BunTest(dir string) runner.Command {
	return command("bun", "bun", dir, "--no-install", "test")
}

// BunTestHelp points to the native runner's own help, never a package script.
func BunTestHelp(dir string) runner.Command {
	return command("bun", "bun", dir, "test", "--help")
}
