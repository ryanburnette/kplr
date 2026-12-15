package cli

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/ryanburnette/kplr/internal/agent"
	"github.com/ryanburnette/kplr/internal/launch"
	"github.com/ryanburnette/kplr/internal/terminal"
)

func (codexAgentConfig) launcherSlot() string { return "default" }

type codexAgentConfig struct {
	MatchHostVersion bool   `json:"match_host_version"`
	SandboxMode      string `json:"sandbox_mode"`
	DisableDaemon    bool   `json:"disable_daemon"`
	Executable       string `json:"executable"`
	Inference        string `json:"inference"`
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

func (c codexAgentConfig) Inspect(w *terminal.Table, _ string) {
	if c.MatchHostVersion {
		codexVersionConfig{}.Inspect(w, "")
	}
	w.AddRow("Codex agent", "configured", fmt.Sprintf("%q, %s inference, inner sandbox %q, daemon disabled: %t", c.Executable, c.Inference, c.SandboxMode, c.DisableDaemon))
}

func (c codexAgentConfig) Prepare(p *launch.Plan) error {
	if c.MatchHostVersion {
		if err := (codexVersionConfig{}).Prepare(p); err != nil {
			return err
		}
	}
	directory, err := agent.WriteCodexLauncher(p.Directory)
	if err != nil {
		return err
	}
	p.Environment["KPLR_AGENT_CONTEXT"] = directory
	p.Environment["KPLR_CODEX_AGENT_CONTEXT"] = directory
	p.Environment["KPLR_CODEX_SANDBOX_MODE"] = c.SandboxMode
	p.Environment["KPLR_CODEX_DISABLE_DAEMON"] = strconv.FormatBool(c.DisableDaemon)
	p.Environment["KPLR_CODEX_EXECUTABLE"] = c.Executable
	p.Environment["KPLR_CODEX_INFERENCE"] = c.Inference
	return nil
}

var agentSlot = regexp.MustCompile(`^[a-z][a-z0-9]*$`)

type projectAgentConfig struct {
	Slot     string `json:"slot"`
	Launcher string `json:"launcher"`
}

func (c projectAgentConfig) launcherSlot() string {
	if c.Slot == "" {
		return "default"
	}
	return c.Slot
}

func configureProjectAgent(c projectAgentConfig) (component, error) {
	if c.Slot != "" && !agentSlot.MatchString(c.Slot) {
		return nil, errors.New("agent launcher slot requires lowercase letters and digits")
	}
	if !filepath.IsLocal(c.Launcher) || filepath.Clean(c.Launcher) == "." {
		return nil, errors.New("agent launcher must be a file relative to .kplr")
	}
	return c, nil
}

func (c projectAgentConfig) Inspect(w *terminal.Table, _ string) {
	w.AddRow("Agent launcher", "declared", fmt.Sprintf("%q under .kplr", c.Launcher))
}

func (c projectAgentConfig) Prepare(p *launch.Plan) error {
	root, err := os.OpenRoot(filepath.Join(p.Root, ".kplr"))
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
	slot, output := c.launcherSlot(), "KPLR_AGENT_CONTEXT"
	if slot != "default" {
		output = "KPLR_AGENT_" + strings.ToUpper(slot) + "_CONTEXT"
	}
	directory, err := agent.WriteLauncher(p.Directory, slot, script, "")
	if err != nil {
		return err
	}
	p.Environment[output] = directory
	return nil
}

type piAgentConfig struct {
	Executable string `json:"executable"`
}

func (piAgentConfig) launcherSlot() string { return "pi" }

func configurePi(c piAgentConfig) (component, error) {
	if c.Executable == "" {
		c.Executable = "/usr/local/bin/pi"
	}
	if !path.IsAbs(c.Executable) {
		return nil, errors.New("Pi executable requires an absolute container path")
	}
	return c, nil
}

func (c piAgentConfig) Inspect(w *terminal.Table, _ string) {
	w.AddRow("Pi agent", "configured", fmt.Sprintf("%q", c.Executable))
}

func (c piAgentConfig) Prepare(p *launch.Plan) error {
	directory, err := agent.WritePiLauncher(p.Directory)
	if err != nil {
		return err
	}
	p.Environment["KPLR_AGENT_PI_CONTEXT"] = directory
	p.Environment["KPLR_PI_EXECUTABLE"] = c.Executable
	return nil
}
