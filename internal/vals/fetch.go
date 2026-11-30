// SPEC: _spec/internal/vals/best-models.puml (FRESHNESS, SNAPSHOT)
package vals

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// URL is Vals AI's machine-readable leaderboard feed.
const URL = "https://www.vals.ai/llms-full.txt"

// EnvSwitch set to off keeps proveo off the network: cache, then snapshot.
const EnvSwitch = "PROVEO_VALS"

// Where a Feed's text came from.
const (
	SourceFetched  = "vals.ai"
	SourceCache    = "cache"
	SourceSnapshot = "snapshot"
)

const (
	freshFor     = 24 * time.Hour
	retryAfter   = time.Hour
	fetchTimeout = 3 * time.Second
	maxFeedBytes = 4 << 20
	cacheFile    = "llms-full.txt"
	stateFile    = "state.json"
)

// Loader reads the feed through a cache in Dir, asking URL at most once a day.
type Loader struct {
	Dir    string
	URL    string
	Client *http.Client
	Now    func() time.Time
	Getenv func(string) string
}

// NewLoader is a Loader on Vals AI's feed with its cache in dir.
func NewLoader(dir string) Loader {
	return Loader{Dir: dir, URL: URL, Client: http.DefaultClient, Now: time.Now, Getenv: os.Getenv}
}

type state struct {
	Checked time.Time `json:"checked"`
	ETag    string    `json:"etag,omitempty"`
}

// Load is the freshest complete feed it can reach: a fetch when the cache is a day old, else the cache, else the snapshot.
func (l Loader) Load(ctx context.Context) Feed {
	st := l.readState()
	cached, haveCache := l.readCache()
	switch {
	case strings.EqualFold(strings.TrimSpace(l.Getenv(EnvSwitch)), "off"):
	case l.Now().Sub(st.Checked) < freshFor:
	default:
		if f, ok := l.fetch(ctx, &st, haveCache); ok {
			return f
		}
	}
	if haveCache {
		return cached
	}
	f, _ := Parse(snapshot)
	f.Source = SourceSnapshot
	return f
}

func (l Loader) fetch(ctx context.Context, st *state, haveCache bool) (Feed, bool) {
	etag := ""
	if haveCache {
		etag = st.ETag
	}
	body, newTag, status, err := get(ctx, l.Client, l.URL, etag)
	now := l.Now()
	switch {
	case err == nil && status == http.StatusNotModified && haveCache:
		st.Checked = now
		l.writeState(*st)
		return Feed{}, false
	case err == nil && status == http.StatusOK:
		if f, perr := Parse(body); perr == nil && f.Complete() == nil {
			if werr := writeFile(filepath.Join(l.Dir, cacheFile), body); werr == nil {
				l.writeState(state{Checked: now, ETag: newTag})
			}
			f.Source = SourceFetched
			return f, true
		}
	}
	st.Checked = now.Add(retryAfter - freshFor)
	l.writeState(*st)
	return Feed{}, false
}

func get(ctx context.Context, client *http.Client, url, etag string) ([]byte, string, int, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", 0, err
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes))
	return body, resp.Header.Get("ETag"), resp.StatusCode, err
}

func (l Loader) readState() state {
	var st state
	if b, err := os.ReadFile(filepath.Join(l.Dir, stateFile)); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func (l Loader) writeState(st state) {
	if b, err := json.Marshal(st); err == nil {
		_ = writeFile(filepath.Join(l.Dir, stateFile), b)
	}
}

func (l Loader) readCache() (Feed, bool) {
	b, err := os.ReadFile(filepath.Join(l.Dir, cacheFile))
	if err != nil {
		return Feed{}, false
	}
	f, err := Parse(b)
	if err != nil || f.Complete() != nil {
		return Feed{}, false
	}
	f.Source = SourceCache
	return f, true
}

// writeFile replaces path through a temporary file in its directory.
func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".vals-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Refresh fetches url and rewrites the snapshot at path, refusing a feed without every board family.
func Refresh(ctx context.Context, client *http.Client, url, path string) (Feed, error) {
	body, _, status, err := get(ctx, client, url, "")
	if err != nil {
		return Feed{}, err
	}
	if status != http.StatusOK {
		return Feed{}, fmt.Errorf("%s answered %d", url, status)
	}
	f, err := Parse(body)
	if err == nil {
		err = f.Complete()
	}
	if err != nil {
		return Feed{}, fmt.Errorf("%s: %w; the snapshot is unchanged", url, err)
	}
	return f, writeFile(path, body)
}
