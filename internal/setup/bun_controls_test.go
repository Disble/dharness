package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Disble/dharness/internal/project"
)

// bun test walks the whole project tree, so a workspace member that uses Vitest
// decides the default as much as the root manifest does. This drives a real
// repository because which manifests count is git's answer, not dharness's.
func TestBunTestDefaultFollowsVitestAcrossTheProjectTree(t *testing.T) {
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
			root := t.TempDir()
			tc.files["bun.lock"] = ""
			for name, contents := range tc.files {
				path := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
				git := exec.Command("git", args...)
				git.Dir = root
				if out, err := git.CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v\n%s", args, err, out)
				}
			}
			p, err := project.Discover(root)
			if err != nil {
				t.Fatal(err)
			}

			got, err := ReadBunControls(p)
			if err != nil {
				t.Fatal(err)
			}
			if got.Test != tc.want || !got.Lint || !got.Check {
				t.Errorf("ReadBunControls() = %+v, want Test=%v with lint and check on", got, tc.want)
			}
		})
	}
}
