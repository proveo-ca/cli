package run

import (
	"os"
	"testing"

	"github.com/proveo-ca/proveo/internal/vals"
)

// TestMain pins an unknown host Ollama version and the embedded Vals AI snapshot for every test.
func TestMain(m *testing.M) {
	hostOllamaVersion = func() string { return "" }
	valsFeed = func() vals.Feed {
		f, _ := vals.Parse(vals.Snapshot())
		return f
	}
	os.Exit(m.Run())
}
