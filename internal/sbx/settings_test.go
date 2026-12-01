// SPEC: _spec/cmd/proveo/init-sbx-bootstrap.puml (IMPLICIT SBX SETTINGS)
package sbx

import (
	"errors"
	"slices"
	"testing"
)

func TestInitSettingsTurnOnImagePasteAndRaiseTheVolumeToTheFloor(t *testing.T) {
	for _, tt := range []struct {
		name          string
		paste, volume string
		want          []SettingChange
	}{
		{name: "sbx defaults", paste: "false", volume: "10g", want: []SettingChange{
			{Key: ImagePasteSetting, From: "false", To: "true"}, {Key: DiskVolumeSetting, From: "10g", To: "32g"}}},
		{name: "24g override", paste: "true", volume: "24g", want: []SettingChange{{Key: DiskVolumeSetting, From: "24g", To: "32g"}}},
		{name: "at the floor", paste: "true", volume: "32g"},
		{name: "floor in MiB", paste: "true", volume: "32768m"},
		{name: "larger volume stays", paste: "true", volume: "64g"},
		{name: "unreadable volume", paste: "true", volume: "lots", want: []SettingChange{{Key: DiskVolumeSetting, From: "lots", To: "32g"}}},
		{name: "unset volume", paste: "", volume: "", want: []SettingChange{
			{Key: ImagePasteSetting, To: "true"}, {Key: DiskVolumeSetting, To: "32g"}}},
	} {
		got, err := InitSettings(func(key string) (string, error) {
			return map[string]string{ImagePasteSetting: tt.paste, DiskVolumeSetting: tt.volume}[key], nil
		})
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("%s: InitSettings = %+v, %v; want %+v", tt.name, got, err, tt.want)
		}
	}
	if _, err := InitSettings(func(string) (string, error) { return "", errors.New("no daemon") }); err == nil {
		t.Error("an unreadable sbx must not read as settings to change")
	}
}

func TestSettingValueReadsBoolsAndStrings(t *testing.T) {
	for out, want := range map[string]string{
		`{"key":"clipboard.imagePaste","value":true}`:       "true",
		`{"key":"sandbox.disk.dockerVolume","value":"32g"}`: "32g",
		`{"key":"x","value":""}`:                            "",
	} {
		if got, err := settingValue([]byte(out)); err != nil || got != want {
			t.Errorf("settingValue(%s) = %q, %v; want %q", out, got, err, want)
		}
	}
}
