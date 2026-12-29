package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Disble/dharness/internal/project"
	"github.com/Disble/dharness/internal/tiers"
)

const bunControlsManifest = "bun-controls.json"

// BunControls contains the effective native Bun gate stages for one run.
type BunControls struct {
	Test bool
	// Lint and Check are the staged files each control runs on.
	Lint, Check []string
	// StaticNotices name the staged files a workspace took out of a control.
	StaticNotices []string
	// TestNotice explains why Vitest turned the default Bun test off. It is
	// empty when the test runs or the repository chose "test" itself.
	TestNotice string
}

// bunSelector is one resolved selector and the bun-controls.json that set it,
// relative to the repository root. An empty file means the default applies.
type bunSelector struct {
	enabled bool
	file    string
}

// bunScopes resolves the selectors that apply in each directory, by directory.
type bunScopes struct {
	project project.Project
	known   map[string]map[string]bunSelector
}

// at resolves each selector for a directory relative to the repository root.
//
// The closest file that sets a selector wins, and a selector it omits comes from
// the next file up, then from the default. That is per selector rather than per
// file so a workspace opting out of one control does not silently turn back on
// another that the repository disabled.
func (s bunScopes) at(dir string) (map[string]bunSelector, error) {
	if selectors, ok := s.known[dir]; ok {
		return selectors, nil
	}
	isBun := s.project.PackageManager == "bun"
	selectors := map[string]bunSelector{"test": {enabled: isBun}, "lint": {enabled: isBun}, "check": {enabled: isBun}}
	if dir != "." {
		inherited, err := s.at(path.Dir(dir))
		if err != nil {
			return nil, err
		}
		selectors = maps.Clone(inherited)
	}

	manifest := path.Join(dir, bunControlsManifest)
	own, err := readBunManifest(s.project, manifest)
	if err != nil {
		return nil, err
	}
	for selector, enabled := range own {
		selectors[selector] = bunSelector{enabled: enabled, file: manifest}
	}
	s.known[dir] = selectors
	return selectors, nil
}

// readBunManifest reads and validates one bun-controls.json, named relative to
// the repository root. A missing file sets nothing.
func readBunManifest(p project.Project, manifest string) (map[string]bool, error) {
	raw, err := os.ReadFile(filepath.Join(p.Root, filepath.FromSlash(manifest)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read Bun controls in %s: %w; make the file readable or remove it", manifest, err)
	}

	invalid := fmt.Errorf("Invalid Bun controls in %s: expected a JSON object with only optional booleans %q, %q, and %q; fix or remove %s",
		manifest, "test", "lint", "check", manifest)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, invalid
	}
	own := map[string]bool{}
	for key, value := range fields {
		known := key == "test" || key == "lint" || key == "check"
		if !known || string(value) != "true" && string(value) != "false" {
			return nil, invalid
		}
		own[key] = string(value) == "true"
	}

	isBun := p.PackageManager == "bun"
	switch {
	case !isBun && own["test"]:
		return nil, fmt.Errorf("Bun tests in %s require a detected Bun project; track its Bun lockfile and use Bun, or set %q to false", manifest, "test")
	case !isBun && (own["lint"] || own["check"]):
		return nil, fmt.Errorf("Bun lint and type checks in %s require a detected Bun project; track its Bun lockfile and use Bun, or set %q and %q to false", manifest, "lint", "check")
	case own["test"] && coverageTiersActivated(p):
		return nil, fmt.Errorf("Bun tests in %s cannot be combined with managed Vitest coverage (%s); set %q to false or remove %s",
			manifest, tiers.ManifestName, "test", manifest)
	}
	return own, nil
}

// ReadBunControls resolves the native controls for a check run over targets,
// the staged files relative to the JS project. It never starts Bun.
//
// Each file follows its own workspace, with one addition: when a workspace file
// disables a control for the directory dharness was run from, the files outside
// that workspace are left out too. That run is its gate, and they are only
// passing through it. The root file has nothing outside it to cover.
func ReadBunControls(p project.Project, targets []string) (BunControls, error) {
	scopes := bunScopes{project: p, known: map[string]map[string]bunSelector{}}
	caller, err := scopes.at(path.Clean(p.From))
	if err != nil {
		return BunControls{}, err
	}

	var controls BunControls
	for _, control := range []struct {
		selector string
		targets  *[]string
	}{{"lint", &controls.Lint}, {"check", &controls.Check}} {
		left := map[string][]string{}
		var files []string
		for _, target := range targets {
			file := path.Join(p.SourceRel(), target)
			own, err := scopes.at(path.Dir(file))
			if err != nil {
				return BunControls{}, err
			}
			decided := own[control.selector]
			if run := caller[control.selector]; decided.enabled && !within(path.Dir(run.file), file) {
				decided = run
			}
			if decided.enabled {
				*control.targets = append(*control.targets, target)
				continue
			}
			if left[decided.file] == nil {
				files = append(files, decided.file)
			}
			left[decided.file] = append(left[decided.file], file)
		}
		for _, file := range files {
			controls.StaticNotices = append(controls.StaticNotices, bunStaticNotice(control.selector, file, left[file]))
		}
	}

	test := caller["test"]
	controls.Test = test.enabled
	switch {
	case !controls.Test:
	case coverageTiersActivated(p):
		controls.Test = false
		controls.TestNotice = fmt.Sprintf("\nbun test did not run: %s manages Vitest coverage here.\nSet %q to false in %s to hide this notice.\n",
			tiers.ManifestName, "test", bunControlsManifest)
	case test.file == "" && p.DeclaresInTree("vitest"):
		// Bun's runner reads Vitest suites but not vitest.config: its aliases,
		// setupFiles and exclude are lost, so a passing suite can fail here.
		controls.Test = false
		controls.TestNotice = fmt.Sprintf("\nbun test did not run: a package.json in this project declares Vitest.\nIn %s, set %q to true to run it or to false to hide this notice.\n",
			bunControlsManifest, "test")
	}
	return controls, nil
}

// ValidateBunControls checks every bun-controls.json a check run could read,
// for sync. Which ones a given run reads depends on what is staged, so this
// covers the JS project and the directories above it. Another project in the
// repository answers to its own package manager and is left to its own sync. The
// one file this can miss is a git-ignored one outside the directory sync runs
// from.
func ValidateBunControls(p project.Project) error {
	if _, err := ReadBunControls(p, nil); err != nil {
		return err
	}
	manifests, err := p.FilesNamed(bunControlsManifest)
	if err != nil {
		return err
	}
	source := path.Clean(p.SourceRel())
	for _, manifest := range manifests {
		if !within(source, manifest) && !within(path.Dir(manifest), source) {
			continue
		}
		if _, err := readBunManifest(p, manifest); err != nil {
			return err
		}
	}
	return nil
}

// bunStaticNotice says which file turned a static control off and for what. The
// root file and the package manager's default set the baseline of the whole
// repository, so only a workspace that departs from it is worth a line per run.
func bunStaticNotice(selector, manifest string, files []string) string {
	if manifest == "" || manifest == bunControlsManifest {
		return ""
	}
	notice := fmt.Sprintf("\nbun %s did not run on %d staged file(s): %s sets %q to false.\n", selector, len(files), manifest, selector)
	var follow []string
	if selector == "check" {
		follow = append(follow, "Nothing in this gate type checked them.")
	}
	workspace := path.Dir(manifest)
	var outside string
	for _, file := range files {
		if !within(workspace, file) {
			outside += "    " + file + "\n"
		}
	}
	if outside != "" {
		follow = append(follow, "These are outside "+workspace+":")
	}
	if len(follow) > 0 {
		notice += strings.Join(follow, " ") + "\n"
	}
	return notice + outside
}

// within reports whether file lies under dir, both relative to the repository
// root with forward slashes.
func within(dir, file string) bool {
	return dir == "." || strings.HasPrefix(file, dir+"/")
}
