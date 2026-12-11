package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Disble/dharness/internal/jsconfig"
	"github.com/Disble/dharness/internal/preset"
	"github.com/Disble/dharness/internal/project"
	"github.com/Disble/dharness/internal/runner"
)

// TestOwnedEslintConfigParamListMatchesBindingsByteForByte pins the
// structural property design decision 3 states: the factory's destructuring
// and its returned array are built from the same layers slice, so a
// binding contributed by a preset shows up as both a parameter and a
// spread, spelled identically.
func TestOwnedEslintConfigParamListMatchesBindingsByteForByte(t *testing.T) {
	p := project.At(t.TempDir(), t.TempDir())
	layers := []preset.Layer{
		{Package: "eslint-config-next", Binding: "dharnessNext", Spread: true, Because: "published by Next.js"},
	}

	got := ownedEslintConfig(p, layers, jsconfig.ESM)

	if !strings.Contains(got, "export default function dharnessLayer({ plugin, dharnessNext }) {") {
		t.Errorf("ownedEslintConfig() parameter list does not match the binding list byte-for-byte:\n%s", got)
	}
	if !strings.Contains(got, "...dharnessNext,") {
		t.Errorf("ownedEslintConfig() does not spread the contributed layer:\n%s", got)
	}
}

// TestOwnedEslintConfigWithNoLayersHasOnlyThePluginParam triangulates the
// case above with a different input: real contributions land in slice 5, so
// preset.Layers(preset.Resolve(p)) returns empty today, and the factory must
// still be valid JavaScript with no dangling comma or empty destructure.
func TestOwnedEslintConfigWithNoLayersHasOnlyThePluginParam(t *testing.T) {
	p := project.At(t.TempDir(), t.TempDir())

	got := ownedEslintConfig(p, nil, jsconfig.ESM)

	if !strings.Contains(got, "export default function dharnessLayer({ plugin }) {") {
		t.Errorf("ownedEslintConfig() = %q, want the plugin-only parameter list with no layers", got)
	}
	if strings.Contains(got, "...") {
		t.Errorf("ownedEslintConfig() spreads something with no layers contributed:\n%s", got)
	}
}

// TestOwnedEslintConfigRendersEverySeverityFromDefaultSeverity proves the
// seven rules are rendered from the same DefaultSeverity function
// doctorConfigStep used, not a second, divergent copy of the values.
func TestOwnedEslintConfigRendersEverySeverityFromDefaultSeverity(t *testing.T) {
	root := t.TempDir()
	t.Cleanup(project.SetGitOutputForTest(func(string, ...string) ([]byte, error) {
		return []byte("components/index.ts"), nil
	}))
	p := project.Project{Root: root, Source: root, InRepository: true}

	got := ownedEslintConfig(p, nil, jsconfig.ESM)

	for _, id := range RuleIDs() {
		want := fmt.Sprintf("%q: %q,", id, DefaultSeverity(p, id))
		if !strings.Contains(got, want) {
			t.Errorf("ownedEslintConfig() is missing %s, want it rendered from DefaultSeverity:\n%s", want, got)
		}
	}
}

// TestOwnedEslintConfigRefusesMixedModules pins strict-colocation at error
// in every project, barrels or not. It is the rule that keeps a main module
// from holding types, constants and helpers beside its function; it was lost
// when dlinter was deprecated, and a file under the line ceiling passed every
// other rule.
func TestOwnedEslintConfigRefusesMixedModules(t *testing.T) {
	for name, tree := range map[string]string{"with barrels": "components/index.ts", "without barrels": ""} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			t.Cleanup(project.SetGitOutputForTest(func(string, ...string) ([]byte, error) {
				return []byte(tree), nil
			}))
			p := project.Project{Root: root, Source: root, InRepository: true}

			got := ownedEslintConfig(p, nil, jsconfig.ESM)

			if want := `"dharness/strict-colocation": "error",`; !strings.Contains(got, want) {
				t.Errorf("ownedEslintConfig() is missing %s:\n%s", want, got)
			}
		})
	}
}

// TestOwnedEslintConfigNamesTheDharnessPluginBinding pins the fixed,
// unnamespaced "plugin" parameter design decision 3 gives the rules
// plugin itself — every project gets it, unconditionally, so it carries no
// binding name of its own the way a preset-contributed layer does.
func TestOwnedEslintConfigNamesTheDharnessPluginBinding(t *testing.T) {
	p := project.At(t.TempDir(), t.TempDir())

	got := ownedEslintConfig(p, nil, jsconfig.ESM)

	if !strings.Contains(got, "plugins: { dharness: plugin }") {
		t.Errorf("ownedEslintConfig() = %q, want the plugin bound under the dharness key", got)
	}
}

// TestEslintImportRegionRendersThePluginAndTheOwnedFactoryImport pins the
// no-layers case: the marker pair, the plugin's own import and the owned
// factory's import, computed via ownedFrom the same way fallow.jsonc's
// reference is (files.go's stated reason for both to exist).
func TestEslintImportRegionRendersThePluginAndTheOwnedFactoryImport(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}

	got := eslintImportRegion(p, p.Source, nil, jsconfig.ESM, "", "\n")

	want := eslintImportBegin + "\n" +
		"import dharnessPlugin from \"dharness-eslint-plugin\";\n" +
		"import dharnessLayer from \"./.dharness/eslint.config.mjs\";\n" +
		eslintImportEnd + "\n"
	if got != want {
		t.Errorf("eslintImportRegion() = %q, want %q", got, want)
	}
}

// TestEslintImportRegionRendersOneImportPerLayer triangulates the case
// above with a contributed layer: the binding is both imported and later
// passed to the factory call, spelled identically (design decision 3).
func TestEslintImportRegionRendersOneImportPerLayer(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}
	layers := []preset.Layer{{Package: "eslint-config-next", Binding: "dharnessNext", Because: "published by Next.js"}}

	got := eslintImportRegion(p, p.Source, layers, jsconfig.ESM, "", "\n")

	if !strings.Contains(got, "import dharnessNext from \"eslint-config-next\";\n") {
		t.Errorf("eslintImportRegion() does not import the contributed layer:\n%s", got)
	}
}

// TestEslintImportRegionResolvesFromASplitLayout pins the split-layout
// shape ownedFrom already gives .fallowrc.json: the reference climbs out of
// Source to reach Root/.dharness/, exactly the same relative path a project
// config would need to resolve the owned factory.
func TestEslintImportRegionResolvesFromASplitLayout(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "frontend")
	p := project.Project{Root: root, Source: source}

	got := eslintImportRegion(p, p.Source, nil, jsconfig.ESM, "", "\n")

	if !strings.Contains(got, "import dharnessLayer from \"../.dharness/eslint.config.mjs\";\n") {
		t.Errorf("eslintImportRegion() does not resolve from the split layout:\n%s", got)
	}
}

// TestEslintLayerRegionCallsTheFactoryWithEveryBinding pins the spread
// element's own shape: the marker pair, the plugin passed under its fixed
// "plugin" parameter name, and every contributed layer passed under its own
// binding — shorthand, since the local name already matches.
func TestEslintLayerRegionCallsTheFactoryWithEveryBinding(t *testing.T) {
	layers := []preset.Layer{{Package: "eslint-config-next", Binding: "dharnessNext", Because: "published by Next.js"}}

	got := eslintLayerRegion(layers, "  ", "\n")

	want := "  " + eslintLayerBegin + "\n" +
		"  ...dharnessLayer({ plugin: dharnessPlugin, dharnessNext }),\n" +
		"  " + eslintLayerEnd + "\n"
	if got != want {
		t.Errorf("eslintLayerRegion() = %q, want %q", got, want)
	}
}

// TestEslintLayerRegionWithNoLayersCallsWithOnlyThePlugin triangulates the
// case above with no contributed layers — the shape generic and Wails
// projects render today.
func TestEslintLayerRegionWithNoLayersCallsWithOnlyThePlugin(t *testing.T) {
	got := eslintLayerRegion(nil, "  ", "\n")

	if !strings.Contains(got, "...dharnessLayer({ plugin: dharnessPlugin }),\n") {
		t.Errorf("eslintLayerRegion() = %q, want the plugin-only call with no layers", got)
	}
}

// TestLayerExpressionRendersEveryDocumentedForm pins the four shapes the
// frameworks' own documentation actually uses. v1's renderer could spell
// only the first of them, which is why three of these were unreachable
// before Layer gained Accessor and Spread.
func TestLayerExpressionRendersEveryDocumentedForm(t *testing.T) {
	cases := []struct {
		name  string
		layer preset.Layer
		want  string
	}{
		{
			// Next.js: `import nextVitals from "eslint-config-next/core-web-vitals"` then `...nextVitals`.
			name:  "array spread",
			layer: preset.Layer{Binding: "dharnessNext", Spread: true},
			want:  "...dharnessNext",
		},
		{
			// react-doctor: a preset read off `configs` is one config object,
			// included as-is rather than spread.
			name:  "single object",
			layer: preset.Layer{Binding: "dharnessReactDoctor"},
			want:  "dharnessReactDoctor",
		},
		{
			// react-doctor: `reactDoctor.configs.next`.
			name:  "identifier accessor",
			layer: preset.Layer{Binding: "dharnessReactDoctor", Accessor: []string{"configs", "next"}},
			want:  `dharnessReactDoctor.configs.next`,
		},
		{
			// react-doctor: `reactDoctor.configs["react-native"]` — a hyphen is not an identifier.
			name:  "subscripted accessor",
			layer: preset.Layer{Binding: "dharnessReactDoctor", Accessor: []string{"configs", "react-native"}},
			want:  `dharnessReactDoctor.configs["react-native"]`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := layerExpression(c.layer, jsconfig.ESM); got != c.want {
				t.Errorf("layerExpression() = %q, want %q", got, c.want)
			}
		})
	}
}

// TestLayerExpressionSpreadsAnAccessedArray triangulates the two axes as
// independent: an accessor that resolves to a config array is both accessed
// and spread. typescript-eslint's recommendedTypeChecked is this shape.
func TestLayerExpressionSpreadsAnAccessedArray(t *testing.T) {
	layer := preset.Layer{Binding: "dharnessTs", Accessor: []string{"configs", "recommended"}, Spread: true}
	if got, want := layerExpression(layer, jsconfig.ESM), "...dharnessTs.configs.recommended"; got != want {
		t.Errorf("layerExpression() = %q, want %q", got, want)
	}
}

// TestOneModuleIsImportedOnceForSeveralLayers pins what makes the
// react-doctor mapping possible at all: every framework preset reads a
// different config off one module, so nextjs and expo both contribute a
// layer bound to dharnessReactDoctor. Emitting that import twice is a
// SyntaxError — an ES module cannot bind one identifier in two import
// declarations — so the region must dedupe it while keeping both
// expressions.
func TestOneModuleIsImportedOnceForSeveralLayers(t *testing.T) {
	p := project.At(t.TempDir(), t.TempDir())
	layers := []preset.Layer{
		{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "next"}, Because: "documented"},
		{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "react-native"}, Because: "documented"},
	}

	got := eslintImportRegion(p, t.TempDir(), layers, jsconfig.ESM, "", "\n")

	if n := strings.Count(got, `import dharnessReactDoctor from "eslint-plugin-react-doctor";`); n != 1 {
		t.Errorf("eslintImportRegion() emitted the import %d times, want exactly 1:\n%s", n, got)
	}
}

// TestOneModuleIsDestructuredOnceForSeveralLayers is the same rule over the
// factory's parameter list: a duplicated parameter name in a destructuring
// pattern is a SyntaxError in strict mode, which every ES module is.
func TestOneModuleIsDestructuredOnceForSeveralLayers(t *testing.T) {
	p := project.At(t.TempDir(), t.TempDir())
	layers := []preset.Layer{
		{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "next"}, Because: "documented"},
		{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "react-native"}, Because: "documented"},
	}

	got := ownedEslintConfig(p, layers, jsconfig.ESM)

	if !strings.Contains(got, "export default function dharnessLayer({ plugin, dharnessReactDoctor }) {") {
		t.Errorf("ownedEslintConfig() did not dedupe the repeated binding in its parameter list:\n%s", got)
	}
	for _, want := range []string{"dharnessReactDoctor.configs.next,", `dharnessReactDoctor.configs["react-native"],`} {
		if !strings.Contains(got, want) {
			t.Errorf("ownedEslintConfig() is missing %s — deduping the binding must not drop an expression:\n%s", want, got)
		}
	}
}

// TestLayerRegionPassesEachBindingOnce is the third place the same binding
// list is spelled: the call site. A repeated key in an object literal is
// legal JavaScript but passes the module twice for no reason, and the three
// renderings must agree or the factory receives something it did not
// destructure.
func TestLayerRegionPassesEachBindingOnce(t *testing.T) {
	layers := []preset.Layer{
		{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "next"}, Because: "documented"},
		{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "react-native"}, Because: "documented"},
	}

	got := eslintLayerRegion(layers, "", "\n")

	if !strings.Contains(got, "...dharnessLayer({ plugin: dharnessPlugin, dharnessReactDoctor }),") {
		t.Errorf("eslintLayerRegion() did not dedupe the repeated binding:\n%s", got)
	}
}

// TestOwnedImportSpecifierIsRelative pins what Node's resolver requires and
// a path does not carry on its own. ownedFrom returns filepath.Rel's answer,
// and for a project whose config sits beside .dharness/ that is
// ".dharness/eslint.config.mjs" — which Node reads as a *bare* specifier,
// because an ES module's relative specifier has to begin with "./" or
// "../". It resolves as a package named ".dharness", is not found, and
// ESLint fails to load the config at startup.
//
// fallow's and lefthook's own `extends` take the same path happily, which is
// why one renderer producing it for all three went unnoticed: only the
// JavaScript one is resolved by Node.
func TestOwnedImportSpecifierIsRelative(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}

	got := eslintImportRegion(p, p.Source, nil, jsconfig.ESM, "", "\n")

	if !strings.Contains(got, `from "./.dharness/eslint.config.mjs";`) {
		t.Errorf("eslintImportRegion() does not emit a relative specifier Node can resolve:\n%s", got)
	}
}

// TestOwnedImportSpecifierKeepsAnAscendingPath triangulates the rule above:
// a split layout already begins with "../", which is a relative specifier,
// and prefixing it again would climb one directory too few.
func TestOwnedImportSpecifierKeepsAnAscendingPath(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: filepath.Join(root, "frontend")}

	got := eslintImportRegion(p, p.Source, nil, jsconfig.ESM, "", "\n")

	if !strings.Contains(got, `from "../.dharness/eslint.config.mjs";`) {
		t.Errorf("eslintImportRegion() rewrote an already-relative ascending path:\n%s", got)
	}
}

// TestImportRegionRendersCommonJSDeclarations pins the dialect half of flat
// config support: `npx expo lint` generates a CommonJS eslint.config.js, and
// an `import` statement spliced into one is a SyntaxError.
func TestImportRegionRendersCommonJSDeclarations(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}
	layers := []preset.Layer{{Package: "eslint-config-expo/flat.js", Binding: "dharnessExpo", Because: "documented"}}

	got := eslintImportRegion(p, p.Source, layers, jsconfig.CommonJS, "", "\n")

	for _, want := range []string{
		`const dharnessPlugin = require("dharness-eslint-plugin");`,
		`const dharnessExpo = require("eslint-config-expo/flat.js");`,
		`const dharnessLayer = require("./.dharness/eslint.config.cjs");`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("eslintImportRegion() is missing %s:\n%s", want, got)
		}
	}
	// The marker text itself contains "eslint-import", so the check is for a
	// declaration rather than for the word.
	if strings.Contains(got, "\nimport ") {
		t.Errorf("eslintImportRegion() emitted an ESM import into a CommonJS config:\n%s", got)
	}
}

// TestOwnedConfigIsWrittenInTheProjectsOwnDialect pins the other side of the
// same requirement. The project's config loads .dharness/eslint.config.cjs by
// the mechanism its own dialect gives it, so the owned file has to export
// the way that mechanism reads: a CommonJS config calling require() on a
// file that says `export default` gets a function it cannot call.
func TestOwnedConfigIsWrittenInTheProjectsOwnDialect(t *testing.T) {
	p := project.At(t.TempDir(), t.TempDir())

	esm := ownedEslintConfig(p, nil, jsconfig.ESM)
	if !strings.Contains(esm, "export default function dharnessLayer({ plugin }) {") {
		t.Errorf("ownedEslintConfig() ESM form = %q", esm)
	}

	cjs := ownedEslintConfig(p, nil, jsconfig.CommonJS)
	if !strings.Contains(cjs, "module.exports = function dharnessLayer({ plugin }) {") {
		t.Errorf("ownedEslintConfig() CommonJS form = %q", cjs)
	}
	if strings.Contains(cjs, "export default") {
		t.Errorf("ownedEslintConfig() CommonJS form still carries an ESM export:\n%s", cjs)
	}
}

// TestOneConfigIsIncludedOnce pins the deduplication the shared
// recommended layer forces. Both framework presets contribute react-doctor's
// framework-independent rules, so a repository matching two of them offers
// the identical expression twice, and rendering it twice reads as a bug in a
// file people open.
//
// First occurrence wins, which is the only ordering that is safe to assert:
// dropping a later copy can only matter if something between the two turned
// a rule off that the copy would turn back on, and dharness never needs the
// same config object to do that.
func TestOneConfigIsIncludedOnce(t *testing.T) {
	p := project.At(t.TempDir(), t.TempDir())
	recommended := preset.Layer{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "recommended"}, Because: "documented"}
	layers := []preset.Layer{
		recommended,
		{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "next"}, Because: "documented"},
		recommended,
		{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "react-native"}, Because: "documented"},
	}

	got := ownedEslintConfig(p, layers, jsconfig.ESM)

	if n := strings.Count(got, "dharnessReactDoctor.configs.recommended,"); n != 1 {
		t.Errorf("ownedEslintConfig() included the shared config %d times, want 1:\n%s", n, got)
	}
	for _, want := range []string{"dharnessReactDoctor.configs.next,", `dharnessReactDoctor.configs["react-native"],`} {
		if !strings.Contains(got, want) {
			t.Errorf("ownedEslintConfig() dropped %s while deduping:\n%s", want, got)
		}
	}
}

// TestDedupeKeepsTheFirstOccurrence triangulates the rule above on position:
// the surviving copy is the earlier one, so every later config still layers
// on top of it.
func TestDedupeKeepsTheFirstOccurrence(t *testing.T) {
	p := project.At(t.TempDir(), t.TempDir())
	shared := preset.Layer{Package: "x", Binding: "dharnessX", Because: "documented"}
	layers := []preset.Layer{shared, {Package: "y", Binding: "dharnessY", Because: "documented"}, shared}

	got := ownedEslintConfig(p, layers, jsconfig.ESM)

	if strings.Index(got, "dharnessX,") > strings.Index(got, "dharnessY,") {
		t.Errorf("ownedEslintConfig() kept the later copy, not the first:\n%s", got)
	}
}

// TestCommonJSUnwrapsAnESModuleNamespace pins the interop the Expo sandbox
// found, which no Go test could have: `require()` of an ES module returns
// the module *namespace*, not its default export, so
// `require("eslint-plugin-react-doctor").configs` is undefined and ESLint
// dies with "Cannot read properties of undefined". The same package reached
// through `import` is already the default export.
//
// Measured against eslint-plugin-react-doctor 0.9.12 and
// eslint-config-expo/flat.js 57.0.2: the first comes back with
// Symbol.toStringTag === "Module" and its configs under .default, the second
// is a plain CommonJS config array with no tag at all. Unwrapping only a
// tagged namespace is what keeps both correct.
func TestCommonJSUnwrapsAnESModuleNamespace(t *testing.T) {
	p := project.At(t.TempDir(), t.TempDir())
	layers := []preset.Layer{
		{Package: "eslint-config-expo/flat.js", Binding: "dharnessExpo", Because: "documented"},
		{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "recommended"}, Because: "documented"},
	}

	got := ownedEslintConfig(p, layers, jsconfig.CommonJS)

	if !strings.Contains(got, "const dharnessDefault = (m) =>") {
		t.Errorf("ownedEslintConfig() CommonJS form carries no interop helper:\n%s", got)
	}
	for _, want := range []string{
		"dharnessDefault(dharnessExpo),",
		"dharnessDefault(dharnessReactDoctor).configs.recommended,",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ownedEslintConfig() is missing %s:\n%s", want, got)
		}
	}
}

// TestESMDoesNotCarryTheInteropHelper triangulates the case above: a default
// import is never a module namespace, so the helper can never fire there and
// emitting it would be noise in the file every ESM project opens.
func TestESMDoesNotCarryTheInteropHelper(t *testing.T) {
	p := project.At(t.TempDir(), t.TempDir())
	layers := []preset.Layer{{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "next"}, Because: "documented"}}

	got := ownedEslintConfig(p, layers, jsconfig.ESM)

	if strings.Contains(got, "dharnessDefault") {
		t.Errorf("ownedEslintConfig() ESM form carries the CommonJS interop helper:\n%s", got)
	}
	if !strings.Contains(got, "dharnessReactDoctor.configs.next,") {
		t.Errorf("ownedEslintConfig() ESM form does not read the config directly:\n%s", got)
	}
}

// TestOwnedEslintConfigIgnoresTheDirectoryDharnessOwns is F4: the first
// error ESLint reported once the layer was finally wired came from
// dharness's own generated file — `dharness/require-jsdoc` firing on the
// `export default function dharnessLayer(...)` this very function writes.
//
// The file's own header says dharness rewrites it, so any JSDoc a user adds
// is gone on the next sync. A rule nobody can satisfy is worse than no rule:
// the layer ignores the directory it owns instead. That also covers whatever
// else lands in .dharness/ later, which emitting one JSDoc comment would
// not.
//
// It is the array's first element and carries nothing but `ignores`, which
// is what makes ESLint read it as a global ignore rather than as
// configuration for matched files.
func TestOwnedEslintConfigIgnoresTheDirectoryDharnessOwns(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}

	got := ownedEslintConfig(p, nil, jsconfig.ESM)

	want := fmt.Sprintf("    { ignores: [%q] },\n", project.Dir+"/**")
	if !strings.Contains(got, want) {
		t.Errorf("ownedEslintConfig() does not ignore the directory it owns, want %s:\n%s", want, got)
	}
	if !strings.Contains(got, "return [\n"+want) {
		t.Errorf("the ignore is not the array's first element:\n%s", got)
	}
}

// TestOwnedEslintConfigOmitsTheIgnoreOutsideTheEslintBasePath is the split
// layout: the project's ESLint config lives with package.json and the owned
// directory sits at the repository root, so the pattern would have to climb
// out of ESLint's base path — which ESLint does not accept, and does not
// need, because nothing above that path is linted in the first place.
func TestOwnedEslintConfigOmitsTheIgnoreOutsideTheEslintBasePath(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "frontend")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	p := project.Project{Root: root, Source: source}

	got := ownedEslintConfig(p, nil, jsconfig.ESM)

	if strings.Contains(got, "ignores:") {
		t.Errorf("ownedEslintConfig() emitted an ignore pattern that climbs out of the base path:\n%s", got)
	}
}

// TestOwnedEslintFileNameCarriesItsDialect is F5/C4: the generated file was
// always called eslint.config.js, whatever was written inside it.
//
// In a Next.js project — package.json with no "type", which is the norm —
// that means ESM syntax in a .js file, and Node prints
// MODULE_TYPELESS_PACKAGE_JSON on every ESLint run, which for an adopted
// project is every gated commit. Node's own remedy, adding "type": "module"
// to package.json, is a far larger change than the warning warrants and is
// wrong for Next.js.
//
// The extension answers instead, and it also closes a case that was broken
// rather than noisy: module.exports in a .js file inside a package.json that
// *does* declare "type": "module" is a SyntaxError, not a warning.
func TestOwnedEslintFileNameCarriesItsDialect(t *testing.T) {
	if got := ownedEslintName(jsconfig.ESM); got != "eslint.config.mjs" {
		t.Errorf("ownedEslintName(ESM) = %q, want eslint.config.mjs", got)
	}
	if got := ownedEslintName(jsconfig.CommonJS); got != "eslint.config.cjs" {
		t.Errorf("ownedEslintName(CommonJS) = %q, want eslint.config.cjs", got)
	}
}

// TestOwnedFilesStepRemovesTheLegacyOwnedEslintConfig covers the upgrade: a
// project adopted before F5 carries .dharness/eslint.config.js, and the
// reference in its own config is rewritten to the new name by the marked
// region. Leaving the old file behind would commit a config nothing imports.
func TestOwnedFilesStepRemovesTheLegacyOwnedEslintConfig(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}
	legacy := filepath.Join(root, project.Dir, ownedEslintLegacyName)
	if err := os.MkdirAll(filepath.Join(root, project.Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	writeStepFixtureFile(t, filepath.Join(root, project.Dir), ownedEslintLegacyName, "// written by an older dharness\n")

	if _, err := (ownedFilesStep{}).Apply(p, &Writer{}, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Errorf("Apply() left %s behind; nothing imports it any more", ownedEslintLegacyName)
	}
	if _, err := os.Stat(filepath.Join(root, project.Dir, ownedEslintName(jsconfig.ESM))); err != nil {
		t.Errorf("Apply() did not write the dialect-named file: %v", err)
	}
}

// TestOwnedFilesStepRestoresTheLegacyFileOnRollback keeps the removal inside
// the same transaction as every other write: a run that fails later put the
// repository back as it found it, and a deleted file is not an exception to
// that.
func TestOwnedFilesStepRestoresTheLegacyFileOnRollback(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Root: root, Source: root}
	legacy := filepath.Join(root, project.Dir, ownedEslintLegacyName)
	if err := os.MkdirAll(filepath.Join(root, project.Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	writeStepFixtureFile(t, filepath.Join(root, project.Dir), ownedEslintLegacyName, "// written by an older dharness\n")

	w := &Writer{}
	if _, err := (ownedFilesStep{}).Apply(p, w, io.Discard); err != nil {
		t.Fatalf("Apply() = %v", err)
	}
	if err := w.Undo(); err != nil {
		t.Fatalf("Undo() = %v", err)
	}

	raw, err := os.ReadFile(legacy)
	if err != nil {
		t.Fatalf("Undo() did not restore the legacy file: %v", err)
	}
	if string(raw) != "// written by an older dharness\n" {
		t.Errorf("Undo() restored %q, want the bytes it found", raw)
	}
}

// TestContributedLayersDropsWhatTheProjectAlreadySpreads is the duplication
// the splice created once jsconfig learned create-next-app's shape.
//
// The scaffolder's config spreads eslint-config-next/core-web-vitals and
// eslint-config-next/typescript itself. The nextjs preset contributes the
// same two packages, so the wired result imported each one twice under two
// names and spread both — the framework's whole config applied twice, in a
// file dharness had just edited.
//
// dharness contributes what is missing, not what is already there. That
// keeps the fix inside what dharness owns: nothing of the project's is
// rewritten, and the marked regions stay the only bytes this tool touches.
func TestContributedLayersDropsWhatTheProjectAlreadySpreads(t *testing.T) {
	config := []byte(`import { defineConfig } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";

const eslintConfig = defineConfig([...nextVitals]);
export default eslintConfig;
`)
	layers := []preset.Layer{
		{Package: "eslint-config-next/core-web-vitals", Binding: "dharnessNext", Spread: true},
		{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor"},
	}

	got := contributedLayers(project.Project{}, layers, config)

	if len(got) != 1 || got[0].Package != "eslint-plugin-react-doctor" {
		t.Errorf("contributedLayers() = %v, want only the layer the project does not already have", got)
	}
}

// TestContributedLayersIgnoresDharnessOwnImportRegion is what keeps the
// filter from oscillating. dharness's own marked region imports every layer
// it contributes, so reading the file back without excluding that region
// would drop every layer on the second run and re-add them on the third.
func TestContributedLayersIgnoresDharnessOwnImportRegion(t *testing.T) {
	config := []byte(eslintImportBegin + `
import dharnessPlugin from "dharness-eslint-plugin";
import dharnessNext from "eslint-config-next/core-web-vitals";
` + eslintImportEnd + `

export default [];
`)
	layers := []preset.Layer{{Package: "eslint-config-next/core-web-vitals", Binding: "dharnessNext", Spread: true}}

	if got := contributedLayers(project.Project{}, layers, config); len(got) != 1 {
		t.Errorf("contributedLayers() = %v, want the layer kept: dharness's own import is not the project's", got)
	}
}

// TestContributedLayersKeepsADifferentSubpath pins the comparison at the
// specifier rather than the package. eslint-config-next and
// eslint-config-next/core-web-vitals are different configs — the bare one is
// the weaker base — so a project spreading one has not already got the
// other.
func TestContributedLayersKeepsADifferentSubpath(t *testing.T) {
	config := []byte("import next from \"eslint-config-next\";\nexport default [...next];\n")
	layers := []preset.Layer{{Package: "eslint-config-next/core-web-vitals", Binding: "dharnessNext", Spread: true}}

	if got := contributedLayers(project.Project{}, layers, config); len(got) != 1 {
		t.Errorf("contributedLayers() = %v, want the subpath kept", got)
	}
}

// TestContributedLayersFoldsTheJSExtension is the other half of the subpath
// rule, and the reason contributedLayers survived the Expo specifier gaining
// ".js". dharness contributes "eslint-config-expo/flat.js" because Node ESM
// refuses the bare subpath as a directory import; `npx expo lint` generates
// `require("eslint-config-expo/flat")`, and CommonJS resolves both spellings
// to the same file — measured on 57.0.2, the two requires return the
// identical instance.
//
// Compared literally, the project would stop looking like it already had the
// config and the whole thing would come back a second time in a file that
// already spreads it.
func TestContributedLayersFoldsTheJSExtension(t *testing.T) {
	config := []byte("const expoConfig = require('eslint-config-expo/flat');\nmodule.exports = [expoConfig];\n")
	layers := []preset.Layer{{Package: "eslint-config-expo/flat.js", Binding: "dharnessExpo", Spread: true}}

	if got := contributedLayers(project.Project{}, layers, config); len(got) != 0 {
		t.Errorf("contributedLayers() = %v, want the layer dropped: require() resolves both spellings to one file", got)
	}
}

// TestContributedLayersFoldsNothingButJS holds the fold to the one extension
// it is true for. require() appends ".js" to a specifier written without
// one, so those two spellings are provably one module; it does not append
// ".mjs", so "X/foo" and "X/foo.mjs" are different files and folding them
// would drop a layer the project has not got.
func TestContributedLayersFoldsNothingButJS(t *testing.T) {
	config := []byte("import base from \"eslint-config-example/flat\";\nexport default [...base];\n")
	layers := []preset.Layer{{Package: "eslint-config-example/flat.mjs", Binding: "dharnessExample", Spread: true}}

	if got := contributedLayers(project.Project{}, layers, config); len(got) != 1 {
		t.Errorf("contributedLayers() = %v, want the layer kept: .mjs is not what require() would have resolved", got)
	}
}

// eslintPrintConfigStub seams runner.Run so a probe answers with the plugin
// list a real `eslint --print-config` would print, in ESLint's own
// "key:name@version" shape.
func eslintPrintConfigStub(t *testing.T, plugins ...string) {
	t.Helper()
	resetPluginProbeForTest()
	t.Cleanup(resetPluginProbeForTest)
	t.Cleanup(runner.SetForTest(func(_ runner.Command, stdout, _ io.Writer) error {
		resolved := struct {
			Plugins []string `json:"plugins"`
		}{Plugins: plugins}
		return json.NewEncoder(stdout).Encode(resolved)
	}))
}

// eslintProject is the fixture the withdrawal tests share: a JS project with
// a local ESLint and a flat config carrying whatever src says.
func eslintProject(t *testing.T, src string) project.Project {
	t.Helper()
	root := t.TempDir()
	for name, contents := range map[string]string{
		"package.json":      `{"name":"x"}`,
		"package-lock.json": `{"lockfileVersion":3}`,
		"eslint.config.js":  src,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	binary := filepath.Join(root, "node_modules", ".bin", "eslint")
	if runtime.GOOS == "windows" {
		binary += ".cmd"
	}
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return project.Project{Root: root, Source: root}
}

// reactDoctorLayers is the pair every framework preset contributes, reduced
// to what the withdrawal rule reads.
// The withdrawable layer sits in the middle on purpose: a rule that stopped
// at it rather than skipping it would produce the same list as one that
// skipped it if it were last, and the two are not the same rule.
func reactDoctorLayers() []preset.Layer {
	return []preset.Layer{
		{Package: "eslint-config-expo/flat.js", Binding: "dharnessExpo", Spread: true, Because: "documented"},
		{Package: "eslint-plugin-react-doctor", Binding: "dharnessReactDoctor", Accessor: []string{"configs", "recommended"}, Registers: "react-doctor", Because: "documented"},
		{Package: "eslint-config-next/typescript", Binding: "dharnessNextTypeScript", Spread: true, Because: "documented"},
	}
}

// TestContributedLayersWithdrawsAPluginTheProjectAlreadyRegisters is the
// defect this rule exists for. Flat config refuses one plugin key
// registered twice from two instances, and a project that already loads
// react-doctor through another package makes dharness's copy the second
// one. Contributing it anyway produces a config ESLint cannot load at all,
// which is strictly worse than contributing everything else.
//
// The Expo layer stays. It registers four plugins and is still a
// framework's environment rather than one plugin's rules, which is what
// Registers being empty on it says.
func TestContributedLayersWithdrawsAPluginTheProjectAlreadyRegisters(t *testing.T) {
	eslintPrintConfigStub(t, "@", "react-doctor:react-doctor@0.7.4", "react")
	p := eslintProject(t, "import dlinter from \"dlinter-ts-react\";\nexport default [...dlinter];\n")

	got := contributedLayers(p, reactDoctorLayers(), []byte("import dlinter from \"dlinter-ts-react\";\n"))

	if len(got) != 2 {
		t.Fatalf("contributedLayers() = %v, want the react-doctor layer withdrawn and both framework layers kept", got)
	}
	if got[0].Package != "eslint-config-expo/flat.js" || got[1].Package != "eslint-config-next/typescript" {
		t.Errorf("contributedLayers() = %v, want withdrawal to skip the layer rather than stop at it", got)
	}
}

// TestContributedLayersKeepsWhatDharnessItselfRegistered is the half that
// makes the answer stable across runs. On the second sync the plugin is in
// the resolved list because dharness put it there, and withdrawing it would
// drop every react-doctor layer on run two and re-add them on run three.
//
// Read off dharness's own import region rather than remembered: the region
// names what dharness contributed last time, and the config having resolved
// at all proves there was no collision.
func TestContributedLayersKeepsWhatDharnessItselfRegistered(t *testing.T) {
	eslintPrintConfigStub(t, "@", "react-doctor:react-doctor@0.9.12")
	wired := eslintImportBegin + "\nimport dharnessReactDoctor from \"eslint-plugin-react-doctor\";\n" + eslintImportEnd + "\n\nexport default [];\n"
	p := eslintProject(t, wired)

	got := contributedLayers(p, reactDoctorLayers(), []byte(wired))

	if len(got) != 3 {
		t.Errorf("contributedLayers() = %v, want every layer kept: dharness registered that plugin itself", got)
	}
}

// TestContributedLayersWithdrawsNothingWhenTheConfigCannotResolve holds the
// order between this rule and eslintExtendsStep's own check. A config ESLint
// cannot load reports no plugins at all, and withdrawing on that would be
// guessing at which registration was the problem — the step's failure is
// what speaks instead.
func TestContributedLayersWithdrawsNothingWhenTheConfigCannotResolve(t *testing.T) {
	resetPluginProbeForTest()
	t.Cleanup(resetPluginProbeForTest)
	t.Cleanup(runner.SetForTest(func(runner.Command, io.Writer, io.Writer) error {
		return errors.New("exit status 2")
	}))
	p := eslintProject(t, "export default [];\n")

	if got := contributedLayers(p, reactDoctorLayers(), []byte("export default [];\n")); len(got) != 3 {
		t.Errorf("contributedLayers() = %v, want everything contributed when nothing was measured", got)
	}
}

// TestContributedLayersWithdrawsNothingWithoutESLint is the absence row, the
// same shape every other measurement in this package uses: no local binary
// is no measurement and never a silent reduction (§20).
func TestContributedLayersWithdrawsNothingWithoutESLint(t *testing.T) {
	var commands []runner.Command
	resetPluginProbeForTest()
	t.Cleanup(resetPluginProbeForTest)
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, _, _ io.Writer) error {
		commands = append(commands, cmd)
		return nil
	}))

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "eslint.config.js"), []byte("export default [];\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := project.Project{Root: root, Source: root}

	if got := contributedLayers(p, reactDoctorLayers(), []byte("export default [];\n")); len(got) != 3 {
		t.Errorf("contributedLayers() = %v, want everything contributed with no ESLint to ask", got)
	}
	if len(commands) != 0 {
		t.Errorf("contributedLayers() ran %d commands with no local binary, want 0", len(commands))
	}
}

// TestRegisteredPluginsReadsOnlyTheKey pins what is read out of ESLint's
// JSON. Entries are "key:name@version" — the key is what flat config
// refuses to see twice, and the name and version after it identify the
// build, which is a different question this rule does not ask.
func TestRegisteredPluginsReadsOnlyTheKey(t *testing.T) {
	eslintPrintConfigStub(t, "@", "import:eslint-plugin-import@2.32.0", "react", "react-doctor:react-doctor@0.9.12")
	p := eslintProject(t, "export default [];\n")

	keys := registeredPlugins(p)

	for _, want := range []string{"@", "import", "react", "react-doctor"} {
		if _, ok := keys[want]; !ok {
			t.Errorf("registeredPlugins() = %v, want it to carry %q", keys, want)
		}
	}
	if _, ok := keys["react-doctor:react-doctor@0.9.12"]; ok {
		t.Error("registeredPlugins() kept the whole entry as a key, want the key before the colon")
	}
	// The build after the colon is kept as the value: the withdrawal note
	// names it, and it is the same read that decided the withdrawal.
	if keys["react-doctor"] != "react-doctor@0.9.12" {
		t.Errorf("registeredPlugins()[%q] = %q, want the build ESLint reported", "react-doctor", keys["react-doctor"])
	}
}

// eslintPrintConfigPerFile seams runner.Run so each probed path gets its own
// plugin list, which is the only way to express what a real flat config
// does: a plugin registered under files ["**/*.ts", "**/*.tsx"] is in the
// config resolved for a .tsx file and absent from the one resolved for the
// .mjs config file beside it.
func eslintPrintConfigPerFile(t *testing.T, byFile map[string][]string) {
	t.Helper()
	resetPluginProbeForTest()
	t.Cleanup(resetPluginProbeForTest)
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, _ io.Writer) error {
		file := cmd.Args[len(cmd.Args)-1]
		resolved := struct {
			Plugins []string `json:"plugins"`
		}{Plugins: byFile[file]}
		return json.NewEncoder(stdout).Encode(resolved)
	}))
}

// TestContributedLayersWithdrawsAPluginScopedToOneExtension is the defect
// 1.7.3 shipped. A plugin redefinition is scoped to the configs that apply
// to one file, so a project registering react-doctor under files
// ["**/*.ts", "**/*.tsx"] — which is how dlinter-ts-react registers it —
// does not register it in the config resolved for the .mjs config file
// beside those sources.
//
// 1.7.3 asked exactly that one file, saw no registration, contributed the
// layer, and left the verifier to find the collision the detector had just
// been told about in another form. Measured on the reporting project:
// --print-config on eslint.config.mjs returns ["@"] and on a .tsx returns
// ["@", "react-doctor:react-doctor@0.7.4"].
//
// The two questions have to be asked over the same paths, which is what
// this holds.
func TestContributedLayersWithdrawsAPluginScopedToOneExtension(t *testing.T) {
	root := t.TempDir()
	writeNestedFixtureFile(t, filepath.Join(root, "src"), "screen.tsx", "")
	writeGoldenFixtureFile(t, root, "package.json", `{"name":"x"}`)
	writeGoldenFixtureFile(t, root, "package-lock.json", `{"lockfileVersion":3}`)
	writeGoldenFixtureFile(t, root, "eslint.config.mjs", "export default [];\n")
	writeLocalESLintBinary(t, root)

	// The config file's own extension reports nothing, exactly as measured.
	eslintPrintConfigPerFile(t, map[string][]string{
		"eslint.config.mjs": {"@"},
		"src/screen.tsx":    {"@", "react-doctor:react-doctor@0.7.4"},
	})

	p := project.Project{Root: root, Source: root}
	got := contributedLayers(p, reactDoctorLayers(), []byte("export default [];\n"))

	for _, layer := range got {
		if layer.Registers == "react-doctor" {
			t.Errorf("contributedLayers() kept %v; the project registers that plugin for .tsx, and the config file alone cannot see it", layer)
		}
	}
	if len(got) != 2 {
		t.Errorf("contributedLayers() = %v, want the two framework layers kept", got)
	}
}

// TestRegisteredPluginsAsksEveryProbePath pins the mechanism behind it: the
// answer is the union over the same paths eslintExtendsStep's own check
// asks about, because a collision on any file dharness would lint is a
// config that does not load.
func TestRegisteredPluginsAsksEveryProbePath(t *testing.T) {
	root := t.TempDir()
	writeNestedFixtureFile(t, filepath.Join(root, "src"), "screen.tsx", "")
	writeNestedFixtureFile(t, filepath.Join(root, "src"), "thing.ts", "")
	writeGoldenFixtureFile(t, root, "eslint.config.mjs", "export default [];\n")
	writeLocalESLintBinary(t, root)

	var asked []string
	resetPluginProbeForTest()
	t.Cleanup(resetPluginProbeForTest)
	t.Cleanup(runner.SetForTest(func(cmd runner.Command, stdout, _ io.Writer) error {
		file := cmd.Args[len(cmd.Args)-1]
		asked = append(asked, file)
		plugins := []string{"@"}
		if file == "src/screen.tsx" {
			plugins = append(plugins, "react-doctor:react-doctor@0.7.4")
		}
		return json.NewEncoder(stdout).Encode(struct {
			Plugins []string `json:"plugins"`
		}{Plugins: plugins})
	}))

	keys := registeredPlugins(project.Project{Root: root, Source: root})

	if _, ok := keys["react-doctor"]; !ok {
		t.Errorf("registeredPlugins() = %v, want the key only one probed path reports", keys)
	}
	if len(asked) < 3 {
		t.Errorf("registeredPlugins() asked about %v, want one path per source extension", asked)
	}
}

// TestOwnedEslintConfigScopesTheRulesBlockToRecognizedSources is the guard
// for the silence this closes: a flat-config object with no `files` applies
// only where the consumer's own matchers already reach, so in a project whose
// matcher covers `.ts` and not `.tsx` the owned rules never ran on `.tsx` —
// ESLint reported nothing and exited 0.
//
// The block declares dharness's own matchers instead, and they are pinned
// here as literals rather than recomputed from project.SourceExtensions: this
// test is the second reader of that list, and recomputing it would make the
// assertion agree with the generator by construction.
//
// The per-letter character classes are what makes each glob as
// case-insensitive as project.IsSourceFile. Flat-config globs match
// case-sensitively — measured against ESLint 10.11.0, where
// `files: ["**/*.tsx"]` reports "File ignored because no matching
// configuration was supplied" for src/Upper.TSX and exits 0 — while
// IsSourceFile lower-cases the extension before comparing it.
func TestOwnedEslintConfigScopesTheRulesBlockToRecognizedSources(t *testing.T) {
	p := project.At(t.TempDir(), t.TempDir())

	got := ownedEslintConfig(p, nil, jsconfig.ESM)

	want := "    {\n" +
		"      // dharness's own source matchers, case-folded because flat-config\n" +
		"      // globs are case-sensitive and IsSourceFile's extension check is not.\n" +
		"      files: [\n" +
		"        \"**/*.[tT][sS]\",\n" +
		"        \"**/*.[tT][sS][xX]\",\n" +
		"        \"**/*.[jJ][sS]\",\n" +
		"        \"**/*.[jJ][sS][xX]\",\n" +
		"        \"**/*.[mM][tT][sS]\",\n" +
		"        \"**/*.[cC][tT][sS]\",\n" +
		"        \"**/*.[mM][jJ][sS]\",\n" +
		"        \"**/*.[cC][jJ][sS]\",\n" +
		"      ],\n" +
		"      plugins: { dharness: plugin },\n"
	if !strings.Contains(got, want) {
		t.Errorf("ownedEslintConfig() does not scope the rules block to dharness's own source matchers.\nwant:\n%s\ngot:\n%s", want, got)
	}
}
