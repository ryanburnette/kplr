package cli

import (
	"io"
	"os"
	"path/filepath"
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
		if err := os.WriteFile(filepath.Join(configDir, "local.sh"), []byte(script), 0700); err != nil {
			t.Fatal(err)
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
