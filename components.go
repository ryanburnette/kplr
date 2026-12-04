package main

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
	"strings"

	"github.com/ryanburnette/kplr/bridge/basecamp"
	"github.com/ryanburnette/kplr/bridge/git"
	"github.com/ryanburnette/kplr/bridge/inference"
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
	inspect(*cliTable, string)
	prepare(*launchPlan) error
}

type componentType struct {
	decode func(json.RawMessage) (component, error)
	bridge hostBridge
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
	bridge hostBridge
}

func (c workerComponent) prepare(p *launchPlan) error {
	if err := c.component.prepare(p); err != nil {
		return err
	}
	p.bridges = append(p.bridges, c.bridge)
	return nil
}

func bridgeType[T any](configure func(T) (component, error), bridge hostBridge, serve func() error) componentType {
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
	"agent/launcher":          componentConfig(configureProjectAgent),
	"runtime/apple-container": componentConfig(configureApple),
	"runtime/colima-compose":  componentConfig(configureColima),
	"mount/host-skills":       componentConfig(configureSkills),
	"bridge/chrome":           componentConfig(configureChrome),
	"bridge/brave-search":     bridgeType(configureBrave, hostBridge{"brave-search-serve", "KPLR_BRAVE_TOKEN", "KPLR_BRAVE_URL", "http://", ""}, serveBrave),
	"build/codex-version":     componentConfig(configureCodexVersion),
	"build/bridge-client":     componentConfig(configureBridgeClient),
	"bridge/git": bridgeType(configureGit, hostBridge{"bridge-serve", "KPLR_GIT_BRIDGE_TOKEN", "KPLR_GIT_BRIDGE", "", ""}, func() error {
		return gitbridge.Run("git-bridge", []string{"serve"})
	}),
	"bridge/codex-inference": bridgeType(configureCodex, hostBridge{"inference-serve", "KPLR_INFERENCE_TOKEN", "KPLR_INFERENCE_URL", "http://", "/v1"}, func() error {
		return inference.Serve(os.Getenv("KPLR_INFERENCE_MODEL"), os.Getenv("KPLR_INFERENCE_TOKEN"), os.Getenv("KPLR_CODEX_AUTH"))
	}),
	"bridge/chat-inference": bridgeType(configureChat, hostBridge{"chat-inference-serve", "KPLR_CHAT_TOKEN", "KPLR_CHAT_URL", "http://", "/v1"}, func() error {
		var route inference.ChatRoute
		if err := json.Unmarshal([]byte(os.Getenv("KPLR_CHAT_ROUTE")), &route); err != nil {
			return fmt.Errorf("read chat inference route: %w", err)
		}
		return route.Serve(os.Getenv("KPLR_CHAT_TOKEN"))
	}),
	"bridge/basecamp": bridgeType(configureBasecamp, hostBridge{"basecamp-serve", "KPLR_BASECAMP_TOKEN", "KPLR_BASECAMP_URL", "http://", ""}, func() error {
		return basecampbridge.Serve(os.Getenv("KPLR_BASECAMP_TOKEN"))
	}),
}

type recipeComponent struct {
	name string
	component
}

type runtimeComponent interface {
	component
	launch(*launchPlan, []string) error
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
	seen := make(map[string]string)
	outputs := make(map[string]string)
	for _, name := range slices.Sorted(maps.Keys(manifest.Components)) {
		spec := manifest.Components[name]
		if !skillName.MatchString(name) {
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
	if project.runtime == nil {
		return projectRecipe{}, errors.New("recipe requires a runtime component")
	}
	return project, nil
}

type launchPlan struct {
	root, directory, binary string
	environment             map[string]string
	skills                  []skillSelection
	bridges                 []hostBridge
	appleContainer          bool
	hostEndpoints           []hostEndpoint
}

func (p *launchPlan) shellPlan() string {
	var script strings.Builder
	script.WriteString("unset BU_CDP_WS\n")
	for _, kind := range slices.Sorted(maps.Keys(componentTypes)) {
		entry := componentTypes[kind]
		if entry.serve != nil {
			fmt.Fprintf(&script, "unset %s %s\n", entry.bridge.token, entry.bridge.endpoint)
		}
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
	for _, name := range slices.Sorted(maps.Keys(p.environment)) {
		fmt.Fprintf(&script, "export %s=%s\n", name, quote(p.environment[name]))
	}
	script.WriteString("fn_start_all_bridges() {\n:\n")
	for _, b := range p.bridges {
		script.WriteString("fn_start_bridge")
		for _, arg := range []string{b.worker, b.token, b.endpoint, b.prefix, b.suffix} {
			script.WriteString(" " + quote(arg))
		}
		script.WriteByte('\n')
	}
	script.WriteString("}\n")
	return script.String()
}

type hostBridge struct {
	worker, token, endpoint, prefix, suffix string
}

type hostEndpoint struct {
	address, port string
}
