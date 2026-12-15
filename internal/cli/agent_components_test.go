package cli

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryanburnette/kplr/internal/launch"
)

func TestRecipeCanReplaceAgentLauncher(t *testing.T) {
	root := t.TempDir()
	configDir := filepath.Join(root, ".kplr")
	if err := os.Mkdir(configDir, 0700); err != nil {
		t.Fatal(err)
	}
	const script = "#!/bin/sh\nexit 17\n"
	const sandbox = `"sandbox":{"type":"runtime/colima-compose","config":{"firewall":{"firewall_table":"test","bridge_interface":"br-test"}}}`
	for _, step := range []struct{ component, want string }{
		{`{"type":"agent/codex","config":{"executable":"/opt/codex","inference":"native"}}`, ""},
		{`{"type":"agent/launcher","config":{"launcher":"local.sh"}}`, script},
	} {
		manifest := `{"version":5,"components":{` + sandbox + `,"agent":` + step.component + `}}`
		if err := os.WriteFile(filepath.Join(configDir, "config.json"), []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
		if err := run([]string{"-C", root, "inspect"}, io.Discard); err != nil {
			t.Fatal(err)
		}
		if step.want != "" {
			t.Setenv("PATH", t.TempDir())
			err := run([]string{"-C", root, "run"}, io.Discard)
			if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), `prepare component "agent"`) {
				t.Fatalf("missing launcher: %v", err)
			}
			if err := os.WriteFile(filepath.Join(configDir, "local.sh"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
		}
		project, err := readRecipe(root)
		if err != nil {
			t.Fatal(err)
		}
		plan := &launch.Plan{Root: root, Directory: t.TempDir(), Environment: make(map[string]string)}
		for _, instance := range project.components {
			if err := instance.Prepare(plan); err != nil {
				t.Fatal(err)
			}
		}
		launcher, err := os.ReadFile(filepath.Join(plan.Environment["KPLR_AGENT_CONTEXT"], "launcher"))
		if err != nil {
			t.Fatal(err)
		}
		if step.want != "" && string(launcher) != step.want {
			t.Fatalf("project launcher = %q, want %q", launcher, step.want)
		}
		if step.want == "" && (plan.Environment["KPLR_CODEX_EXECUTABLE"] != "/opt/codex" || plan.Environment["KPLR_CODEX_INFERENCE"] != "native") {
			t.Fatal("built-in settings did not reach the launcher")
		}
	}
}

func TestCodexHostVersion(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	if err := os.Mkdir(filepath.Join(root, ".kplr"), 0700); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, ".kplr", "config.json")
	const recipe = `{"version":5,"components":{"sandbox":{"type":"runtime/colima-compose","config":{"firewall":{"firewall_table":"test","bridge_interface":"br-test"}}},"agent":{"type":"agent/codex","config":{"match_host_version":true}}`
	if err := os.WriteFile(manifest, []byte(recipe+"}}"), 0600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := run([]string{"-C", root, "inspect"}, &out); err != nil || !strings.Contains(out.String(), "host Codex CLI version") {
		t.Fatalf("inspect: %v %s", err, out.String())
	}
	plan := &launch.Plan{Directory: t.TempDir(), Environment: map[string]string{}}
	normal, err := configureCodexAgent(codexAgentConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if err := normal.Prepare(plan); err != nil {
		t.Fatal(err)
	}
	if _, ok := plan.Environment["KPLR_CODEX_VERSION"]; ok {
		t.Fatal("unexpected host version")
	}
	if err := os.WriteFile(filepath.Join(root, "codex"), []byte("#!/bin/sh\nset -eu\ntest \"$1\" = --version\necho 'codex-cli 1.2.3'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	project, err := readRecipe(root)
	if err != nil {
		t.Fatal(err)
	}
	plan.Directory = t.TempDir()
	for _, item := range project.components {
		if err := item.Prepare(plan); err != nil {
			t.Fatal(err)
		}
	}
	if got := plan.Environment["KPLR_CODEX_VERSION"]; got != "1.2.3" {
		t.Fatalf("version = %q", got)
	}
	if err := os.WriteFile(manifest, []byte(recipe+`,"version":{"type":"build/codex-version","config":{}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readRecipe(root); err == nil || !strings.Contains(err.Error(), "match_host_version") {
		t.Fatalf("duplicate version source: %v", err)
	}
}

func TestPiLauncher(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "pi stub")
	if err := os.WriteFile(executable, []byte(`#!/bin/sh
set -eu
test "$#" = 3
test "$1" = "--mode"
test "$2" = "json"
test "$3" = "prompt with spaces"
cat
echo diagnostic >&2
exit 7
`), 0700); err != nil {
		t.Fatal(err)
	}
	adapter, err := configurePi(piAgentConfig{Executable: executable})
	if err != nil {
		t.Fatal(err)
	}
	plan := &launch.Plan{Directory: root, Environment: map[string]string{}}
	if err := adapter.Prepare(plan); err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(plan.Environment["KPLR_AGENT_PI_CONTEXT"], "launcher")
	cmd := exec.Command("/bin/sh", launcher, "--mode", "json", "prompt with spaces")
	cmd.Env = []string{"KPLR_PI_EXECUTABLE=" + plan.Environment["KPLR_PI_EXECUTABLE"]}
	cmd.Stdin = strings.NewReader("input\n")
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 7 || stdout.String() != "input\n" || stderr.String() != "diagnostic\n" {
		t.Fatalf("Pi launcher: %v, stdout %q, stderr %q", err, stdout.String(), stderr.String())
	}
}
