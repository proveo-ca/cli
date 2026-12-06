// SPEC: _spec/tests/testing-strategy.puml
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"

	"github.com/proveo-ca/proveo/internal/sbx"
	"github.com/proveo-ca/proveo/internal/ui"
)

var exactSBXVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func validSBXVersion(version string) bool { return exactSBXVersion.MatchString(version) }

func selectSBX(want string, required bool) (func(), string, error) {
	if want != "" && !validSBXVersion(want) {
		return nil, "", fmt.Errorf("invalid sbx version %q; use X.Y.Z", want)
	}
	if want != "" && sbx.Older(want, sbx.MinVersion) {
		return nil, "", fmt.Errorf("sbx %s is older than the supported minimum %s", want, sbx.MinVersion)
	}
	bin, err := exec.LookPath(sbx.Binary)
	var version string
	if err == nil {
		bin, err = filepath.Abs(bin)
		if err == nil {
			version, err = sbx.VersionAt(bin)
		}
	}
	if want != "" && (err != nil || version != want) {
		bin, err = cachedSBX(want)
		if err == nil {
			version, err = sbx.VersionAt(bin)
			if err == nil && version != want {
				err = fmt.Errorf("staged sbx reports %s, wanted %s", version, want)
			}
		}
	}
	if err != nil {
		if !required && want == "" && errors.Is(err, exec.ErrNotFound) {
			return func() {}, "", nil
		}
		return nil, "", fmt.Errorf("resolve E2E sbx: %w", err)
	}
	if required || want != "" {
		if sbx.Older(version, sbx.MinVersion) {
			return nil, "", fmt.Errorf("sbx %s is older than the supported minimum %s", version, sbx.MinVersion)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, bin, "ls").CombinedOutput(); err != nil {
			return nil, "", fmt.Errorf("sbx %s (%s) cannot list sandboxes: %w\n%s", version, bin, err, out)
		}
	}
	if note := sbx.UnverifiedNote(version); note != "" {
		ui.Warnf("%s", note)
	}
	prev := os.Getenv("PATH")
	if err := os.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+prev); err != nil {
		return nil, "", err
	}
	return func() { _ = os.Setenv("PATH", prev) }, version, nil
}

func cachedSBX(version string) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	root := filepath.Join(cache, "proveo", "e2e-sbx")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	prefix := filepath.Join(root, version)
	bin := filepath.Join(prefix, "bin", sbx.Binary)
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	stage, err := os.MkdirTemp(root, ".install-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	candidate, err := stageSBX(version, stage)
	if err != nil {
		return "", err
	}
	if got, err := sbx.VersionAt(candidate); err != nil || got != version {
		return "", fmt.Errorf("staged sbx reported %q, wanted %s (probe: %v)", got, version, err)
	}
	if err := os.Rename(filepath.Join(stage, "prefix"), prefix); err != nil {
		if _, statErr := os.Stat(bin); statErr != nil {
			return "", err
		}
	}
	return bin, nil
}

func stageSBX(version, dir string) (string, error) {
	plan, err := sbx.PlanFor(sbx.DetectHost(), filepath.Join(dir, "prefix"), dir)
	if err != nil {
		return "", err
	}
	if plan.Bin == "" {
		return "", fmt.Errorf("no run-local sbx archive for this platform; put sbx %s on PATH", version)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	tag := "v" + version
	base := "https://api.github.com/repos/" + sbx.ReleaseRepo + "/releases/tags/"
	var release struct {
		Assets []struct {
			Name   string
			Digest string
		}
	}
	err = readSBXRelease(ctx, base+tag, func(body io.Reader) error {
		return json.NewDecoder(io.LimitReader(body, 4<<20)).Decode(&release)
	})
	if err != nil {
		return "", err
	}
	for _, asset := range release.Assets {
		if asset.Name != plan.Asset || asset.Digest == "" {
			continue
		}
		url := "https://github.com/" + sbx.ReleaseRepo + "/releases/download/" + tag + "/" + plan.Asset
		err = readSBXRelease(ctx, url, func(body io.Reader) error {
			file, err := os.Create(filepath.Join(dir, plan.Asset))
			if err != nil {
				return err
			}
			hash := sha256.New()
			_, err = io.Copy(io.MultiWriter(file, hash), body)
			if err := errors.Join(err, file.Close()); err != nil {
				return err
			}
			if asset.Digest != fmt.Sprintf("sha256:%x", hash.Sum(nil)) {
				return fmt.Errorf("sbx %s archive digest mismatch", version)
			}
			return nil
		})
		if err != nil {
			return "", err
		}
		for _, step := range plan.Steps {
			if filepath.Base(step.Argv[0]) == "install.sh" {
				profile := filepath.Join(filepath.Dir(step.Argv[0]), "apparmor-profile")
				if err := os.Remove(profile); err != nil && !errors.Is(err, os.ErrNotExist) {
					return "", err
				}
			}
			cmd := exec.CommandContext(ctx, step.Argv[0], step.Argv[1:]...)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), step.Env...)
			if out, err := cmd.CombinedOutput(); err != nil {
				return "", fmt.Errorf("%s: %w\n%s", step.What, err, out)
			}
		}
		return plan.Bin, nil
	}
	return "", fmt.Errorf("sbx %s has no %s with a published digest", version, plan.Asset)
}

func readSBXRelease(ctx context.Context, url string, read func(io.Reader) error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %s", url, res.Status)
	}
	return read(res.Body)
}
