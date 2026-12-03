package main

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
)

//go:embed colima.sh
var colimaLauncher string

var firewallName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var interfaceName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,15}$`)

type colimaFirewall struct {
	FirewallTable   string `json:"firewall_table"`
	BridgeInterface string `json:"bridge_interface"`
}

type mount struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Access string `json:"access"`
}

type toolInventory struct {
	Host      []string `json:"host"`
	Container []string `json:"container"`
}

type colimaConfig struct {
	Firewall    colimaFirewall `json:"firewall"`
	DockerFiles []string       `json:"docker_files"`
	Shell       string         `json:"shell"`
	Tools       toolInventory  `json:"tools"`
	Mounts      []mount        `json:"mounts"`

	DeclaredBridges []chromeConfig `json:"declared_bridges"`
}

func configureColima(cfg colimaConfig) (component, error) {
	if !firewallName.MatchString(cfg.Firewall.FirewallTable) || !interfaceName.MatchString(cfg.Firewall.BridgeInterface) {
		return nil, errors.New("Colima requires a valid firewall table and bridge interface")
	}
	for _, file := range cfg.DockerFiles {
		if !filepath.IsLocal(file) {
			return nil, fmt.Errorf("Docker file %q must be relative to the project", file)
		}
	}
	for _, m := range cfg.Mounts {
		if !path.IsAbs(m.Target) || (m.Access != "ro" && m.Access != "rw") {
			return nil, fmt.Errorf("mount %q requires an absolute target and ro or rw access", m.Name)
		}
	}
	return cfg, nil
}

func (c colimaConfig) inspect(w *cliTable, root string) {
	w.row("Runtime", "declared", fmt.Sprintf("Colima, firewall %q on %q", c.Firewall.FirewallTable, c.Firewall.BridgeInterface))
	for _, file := range c.DockerFiles {
		w.row("Docker file", fileStatus(root, file), fmt.Sprintf("%q", file))
	}
	if c.Shell != "" {
		w.row("Shell", "declared", fmt.Sprintf("%q", c.Shell))
	}
	for _, tool := range c.Tools.Host {
		location, err := exec.LookPath(tool)
		if err != nil {
			w.row("Host tool", "missing", fmt.Sprintf("%q", tool))
			continue
		}
		w.row("Host tool", "found", fmt.Sprintf("%q → %q", tool, location))
	}
	for _, tool := range c.Tools.Container {
		w.row("Container tool", "declared", fmt.Sprintf("%q", tool))
	}
	for _, m := range c.Mounts {
		w.row("Mount", "declared "+m.Access, fmt.Sprintf("%q → %q", m.Name, m.Target))
	}
	for _, b := range c.DeclaredBridges {
		b.inspect(w, root)
	}
}

func (c colimaConfig) prepare(p *launchPlan) error {
	p.environment["KPLR_SANDBOX_UID"] = strconv.Itoa(os.Getuid())
	p.environment["KPLR_SANDBOX_GID"] = strconv.Itoa(os.Getgid())
	return nil
}

func (c colimaConfig) launch(p *launchPlan, args []string) error {
	files, err := skillComposeFiles(p.root, p.directory, c.DockerFiles, p.skills)
	if err != nil {
		return err
	}
	if files != "" {
		p.environment["COMPOSE_FILE"] = files
		p.environment["COMPOSE_PATH_SEPARATOR"] = "|"
	}
	planFile := filepath.Join(p.directory, "launch.sh")
	if err := os.WriteFile(planFile, []byte(p.shellPlan()), 0600); err != nil {
		return fmt.Errorf("write launch plan: %w", err)
	}
	var endpointRules strings.Builder
	for _, endpoint := range p.hostEndpoints {
		fmt.Fprintf(&endpointRules, "ip daddr %s tcp dport %s accept\n", endpoint.address, endpoint.port)
	}
	launcher := exec.Command("/bin/sh")
	launcher.Dir = p.root
	environment := append(launcher.Environ(),
		"KPLR_FIREWALL_TABLE="+c.Firewall.FirewallTable,
		"KPLR_BRIDGE_INTERFACE="+c.Firewall.BridgeInterface,
		"KPLR_BINARY="+p.binary,
		"KPLR_RUNTIME_DIR="+p.directory,
		"KPLR_HOST_ENDPOINT_RULES="+endpointRules.String(),
	)
	command := append([]string{"sh", "-c", colimaLauncher, "kplr run"}, args...)
	if err := os.Chdir(p.root); err != nil {
		return fmt.Errorf("enter project directory: %w", err)
	}
	if err := syscall.Exec("/bin/sh", command, environment); err != nil {
		return fmt.Errorf("start Colima sandbox: %w", err)
	}
	return nil
}
