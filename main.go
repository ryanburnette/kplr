package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"syscall"
	"text/tabwriter"
)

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
	Version     int      `json:"version"`
	Launcher    string   `json:"launcher"`
	DockerFiles []string `json:"docker_files"`
	Shell       string   `json:"shell"`
	Tools       struct {
		Host      []string `json:"host"`
		Container []string `json:"container"`
	} `json:"tools"`
	Mounts  []mount  `json:"mounts"`
	Bridges []bridge `json:"bridges"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("kplr", flag.ContinueOnError)
	flags.SetOutput(output)
	project := flags.String("C", ".", "project directory")
	flags.Usage = func() {
		fmt.Fprintln(output, "Usage: kplr [-C directory] inspect | run [command ...]")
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
	case "run":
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
	if args[0] == "inspect" {
		return inspect(output, root, cfg)
	}
	launcher := filepath.Join(root, cfg.Launcher)
	if err := os.Chdir(root); err != nil {
		return fmt.Errorf("enter project directory: %w", err)
	}
	if err := syscall.Exec(launcher, append([]string{launcher}, args[1:]...), os.Environ()); err != nil {
		return fmt.Errorf("run launcher %q: %w", cfg.Launcher, err)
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
	if cfg.Version != 1 {
		return cfg, fmt.Errorf("unsupported manifest version %d", cfg.Version)
	}
	if !filepath.IsLocal(cfg.Launcher) || filepath.Clean(cfg.Launcher) == "." {
		return cfg, errors.New("launcher must be a path relative to the project")
	}
	for _, file := range cfg.DockerFiles {
		if !filepath.IsLocal(file) {
			return cfg, fmt.Errorf("Docker file %q must be relative to the project", file)
		}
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
	fmt.Fprintf(w, "Launcher\t%s\t%q\n", fileStatus(root, cfg.Launcher), cfg.Launcher)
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
	for _, b := range cfg.Bridges {
		fmt.Fprintf(w, "Bridge\tdeclared\t%q — %q\n", b.Name, b.Scope)
	}
	return w.Flush()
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
