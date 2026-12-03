package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCodexAgentDefaultsToReadOnly(t *testing.T) {
	agent, err := configureCodexAgent(codexAgentConfig{})
	if err != nil {
		t.Fatal(err)
	}
	plan := &launchPlan{directory: t.TempDir(), environment: make(map[string]string)}
	if err := agent.prepare(plan); err != nil {
		t.Fatal(err)
	}
	if mode := plan.environment["KPLR_CODEX_SANDBOX_MODE"]; mode != "read-only" {
		t.Fatalf("sandbox mode = %q, want read-only", mode)
	}
	if _, err := os.Stat(filepath.Join(plan.environment["KPLR_CODEX_AGENT_CONTEXT"], "codex")); err != nil {
		t.Fatal(err)
	}
	if _, err := configureCodexAgent(codexAgentConfig{SandboxMode: "unrestricted"}); err == nil {
		t.Fatal("accepted an invalid sandbox mode")
	}
}
