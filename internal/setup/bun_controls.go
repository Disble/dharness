package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Disble/dharness/internal/project"
	"github.com/Disble/dharness/internal/tiers"
)

const bunControlsManifest = "bun-controls.json"

// BunControls contains the effective native Bun gate stages for the repository.
type BunControls struct {
	Test, Lint, Check bool
}

// ReadBunControls resolves the project defaults and repository overrides for
// sync and check. It never starts Bun or writes a setup artifact.
func ReadBunControls(p project.Project) (BunControls, error) {
	raw, err := os.ReadFile(filepath.Join(p.Root, bunControlsManifest))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return BunControls{}, fmt.Errorf("cannot read Bun controls in %s: %w; make the file readable or remove it", bunControlsManifest, err)
	}

	invalid := fmt.Errorf("Invalid Bun controls in %s: expected a JSON object with only optional booleans %q, %q, and %q; fix or remove %s",
		bunControlsManifest, "test", "lint", "check", bunControlsManifest)
	var fields map[string]json.RawMessage
	if err == nil {
		if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
			return BunControls{}, invalid
		}
	}

	isBun := p.PackageManager == "bun"
	// Bun's runner reads Vitest suites but not vitest.config: its aliases,
	// setupFiles and exclude are lost, so a passing suite can fail here.
	controls := BunControls{Test: isBun && !p.DeclaresInTree("vitest"), Lint: isBun, Check: isBun}
	for key, value := range fields {
		if string(value) != "true" && string(value) != "false" {
			return BunControls{}, invalid
		}
		enabled := string(value) == "true"
		switch key {
		case "test":
			controls.Test = enabled
		case "lint":
			controls.Lint = enabled
		case "check":
			controls.Check = enabled
		default:
			return BunControls{}, invalid
		}
	}

	if !isBun {
		switch {
		case controls.Test:
			return BunControls{}, fmt.Errorf("Bun tests in %s require a detected Bun project; track its Bun lockfile and use Bun, or set %q to false", bunControlsManifest, "test")
		case controls.Lint || controls.Check:
			return BunControls{}, fmt.Errorf("Bun lint and type checks in %s require a detected Bun project; track its Bun lockfile and use Bun, or set %q and %q to false", bunControlsManifest, "lint", "check")
		}
	}
	if controls.Test && coverageTiersActivated(p) {
		if _, explicit := fields["test"]; explicit {
			return BunControls{}, fmt.Errorf("Bun tests in %s cannot be combined with managed Vitest coverage (%s); set %q to false or remove %s",
				bunControlsManifest, tiers.ManifestName, "test", bunControlsManifest)
		}
		controls.Test = false
	}
	return controls, nil
}
