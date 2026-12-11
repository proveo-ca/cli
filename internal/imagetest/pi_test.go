//go:build image

// SPEC: _spec/defs/pi/pi-harness.puml
package imagetest_test

import (
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/imagetest"
)

func TestImagePi(t *testing.T) {
	img := imagetest.Resolve("pi", "proveo/pi:latest")
	s := imagetest.New(t, img)
	s.Success("Pi and the seed tools run as the agent", img,
		`test "$(id -u)" = 1000 && command -v proveo-seed && command -v proveo-await-seed && pi --version`)
	s.Check("the entrypoint passes --version to the pinned Pi release", func(t *testing.T) {
		want := imagetest.Docker(imagetest.DefaultTimeout, nil, "image", "inspect",
			"--format", `{{index .Config.Labels "proveo.agent.version"}}`, img)
		if !want.OK() || strings.TrimSpace(want.Out) == "" {
			t.Fatalf("read pinned Pi version: %v %s", want.Err, want.Out)
		}
		got := imagetest.Docker(time.Minute, nil, "run", "--rm", "--network", "none",
			"-e", "PROVEO_SEED_PHASE=none", img, "--version")
		if !got.OK() || !strings.HasSuffix(strings.TrimSpace(got.Out), strings.TrimSpace(want.Out)) {
			t.Fatalf("entrypoint did not reach Pi %q: %v\n%s", strings.TrimSpace(want.Out), got.Err, got.Out)
		}
	})
	overlaySwap(s, "pi", img)
}
