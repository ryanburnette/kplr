package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectSeparatesDeclaredAndObserved(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".kplr"), 0700); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"version":3,"colima":{"firewall_table":"example","bridge_interface":"br-example"},"git_bridge":{"gitea_host":"git.example.org","gitea_repo":"owner/project","gitea_ssh_port":443},"docker_files":["compose.yaml","compose.override.yaml"],"tools":{"container":["codex"]},"bridges":[{"name":"Git","scope":"configured repos"}]}`)
	if err := os.WriteFile(filepath.Join(root, ".kplr", "config.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "compose.yaml"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	if err := run([]string{"-C", root, "inspect"}, &output); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"present", "missing", "declared", "codex", "git.example.org/owner/project"} {
		if !strings.Contains(output.String(), value) {
			t.Errorf("inspect missing %q in %q", value, output.String())
		}
	}
}
