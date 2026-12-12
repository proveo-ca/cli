// SPEC: _spec/internal/dashboard/review-reports.puml
package plantuml

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// IdentityURL is the one remote include a checked diagram may name: the identity theme.
const IdentityURL = "https://raw.githubusercontent.com/proveo-ca/identity/"

// Timeout bounds one plantuml run.
const Timeout = 30 * time.Second

// Run runs plantuml on src from dir with the given output flag; env adds to the inherited environment.
var Run = func(dir, src, format string, env ...string) ([]byte, []byte, error) {
	bin, err := exec.LookPath("plantuml")
	if err != nil {
		return nil, nil, errors.New("plantuml is not on PATH")
	}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	args := []string{format, "-pipe", "-charset", "UTF-8"}
	if format == "-tpng" {
		args = append(args, "-Sdpi=288")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.Stdin = dir, strings.NewReader(src)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	if ctx.Err() != nil {
		err = errors.New("plantuml took over 30 s")
	}
	return out.Bytes(), errOut.Bytes(), err
}

// SafeEnv confines a plantuml run to dir's files and the identity URL.
func SafeEnv(dir string) []string {
	return []string{"PLANTUML_SECURITY_PROFILE=ALLOWLIST", "plantuml.include.path=" + dir, "plantuml.allowlist.url=" + IdentityURL}
}

// IsDiagram is true for the PlantUML source extensions.
func IsDiagram(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".puml", ".plantuml", ".pu", ".iuml", ".wsd":
		return true
	}
	return false
}

var (
	errorLine = regexp.MustCompile(`(?m)^ERROR\n([0-9]+)\n(.+)$`)
	exception = regexp.MustCompile(`([A-Za-z]+Exception)(?:: ([^\n]+))?`)
	startTag  = regexp.MustCompile(`(?m)^\s*@start([a-z]+)`)
	activity  = regexp.MustCompile(`(?m)^\s*(?:start|stop|end)\s*$|^\s*:[^\n]*;\s*$|^\s*if\s*\(`)
	sequence  = regexp.MustCompile(`(?m)^\s*(?:participant|actor|boundary|control|entity|collections|queue)\s`)
	component = regexp.MustCompile(`(?m)^\s*(?:component|database|node|package|rectangle|cloud|interface|frame)\s`)
	includeAt = regexp.MustCompile(`^!(include[a-z]*|import)\s+(.*)$`)
	themeFrom = regexp.MustCompile(`^!theme\s+\S+\s+from\s`)
	bareFile  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(?:![A-Za-z0-9_]+)?$`)
	stdlib    = regexp.MustCompile(`^<[A-Za-z0-9_/.-]+>$`)
	hostCalls = regexp.MustCompile(`%(?:load_json|getenv|file_exists|dirpath|filename)\b|<img:`)
)

// Why names plantuml's complaint in one line: the source line it stopped at, the exception, or the error.
func Why(out, errOut []byte, err error) string {
	all := string(errOut) + "\n" + string(out)
	if m := errorLine.FindStringSubmatch(all); m != nil {
		return "line " + m[1] + ": " + m[2]
	}
	if m := exception.FindStringSubmatch(all); m != nil {
		why := m[1]
		if at := strings.TrimPrefix(filepath.Ext(strings.TrimSpace(m[2])), "."); at != "" {
			why += " in " + at
		}
		return "plantuml crashed: " + why
	}
	if line := lastLine(string(errOut)); line != "" && !strings.Contains(err.Error(), "PATH") {
		return line
	}
	return err.Error()
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// Kind is the diagram's family: wbs, mindmap, sequence, activity, component, or the @start tag it names.
func Kind(src string) string {
	m := startTag.FindStringSubmatch(src)
	switch {
	case m == nil:
		return "unknown"
	case m[1] != "uml":
		return m[1]
	case activity.MatchString(src):
		return "activity"
	case sequence.MatchString(src):
		return "sequence"
	case component.MatchString(src):
		return "component"
	}
	return "uml"
}

// Unsafe is the first line that would reach past the diagram's folder, with why; 0 when every line stays inside.
func Unsafe(src string) (int, string) {
	for i, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "'") {
			continue
		}
		if m := hostCalls.FindString(line); m != "" {
			return i + 1, m + " reads the host"
		}
		if themeFrom.MatchString(line) {
			return i + 1, "!theme … from loads a file or URL"
		}
		m := includeAt.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		arg := strings.TrimSpace(m[2])
		switch {
		case strings.HasPrefix(arg, IdentityURL) && !strings.ContainsAny(arg, "$%"):
		case stdlib.MatchString(arg) && !strings.Contains(arg, ".."):
		case bareFile.MatchString(arg) && arg != "." && arg != "..":
		default:
			return i + 1, "!" + m[1] + " " + clip(arg, 60) + " reaches outside the folder"
		}
	}
	return 0, ""
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// UnsafeWhy is Unsafe as one line for a title or a manifest, "" when the diagram is safe.
func UnsafeWhy(src string) string {
	if line, why := Unsafe(src); line > 0 {
		return "unsafe at line " + strconv.Itoa(line) + ": " + why
	}
	return ""
}
