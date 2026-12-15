package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/ryanburnette/kplr/internal/launch"
	"github.com/ryanburnette/kplr/internal/terminal"
)

func Main() int {
	// The Colima launcher uses the same status template as the CLI.
	if len(os.Args) == 4 && os.Args[1] == "__status" && (os.Args[2] == "run" || os.Args[2] == "error") {
		if err := terminal.Status(os.Stderr, os.Args[2], os.Args[3]); err != nil {
			return 1
		}
		return 0
	}
	if err := run(os.Args[1:], os.Stdout); err != nil {
		var workloadExit launch.WorkloadExit
		if errors.As(err, &workloadExit) {
			return workloadExit.Code
		}
		_ = terminal.Status(os.Stderr, "error", err.Error())
		return 1
	}
	return 0
}

func run(args []string, output io.Writer) error {
	if len(args) == 1 {
		for _, entry := range componentTypes {
			if entry.serve != nil && entry.bridge.Worker == args[0] {
				return entry.serve()
			}
		}
	}
	flags := flag.NewFlagSet("kplr", flag.ContinueOnError)
	flags.SetOutput(output)
	projectDir := flags.String("C", ".", "project directory")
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
	root, err := filepath.Abs(*projectDir)
	if err != nil {
		return fmt.Errorf("resolve project directory: %w", err)
	}
	project, err := readRecipe(root)
	if err != nil {
		return err
	}
	switch args[0] {
	case "inspect":
		w := new(terminal.Table)
		project.runtime.Inspect(w, root)
		for _, instance := range project.components {
			if _, ok := instance.component.(runtimeComponent); !ok {
				instance.Inspect(w, root)
			}
		}
		return w.Write(output, "inspect", root, "SURFACE", "STATUS", "DETAIL")
	case "skills":
		for _, instance := range project.components {
			if skills, ok := instance.component.(skillsConfig); ok {
				return skillsCommand(root, skills.Selections, args[1:], output)
			}
		}
		return skillsCommand(root, nil, args[1:], output)
	}
	binary, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate kplr: %w", err)
	}
	directory, err := os.MkdirTemp("", "kplr-runtime-")
	if err != nil {
		return fmt.Errorf("create .kplr runtime directory: %w", err)
	}
	defer os.RemoveAll(directory)
	plan := &launch.Plan{Root: root, Directory: directory, Binary: binary, Environment: make(map[string]string)}
	if err := project.runtime.Prepare(plan); err != nil {
		return fmt.Errorf("prepare runtime: %w", err)
	}
	for _, kind := range slices.Sorted(maps.Keys(componentTypes)) {
		entry := componentTypes[kind]
		if entry.serve != nil {
			plan.ClearBridgeEnv = append(plan.ClearBridgeEnv, entry.bridge.TokenEnv, entry.bridge.EndpointEnv)
		}
	}
	for _, instance := range project.components {
		if _, ok := instance.component.(runtimeComponent); ok {
			continue
		}
		if err := instance.Prepare(plan); err != nil {
			return fmt.Errorf("prepare component %q: %w", instance.name, err)
		}
	}
	return project.runtime.Launch(plan, args[1:])
}
