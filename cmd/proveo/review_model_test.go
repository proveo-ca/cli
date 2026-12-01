// SPEC: _spec/internal/vals/best-models.puml (WHERE A PICK APPLIES)
package main

import (
	"context"
	"testing"

	"github.com/proveo-ca/proveo/internal/vals"
)

func TestAReviewTakesItsHarnessBestModelUnlessTold(t *testing.T) {
	t.Setenv("PROVEO_STATE_ROOT", t.TempDir())
	t.Setenv(vals.EnvSwitch, "off")
	ctx := context.Background()
	if got := reviewModel(ctx, "claudecode", ""); got != "claude-fable-5-2" {
		t.Errorf("claudecode review = %q; want the snapshot's Terminal-Bench 4.0 leader", got)
	}
	if got := reviewModel(ctx, "claudecode", " claude-opus-5-5 "); got != "claude-opus-5-5" {
		t.Errorf("--model claude-opus-5-5 = %q; an explicit model wins", got)
	}
	if got := reviewModel(ctx, "hermes", ""); got != "" {
		t.Errorf("hermes review = %q; hermes keeps its default", got)
	}
}
