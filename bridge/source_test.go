package bridge

import (
	"os"
	"path/filepath"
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
