package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"

	"github.com/ryanburnette/kplr/agent"
)

func (openCodeAgentConfig) launcherSlot() string { return "opencode" }

type openCodeAgentConfig struct {
	Executable          string              `json:"executable"`
	Standalone          bool                `json:"standalone"`
	SeedHostPreferences bool                `json:"seed_host_preferences"`
	Preferences         openCodePreferences `json:"preferences"`
}

type openCodePreferences struct {
	Theme struct {
		Name string `json:"name,omitempty"`
		Mode string `json:"mode,omitempty"`
	} `json:"theme,omitzero"`
	Session struct {
		Sidebar  string `json:"sidebar,omitempty"`
		Thinking string `json:"thinking,omitempty"`
	} `json:"session,omitzero"`
	Tabs struct {
		Mode string `json:"mode,omitempty"`
	} `json:"tabs,omitzero"`
}

func configureOpenCode(c openCodeAgentConfig) (component, error) {
	if c.Executable == "" {
		c.Executable = "/usr/local/bin/opencode-cli"
	}
	if !path.IsAbs(c.Executable) {
		return nil, errors.New("OpenCode executable requires an absolute container path")
	}
	return c, nil
}

func (c openCodeAgentConfig) inspect(w *cliTable, _ string) {
	w.row("OpenCode agent", "configured", fmt.Sprintf("%q, standalone: %t, seed host preferences: %t", c.Executable, c.Standalone, c.SeedHostPreferences))
}

func (c openCodeAgentConfig) prepare(p *launchPlan) error {
	prefs := c.Preferences
	if c.SeedHostPreferences {
		hostConfig := os.Getenv("XDG_CONFIG_HOME")
		var err error
		// OpenCode uses XDG paths, including on macOS.
		if hostConfig == "" {
			var home string
			home, err = os.UserHomeDir()
			hostConfig = filepath.Join(home, ".config")
		}
		if err != nil {
			return fmt.Errorf("locate host OpenCode settings: %w", err)
		}
		data, err := os.ReadFile(filepath.Join(hostConfig, "opencode", "cli.json"))
		if err == nil {
			if err := json.Unmarshal(data, &prefs); err != nil {
				return fmt.Errorf("read host OpenCode terminal preferences: %w", err)
			}
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("read host OpenCode terminal preferences: %w", err)
		}
	}
	data, err := json.Marshal(prefs)
	if err != nil {
		return fmt.Errorf("encode OpenCode terminal preferences: %w", err)
	}
	directory, err := agent.WriteOpenCodeLauncher(p.directory)
	if err != nil {
		return err
	}
	p.environment["KPLR_AGENT_OPENCODE_CONTEXT"] = directory
	p.environment["KPLR_OPENCODE_PREFERENCES"] = string(data)
	p.environment["KPLR_OPENCODE_EXECUTABLE"] = c.Executable
	p.environment["KPLR_OPENCODE_STANDALONE"] = strconv.FormatBool(c.Standalone)
	return nil
}
