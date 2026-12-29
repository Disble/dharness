package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Disble/dharness/internal/project"
)

// bun test walks the whole project tree, so a workspace member that uses Vitest
// decides the default as much as the root manifest does. This drives a real
// repository because which manifests count is git's answer, not dharness's.
func TestBunTestDefaultFollowsVitestAcrossTheProjectTree(t *testing.T) {
	unsetInheritedGit(t)

	const vitest = `{"devDependencies":{"vitest":"^4.0.0"}}`
	const workspace = `{"workspaces":["packages/*"]}`
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"no Vitest", map[string]string{"package.json": workspace, "packages/app/package.json": "{}"}, true},
		{"root devDependencies", map[string]string{"package.json": vitest}, false},
		{"root dependencies", map[string]string{"package.json": `{"dependencies":{"vitest":"^4.0.0"}}`}, false},
		{"one workspace member", map[string]string{"package.json": workspace, "packages/app/package.json": vitest, "packages/lib/package.json": "{}"}, false},
		{"member opted in explicitly", map[string]string{"package.json": workspace, "packages/app/package.json": vitest, bunControlsManifest: `{"test":true}`}, true},
		{"installed dependency", map[string]string{"package.json": "{}", ".gitignore": "node_modules/\n", "node_modules/dep/package.json": vitest}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.files["bun.lock"] = ""
			root := gitTree(t, tc.files)
			p, err := project.Discover(root)
			if err != nil {
				t.Fatal(err)
			}

			got, err := ReadBunControls(p, []string{"a.ts"})
			if err != nil {
				t.Fatal(err)
			}
			if got.Test != tc.want || len(got.Lint) != 1 || len(got.Check) != 1 {
				t.Errorf("ReadBunControls() = %+v, want Test=%v with lint and check on", got, tc.want)
			}
		})
	}
}

// Which workspace files a check run reads depends on what is staged, so sync has
// to reach all of them: tracked or just written, but never an installed copy.
func TestValidateBunControlsReachesEveryWorkspace(t *testing.T) {
	unsetInheritedGit(t)
	for _, tc := range []struct{ name, tracked, untracked, invalid string }{
		{name: "tracked", tracked: "plugins/a/bun-controls.json", invalid: "plugins/a/bun-controls.json"},
		{name: "untracked", untracked: "plugins/a/bun-controls.json", invalid: "plugins/a/bun-controls.json"},
		{name: "installed dependency", untracked: "node_modules/dep/bun-controls.json"},
		{name: "another file that ends the same", tracked: "plugins/a/my-bun-controls.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"bun.lock": "", "package.json": "{}", ".gitignore": "node_modules/\n"}
			if tc.tracked != "" {
				files[tc.tracked] = "null"
			}
			root := gitTree(t, files)
			if tc.untracked != "" {
				writeTree(t, root, map[string]string{tc.untracked: "null"})
			}
			p, err := project.Discover(root)
			if err != nil {
				t.Fatal(err)
			}
			err = ValidateBunControls(p)
			if tc.invalid == "" && err != nil || tc.invalid != "" && (err == nil || !strings.HasPrefix(err.Error(), "Invalid Bun controls in "+tc.invalid+":")) {
				t.Errorf("ValidateBunControls() = %v, want a refusal of %q", err, tc.invalid)
			}
		})
	}
}

// A repository can hold independent projects, and each one's file is only valid
// against its own package manager.
func TestValidateBunControlsLeavesOtherProjectsAlone(t *testing.T) {
	unsetInheritedGit(t)
	root := gitTree(t, map[string]string{
		"app-bun/bun.lock": "", "app-bun/package.json": "{}", "app-bun/bun-controls.json": `{"check":true}`,
		"app-npm/package-lock.json": "{}", "app-npm/package.json": "{}", "app-npm/sub/bun-controls.json": "{}",
	})
	p, err := project.Discover(filepath.Join(root, "app-npm"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateBunControls(p); err != nil {
		t.Errorf("ValidateBunControls() = %v, want the other project's file left alone", err)
	}

	// Listed after the one left alone, so passing over it must not end the walk.
	writeTree(t, root, map[string]string{"app-npm/sub/bun-controls.json": `{"check":true}`})
	if err := ValidateBunControls(p); err == nil || !strings.Contains(err.Error(), "app-npm/sub/bun-controls.json") {
		t.Errorf("ValidateBunControls() = %v, want a refusal of this project's own file", err)
	}
}

// check reads the files above the JS project too, wherever sync is run from.
func TestValidateBunControlsReachesAboveTheProject(t *testing.T) {
	unsetInheritedGit(t)
	root := gitTree(t, map[string]string{
		"apps/frontend/bun.lock": "", "apps/frontend/package.json": "{}", "apps/bun-controls.json": "null",
	})
	p, err := project.Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateBunControls(p); err == nil || !strings.Contains(err.Error(), "apps/bun-controls.json") {
		t.Errorf("ValidateBunControls() = %v, want a refusal of apps/bun-controls.json", err)
	}
}

func unsetInheritedGit(t *testing.T) {
	t.Helper()
	// Inside the pre-commit gate GIT_INDEX_FILE names the commit being built, so
	// the fixture's git add would overwrite it.
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_PREFIX"} {
		if inherited, ok := os.LookupEnv(name); ok {
			t.Setenv(name, inherited) // registers the restore
			if err := os.Unsetenv(name); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// gitTree is a real repository with these files in its index.
func gitTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, files)
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		git := exec.Command("git", args...)
		git.Dir = root
		if out, err := git.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return root
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
