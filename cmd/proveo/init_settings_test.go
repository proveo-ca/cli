// SPEC: _spec/cmd/proveo/init-sbx-bootstrap.puml (IMPLICIT SBX SETTINGS)
package main

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/proveo-ca/proveo/internal/choiceui"
	"github.com/proveo-ca/proveo/internal/sbx"
)

// TestMain keeps the package off the host's sbx settings: a test that wants a change stubs both.
func TestMain(m *testing.M) {
	sbxSettingGetter = func(string) func(string) (string, error) { return heldSettings }
	setSbxSetting = func(_, key, _ string) error { panic("a test wrote the host's sbx setting " + key) }
	os.Exit(m.Run())
}

func heldSettings(key string) (string, error) {
	return map[string]string{sbx.ImagePasteSetting: "true", sbx.DiskVolumeSetting: "32g"}[key], nil
}

func stubSettings(t *testing.T, held map[string]string, fail string) *[]string {
	t.Helper()
	prevGet, prevSet := sbxSettingGetter, setSbxSetting
	t.Cleanup(func() { sbxSettingGetter, setSbxSetting = prevGet, prevSet })
	var set []string
	sbxSettingGetter = func(string) func(string) (string, error) {
		return func(key string) (string, error) { return held[key], nil }
	}
	setSbxSetting = func(_, key, value string) error {
		if key == fail {
			return errors.New("denied")
		}
		set = append(set, key+" "+value)
		return nil
	}
	return &set
}

func TestInitWritesImagePasteAndTheDockerVolumeWithoutAsking(t *testing.T) {
	set := stubSettings(t, map[string]string{sbx.ImagePasteSetting: "false", sbx.DiskVolumeSetting: "24g"}, "")
	rep := &initReport{}
	steps := applySbx(initDecisions{Install: installSkip}, applyCtx{rep: rep})
	at := slices.IndexFunc(steps, func(s applyStep) bool { return s.label == rowSettings })
	if at < 0 || steps[at].name != "" || at != len(steps)-1 {
		t.Fatalf("the settings step must run last and unlisted: %+v", stepNames(steps))
	}
	if err := steps[at].run(); err != nil {
		t.Fatal(err)
	}
	if want := []string{"clipboard.imagePaste true", "sandbox.disk.dockerVolume 32g"}; !slices.Equal(*set, want) {
		t.Errorf("set %v, want %v", *set, want)
	}
	mark, text := steps[at].outcome()
	if mark != choiceui.MarkDone || text != "clipboard.imagePaste false → true · sandbox.disk.dockerVolume 24g → 32g" {
		t.Errorf("outcome = %v %q", mark, text)
	}
	if plain := applySbx(initDecisions{Install: installSkip}, applyCtx{}); slices.ContainsFunc(plain, func(s applyStep) bool { return s.label == rowSettings }) {
		t.Error("a plan read only for its names asked sbx for settings")
	}
}

func TestASettingSbxRefusesWarnsWithTheCommand(t *testing.T) {
	stubSettings(t, map[string]string{sbx.ImagePasteSetting: "false", sbx.DiskVolumeSetting: "32g"}, sbx.ImagePasteSetting)
	rep := &initReport{}
	s := settingsStep(applyCtx{rep: rep}, func() string { return "sbx" })
	if err := s.run(); err != nil {
		t.Fatalf("a refused setting must not stop init: %v", err)
	}
	if mark, text := s.outcome(); mark != choiceui.MarkNeeds || text != "not changed" {
		t.Errorf("outcome = %v %q, want needs · not changed", mark, text)
	}
	items := rep.about[rowSettings]
	if len(items) != 1 || !items[0].Warn || !strings.Contains(strings.Join(items[0].Detail, "\n"), "settings set clipboard.imagePaste true") {
		t.Errorf("items = %+v, want a warning naming the command", items)
	}
}

func TestTheResultNamesNoSettingsWhenSbxHeldThem(t *testing.T) {
	stubSettings(t, map[string]string{sbx.ImagePasteSetting: "true", sbx.DiskVolumeSetting: "64g"}, "")
	s := settingsStep(applyCtx{rep: &initReport{}}, func() string { return "sbx" })
	if err := s.run(); err != nil {
		t.Fatal(err)
	}
	rec := &initRecord{}
	mark, text := s.result(nil, rec)
	if _, shown := (&initReport{}).stepRow(rec, rowSettings, nil); shown {
		t.Errorf("the result shows sbx settings (%v %q) with nothing changed", mark, text)
	}
}
