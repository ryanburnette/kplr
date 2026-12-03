package main

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/ryanburnette/kplr/bridge/basecamp"
	"github.com/ryanburnette/kplr/bridge/git"
	"github.com/ryanburnette/kplr/bridge/inference"
)

//go:embed colima.sh
var colimaLauncher string

//go:embed go.mod bridge/git/*.go bridge/basecamp/client/*.go bridge/client/main.go
var bridgeSources embed.FS

type inferenceConfig struct {
	Model string `json:"model"`
}

type gitBridgeConfig struct {
	Repositories []gitbridge.Repository `json:"repositories"`
}

var firewallName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var interfaceName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,15}$`)

type colimaRuntime struct {
	FirewallTable   string `json:"firewall_table"`
	BridgeInterface string `json:"bridge_interface"`
}

type mount struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Access string `json:"access"`
}

type bridge struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

type config struct {
	ChatInference  *inference.ChatRoute `json:"openai_chat_inference"`
	BasecampBridge bool                 `json:"basecamp_bridge"`
	Version        int                  `json:"version"`
	Runtime        colimaRuntime        `json:"colima"`
	GitBridge      gitBridgeConfig      `json:"git_bridge"`
	Inference      *inferenceConfig     `json:"codex_inference"`
	DockerFiles    []string             `json:"docker_files"`
	Shell          string               `json:"shell"`
	Tools          struct {
		Host      []string `json:"host"`
		Container []string `json:"container"`
	} `json:"tools"`
	Skills  []skillSelection `json:"skills"`
	Mounts  []mount          `json:"mounts"`
	Bridges []bridge         `json:"bridges"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, output io.Writer) error {
	if len(args) == 1 && args[0] == "basecamp-serve" {
		return basecampbridge.Serve(os.Getenv("KPLR_BASECAMP_TOKEN"))
	}
	if len(args) == 1 && args[0] == "chat-inference-serve" {
		var route inference.ChatRoute
		if err := json.Unmarshal([]byte(os.Getenv("KPLR_CHAT_ROUTE")), &route); err != nil {
			return fmt.Errorf("read chat inference route: %w", err)
		}
		return route.Serve(os.Getenv("KPLR_CHAT_TOKEN"))
	}
	if len(args) == 1 && args[0] == "inference-serve" {
		return inference.Serve(os.Getenv("KPLR_INFERENCE_MODEL"), os.Getenv("KPLR_INFERENCE_TOKEN"), os.Getenv("KPLR_CODEX_AUTH"))
	}
	if len(args) == 1 && args[0] == "bridge-serve" {
		return gitbridge.Run("git-bridge", []string{"serve"})
	}
	flags := flag.NewFlagSet("kplr", flag.ContinueOnError)
	flags.SetOutput(output)
	project := flags.String("C", ".", "project directory")
	flags.Usage = func() {
		fmt.Fprintln(output, "Usage: kplr [-C directory] inspect | skills [command ...] | run [command ...]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	args = flags.Args()
	if len(args) == 0 || args[0] == "help" {
		flags.Usage()
		return nil
	}
	switch args[0] {
	case "inspect":
		if len(args) != 1 {
			return errors.New("inspect takes no command arguments")
		}
	case "run", "skills":
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	root, err := filepath.Abs(*project)
	if err != nil {
		return fmt.Errorf("resolve project directory: %w", err)
	}
	cfg, err := readConfig(root)
	if err != nil {
		return err
	}
	if args[0] == "skills" {
		return skillsCommand(root, cfg.Skills, args[1:], output)
	}
	if args[0] == "inspect" {
		return inspect(output, root, cfg)
	}
	if err := os.Chdir(root); err != nil {
		return fmt.Errorf("enter project directory: %w", err)
	}
	binary, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate kplr: %w", err)
	}
	runtimeDir, err := os.MkdirTemp("", "kplr-runtime-")
	if err != nil {
		return fmt.Errorf("create kplr runtime directory: %w", err)
	}
	defer os.RemoveAll(runtimeDir)
	composeFiles, err := skillComposeFiles(root, runtimeDir, cfg)
	if err != nil {
		return err
	}
	bridgeContext := filepath.Join(runtimeDir, "gitbridge")
	if err := writeBridgeContext(bridgeContext); err != nil {
		return err
	}
	model := ""
	if cfg.Inference != nil {
		model = cfg.Inference.Model
	}
	gitPolicy, err := json.Marshal(cfg.GitBridge.Repositories)
	if err != nil {
		return fmt.Errorf("encode Git repository policy: %w", err)
	}
	chatRoute := ""
	if cfg.ChatInference != nil {
		encoded, err := json.Marshal(cfg.ChatInference)
		if err != nil {
			return fmt.Errorf("encode chat inference route: %w", err)
		}
		chatRoute = string(encoded)
	}
	for name, value := range map[string]string{
		"KPLR_SKILL_COMPOSE_FILES": composeFiles,
		"KPLR_CHAT_ROUTE":          chatRoute,
		"KPLR_INFERENCE_MODEL":     model,
		"KPLR_BASECAMP_ENABLED":    strconv.FormatBool(cfg.BasecampBridge),
		"KPLR_FIREWALL_TABLE":      cfg.Runtime.FirewallTable,
		"KPLR_BRIDGE_INTERFACE":    cfg.Runtime.BridgeInterface,
		"KPLR_BINARY":              binary,
		"KPLR_RUNTIME_DIR":         runtimeDir,
		"KPLR_GIT_BRIDGE_CONTEXT":  bridgeContext,
		"KPLR_GIT_REPOSITORIES":    string(gitPolicy),
	} {
		if err := os.Setenv(name, value); err != nil {
			return fmt.Errorf("set runtime configuration %s: %w", name, err)
		}
	}
	command := append([]string{"sh", "-c", colimaLauncher, "kplr run"}, args[1:]...)
	if err := syscall.Exec("/bin/sh", command, os.Environ()); err != nil {
		return fmt.Errorf("start Colima sandbox: %w", err)
	}
	return nil
}

func readConfig(root string) (config, error) {
	var cfg config
	file, err := os.Open(filepath.Join(root, ".kplr", "config.json"))
	if err != nil {
		return cfg, fmt.Errorf("open project manifest: %w", err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("decode project manifest: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return cfg, errors.New("project manifest must contain exactly one JSON object")
	}
	if cfg.Version != 4 {
		return cfg, fmt.Errorf("unsupported manifest version %d", cfg.Version)
	}
	if !firewallName.MatchString(cfg.Runtime.FirewallTable) || !interfaceName.MatchString(cfg.Runtime.BridgeInterface) {
		return cfg, errors.New("colima requires a valid firewall table and bridge interface")
	}
	if err := gitbridge.ValidateRepositories(cfg.GitBridge.Repositories); err != nil {
		return cfg, fmt.Errorf("git_bridge: %w", err)
	}
	if cfg.Inference != nil && !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`).MatchString(cfg.Inference.Model) {
		return cfg, errors.New("codex_inference requires a valid model name")
	}
	if cfg.ChatInference != nil {
		if err := cfg.ChatInference.Validate(); err != nil {
			return cfg, err
		}
	}
	for _, file := range cfg.DockerFiles {
		if !filepath.IsLocal(file) {
			return cfg, fmt.Errorf("Docker file %q must be relative to the project", file)
		}
	}
	if err := validateSkills(cfg.Skills); err != nil {
		return cfg, err
	}
	for _, m := range cfg.Mounts {
		if !path.IsAbs(m.Target) || (m.Access != "ro" && m.Access != "rw") {
			return cfg, fmt.Errorf("mount %q requires an absolute target and ro or rw access", m.Name)
		}
	}
	return cfg, nil
}

func inspect(output io.Writer, root string, cfg config) error {
	w := tabwriter.NewWriter(output, 0, 0, 3, ' ', tabwriter.DiscardEmptyColumns)
	fmt.Fprintf(w, "kplr inspect\t%s\n\n", root)
	fmt.Fprintln(w, "SURFACE\tSTATUS\tDETAIL")
	fmt.Fprintf(w, "Runtime\tdeclared\tColima, firewall %q on %q\n", cfg.Runtime.FirewallTable, cfg.Runtime.BridgeInterface)
	for _, file := range cfg.DockerFiles {
		fmt.Fprintf(w, "Docker file\t%s\t%q\n", fileStatus(root, file), file)
	}
	if cfg.Shell != "" {
		fmt.Fprintf(w, "Shell\tdeclared\t%q\n", cfg.Shell)
	}
	for _, tool := range cfg.Tools.Host {
		location, err := exec.LookPath(tool)
		if err != nil {
			fmt.Fprintf(w, "Host tool\tmissing\t%q\n", tool)
			continue
		}
		fmt.Fprintf(w, "Host tool\tfound\t%q → %q\n", tool, location)
	}
	for _, tool := range cfg.Tools.Container {
		fmt.Fprintf(w, "Container tool\tdeclared\t%q\n", tool)
	}
	for _, m := range cfg.Mounts {
		fmt.Fprintf(w, "Mount\tdeclared %s\t%q → %q\n", m.Access, m.Name, m.Target)
	}
	catalog, catalogErr := skillCatalog()
	for _, skill := range cfg.Skills {
		status := "selected rw"
		if skill.readOnly() {
			status = "selected ro"
		}
		source, err := skillSource(catalog, skill.Name)
		if catalogErr != nil || err != nil {
			fmt.Fprintf(w, "Skill\tmissing\t%q\n", skill.Name)
			continue
		}
		fmt.Fprintf(w, "Skill\t%s\t%q → %q\n", status, source, skillTarget+skill.Name)
	}
	if cfg.Inference != nil {
		fmt.Fprintf(w, "Codex inference\tconfigured\t%q via ChatGPT on the Mac; credentials stay on the host\n", cfg.Inference.Model)
	}
	if cfg.ChatInference != nil {
		fmt.Fprintf(w, "Chat inference\tconfigured\t%q via %q; credentials stay on the host\n", cfg.ChatInference.Model, cfg.ChatInference.Endpoint)
	}
	if cfg.BasecampBridge {
		fmt.Fprintln(w, "Basecamp CLI bridge\tconfigured\tall account API operations allowed by the Mac Basecamp login")
	}
	fmt.Fprintln(w, "Git bridge\tconfigured\tkplr, credentials stay on the host")
	for _, repository := range cfg.GitBridge.Repositories {
		fmt.Fprintf(w, "Git bridge\t%s\t%q (SSH port %d): %s\n", repository.Forge, repository.Host+"/"+repository.Repo, repository.SSHPort, strings.Join(repository.Allow, ", "))
	}
	for _, b := range cfg.Bridges {
		fmt.Fprintf(w, "Bridge\tdeclared\t%q — %q\n", b.Name, b.Scope)
	}
	return w.Flush()
}

func writeBridgeContext(contextDir string) error {
	return fs.WalkDir(bridgeSources, ".", func(source string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("read bundled bridge source: %w", err)
		}
		if entry.IsDir() {
			return nil
		}
		target := source
		if source == "bridge/client/main.go" {
			target = "main.go"
		}
		file := filepath.Join(contextDir, target)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			return fmt.Errorf("create bridge build context: %w", err)
		}
		data, err := bridgeSources.ReadFile(source)
		if err != nil {
			return fmt.Errorf("read bundled bridge source %s: %w", source, err)
		}
		if err := os.WriteFile(file, data, 0600); err != nil {
			return fmt.Errorf("write bridge build context %s: %w", target, err)
		}
		return nil
	})
}

func fileStatus(root, file string) string {
	info, err := os.Stat(filepath.Join(root, file))
	if err == nil && info.Mode().IsRegular() {
		return "present"
	}
	if errors.Is(err, os.ErrNotExist) {
		return "missing"
	}
	return "unavailable"
}
