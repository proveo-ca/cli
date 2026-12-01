package run

import (
	"os"
	"testing"

	"github.com/proveo-ca/proveo/internal/vals"
)

// TestMain pins an unknown host Ollama version, a 512 GiB host and the embedded Vals AI snapshot for every test.
func TestMain(m *testing.M) {
	hostOllamaVersion = func() string { return "" }
	hostCapacity = func() uint64 { return 512 << 30 }
	valsFeed = func() vals.Feed {
		f, _ := vals.Parse(vals.Snapshot())
		return f
	}
	os.Exit(m.Run())
}
