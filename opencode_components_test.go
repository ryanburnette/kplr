package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOpenCodeSeedsSettingsOnce(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	dir := filepath.Join(home, "opencode")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cli.json"), []byte(`{"theme":{"name":"catppuccin"},"plugins":["unwanted"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	launchHome := t.TempDir()
	adapter, err := configureOpenCode(openCodeAgentConfig{SeedHostPreferences: true, Executable: "/usr/bin/true"})
	if err != nil {
		t.Fatal(err)
	}
	plan := &launchPlan{directory: t.TempDir(), environment: map[string]string{}}
	if err := adapter.prepare(plan); err != nil {
		t.Fatal(err)
	}
	run := func() {
		t.Helper()
		cmd := exec.Command("/bin/sh", filepath.Join(plan.environment["KPLR_AGENT_OPENCODE_CONTEXT"], "launcher"))
		cmd.Env = append(cmd.Environ(), "XDG_CONFIG_HOME="+launchHome, "KPLR_OPENCODE_PREFERENCES="+plan.environment["KPLR_OPENCODE_PREFERENCES"], "KPLR_OPENCODE_EXECUTABLE="+plan.environment["KPLR_OPENCODE_EXECUTABLE"])
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("launch: %v: %s", err, data)
		}
	}
	run()
	file := filepath.Join(launchHome, "opencode", "cli.json")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.TrimSpace(data), []byte(`{"theme":{"name":"catppuccin"}}`)) {
		t.Fatalf("seed = %s", data)
	}
	updated := []byte(`{"session":{"sidebar":"auto"}}`)
	if err := os.WriteFile(file, updated, 0600); err != nil {
		t.Fatal(err)
	}
	run()
	data, err = os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, updated) {
		t.Fatalf("launch replaced edited settings: %s", data)
	}
}
