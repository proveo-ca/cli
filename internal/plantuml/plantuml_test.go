// SPEC: _spec/internal/dashboard/review-reports.puml
package plantuml

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestKindNamesTheDiagramFamily(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]string{
		"@startwbs\n* a\n@endwbs":                                       "wbs",
		"@startmindmap\n* a\n@endmindmap":                               "mindmap",
		"@startuml\nparticipant a\na -> b : x\n@enduml":                 "sequence",
		"@startuml\nstart\n:collect;\nstop\n@enduml":                    "activity",
		"@startuml\ncomponent \"a\" as A\ndatabase b\nA --> b\n@enduml": "component",
		"@startuml\na -> b\n@enduml":                                    "uml",
		"no diagram here":                                               "unknown",
	} {
		if got := Kind(src); got != want {
			t.Errorf("Kind(%q) = %q, want %q", src, got, want)
		}
	}
}

func TestUnsafeRefusesEveryIncludeThatLeavesTheFolder(t *testing.T) {
	t.Parallel()
	safe := []string{
		"!include https://raw.githubusercontent.com/proveo-ca/identity/main/proveo.puml",
		"!include pluvo-theme.puml",
		"!include common.iuml",
		"!includesub shapes.iuml!BOXES",
		"!include <C4/C4_Container>",
		"!import lib.zip",
		"' !include /etc/passwd is only a comment",
		"Alice -> Bob : 100% done",
	}
	for _, line := range safe {
		if at, why := Unsafe("@startuml\n" + line + "\n@enduml"); at != 0 {
			t.Errorf("%q flagged at line %d (%s); it stays inside the folder", line, at, why)
		}
	}
	unsafe := map[string]string{
		"!include ../outside.iuml":                                         "reaches outside the folder",
		"!include /Users/me/.ssh/id_rsa":                                   "reaches outside the folder",
		"!include sub/theme.iuml":                                          "reaches outside the folder",
		"!includeurl https://example.com/x.puml":                           "reaches outside the folder",
		"!include https://example.com/x.puml":                              "reaches outside the folder",
		"!include $p":                                                      "reaches outside the folder",
		"!include https://raw.githubusercontent.com/proveo-ca/identity/$v": "reaches outside the folder",
		"!theme spacelab from https://example.com/themes":                  "!theme … from",
		"!$j = %load_json(\"https://example.com/a.json\")":                 "%load_json reads the host",
		"!$h = %getenv(\"HOME\")":                                          "%getenv reads the host",
		"Alice -> Bob : <img:/etc/hosts>":                                  "<img: reads the host",
	}
	for line, want := range unsafe {
		at, why := Unsafe("@startuml\n" + line + "\n@enduml")
		if at != 2 || !strings.Contains(why, want) {
			t.Errorf("Unsafe(%q) = %d %q, want line 2 and %q", line, at, why, want)
		}
	}
	if got := UnsafeWhy("@startuml\n!include ../x\n@enduml"); got != "unsafe at line 2: !include ../x reaches outside the folder" {
		t.Errorf("UnsafeWhy = %q", got)
	}
}

func TestWhyNamesTheLineOrTheCrash(t *testing.T) {
	t.Parallel()
	if got := Why(nil, []byte("ERROR\n4\nSyntax Error? (Assumed diagram type: state)\n"), errors.New("exit status 200")); got != "line 4: Syntax Error? (Assumed diagram type: state)" {
		t.Errorf("syntax error: %q", got)
	}
	crash := "Exception in thread \"main\" java.lang.UnsupportedOperationException: net.sourceforge.plantuml.sequencediagram.teoz.NoteTile\n"
	if got := Why(nil, []byte(crash), errors.New("exit status 1")); got != "plantuml crashed: UnsupportedOperationException in NoteTile" {
		t.Errorf("crash: %q", got)
	}
	if got := Why(nil, nil, errors.New("plantuml is not on PATH")); got != "plantuml is not on PATH" {
		t.Errorf("missing: %q", got)
	}
}

func TestSafeEnvKeepsRealPlantUMLInsideTheFolder(t *testing.T) {
	if _, err := exec.LookPath("plantuml"); err != nil {
		t.Skip("plantuml is not on PATH")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "theme.iuml"), []byte("skinparam shadowing false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, errOut, err := Run(dir, "@startuml\n!include theme.iuml\nAlice -> Bob : hi\n@enduml\n", "-tutxt", SafeEnv(dir)...)
	if err != nil || !strings.Contains(string(out), "hi") {
		t.Fatalf("a same-folder include must draw under SafeEnv: %v %s %s", err, out, errOut)
	}
	out, _, _ = Run(dir, "@startuml\n!include https://example.com/x.puml\nAlice -> Bob : hi\n@enduml\n", "-tutxt", SafeEnv(dir)...)
	if strings.Contains(string(out), "hi") {
		t.Errorf("SafeEnv let plantuml include a URL outside the identity prefix:\n%s", out)
	}
}
