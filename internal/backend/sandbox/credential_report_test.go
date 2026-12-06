package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/google/go-cmp/cmp"

	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestCreateSandboxOnlyHandsStdinToInteractiveConsent(t *testing.T) {
	master, tty, err := pty.Open()
	if err != nil {
		t.Skipf("open PTY: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })
	t.Cleanup(func() { _ = tty.Close() })
	oldStdin, oldStdout, oldStderr := os.Stdin, os.Stdout, os.Stderr
	os.Stdin, os.Stdout, os.Stderr = tty, tty, tty
	t.Cleanup(func() { os.Stdin, os.Stdout, os.Stderr = oldStdin, oldStdout, oldStderr })

	bin := t.TempDir()
	result := filepath.Join(bin, "stdin")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PROVEO_TEST_SBX_STDIN_RESULT", result)
	script := "#!/bin/sh\nif [ -t 0 ] && [ -t 1 ] && [ -t 2 ]; then state=tty; else state=unattended; fi\nprintf '%s\\n' \"$state\" > \"$PROVEO_TEST_SBX_STDIN_RESULT\"\n"
	if err := os.WriteFile(filepath.Join(bin, sbx.Binary), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, create := range map[string]func(Input) error{
		"cursor": func(in Input) error {
			return createSandbox(in, sbx.RunConfig{Name: "probe", Agent: sbx.AgentName("cursor")}, nil, nil)
		},
		"opencode": func(in Input) error {
			return createOpenCodeEngine(sbx.RunConfig{Name: "probe"}, consentInteractive(in))
		},
	} {
		for _, tc := range []struct {
			schedule, want string
			unattended     bool
		}{
			{schedule: "", want: "tty"},
			{schedule: "1", want: "unattended"},
			{unattended: true, want: "unattended"},
		} {
			t.Run(name+"/"+tc.want, func(t *testing.T) {
				t.Setenv("PROVEO_SCHEDULE", tc.schedule)
				if err := create(Input{Unattended: tc.unattended}); err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(result)
				if err != nil || strings.TrimSpace(string(got)) != tc.want {
					t.Fatalf("sbx create stdin = %q, %v, want %q", got, err, tc.want)
				}
			})
		}
	}
}

// SPEC: _spec/internal/sbx/kit-image-source.puml
func TestCreateSandboxInheritsHostEnvironment(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("BUILDX_BUILDER", "ambient")
	t.Setenv("PROVEO_TEST_FORWARDED", "")
	result := filepath.Join(home, "create-env")
	t.Setenv("PROVEO_TEST_CREATE_ENV", result)
	const script = `#!/bin/sh
test -n "$HOME" || exit 2
printf '%s\n' "$HOME" "$BUILDX_BUILDER" "$PROVEO_TEST_FORWARDED" > "$PROVEO_TEST_CREATE_ENV"
`
	if err := os.WriteFile(filepath.Join(home, sbx.Binary), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		hostEnv   []string
		forwarded []string
		want      string
	}{
		{name: "no overrides", want: home + "\nambient\n\n"},
		{name: "builder only", hostEnv: []string{"BUILDX_BUILDER=local"}, want: home + "\nlocal\n\n"},
		{name: "forwarded value and builder", hostEnv: []string{"BUILDX_BUILDER=local"},
			forwarded: []string{"PROVEO_TEST_FORWARDED=forwarded"}, want: home + "\nlocal\nforwarded\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := sbx.RunConfig{Name: "probe", Agent: sbx.AgentName("codex"), HostEnv: tc.hostEnv}
			if err := createSandbox(Input{Target: "codex"}, cfg, nil, tc.forwarded); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(result)
			if err != nil || string(got) != tc.want {
				t.Fatalf("sbx create environment = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

// SPEC: _spec/_plans/claude-unattended-credential-readiness.puml
func TestClaudeUnattendedCreateChecksEffectiveCredentialApproval(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	bindings := sbx.BindingsPath(os.Getenv)
	if err := os.MkdirAll(filepath.Dir(bindings), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROVEO_TEST_CREATE_CALL", filepath.Join(home, "created"))
	t.Setenv("PATH", home+string(os.PathListSeparator)+os.Getenv("PATH"))
	fake := `#!/bin/sh
case "$1" in
  secret)
    test "$2" = ls || exit 5
    test "$PROVEO_TEST_SECRET_LIST" != unreadable || exit 7
    printf '%s\n' "$PROVEO_TEST_SECRET_LIST"
    ;;
  create)
    printf '%s' "${ANTHROPIC_API_KEY:-created}" > "$PROVEO_TEST_CREATE_CALL"
    ;;
  *) exit 8 ;;
esac
`
	if err := os.WriteFile(filepath.Join(home, "sbx"), []byte(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	const key = "(global) service anthropic (stored)"
	const oauth = "(global) service anthropic (oauth configured)"
	const approved = "bindings: {anthropic: {apiKey: {domains: [api.anthropic.com, console.anthropic.com, claude.ai, mcp-proxy.anthropic.com]}}}"
	const partial = "bindings: {anthropic: {apiKey: {domains: [api.anthropic.com]}}}"
	for _, tc := range []struct{ name, binding, store, want string }{
		{name: "approved", binding: approved, store: key},
		{name: "declined or missing", store: key, want: "lacks approval"},
		{name: "missing domains", binding: partial, store: key, want: "lacks approval"},
		{name: "unapproved key alongside oauth", store: key + "\n" + oauth},
		{name: "unreadable bindings", binding: "[", store: key, want: "cannot verify unattended Claude Code credential approval"},
		{name: "unreadable secret listing", binding: approved, store: "unreadable", want: "sbx secret ls"},
		{name: "oauth only", store: oauth},
		{name: "no credential", store: "SCOPE TYPE NAME SECRET"},
		{name: "unrecognized store listing", store: "unexpected output", want: "unrecognized sbx secret list format"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.binding != "" {
				if err := os.WriteFile(bindings, []byte(tc.binding), 0o600); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Remove(bindings) })
			}
			t.Setenv("PROVEO_TEST_SECRET_LIST", tc.store)
			in := Input{Target: "claudecode", Unattended: true, Lookup: func(string) string { return "" }}
			cfg, w, _ := Spec(in)
			err := createSandbox(in, cfg, w.Descriptor.Capabilities, nil)
			_, stat := os.Stat(os.Getenv("PROVEO_TEST_CREATE_CALL"))
			t.Cleanup(func() { _ = os.Remove(os.Getenv("PROVEO_TEST_CREATE_CALL")) })
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) || !os.IsNotExist(stat) {
					t.Fatalf("create = %v, stub marker = %v, want refusal %q before create", err, stat, tc.want)
				}
			} else if err != nil || stat != nil {
				t.Fatalf("create = %v, stub marker = %v", err, stat)
			}
		})
	}
	in := Input{Target: "claudecode", Unattended: true, Forwards: true, Lookup: func(key string) string {
		if key == "ANTHROPIC_API_KEY" {
			return "test-key"
		}
		return ""
	}}
	cfg, w, _ := Spec(in)
	if states := declaredCredentials(w.Descriptor.Capabilities); len(states) != 0 {
		t.Fatalf("forwarded kit unexpectedly declares broker credentials: %v", states)
	}
	t.Setenv("PROVEO_TEST_SECRET_LIST", "unreadable")
	if err := createSandbox(in, cfg, w.Descriptor.Capabilities, []string{"ANTHROPIC_API_KEY=test-key"}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(os.Getenv("PROVEO_TEST_CREATE_CALL"))
	if err != nil || string(got) != "test-key" {
		t.Fatalf("forwarded environment in create = %q, %v", got, err)
	}
}

func upstreamOpenAI() sbx.CapabilityV3 {
	return sbx.CapabilityV3{Type: sbx.CapCredential, Optional: true, Config: map[string]any{
		"service": "openai",
		"phase":   "runtime",
		"apiKey": map[string]any{"name": "OPENAI_API_KEY", "inject": []any{
			map[string]any{"domain": "api.openai.com", "header": "Authorization"},
		}},
		"oauth": map[string]any{
			"tokenEndpoint": map[string]any{"host": "auth.openai.com", "path": "/oauth/token"},
			"resourceHosts": []any{"chatgpt.com"},
		},
	}}
}

// SPEC: _spec/internal/sbx/credential-resolution.puml (R9)
func TestDeclaredCredentialsReadUpstreamMapsAndProveoStructsAlike(t *testing.T) {
	t.Parallel()
	caps := []sbx.CapabilityV3{
		{Type: sbx.CapSbx},
		upstreamOpenAI(),
		{Type: sbx.CapCredential, Optional: true, Config: sbx.CredentialV3{Service: "opencode", Phase: "runtime",
			APIKey: &sbx.APIKeyV3{Name: "OPENCODE_API_KEY", ProxyManaged: true,
				Inject: []sbx.CredInjectV3{{Domain: "opencode.ai", Header: "Authorization"}}}}},
	}
	got := declaredCredentials(caps)
	want := []declaredCredential{
		{Service: "openai", APIKeyHosts: []string{"api.openai.com"}, OAuthHosts: []string{"auth.openai.com", "chatgpt.com"}},
		{Service: "opencode", APIKeyHosts: []string{"opencode.ai"}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("declaredCredentials mismatch (-want +got):\n%s", diff)
	}
}

func TestChosenServiceFollowsTheAuthVarElseTheSubscription(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		target, authVar string
		sub             bool
		want            string
	}{
		{"opencode", "OPENCODE_API_KEY", true, "opencode"},
		{"codex", "", true, "openai"},
		{"claudecode", "", true, "anthropic"},
		{"cursor", "", true, "cursor"},
		{"opencode", "", true, ""},
		{"hermes", "", false, ""},
	} {
		if got := chosenService(tc.target, tc.authVar, tc.sub); got != tc.want {
			t.Errorf("chosenService(%q, %q, %v) = %q, want %q", tc.target, tc.authVar, tc.sub, got, tc.want)
		}
	}
}

// SPEC: _spec/internal/sbx/credential-resolution.puml (R9)
func TestAnUnattendedCreateRefusesWhenItsOwnCredentialIsUnbound(t *testing.T) {
	t.Parallel()
	states := resolveCredentials(declaredCredentials([]sbx.CapabilityV3{upstreamOpenAI()}),
		map[string]sbx.StoreEntry{"openai": {APIKey: true}}, map[string]sbx.Binding{})
	err := unboundRefusal(states, "openai", true, false)
	if err == nil {
		t.Fatal("unattended create with the run's API key unapproved: want a refusal")
	}
	for _, want := range []string{"openai's stored API key has no approval", "Run once in a terminal",
		"    openai:\n      apiKey:\n        domains: [api.openai.com]"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal missing %q:\n%s", want, err)
		}
	}
	oauth := resolveCredentials(declaredCredentials([]sbx.CapabilityV3{upstreamOpenAI()}),
		map[string]sbx.StoreEntry{"openai": {APIKey: true, OAuth: true}}, map[string]sbx.Binding{})
	if err := unboundRefusal(oauth, "openai", true, false); err != nil {
		t.Errorf("an unapproved key with a stored OAuth login falls back to OAuth; unboundRefusal = %v, want nil", err)
	}
	for _, tc := range []struct {
		name                 string
		chosen               string
		created, interactive bool
	}{
		{"a terminal lets sbx ask", "openai", true, true},
		{"a reattach creates nothing", "openai", false, false},
		{"another service is not the run's", "xai", true, false},
		{"no chosen service", "", true, false},
	} {
		if err := unboundRefusal(states, tc.chosen, tc.created, tc.interactive); err != nil {
			t.Errorf("%s: unboundRefusal = %v, want nil", tc.name, err)
		}
	}
}

// SPEC: _spec/internal/sbx/credential-resolution.puml (R10)
func TestCredentialInUseNamesAnAgentOwnedLoginThatOutranksSbx(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		target, out, want string
	}{
		{"opencode", `[{"id":"cred_17f8","integrationID":"openai","active":true,"value":{"methodID":"chatgpt-token-sharing"}}]`,
			"opencode uses openai: an agent-owned login (chatgpt-token-sharing) — it outranks sbx's credential"},
		{"opencode", `[{"id":"sbx-openai","integrationID":"openai","active":true,"value":{"methodID":"chatgpt-browser"}},` +
			`{"id":"cred_old","integrationID":"openai","active":false,"value":{"methodID":"chatgpt-token-sharing"}}]`,
			"opencode uses openai: sbx's credential (sbx-openai)"},
		{"opencode", `[{"id":"cred_mig","integrationID":"openai","label":"OAuth","active":true,` +
			`"value":{"methodID":"chatgpt-browser","access":"oai-oat01-proxy-managed"}}]`,
			"opencode uses openai: sbx's credential (cred_mig)"},
		{"opencode", `[]`, "opencode holds no active credential"},
		{"codex", `{"OPENAI_API_KEY": "proxy-managed"}`, "codex uses sbx's credential (sentinel in its credential file)"},
		{"claudecode", `{"claudeAiOauth":{"accessToken":"sk-ant-oat01-real"}}`, "claudecode uses a credential it holds itself, not sbx's sentinel"},
		{"codex", "", ""},
		{"hermes", `{}`, ""},
	} {
		if got := credentialInUse(tc.target, tc.out); got != tc.want {
			t.Errorf("credentialInUse(%s, %.40s…) = %q, want %q", tc.target, tc.out, got, tc.want)
		}
	}
}

// SPEC: _spec/internal/sbx/credential-resolution.puml (R10)
func TestAnExpiredSbxLoginIsNamedWithItsService(t *testing.T) {
	t.Parallel()
	now := time.UnixMilli(1_794_000_000_000)
	past, future := now.Add(-time.Hour).UnixMilli(), now.Add(time.Hour).UnixMilli()
	rec := func(id string, active bool, access string, expires int64) string {
		return fmt.Sprintf(`{"id":%q,"integrationID":"openai","active":%v,"value":{"methodID":"chatgpt-browser","access":%q,"expires":%d}}`,
			id, active, access, expires)
	}
	for _, tc := range []struct {
		name, target, out, want string
	}{
		{"sbx record past its expiry", "opencode", "[" + rec("sbx-openai", true, "oai-oat01-proxy-managed", past) + "]", "openai"},
		{"expiry in seconds", "opencode", "[" + rec("sbx-openai", true, "oai-oat01-proxy-managed", now.Add(-time.Hour).Unix()) + "]", "openai"},
		{"migrated record holding the sentinel", "opencode", "[" + rec("cred_mig", true, "oai-oat01-proxy-managed", past) + "]", "openai"},
		{"still valid", "opencode", "[" + rec("sbx-openai", true, "oai-oat01-proxy-managed", future) + "]", ""},
		{"inactive", "opencode", "[" + rec("sbx-openai", false, "oai-oat01-proxy-managed", past) + "]", ""},
		{"agent-owned login", "opencode", "[" + rec("cred_native", true, "eyJreal", past) + "]", ""},
		{"no expiry recorded", "opencode", "[" + rec("sbx-github-copilot", true, "gho_x", 0) + "]", ""},
		{"not opencode", "codex", "[" + rec("sbx-openai", true, "oai-oat01-proxy-managed", past) + "]", ""},
		{"unreadable", "opencode", "not json", ""},
		{"one odd expiry hides no other record", "opencode", `[{"id":"sbx-github-copilot","integrationID":"github-copilot","active":true,` +
			`"value":{"access":"gho_x","expires":"soon"}},` + rec("sbx-openai", true, "oai-oat01-proxy-managed", past) + "]", "openai"},
		{"quoted expiry", "opencode", `[{"id":"sbx-openai","integrationID":"openai","active":true,"value":{"access":"oai-oat01-proxy-managed","expires":"` +
			fmt.Sprint(past) + `"}}]`, "openai"},
		{"no integration id", "opencode", `[{"id":"sbx-openai","active":true,"value":{"access":"oai-oat01-proxy-managed","expires":` +
			fmt.Sprint(past) + `}}]`, "openai"},
	} {
		svc, at := expiredSbxLogin(tc.target, tc.out, now)
		if svc != tc.want {
			t.Errorf("%s: service = %q, want %q", tc.name, svc, tc.want)
		}
		if svc != "" && !at.Before(now) {
			t.Errorf("%s: expiry %v is not in the past", tc.name, at)
		}
	}
}

func TestBrokeredWorkloadsPreferStoredOAuth(t *testing.T) {
	for _, tc := range []struct{ target, service string }{
		{"claudecode", "anthropic"},
		{"opencode", "openai"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			for _, oauth := range []bool{true, false} {
				cfg, workload, _ := Spec(Input{
					Target: tc.target,
					Lookup: func(string) string { return "" },
					StoredOAuth: func(sandbox, service string) bool {
						if sandbox == "" || service != tc.service {
							t.Fatalf("unexpected OAuth lookup for %q service %q", sandbox, service)
						}
						return oauth
					},
				})
				declared := declaredCredentials(workload.Descriptor.Capabilities)
				i := slices.IndexFunc(declared, func(c declaredCredential) bool { return c.Service == tc.service })
				if i < 0 {
					t.Fatalf("sandbox %s has no %s credential declaration", cfg.Name, tc.service)
				}
				credential := declared[i]
				if len(credential.OAuthHosts) == 0 || (len(credential.APIKeyHosts) == 0) != oauth {
					t.Fatalf("sandbox %s with stored OAuth %t rendered %+v", cfg.Name, oauth, credential)
				}
			}
		})
	}
}
