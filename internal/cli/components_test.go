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
	for _, key := range []string{"KPLR_BRAVE_SEARCH_TOKEN", "KPLR_BRAVE_SEARCH_URL", "KPLR_BRAVE_TOKEN", "KPLR_BRAVE_URL", "CUSTOM_CDP"} {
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

func TestRecipeComposition(t *testing.T) {
	const runtime = `"dev.vm-1":{"type":"runtime/apple-container","config":{"image":"test","dockerfile":"Dockerfile","command":["/bin/sh"]}}`
	const colima = `"other":{"type":"runtime/colima-compose","config":{"firewall":{"firewall_table":"test","bridge_interface":"br-test"}}}`
	const codex = `"codex":{"type":"agent/codex","config":{"inference":"native"}}`
	const pi = `"pi":{"type":"agent/pi","config":{}}`
	const launcher = `"custom":{"type":"agent/launcher","config":{"launcher":"local.sh"}}`
	recipe := func(entries ...string) string {
		return `{"version":5,"components":{` + strings.Join(entries, ",") + `}}`
	}
	for _, tc := range []struct{ name, manifest, want string }{
		{"runtime only", recipe(runtime), ""},
		{"missing runtime", recipe(codex), "requires a runtime"},
		{"two runtimes", recipe(runtime, colima), "exactly one runtime"},
		{"unsupported version", `{"version":6}`, "unsupported manifest version 6"},
		{"missing version", `{}`, "unsupported manifest version"},
		{"unknown manifest field", `{"version":5,"extra":true}`, "unknown field"},
		{"invalid name", recipe(strings.Replace(runtime, "dev.vm-1", "dev/vm", 1)), "invalid component name"},
		{"missing config", recipe(runtime, `"agent":{"type":"agent/codex"}`), "expected a JSON object"},
		{"array config", recipe(runtime, `"agent":{"type":"agent/codex","config":[]}`), "expected a JSON object"},
		{"distinct slots", recipe(runtime, codex, pi, `"other":{"type":"agent/opencode","config":{}}`), ""},
		{"Pi slot conflict", recipe(runtime, pi, `"custom":{"type":"agent/launcher","config":{"launcher":"local.sh","slot":"pi"}}`), `both provide agent launcher slot "pi"`},
		{"relative Pi executable", recipe(runtime, `"pi":{"type":"agent/pi","config":{"executable":"bin/pi"}}`), "absolute container path"},
		{"default slot conflict", recipe(runtime, codex, launcher), `both provide agent launcher slot "default"`},
		{"invalid slot", recipe(runtime, `"other":{"type":"agent/launcher","config":{"launcher":"other.sh","slot":"2nd"}}`), "launcher slot requires"},
		{"repeated type", recipe(runtime, launcher, `"other":{"type":"agent/launcher","config":{"launcher":"other.sh","slot":"other"}}`), `both use "agent/launcher"`},
		{"version without adapter", recipe(runtime, `"version":{"type":"build/codex-version","config":{}}`), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, ".kplr"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, ".kplr", "config.json"), []byte(tc.manifest), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := readRecipe(root)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}
