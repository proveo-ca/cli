// SPEC: _spec/internal/vals/best-models.puml
package vals

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// feedServer serves body with an ETag, answers a matching If-None-Match with 304, and counts requests.
func feedServer(t *testing.T, body []byte, status int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func loaderAt(dir, url string, now *time.Time) Loader {
	return Loader{Dir: dir, URL: url, Client: http.DefaultClient, Now: func() time.Time { return *now }, Getenv: func(string) string { return "" }}
}

// fresher is the snapshot with a later Vals Index date, so a test can tell a fetched copy from the embedded one.
func fresher() []byte {
	const block = "- Page: https://www.vals.ai/benchmarks/vals_index\n- Category: Index\n- Updated: "
	return []byte(strings.Replace(string(Snapshot()), block+"2026-11-25", block+"2026-12-01", 1))
}

func valsIndexDate(t *testing.T, f Feed) string {
	t.Helper()
	b, ok := f.Current(ValsIndex)
	if !ok {
		t.Fatal("no Vals Index")
	}
	return b.Updated
}

func TestTheFeedIsFetchedAtMostOnceADay(t *testing.T) {
	srv, hits := feedServer(t, fresher(), http.StatusOK)
	dir, now := t.TempDir(), time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	l := loaderAt(dir, srv.URL, &now)
	if f := l.Load(context.Background()); f.Source != SourceFetched || valsIndexDate(t, f) != "2026-12-01" {
		t.Fatalf("first load = %s %s; want a fetched copy", f.Source, valsIndexDate(t, f))
	}
	now = now.Add(23 * time.Hour)
	if f := l.Load(context.Background()); f.Source != SourceCache || hits.Load() != 1 {
		t.Errorf("a load within 24 h = %s after %d requests; want the cache and no request", f.Source, hits.Load())
	}
	now = now.Add(2 * time.Hour)
	if f := l.Load(context.Background()); f.Source != SourceCache || hits.Load() != 2 || valsIndexDate(t, f) != "2026-12-01" {
		t.Errorf("a load after 24 h = %s after %d requests; want one conditional request answered 304", f.Source, hits.Load())
	}
	now = now.Add(time.Hour)
	if l.Load(context.Background()); hits.Load() != 2 {
		t.Errorf("a 304 did not renew the day: %d requests", hits.Load())
	}
}

func TestAFailedFetchKeepsTheLastGoodCopy(t *testing.T) {
	good, _ := feedServer(t, fresher(), http.StatusOK)
	down, hits := feedServer(t, nil, http.StatusBadGateway)
	dir, now := t.TempDir(), time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	loaderAt(dir, good.URL, &now).Load(context.Background())
	now = now.Add(25 * time.Hour)
	l := loaderAt(dir, down.URL, &now)
	if f := l.Load(context.Background()); f.Source != SourceCache || valsIndexDate(t, f) != "2026-12-01" {
		t.Errorf("a failed fetch = %s %s; want the cached copy", f.Source, valsIndexDate(t, f))
	}
	now = now.Add(30 * time.Minute)
	if l.Load(context.Background()); hits.Load() != 1 {
		t.Errorf("a failure retried within the hour: %d requests", hits.Load())
	}
	now = now.Add(31 * time.Minute)
	if l.Load(context.Background()); hits.Load() != 2 {
		t.Errorf("a failure did not retry after an hour: %d requests", hits.Load())
	}
}

func TestAFeedMissingABoardNeverReplacesTheCache(t *testing.T) {
	good, _ := feedServer(t, fresher(), http.StatusOK)
	broken, _ := feedServer(t, []byte("## Vals Index\n- Category: Index\n- Updated: 2027-01-01\nTop 1 by Accuracy:\n1. [A](https://www.vals.ai/models/anthropic_a): 1%\n"), http.StatusOK)
	dir, now := t.TempDir(), time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	loaderAt(dir, good.URL, &now).Load(context.Background())
	now = now.Add(25 * time.Hour)
	if f := loaderAt(dir, broken.URL, &now).Load(context.Background()); f.Source != SourceCache || valsIndexDate(t, f) != "2026-12-01" {
		t.Errorf("a feed without Terminal-Bench = %s %s; want the last good copy", f.Source, valsIndexDate(t, f))
	}
	if b, _ := os.ReadFile(filepath.Join(dir, cacheFile)); !strings.Contains(string(b), "Terminal-Bench 4.0") {
		t.Error("the refused feed overwrote the cache")
	}
}

func TestWithNoCacheAndNoNetworkTheSnapshotAnswers(t *testing.T) {
	down, _ := feedServer(t, nil, http.StatusServiceUnavailable)
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if f := loaderAt(t.TempDir(), down.URL, &now).Load(context.Background()); f.Source != SourceSnapshot || valsIndexDate(t, f) != "2026-11-25" {
		t.Errorf("offline first run = %s; want the embedded snapshot", f.Source)
	}
}

func TestTheSwitchKeepsProveoOffTheNetwork(t *testing.T) {
	srv, hits := feedServer(t, fresher(), http.StatusOK)
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	l := loaderAt(t.TempDir(), srv.URL, &now)
	l.Getenv = func(k string) string {
		if k == EnvSwitch {
			return "off"
		}
		return ""
	}
	if f := l.Load(context.Background()); f.Source != SourceSnapshot || hits.Load() != 0 {
		t.Errorf("%s=off loaded %s after %d requests; want the snapshot and none", EnvSwitch, f.Source, hits.Load())
	}
}

func TestRefreshRewritesTheSnapshotOnlyWithACompleteFeed(t *testing.T) {
	good, _ := feedServer(t, fresher(), http.StatusOK)
	broken, _ := feedServer(t, []byte("<html>moved</html>"), http.StatusOK)
	path := filepath.Join(t.TempDir(), "llms-full.txt")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Refresh(context.Background(), http.DefaultClient, broken.URL, path); err == nil {
		t.Error("a feed with no boards refreshed the snapshot")
	}
	if b, _ := os.ReadFile(path); string(b) != "old" {
		t.Errorf("a refused refresh wrote %q", b)
	}
	f, err := Refresh(context.Background(), http.DefaultClient, good.URL, path)
	if err != nil || valsIndexDate(t, f) != "2026-12-01" {
		t.Fatalf("refresh = %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != string(fresher()) {
		t.Error("the refreshed snapshot is not the fetched feed")
	}
}
