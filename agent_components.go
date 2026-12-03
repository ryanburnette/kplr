package main

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"

	"github.com/ryanburnette/kplr/agent"
)

type codexAgentConfig struct {
	SandboxMode   string `json:"sandbox_mode"`
	DisableDaemon bool   `json:"disable_daemon"`
	Executable    string `json:"executable"`
	Inference     string `json:"inference"`
}

func configureCodexAgent(c codexAgentConfig) (component, error) {
	switch c.SandboxMode {
	case "":
		c.SandboxMode = "read-only"
	case "read-only", "workspace-write", "danger-full-access":
	default:
		return nil, fmt.Errorf("invalid Codex sandbox mode %q", c.SandboxMode)
	}
	if c.Executable == "" {
		c.Executable = "/usr/local/bin/codex-cli"
	}
	if !path.IsAbs(c.Executable) {
		return nil, errors.New("Codex executable requires an absolute container path")
	}
	switch c.Inference {
	case "":
		c.Inference = "bridge"
	case "bridge", "native":
	default:
		return nil, fmt.Errorf("invalid Codex inference mode %q", c.Inference)
	}
	return c, nil
}

func (c codexAgentConfig) inspect(w *cliTable, _ string) {
	w.row("Codex agent", "configured", fmt.Sprintf("%q, %s inference, inner sandbox %q, daemon disabled: %t", c.Executable, c.Inference, c.SandboxMode, c.DisableDaemon))
}

func (c codexAgentConfig) prepare(p *launchPlan) error {
	directory, err := agent.WriteCodexLauncher(p.directory)
	if err != nil {
		return err
	}
	p.environment["KPLR_AGENT_CONTEXT"] = directory
	p.environment["KPLR_CODEX_AGENT_CONTEXT"] = directory
	p.environment["KPLR_CODEX_SANDBOX_MODE"] = c.SandboxMode
	p.environment["KPLR_CODEX_DISABLE_DAEMON"] = strconv.FormatBool(c.DisableDaemon)
	p.environment["KPLR_CODEX_EXECUTABLE"] = c.Executable
	p.environment["KPLR_CODEX_INFERENCE"] = c.Inference
	return nil
}

type projectAgentConfig struct {
	Launcher string `json:"launcher"`
}

func configureProjectAgent(c projectAgentConfig) (component, error) {
	if !filepath.IsLocal(c.Launcher) || filepath.Clean(c.Launcher) == "." {
		return nil, errors.New("agent launcher must be a file relative to .kplr")
	}
	return c, nil
}

func (c projectAgentConfig) inspect(w *cliTable, _ string) {
	w.row("Agent launcher", "declared", fmt.Sprintf("%q under .kplr", c.Launcher))
}

func (c projectAgentConfig) prepare(p *launchPlan) error {
	root, err := os.OpenRoot(filepath.Join(p.root, ".kplr"))
	if err != nil {
		return fmt.Errorf("open project component directory: %w", err)
	}
	defer root.Close()
	info, err := root.Stat(c.Launcher)
	if err != nil {
		return fmt.Errorf("stat project agent launcher: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("project agent launcher must be a regular file")
	}
	script, err := root.ReadFile(c.Launcher)
	if err != nil {
		return fmt.Errorf("read project agent launcher: %w", err)
	}
	directory, err := agent.WriteLauncher(p.directory, script, "")
	if err != nil {
		return err
	}
	p.environment["KPLR_AGENT_CONTEXT"] = directory
	return nil
}
