package tool

import (
	"fmt"
	"testing"
)

// Each path costs its own length plus the separator and the quotes Windows may
// add, so many short paths cannot overflow a limit the names alone respect.
func TestBunLintSplitsPathsAtTheCommandLineBound(t *testing.T) {
	paths := func(count int) []string {
		var targets []string
		for i := range count {
			targets = append(targets, fmt.Sprintf("%097d", i))
		}
		return targets
	}
	for _, tc := range []struct {
		name    string
		targets []string
		want    int
	}{
		{"no paths", nil, 0},
		{"exactly the bound", paths(60), 1},
		{"one character more", append(paths(59), fmt.Sprintf("%098d", 59)), 2},
		{"a second full invocation", paths(120), 2},
		{"one path more", paths(121), 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := len(BunLint("", tc.targets)); got != tc.want {
				t.Errorf("BunLint() = %d invocations, want %d", got, tc.want)
			}
		})
	}
}
