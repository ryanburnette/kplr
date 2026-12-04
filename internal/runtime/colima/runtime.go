package colima

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/ryanburnette/kplr/internal/launch"
	"github.com/ryanburnette/kplr/internal/terminal"
)

//go:embed launcher.sh
var colimaLauncher string

var firewallName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var interfaceName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,15}$`)

type BridgeDescription struct {
	Name  string `json:"name,omitempty"`
	Scope string `json:"scope,omitempty"`
}

type Firewall struct {
	FirewallTable   string `json:"firewall_table"`
	BridgeInterface string `json:"bridge_interface"`
}

type Mount struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Access string `json:"access"`
}

type Tools struct {
	Host      []string `json:"host"`
	Container []string `json:"container"`
}

type Config struct {
	Firewall    Firewall `json:"firewall"`
	DockerFiles []string `json:"docker_files"`
	Shell       string   `json:"shell"`
	Tools       Tools    `json:"tools"`
	Mounts      []Mount  `json:"mounts"`

	DeclaredBridges []BridgeDescription `json:"declared_bridges"`
}

func New(cfg Config) (Config, error) {
	if !firewallName.MatchString(cfg.Firewall.FirewallTable) || !interfaceName.MatchString(cfg.Firewall.BridgeInterface) {
		return Config{}, errors.New("Colima requires a valid firewall table and bridge interface")
	}
	for _, file := range cfg.DockerFiles {
		if !filepath.IsLocal(file) {
			return Config{}, fmt.Errorf("Docker file %q must be relative to the project", file)
		}
	}
	for _, m := range cfg.Mounts {
		if !path.IsAbs(m.Target) || (m.Access != "ro" && m.Access != "rw") {
			return Config{}, fmt.Errorf("mount %q requires an absolute target and ro or rw access", m.Name)
		}
	}
	return cfg, nil
}

func (c Config) Inspect(w *terminal.Table, root string) {
	w.AddRow("Runtime", "declared", fmt.Sprintf("Colima, firewall %q on %q", c.Firewall.FirewallTable, c.Firewall.BridgeInterface))
	for _, file := range c.DockerFiles {
		w.AddRow("Docker file", launch.FileStatus(root, file), fmt.Sprintf("%q", file))
	}
	if c.Shell != "" {
		w.AddRow("Shell", "declared", fmt.Sprintf("%q", c.Shell))
	}
	for _, tool := range c.Tools.Host {
		location, err := exec.LookPath(tool)
		if err != nil {
			w.AddRow("Host tool", "missing", fmt.Sprintf("%q", tool))
			continue
		}
		w.AddRow("Host tool", "found", fmt.Sprintf("%q → %q", tool, location))
	}
	for _, tool := range c.Tools.Container {
		w.AddRow("Container tool", "declared", fmt.Sprintf("%q", tool))
	}
	for _, m := range c.Mounts {
		w.AddRow("Mount", "declared "+m.Access, fmt.Sprintf("%q → %q", m.Name, m.Target))
	}
	for _, b := range c.DeclaredBridges {
		w.AddRow("Bridge", "declared", fmt.Sprintf("%q — %q", b.Name, b.Scope))
	}
}

func (c Config) Prepare(p *launch.Plan) error {
	p.Environment["KPLR_SANDBOX_UID"] = strconv.Itoa(os.Getuid())
	p.Environment["KPLR_SANDBOX_GID"] = strconv.Itoa(os.Getgid())
	return nil
}

func (c Config) Launch(p *launch.Plan, args []string) error {
	launch.AddLegacyEnvironment(p.Environment)
	files, err := skillComposeFiles(p.Root, p.Directory, c.DockerFiles, p.Skills)
	if err != nil {
		return err
	}
	if files != "" {
		p.Environment["COMPOSE_FILE"] = files
		p.Environment["COMPOSE_PATH_SEPARATOR"] = "|"
	}
	planFile := filepath.Join(p.Directory, "launch.sh")
	if err := os.WriteFile(planFile, []byte(shellPlan(p)), 0600); err != nil {
		return fmt.Errorf("write launch plan: %w", err)
	}
	var endpointRules strings.Builder
	for _, endpoint := range p.HostEndpoints {
		fmt.Fprintf(&endpointRules, "ip daddr %s tcp dport %s accept\n", endpoint.Address, endpoint.Port)
	}
	launcher := exec.Command("/bin/sh")
	launcher.Dir = p.Root
	environment := append(launcher.Environ(),
		"KPLR_FIREWALL_TABLE="+c.Firewall.FirewallTable,
		"KPLR_BRIDGE_INTERFACE="+c.Firewall.BridgeInterface,
		"KPLR_BINARY="+p.Binary,
		"KPLR_RUNTIME_DIR="+p.Directory,
		"KPLR_HOST_ENDPOINT_RULES="+endpointRules.String(),
	)
	command := append([]string{"sh", "-c", colimaLauncher, "kplr run"}, args...)
	if err := os.Chdir(p.Root); err != nil {
		return fmt.Errorf("enter project directory: %w", err)
	}
	if err := syscall.Exec("/bin/sh", command, environment); err != nil {
		return fmt.Errorf("start Colima sandbox: %w", err)
	}
	return nil
}
