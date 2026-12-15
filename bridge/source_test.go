package bridge

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBuildContextIncludesOnlySelectedClients(t *testing.T) {
	project := t.TempDir()
	source := filepath.Join(project, ".kplr", "example-client")
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "client.go"), []byte("package example\nfunc Run(string, []string) error { return nil }"), 0600); err != nil {
		t.Fatal(err)
	}
	context := t.TempDir()
	config := ClientConfig{
		Commands:       map[string]string{"example": "example", "tea": "git"},
		ProjectClients: map[string]string{"example": "example-client"},
	}
	if err := config.WriteBuildContext(context, project); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"project/example/client.go", "bridge/git/main.go", "bridge/client/dispatch.go"} {
		if _, err := os.Stat(filepath.Join(context, file)); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(filepath.Join(context, "bridge/basecamp")); !os.IsNotExist(err) {
		t.Fatalf("unselected Basecamp source should be absent, stat error: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(context, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"github.com/ryanburnette/kplr/project/example"`) || !strings.Contains(string(data), "}, nil)") {
		t.Fatalf("unexpected explicit command table:\n%s", data)
	}
}

func TestRepositoryClientBuild(t *testing.T) {
	dir := t.TempDir()
	config := ClientConfig{Commands: map[string]string{"gh": "gh", "tea": "tea", "git-bridge": "git", "legacy": "git"}}
	if err := config.WriteBuildContext(dir, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", "kplr-bridge", ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOWORK=off", "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, tool := range []string{"gh", "tea", "git-bridge"} {
		cmd := exec.Command(filepath.Join(dir, "kplr-bridge"), tool, "ssh")
		cmd.Env = []string{}
		want := "bridge/" + strings.TrimSuffix(tool, "-bridge") + " is unavailable"
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), want) {
			t.Errorf("%s: %v: %s", tool, err, out)
		}
	}
}

func TestProjectForgeClientTakesPrecedence(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".kplr", "custom")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "custom.go"), []byte("package custom"), 0600); err != nil {
		t.Fatal(err)
	}
	context := t.TempDir()
	config := ClientConfig{Commands: map[string]string{"gh": "gh"}, ProjectClients: map[string]string{"gh": "custom"}}
	if err := config.WriteBuildContext(context, root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(context, "project/gh/custom.go")); err != nil {
		t.Fatal(err)
	}
}
