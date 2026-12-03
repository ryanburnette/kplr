package main

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

//go:embed codex-agent.sh
var codexAgentLauncher []byte

type codexAgentConfig struct {
	SandboxMode   string `json:"sandbox_mode"`
	DisableDaemon bool   `json:"disable_daemon"`
}

func configureCodexAgent(c codexAgentConfig) (component, error) {
	switch c.SandboxMode {
	case "":
		c.SandboxMode = "read-only"
	case "read-only", "workspace-write", "danger-full-access":
	default:
		return nil, fmt.Errorf("invalid Codex sandbox mode %q", c.SandboxMode)
	}
	return c, nil
}

func (c codexAgentConfig) inspect(w io.Writer, _ string) {
	fmt.Fprintf(w, "Codex agent\tconfigured\tinner sandbox %q, daemon disabled: %t\n", c.SandboxMode, c.DisableDaemon)
}

func (c codexAgentConfig) prepare(p *launchPlan) error {
	directory := filepath.Join(p.directory, "codex-agent")
	if err := os.Mkdir(directory, 0700); err != nil {
		return fmt.Errorf("create Codex adapter build context: %w", err)
	}
	if err := os.WriteFile(filepath.Join(directory, "codex"), codexAgentLauncher, 0600); err != nil {
		return fmt.Errorf("write Codex adapter: %w", err)
	}
	p.environment["KPLR_CODEX_AGENT_CONTEXT"] = directory
	p.environment["KPLR_CODEX_SANDBOX_MODE"] = c.SandboxMode
	p.environment["KPLR_CODEX_DISABLE_DAEMON"] = strconv.FormatBool(c.DisableDaemon)
	return nil
}
