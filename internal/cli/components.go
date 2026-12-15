package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/ryanburnette/kplr/bridge/basecamp"
	"github.com/ryanburnette/kplr/bridge/git"
	"github.com/ryanburnette/kplr/bridge/inference"
	"github.com/ryanburnette/kplr/internal/launch"
	"github.com/ryanburnette/kplr/internal/runtime/apple"
	"github.com/ryanburnette/kplr/internal/runtime/colima"
	"github.com/ryanburnette/kplr/internal/skills"
	"github.com/ryanburnette/kplr/internal/terminal"
)

type componentSpec struct {
	Type   string          `json:"type"`
	Config json.RawMessage `json:"config"`
}

type recipe struct {
	Version    int                      `json:"version"`
	Components map[string]componentSpec `json:"components"`
}

type component interface {
	Inspect(*terminal.Table, string)
	Prepare(*launch.Plan) error
}

type componentType struct {
	decode func(json.RawMessage) (component, error)
	bridge launch.BridgeWorker
	serve  func() error
}

func componentConfig[T any](configure func(T) (component, error)) componentType {
	return componentType{decode: func(data json.RawMessage) (component, error) {
		var settings T
		if err := decodeObject(data, &settings); err != nil {
			return nil, err
		}
		return configure(settings)
	}}
}

type workerComponent struct {
	component
	bridge launch.BridgeWorker
}

func (c workerComponent) Prepare(p *launch.Plan) error {
	if err := c.component.Prepare(p); err != nil {
		return err
	}
	p.Bridges = append(p.Bridges, c.bridge)
	return nil
}

func bridgeType[T any](configure func(T) (component, error), bridge launch.BridgeWorker, serve func() error) componentType {
	entry := componentConfig(func(value T) (component, error) {
		instance, err := configure(value)
		if err != nil {
			return nil, err
		}
		return workerComponent{instance, bridge}, nil
	})
	entry.bridge, entry.serve = bridge, serve
	return entry
}

var componentTypes = map[string]componentType{
	"agent/codex":             componentConfig(configureCodexAgent),
	"agent/opencode":          componentConfig(configureOpenCode),
	"agent/pi":                componentConfig(configurePi),
	"agent/launcher":          componentConfig(configureProjectAgent),
	"runtime/apple-container": runtimeType(apple.New),
	"runtime/colima-compose":  runtimeType(colima.New),
	"mount/host-skills":       componentConfig(configureSkills),
	"bridge/chrome":           componentConfig(configureChrome),
	"bridge/brave-search":     bridgeType(configureBraveSearch, launch.BridgeWorker{Worker: "brave-search-serve", TokenEnv: "KPLR_BRAVE_SEARCH_TOKEN", EndpointEnv: "KPLR_BRAVE_SEARCH_URL", Prefix: "http://", Suffix: ""}, serveBraveSearch),
	"build/codex-version":     componentConfig(configureCodexVersion),
	"build/bridge-client":     componentConfig(configureBridgeClient),
	"bridge/git":              repositoryBridge(gitbridge.Git, "bridge-serve"),
	"bridge/gh":               repositoryBridge(gitbridge.GH, "gh-serve"),
	"bridge/tea":              repositoryBridge(gitbridge.Tea, "tea-serve"),
	"bridge/codex-inference": bridgeType(configureCodex, launch.BridgeWorker{Worker: "inference-serve", TokenEnv: "KPLR_INFERENCE_TOKEN", EndpointEnv: "KPLR_INFERENCE_URL", Prefix: "http://", Suffix: "/v1"}, func() error {
		return inference.Serve(os.Getenv("KPLR_INFERENCE_MODEL"), os.Getenv("KPLR_INFERENCE_TOKEN"), os.Getenv("KPLR_CODEX_AUTH"))
	}),
	"bridge/chat-inference": bridgeType(configureChat, launch.BridgeWorker{Worker: "chat-inference-serve", TokenEnv: "KPLR_CHAT_TOKEN", EndpointEnv: "KPLR_CHAT_URL", Prefix: "http://", Suffix: "/v1"}, func() error {
		var route inference.ChatRoute
		if err := json.Unmarshal([]byte(os.Getenv("KPLR_CHAT_ROUTE")), &route); err != nil {
			return fmt.Errorf("read chat inference route: %w", err)
		}
		return route.Serve(os.Getenv("KPLR_CHAT_TOKEN"))
	}),
	"bridge/gws": bridgeType(configureGWS, launch.BridgeWorker{Worker: "gws-serve", TokenEnv: "KPLR_GWS_TOKEN", EndpointEnv: "KPLR_GWS_URL", Prefix: "http://"}, serveGWS),
	"bridge/basecamp": bridgeType(configureBasecamp, launch.BridgeWorker{Worker: "basecamp-serve", TokenEnv: "KPLR_BASECAMP_TOKEN", EndpointEnv: "KPLR_BASECAMP_URL", Prefix: "http://", Suffix: ""}, func() error {
		return basecampbridge.Serve(os.Getenv("KPLR_BASECAMP_TOKEN"))
	}),
}

type recipeComponent struct {
	name string
	component
}

type runtimeComponent interface {
	component
	Launch(*launch.Plan, []string) error
}

func runtimeType[T any, R runtimeComponent](configure func(T) (R, error)) componentType {
	return componentConfig(func(settings T) (component, error) {
		runtime, err := configure(settings)
		if err != nil {
			return nil, err
		}
		return runtime, nil
	})
}

type projectRecipe struct {
	components []recipeComponent
	runtime    runtimeComponent
}

func decodeObject(data []byte, target any) error {
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return errors.New("expected a JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.Decode(new(json.RawMessage)) != io.EOF {
		return errors.New("expected exactly one JSON object")
	}
	return nil
}

func readRecipe(root string) (projectRecipe, error) {
	data, err := os.ReadFile(filepath.Join(root, ".kplr", "config.json"))
	if err != nil {
		return projectRecipe{}, fmt.Errorf("open project manifest: %w", err)
	}
	var version struct{ Version int }
	if err := json.Unmarshal(data, &version); err != nil {
		return projectRecipe{}, fmt.Errorf("read manifest version: %w", err)
	}
	var manifest recipe
	switch version.Version {
	case 4:
		var old legacyConfig
		if err := decodeObject(data, &old); err != nil {
			return projectRecipe{}, fmt.Errorf("decode version 4 manifest: %w", err)
		}
		manifest, err = old.componentRecipe()
		if err != nil {
			return projectRecipe{}, err
		}
	case 5:
		if err := decodeObject(data, &manifest); err != nil {
			return projectRecipe{}, fmt.Errorf("decode version 5 manifest: %w", err)
		}
	default:
		return projectRecipe{}, fmt.Errorf("unsupported manifest version %d", version.Version)
	}
	var project projectRecipe
	var matchHostVersion bool
	var gitRepos []gitbridge.Repository
	bridgeEnv := make(map[string]string)
	seen := make(map[string]string)
	outputs := make(map[string]string)
	for _, name := range slices.Sorted(maps.Keys(manifest.Components)) {
		spec := manifest.Components[name]
		if !skills.ValidName(name) {
			return projectRecipe{}, fmt.Errorf("invalid component name %q", name)
		}
		entry, ok := componentTypes[spec.Type]
		if !ok {
			return projectRecipe{}, fmt.Errorf("component %q has unknown type %q", name, spec.Type)
		}
		if previous, exists := seen[spec.Type]; exists {
			return projectRecipe{}, fmt.Errorf("components %q and %q both use %q, which supports one instance per recipe", previous, name, spec.Type)
		}
		instance, err := entry.decode(spec.Config)
		if err != nil {
			return projectRecipe{}, fmt.Errorf("component %q (%s): %w", name, spec.Type, err)
		}
		if agent, ok := instance.(codexAgentConfig); ok {
			matchHostVersion = agent.MatchHostVersion
		}
		if worker, ok := instance.(workerComponent); ok {
			if config, ok := worker.component.(repositoryConfig); ok && config.service == gitbridge.Git {
				gitRepos = config.Repositories
			}
		}
		endpoint := entry.bridge.EndpointEnv
		if chrome, ok := instance.(chromeConfig); ok {
			endpoint = chrome.EndpointEnv
		}
		token := entry.bridge.TokenEnv
		for _, key := range []string{endpoint, token, launch.LegacyEnvironmentName(endpoint), launch.LegacyEnvironmentName(token)} {
			if key == "" {
				continue
			}
			if previous, exists := bridgeEnv[key]; exists {
				return projectRecipe{}, fmt.Errorf("bridges %q and %q both set %q", previous, name, key)
			}
			bridgeEnv[key] = name
		}
		if launcher, ok := instance.(interface{ launcherSlot() string }); ok {
			slot := launcher.launcherSlot()
			if previous, exists := outputs[slot]; exists {
				return projectRecipe{}, fmt.Errorf("components %q and %q both provide agent launcher slot %q", previous, name, slot)
			}
			outputs[slot] = name
		}
		if runtime, ok := instance.(runtimeComponent); ok {
			if project.runtime != nil {
				return projectRecipe{}, errors.New("recipe requires exactly one runtime component")
			}
			project.runtime = runtime
		}
		seen[spec.Type] = name
		project.components = append(project.components, recipeComponent{name, instance})
	}
	for _, r := range gitRepos {
		if legacy := r.LegacyService(); legacy != "" && seen["bridge/"+string(legacy)] != "" {
			return projectRecipe{}, fmt.Errorf("move all %s operations from bridge/git to bridge/%s", r.Forge, legacy)
		}
	}
	if matchHostVersion && seen["build/codex-version"] != "" {
		return projectRecipe{}, errors.New("use either agent/codex match_host_version or build/codex-version")
	}
	if project.runtime == nil {
		return projectRecipe{}, errors.New("recipe requires a runtime component")
	}
	return project, nil
}
