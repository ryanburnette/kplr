package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryanburnette/kplr/internal/skills"
)

func TestVersionFiveRecipe(t *testing.T) {
	root := t.TempDir()
	manifest := filepath.Join(root, ".kplr", "config.json")
	if err := os.MkdirAll(filepath.Dir(manifest), 0700); err != nil {
		t.Fatal(err)
	}
	const runtime = `"sandbox":{"type":"runtime/colima-compose","config":{"firewall":{"firewall_table":"test","bridge_interface":"br-test"}}}`
	for _, step := range []struct{ extra, want string }{
		{`,"chosen-skills":{"type":"mount/host-skills","config":{"selections":[]}}`, ""},
		{`,"typo":{"type":"bridge/basecamp","config":{"url":"x"}}`, "unknown field"},
		{`,"mistyped":{"type":"bridge/unknown","config":{}}`, "unknown type"},
		{`,"empty":{"type":"bridge/basecamp","config":null}`, "expected a JSON object"},
	} {
		data := []byte(`{"version":5,"components":{` + runtime + step.extra + `}}`)
		if err := os.WriteFile(manifest, data, 0600); err != nil {
			t.Fatal(err)
		}
		err := run([]string{"-C", root, "inspect"}, io.Discard)
		if step.want != "" {
			if err == nil || !strings.Contains(err.Error(), step.want) {
				t.Fatalf("expected %q, got %v", step.want, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := saveSkills(root, []skills.Selection{{Name: "example"}}); err != nil {
			t.Fatal(err)
		}
		updated, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		var saved recipe
		if err := json.Unmarshal(updated, &saved); err != nil {
			t.Fatal(err)
		}
		if len(saved.Components) != 2 || !strings.Contains(string(saved.Components["chosen-skills"].Config), "example") {
			t.Fatalf("unexpected updated manifest: %s", updated)
		}
	}
}
