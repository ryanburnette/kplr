package cli

import (
	"encoding/json"
	"fmt"

	"github.com/ryanburnette/kplr/bridge/inference"
	"github.com/ryanburnette/kplr/internal/runtime/colima"
	"github.com/ryanburnette/kplr/internal/skills"
)

type legacyConfig struct {
	Version     int                  `json:"version"`
	Runtime     colima.Firewall      `json:"colima"`
	Git         repositoryConfig     `json:"git_bridge"`
	Codex       *inferenceConfig     `json:"codex_inference"`
	Chat        *inference.ChatRoute `json:"openai_chat_inference"`
	Basecamp    bool                 `json:"basecamp_bridge"`
	DockerFiles []string             `json:"docker_files"`
	Shell       string               `json:"shell"`
	Tools       colima.Tools         `json:"tools"`
	Mounts      []colima.Mount       `json:"mounts"`
	Skills      []skills.Selection   `json:"skills"`
	Bridges     []chromeConfig       `json:"bridges"`
}

func (c legacyConfig) componentRecipe() (recipe, error) {
	result := recipe{Version: 5, Components: make(map[string]componentSpec)}
	add := func(name, kind string, settings any) error {
		data, err := json.Marshal(settings)
		if err != nil {
			return fmt.Errorf("translate %s settings: %w", name, err)
		}
		result.Components[name] = componentSpec{kind, data}
		return nil
	}
	chrome := chromeConfig{}
	var declared []colima.BridgeDescription
	for _, bridge := range c.Bridges {
		if bridge.Name == "Chrome" && chrome.Name == "" {
			chrome = bridge
			continue
		}
		declared = append(declared, colima.BridgeDescription{Name: bridge.Name, Scope: bridge.Scope})
	}
	runtime := colima.Config{Firewall: c.Runtime, DockerFiles: c.DockerFiles, Shell: c.Shell, Tools: c.Tools, Mounts: c.Mounts, DeclaredBridges: declared}
	for _, entry := range []struct {
		name, kind string
		settings   any
		enabled    bool
	}{
		{"sandbox", "runtime/colima-compose", runtime, true},
		{"codex-version", "build/codex-version", codexVersionConfig{}, true},
		{"bridge-client", "build/bridge-client", bridgeClientConfig{}, true},
		{"skills", "mount/host-skills", skillsConfig{Selections: c.Skills}, true},
		{"chrome", "bridge/chrome", chrome, true},
		{"git", "bridge/git", c.Git, true},
		{"codex", "bridge/codex-inference", c.Codex, c.Codex != nil},
		{"chat", "bridge/chat-inference", c.Chat, c.Chat != nil},
		{"basecamp", "bridge/basecamp", struct{}{}, c.Basecamp},
	} {
		if entry.enabled {
			if err := add(entry.name, entry.kind, entry.settings); err != nil {
				return recipe{}, err
			}
		}
	}
	return result, nil
}
