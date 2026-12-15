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

func TestBridgeDeclarations(t *testing.T) {
	root := t.TempDir()
	manifest := filepath.Join(root, ".kplr", "config.json")
	if err := os.Mkdir(filepath.Dir(manifest), 0700); err != nil {
		t.Fatal(err)
	}
	const data = `{"version":5,"components":{
 "runtime":{"type":"runtime/colima-compose","config":{"firewall":{"firewall_table":"test","bridge_interface":"br-test"}}},
 "browser":{"type":"bridge/chrome","config":{"name":"Example","scope":"project description","endpoint_env":"CUSTOM_CDP"}},
 "search":{"type":"bridge/brave-search","config":{"secret":"hidden-key"}},
 "tasks":{"type":"bridge/basecamp","config":{}},
 "workspace":{"type":"bridge/gws","config":{"container":"example","allow":["calendar events list"]}}
 }}`
	for _, key := range []string{"KPLR_BRAVE_SEARCH_TOKEN", "KPLR_BRAVE_SEARCH_URL", "CUSTOM_CDP"} {
		if err := os.WriteFile(manifest, []byte(strings.ReplaceAll(data, "CUSTOM_CDP", key)), 0600); err != nil {
			t.Fatal(err)
		}
		var output strings.Builder
		err := run([]string{"-C", root, "inspect"}, &output)
		if key != "CUSTOM_CDP" {
			if err == nil || !strings.Contains(err.Error(), "both set") || !strings.Contains(err.Error(), key) {
				t.Fatalf("collision %q: %v", key, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		plain := strings.Join(strings.Fields(output.String()), " ")
		for _, want := range []string{"Chrome bridge declared host browser debugging via CUSTOM_CDP", "project description", "Brave Search bridge declared", "Basecamp bridge declared", "GWS bridge declared", "calendar events list"} {
			if !strings.Contains(plain, want) {
				t.Errorf("missing %q in %s", want, plain)
			}
		}
		if strings.Contains(plain, "hidden-key") {
			t.Fatal("inspection exposed secret lookup name")
		}
	}
}
