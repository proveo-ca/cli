//go:build !windows

// SPEC: _spec/internal/maintain/model-archive.puml
package archive

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCatalogCoversOpenWeightAndArchiveOnlyModels(t *testing.T) {
	docs := read(t, "../../../_spec/model-benchmarks/sources.md")
	base := regexp.MustCompile(`https://huggingface\.co/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)`)
	var want []string
	excluded := make(map[string]bool)
	for _, heading := range []string{"Archive exclusions", "Cards", "Archive-only models"} {
		_, section, found := strings.Cut(docs, "\n## "+heading+"\n")
		if !found {
			t.Fatalf("%s section missing", heading)
		}
		section, _, _ = strings.Cut(section, "\n## ")
		for line := range strings.SplitSeq(section, "\n") {
			if !strings.HasPrefix(line, "| ") || strings.Contains(line, " ref |") {
				continue
			}
			if match := base.FindStringSubmatch(line); len(match) > 0 {
				model := match[1]
				if heading == "Archive exclusions" {
					excluded[model] = true
				} else if !excluded[model] {
					want = append(want, model+"/gguf", model+"/mlx")
				}
			}
		}
	}

	var got []string
	for line := range strings.SplitSeq(read(t, "catalog.tsv"), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 5 {
			t.Fatalf("invalid catalog row %q", line)
		}
		got = append(got, fields[0]+"/"+fields[1])
	}
	slices.Sort(want)
	slices.Sort(got)
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Fatalf("catalog differs from documented archive membership:\ngot  %v\nwant %v", got, want)
	}
}

func TestArchivePlansResumesAndVerifies(t *testing.T) {
	for _, name := range []string{"bash", "curl", "jq", "git"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s unavailable: %v", name, err)
		}
	}
	curl, err := exec.LookPath("curl")
	if err != nil {
		t.Fatal(err)
	}

	const revision = "0123456789012345678901234567890123456789"
	type file struct {
		name, body string
		weight     bool
	}
	files := map[string][]file{
		"example/gguf": {
			{"model-Q4.gguf", "abc123", true},
			{"model-Q8.gguf", "excluded", true},
			{"README.md", "GGUF card", false},
		},
		"example/mlx": {
			{"model.safetensors", "mlx weights", true},
			{"experts/part one.bin", "mlx experts", true},
			{"config.json", "{}", false},
			{"LICENSE", "", false},
		},
	}

	var transfers atomic.Int32
	var resumed atomic.Bool
	var oversized atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for repo, entries := range files {
			switch {
			case r.URL.Path == "/api/models/"+repo+"/revision/"+revision:
				var siblings []map[string]any
				for _, f := range entries {
					entry := map[string]any{"rfilename": f.name, "size": len(f.body)}
					if f.weight {
						entry["lfs"] = map[string]string{"sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(f.body)))}
						if oversized.Load() {
							entry["size"] = int64(3000000000000)
						}
					} else {
						blob := fmt.Sprintf("blob %d\x00%s", len(f.body), f.body)
						entry["blobId"] = fmt.Sprintf("%x", sha1.Sum([]byte(blob)))
					}
					siblings = append(siblings, entry)
				}
				if err := json.NewEncoder(w).Encode(map[string]any{"sha": revision, "gated": false, "siblings": siblings}); err != nil {
					t.Error(err)
				}
				return
			case strings.HasPrefix(r.URL.Path, "/"+repo+"/resolve/"+revision+"/"):
				for _, f := range entries {
					if r.URL.Path != "/"+repo+"/resolve/"+revision+"/"+f.name {
						continue
					}
					transfers.Add(1)
					if f.name == "model-Q4.gguf" {
						resumed.Store(r.Header.Get("Range") == "bytes=3-")
					}
					http.ServeContent(w, r, f.name, time.Time{}, bytes.NewReader([]byte(f.body)))
					return
				}
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)

	working := t.TempDir()
	script := filepath.Join(working, "archive-models.sh")
	write(t, script, read(t, "archive-models.sh"), 0o755)
	write(t, filepath.Join(working, "catalog.tsv"), fmt.Sprintf("base/model\tgguf\texample/gguf\t%s\t-Q4[.]gguf$\nbase/model\tmlx\texample/mlx\t%s\t-\n", revision, revision), 0o644)
	write(t, filepath.Join(working, "curl"), `#!/usr/bin/env bash
args=()
for arg; do
  args+=("${arg/https:\/\/huggingface.co/$ARCHIVE_TEST_ENDPOINT}")
done
exec "$ARCHIVE_TEST_CURL" "${args[@]}"
`, 0o755)
	run := func(args ...string) (string, error) {
		cmd := exec.Command(script, args...)
		cmd.Env = append(os.Environ(), "PATH="+working+string(os.PathListSeparator)+os.Getenv("PATH"),
			"ARCHIVE_TEST_ENDPOINT="+server.URL, "ARCHIVE_TEST_CURL="+curl)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	if got, err := run("--plan"); err != nil ||
		!strings.Contains(got, "gguf total: 15 bytes") ||
		!strings.Contains(got, "mlx total: 24 bytes") ||
		!strings.Contains(got, "Selected: gguf (15 bytes)") || transfers.Load() != 0 {
		t.Fatalf("plan issued downloads or reported wrong bytes: %v\n%s", err, got)
	}

	dest := filepath.Join(working, "archive directory")
	oversized.Store(true)
	if out, err := run("--download", dest); err == nil ||
		!strings.Contains(out, "archive budget") || transfers.Load() != 0 {
		t.Fatalf("oversized download was not rejected: %v\n%s", err, out)
	}
	oversized.Store(false)
	gguf := filepath.Join(dest, "base/model/gguf", revision, "model-Q4.gguf")
	write(t, gguf+".part", "abc", 0o644)
	if out, err := run("--download", dest); err != nil {
		t.Fatalf("download failed: %v\n%s", err, out)
	}
	if !resumed.Load() || transfers.Load() != 2 {
		t.Fatalf("resumed = %v, transfers = %d", resumed.Load(), transfers.Load())
	}
	if got := read(t, gguf); got != "abc123" {
		t.Fatalf("resumed file = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dest, "base/model/mlx")); !os.IsNotExist(err) {
		t.Fatalf("unselected MLX snapshot was downloaded: %v", err)
	}
	manifest := read(t, filepath.Join(dest, "manifest.json"))
	if strings.Contains(manifest, "model-Q8.gguf") || !strings.Contains(manifest, revision) {
		t.Fatalf("unexpected archive manifest: %s", manifest)
	}
	if out, err := run("--download", dest); err != nil || transfers.Load() != 2 {
		t.Fatalf("rerun re-downloaded files or failed: %v\n%s", err, out)
	}

	write(t, gguf, "wrong!", 0o644)
	if out, err := run("--download", dest); err == nil || !strings.Contains(out, "failed verification") {
		t.Fatalf("corrupted file passed verification: %v\n%s", err, out)
	}
	if got := read(t, gguf); got != "wrong!" {
		t.Fatalf("archive replaced the existing file: %q", got)
	}

	mlxDest := filepath.Join(working, "mlx archive")
	if out, err := run("--download", mlxDest, "--format", "mlx"); err != nil || transfers.Load() != 6 {
		t.Fatalf("explicit MLX download failed or downloaded another format: %v\n%s", err, out)
	}
	if got := read(t, filepath.Join(mlxDest, "base/model/mlx", revision, "experts/part one.bin")); got != "mlx experts" {
		t.Fatalf("MLX expert file = %q", got)
	}

	catalog := filepath.Join(working, "catalog.tsv")
	original := read(t, catalog)
	write(t, catalog, original+strings.ReplaceAll(original, "base/model", "base/other"), 0o644)
	if out, err := run("--plan", "--exclude", "base/other"); err != nil ||
		strings.Contains(out, "base/other") || !strings.Contains(out, "Selected: gguf (15 bytes)") {
		t.Fatalf("plan did not exclude both formats for the model: %v\n%s", err, out)
	}
	if out, err := run("--plan", "--exclude", "base/missing"); err == nil ||
		!strings.Contains(out, "unknown excluded model") {
		t.Fatalf("unknown model exclusion was accepted: %v\n%s", err, out)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func write(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}
