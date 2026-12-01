// SPEC: _spec/cmd/proveo/init-sbx-bootstrap.puml (IMPLICIT SBX SETTINGS)
package sbx

import (
	"encoding/json"
	"strconv"
	"time"
)

const (
	ImagePasteSetting = "clipboard.imagePaste"
	// DiskVolumeFloor is the smallest Docker volume init leaves per sandbox; the disk ledger reserves it per instance.
	DiskVolumeFloor = "32g"
)

// SettingChange is one sbx setting init writes: From is what sbx held, "" when unreadable.
type SettingChange struct{ Key, From, To string }

// SettingGetter reads one setting's value through bin, as `sbx settings get --json` prints it.
func SettingGetter(bin string) func(key string) (string, error) {
	return func(key string) (string, error) {
		out, err := boundedWith(4*time.Second, bin, "settings", "get", "--json", key)
		if err != nil {
			return "", err
		}
		return settingValue(out)
	}
}

func settingValue(out []byte) (string, error) {
	var setting struct{ Value json.RawMessage }
	if err := json.Unmarshal(out, &setting); err != nil {
		return "", err
	}
	var shown string
	if json.Unmarshal(setting.Value, &shown) != nil {
		shown = string(setting.Value)
	}
	return shown, nil
}

// InitSettings is what init changes: image paste on, and the Docker volume raised to DiskVolumeFloor; a larger volume stays.
func InitSettings(get func(key string) (string, error)) ([]SettingChange, error) {
	var out []SettingChange
	paste, err := get(ImagePasteSetting)
	if err != nil {
		return nil, err
	}
	if on, err := strconv.ParseBool(paste); err != nil || !on {
		out = append(out, SettingChange{Key: ImagePasteSetting, From: paste, To: "true"})
	}
	volume, err := get(DiskVolumeSetting)
	if err != nil {
		return nil, err
	}
	floor, _ := parseDiskSize(DiskVolumeFloor)
	if size, err := parseDiskSize(volume); err != nil || size < floor {
		out = append(out, SettingChange{Key: DiskVolumeSetting, From: volume, To: DiskVolumeFloor})
	}
	return out, nil
}
