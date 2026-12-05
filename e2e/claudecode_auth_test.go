//go:build e2e

// SPEC: _spec/_paradigms/credential-boundary.puml

package e2e

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/backend/sandbox"
	"github.com/proveo-ca/proveo/internal/manifest"
	"github.com/proveo-ca/proveo/internal/run"
	"github.com/proveo-ca/proveo/internal/sbx"
	"github.com/proveo-ca/proveo/internal/schedule"
)

// TestClaudeCodeAuth asserts the CREDENTIAL BOUNDARY rather than the model:
// that a credential the operator holds still authenticates after crossing the
// egress layer, under both ways of handling it.
func TestClaudeCodeAuth(t *testing.T) {
	const required = "PROVEO_CLAUDE_AUTH_TEST"
	failSkipsWhenOptedIn(t, required)
	requireHarness(t, "claudecode")

	proveoBin := buildProveo(t)

	for _, c := range claudecodeAuth {
		t.Run(c.name, func(t *testing.T) {
			for _, creds := range run.CredentialModes() {
				t.Run(creds, func(t *testing.T) {
					failSkipsWhenOptedIn(t, required)
					if creds == "broker" {
						requireClaudeBrokerCredential(t, c)
					} else {
						requireValidAnthropicCredential(t, c)
					}
					probeCredentialBoundary(t, c, proveoBin, creds)
				})
			}
		})
	}
}

const claudeRunRequired = "PROVEO_CLAUDE_RUN_TEST"

func requireClaudeBrokerCredential(t *testing.T, c claudecodeAuthCase) {
	t.Helper()
	store, err := sbx.ReadStoreEntriesFor("")
	if err != nil {
		t.Fatalf("read Anthropic credentials with sbx secret ls: %v", err)
	}
	entry := store["anthropic"]
	if c.bearer {
		if !entry.OAuth || entry.APIKey {
			t.Skip("the brokered subscription probe needs an sbx Anthropic sign-in as its sole Anthropic mechanism")
		}
		return
	}
	if !entry.APIKey {
		t.Skip("the brokered API-key probe needs an Anthropic API key in the sbx secret store")
	}
	path := sbx.BindingsPath(os.Getenv)
	bindings, err := sbx.LoadBindings(path)
	if err != nil {
		t.Fatalf("read sbx credential approvals in %s: %v", path, err)
	}
	_, w, _ := sandbox.Spec(sandbox.Input{Target: "claudecode", Lookup: func(string) string { return "" }})
	for _, d := range w.Credentials() {
		if d.Service != "anthropic" || d.APIKey == nil {
			continue
		}
		var domains []string
		for _, rule := range d.APIKey.Inject {
			domains = append(domains, rule.Domain)
		}
		if !bindings[d.Service].CoversAPIKeyDomains(domains) {
			t.Skipf("approve the Anthropic binding for %v in %s before running the brokered API-key probe", domains, path)
		}
		return
	}
	t.Fatal("Claude Code workload has no Anthropic API-key declaration")
}

func declaredSecrets(t *testing.T, target string) map[string]bool {
	t.Helper()
	ms, err := manifest.Load(filepath.Join(repoRoot(t), "defs"))
	if err != nil {
		t.Fatalf("load manifests: %v", err)
	}
	for _, m := range ms {
		if _, ok := m.Images[target]; !ok {
			continue
		}
		out := map[string]bool{}
		for _, e := range m.Env {
			if e.Secret {
				out[e.Name] = true
			}
		}
		return out
	}
	t.Fatalf("no manifest declares an image for target %q", target)
	return nil
}

// claudecodeAuthCase is one credential the anthropic provider accepts, and how.
type claudecodeAuthCase struct {
	name   string
	envVar string
	header string
	bearer bool
	// beta is the anthropic-beta this credential requires, if any.
	beta string
}

var claudecodeAuth = []claudecodeAuthCase{
	{name: "api-key", envVar: "ANTHROPIC_API_KEY", header: "x-api-key"},
	{
		name: "subscription", envVar: "CLAUDE_CODE_OAUTH_TOKEN",
		header: "authorization", bearer: true, beta: "oauth-2025-04-20",
	},
}

func probeCredentialBoundary(t *testing.T, c claudecodeAuthCase, proveoBin, creds string) {
	t.Helper()

	work := t.TempDir()
	// claudecode's output mount — create it host-side so the bind lands on a dir
	// this user owns.
	if err := os.MkdirAll(filepath.Join(work, "reports"), 0o755); err != nil {
		t.Fatal(err)
	}

	before, _ := sbxSandboxNames()
	sess := schedule.NewTmux(fmt.Sprintf("proveo-auth-%s-%s-%d", c.name, creds, os.Getpid()), nil)
	t.Cleanup(sess.Kill)

	cmd := []string{"env"}
	if creds == "broker" {
		cmd = append(cmd, claudeNoCredentialEnv(t)...)
	} else {
		cmd = append(cmd, childEnvArgsFor(t, c.envVar)...)
	}
	cmd = append(cmd,
		"PROVEO_HOME="+t.TempDir(),
	)
	cmd = append(cmd, proveoBin, "run", "claudecode",
		"--credentials", creds, "--yes", "--input", work)

	if err := sess.Start(220, 50, cmd...); err != nil {
		t.Fatalf("start tmux session: %v", err)
	}
	k := awaitKit(t, sess, before, "claudecode", work)
	out, _ := k.exec(credentialProbeLine(c, creds), 90*time.Second)

	if strings.Contains(out, "PROBE_REASON=credits") {
		t.Skipf("%s is valid and the account has no credits — the provider answered 'credit balance is "+
			"too low' under --credentials %s; fund it to exercise this path", c.envVar, creds)
	}
	if got := probeStatus(out); got != "200" {
		t.Fatalf("%s reached the provider as HTTP %s under --credentials %s, want 200\n%s\n%s",
			c.envVar, got, creds, out, k.pane(40))
	}
	screen, _ := sess.CaptureAll()
	assertCleanBoot(t, screen)
	t.Logf("%s authenticated through --credentials %s (GET /v1/models → 200)",
		c.envVar, creds)
}

func claudeNoCredentialEnv(t *testing.T) []string {
	t.Helper()
	file := filepath.Join(t.TempDir(), ".env")
	writeFile(t, file, nil)
	return append(childEnvArgsNoCredential(t), "PROVEO_ENV_FILE="+file)
}

func credentialProbeLine(c claudecodeAuthCase, creds string) string {
	var b strings.Builder
	b.WriteString(`curl -sS --max-time 30 -o /tmp/probe.body -w 'PROBE=%{http_code}\n'`)
	b.WriteString(` -H 'anthropic-version: 2023-06-01'`)
	if c.beta != "" {
		fmt.Fprintf(&b, " -H 'anthropic-beta: %s'", c.beta)
	}
	if creds == "forward" {
		value := "$" + c.envVar
		if c.bearer {
			value = "Bearer $" + c.envVar
		}
		// Double-quoted so the shell expands the variable: the secret is read from
		// the container's own env and never travels on this test's argv.
		fmt.Fprintf(&b, ` -H "%s: %s"`, c.header, value)
	}
	b.WriteString(" https://api.anthropic.com/v1/models")
	b.WriteString(`; grep -q 'credit balance is too low' /tmp/probe.body && echo PROBE_REASON=credits; rm -f /tmp/probe.body`)
	return b.String()
}

var probeStatusRE = regexp.MustCompile(`^PROBE=(\d{3})$`)

func probeStatus(screen string) string {
	for line := range strings.SplitSeq(screen, "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "%{") || strings.Contains(line, "curl") {
			continue
		}
		if m := probeStatusRE.FindStringSubmatch(line); m != nil {
			return m[1]
		}
	}
	return ""
}

func requireValidAnthropicCredential(t *testing.T, c claudecodeAuthCase) string {
	t.Helper()
	token := hostEnvValue(t, c.envVar)
	if token == "" {
		t.Skipf("%s not present in the environment or the repo .env", c.envVar)
	}
	if status := anthropicModelsStatus(c, token); status != http.StatusOK {
		t.Skipf("%s is present but the provider does not accept it (HTTP %d) — "+
			"supply a working credential to exercise this path", c.envVar, status)
	}
	return token
}

// anthropicModelsStatus is the host-side half of the same question the container
// asks: authenticate against GET /v1/models and report the status.
func anthropicModelsStatus(c claudecodeAuthCase, token string) int {
	req, err := http.NewRequest(http.MethodGet, "https://api.anthropic.com/v1/models", nil)
	if err != nil {
		return 0
	}
	req.Header.Set("anthropic-version", "2023-06-01")
	if c.beta != "" {
		req.Header.Set("anthropic-beta", c.beta)
	}
	if c.bearer {
		req.Header.Set(c.header, "Bearer "+token)
	} else {
		req.Header.Set(c.header, token)
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func childEnvArgsFor(t *testing.T, keep string) []string {
	t.Helper()
	args := childEnvArgs(t)
	for i, a := range args {
		if strings.HasPrefix(a, "PROVEO_ENV_FILE=") {
			args[i] = "PROVEO_ENV_FILE=" + writeSingleCredentialEnv(t, keep)
		}
	}
	return args
}

func writeSingleCredentialEnv(t *testing.T, keep string) string {
	t.Helper()
	var b strings.Builder
	// ONE credential and nothing else.
	fmt.Fprintf(&b, "%s=%s\n", keep, hostEnvValue(t, keep))
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
