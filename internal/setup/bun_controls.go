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

// BunControls contains the repository's opt-ins for native Bun gate stages.
type BunControls struct {
	Test, Lint, Check bool
}

// ReadBunControls validates the same repository-owned opt-in for sync and check.
// It never starts Bun or writes a setup artifact.
func ReadBunControls(p project.Project) (BunControls, error) {
	raw, err := os.ReadFile(filepath.Join(p.Root, bunControlsManifest))
	if errors.Is(err, os.ErrNotExist) {
		return BunControls{}, nil
	}
	if err != nil {
		return BunControls{}, fmt.Errorf("cannot read Bun controls in %s: %w; make the file readable or remove it", bunControlsManifest, err)
	}

	invalid := fmt.Errorf("Invalid Bun controls in %s: expected a JSON object with only optional booleans %q, %q, and %q; fix or remove %s",
		bunControlsManifest, "test", "lint", "check", bunControlsManifest)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return BunControls{}, invalid
	}

	var controls BunControls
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

	if p.PackageManager != "bun" {
		switch {
		case controls.Test:
			return BunControls{}, fmt.Errorf("Bun tests in %s require a detected Bun project; track its Bun lockfile and use Bun, or set %q to false", bunControlsManifest, "test")
		case controls.Lint || controls.Check:
			return BunControls{}, fmt.Errorf("Bun lint and type checks in %s require a detected Bun project; track its Bun lockfile and use Bun, or set %q and %q to false", bunControlsManifest, "lint", "check")
		}
	}
	if controls.Test && coverageTiersActivated(p) {
		return BunControls{}, fmt.Errorf("Bun tests in %s cannot be combined with managed Vitest coverage (%s); set %q to false or remove %s",
			bunControlsManifest, tiers.ManifestName, "test", bunControlsManifest)
	}
	return controls, nil
}
